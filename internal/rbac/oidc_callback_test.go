package rbac

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// callbackHandlers is a Handlers whose OIDC service talks to a fake
// provider, and the log it writes.
func callbackHandlers(t *testing.T) (*Handlers, *fakeIdentityProvider, *bytes.Buffer) {
	t.Helper()
	e := newPolicyEnv(t)
	idp := newFakeIdentityProvider(t, "subject-"+e.tag, e.name("sso-user"))
	var log bytes.Buffer
	svc := NewOIDCService(context.Background(), slog.New(slog.NewTextHandler(&log, nil)), e.store, e.issuer, OIDCConfig{
		Issuer: idp.server.URL, ClientID: idp.clientID, ClientSecret: "secret",
		RedirectURL: "https://console.example.test/callback", Scopes: "openid profile", UsernameClaim: "preferred_username",
	}, noopRecordSystemActivity, noopRecordAudit)
	if !svc.Configured() {
		t.Fatal("the OIDC service did not accept the fake identity provider")
	}
	return &Handlers{oidc: svc}, idp, &log
}

func callback(h *Handlers, query url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.oidcCallback(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?"+query.Encode(), nil))
	return rec
}

func wantRedirect(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || got != want {
		t.Errorf("answer = %d to %q, want %d to %q", rec.Code, got, http.StatusFound, want)
	}
}

func TestOIDCCallback_FailuresReturnToTheLoginPage(t *testing.T) {
	h, _, log := callbackHandlers(t)
	cases := []struct {
		name     string
		query    url.Values
		location string
		logged   []string
	}{
		{"the provider refuses the request",
			url.Values{"error": {"invalid_request"}, "error_description": {"Redirect URL is using an insecure protocol"}, "state": {"s"}},
			"/login.html?sso_error=refused", []string{"invalid_request", "Redirect URL is using an insecure protocol"}},
		{"the person is not allowed in",
			url.Values{"error": {"access_denied"}, "state": {"s"}},
			"/login.html?sso_error=denied", []string{"access_denied"}},
		{"an error wins over a code",
			url.Values{"error": {"server_error"}, "code": {"c"}, "state": {"s"}},
			"/login.html?sso_error=refused", []string{"server_error"}},
		{"nothing at all", url.Values{}, "/login.html?sso_error=failed", []string{"hasCode=false", "hasState=false"}},
		{"no code", url.Values{"state": {"s"}}, "/login.html?sso_error=failed", []string{"hasCode=false", "hasState=true"}},
		{"a state the console never issued",
			url.Values{"code": {"c"}, "state": {"never-issued"}},
			"/login.html?sso_error=expired", []string{ErrInvalidOIDCState.Error()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			log.Reset()
			wantRedirect(t, callback(h, tc.query), tc.location)
			for _, want := range tc.logged {
				if !strings.Contains(log.String(), want) {
					t.Errorf("log does not say %q: %s", want, log)
				}
			}
		})
	}
}

// Anyone can send a browser to the callback, so what it carries must not
// reach the login page, and must not fill the log.
func TestOIDCCallback_ProviderTextStaysOffThePageAndIsBoundedInTheLog(t *testing.T) {
	h, _, log := callbackHandlers(t)
	rec := callback(h, url.Values{
		"error":             {"call-this-number"},
		"error_description": {"line one\nlevel=ERROR forged " + strings.Repeat("x", 5000)},
	})
	wantRedirect(t, rec, "/login.html?sso_error=refused")
	if log.Len() > 1000 {
		t.Errorf("one callback wrote %d bytes to the log", log.Len())
	}
	if n := strings.Count(log.String(), "\n"); n != 1 {
		t.Errorf("one callback wrote %d log lines: %s", n, log)
	}
}

func TestOIDCCallback_ACodeTheProviderWillNotExchange(t *testing.T) {
	h, idp, log := callbackHandlers(t)
	authURL, err := h.oidc.AuthorizationURL(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	idp.server.Close()
	wantRedirect(t, callback(h, url.Values{"code": {"c"}, "state": {parsed.Query().Get("state")}}), "/login.html?sso_error=failed")
	if !strings.Contains(log.String(), "exchange authorization code") {
		t.Errorf("log does not say which step failed: %s", log)
	}
}

func TestOIDCCallback_SuccessStillDeliversTokens(t *testing.T) {
	h, idp, _ := callbackHandlers(t)
	authURL, err := h.oidc.AuthorizationURL(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	idp.mu.Lock()
	idp.nonce = parsed.Query().Get("nonce")
	idp.mu.Unlock()
	rec := callback(h, url.Values{"code": {"c"}, "state": {parsed.Query().Get("state")}})
	if got := rec.Header().Get("Location"); !strings.HasPrefix(got, "/oidc-callback.html#access_token=") {
		t.Errorf("Location = %q, want the tokens", got)
	}
}

func TestNewOIDCService_WarnsAboutAnInsecureRedirectURL(t *testing.T) {
	for redirectURL, want := range map[string]bool{
		"http://console.example.test/api/v1/auth/oidc/callback":  true,
		"HTTP://192.0.2.10:8080/api/v1/auth/oidc/callback":       true,
		"http://localhost.example.test/callback":                 true,
		"https://console.example.test/api/v1/auth/oidc/callback": false,
		"http://localhost:8080/api/v1/auth/oidc/callback":        false,
		"http://console.localhost/callback":                      false,
		"http://127.0.0.1:8080/callback":                         false,
		"http://[::1]:8080/callback":                             false,
		"":                                                       false,
	} {
		var log bytes.Buffer
		NewOIDCService(context.Background(), slog.New(slog.NewTextHandler(&log, nil)), nil, nil, OIDCConfig{
			Issuer: "http://127.0.0.1:1", RedirectURL: redirectURL,
		}, noopRecordSystemActivity, noopRecordAudit)
		if got := strings.Contains(log.String(), "CONSOLE_OIDC_REDIRECT_URL is a plain http"); got != want {
			t.Errorf("%q: warned = %v, want %v", redirectURL, got, want)
		}
	}
}
