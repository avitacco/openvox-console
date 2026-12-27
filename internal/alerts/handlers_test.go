package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

type api struct {
	t      *testing.T
	mux    *http.ServeMux
	scope  nodescope.Scope
	denied bool
	audit  []auditlog.Event
}

func newAPI(f *fixture) *api {
	a := &api{t: f.t, mux: http.NewServeMux(), scope: nodescope.Everything()}
	h := NewHandlers(f.store, func(*http.Request) (nodescope.Scope, error) { return a.scope, nil },
		func(_ *http.Request, e auditlog.Event) { a.audit = append(a.audit, e) })
	h.Register(a.mux, func(p string, next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if a.denied || p != "vulnerabilities:manage" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next(w, r)
		}
	})
	return a
}

func (a *api) do(method, path, body string, want int) map[string]any {
	a.t.Helper()
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/vulnerability-"+path, strings.NewReader(body)))
	if w.Code != want {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	if strings.Contains(w.Body.String(), "hunter2") {
		a.t.Errorf("%s %s answers with the credential: %s", method, path, w.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestHandlers_LifecycleIsAuditedWithoutCredentials(t *testing.T) {
	f := newFixture(t)
	a := newAPI(f)
	d := a.do("POST", "alert-destinations", `{"type":"pager","name":"p","config":{"name":"p"},"credentials":{"key":"hunter2"}}`, 201)
	id := d["id"].(string)
	r := a.do("POST", "alert-rules", fmt.Sprintf(`{"name":"r","destinations":[%q]}`, id), 201)
	rule := r["id"].(string)
	if r["matching"].(map[string]any)["total"].(float64) != 0 {
		t.Errorf("rule = %v", r)
	}
	a.do("GET", "alert-destinations", "", 200)
	a.do("GET", "alert-rules", "", 200)
	a.do("PUT", "alert-rules/"+rule, `{"enabled":false}`, 200)
	a.do("PUT", "alert-destinations/"+id, `{"credentials":{"key":"hunter2-again"}}`, 200)
	if got := a.do("DELETE", "alert-destinations/"+id, "", 409); got["error"] != "used by r" {
		t.Errorf("deleting one in use = %v", got)
	}
	if got := a.do("POST", "alert-destinations/test", fmt.Sprintf(`{"id":%q}`, id), 200); got["sent"] != true {
		t.Errorf("test = %v", got)
	}
	a.do("POST", "alert-destinations", `{"type":"pager","name":"","config":{}}`, 400)
	a.do("POST", "alert-rules", `{"nam":"typo"}`, 400)
	a.do("DELETE", "alert-rules/"+rule, "", 204)
	a.do("DELETE", "alert-destinations/"+id, "", 204)
	a.do("DELETE", "alert-destinations/"+id, "", 404)

	var actions []string
	for _, e := range a.audit {
		actions = append(actions, strings.TrimPrefix(e.Action, "vulnerability.alert."))
	}
	if got, want := strings.Join(actions, " "), "destination.created rule.created rule.updated destination.updated destination.tested rule.deleted destination.deleted"; got != want {
		t.Errorf("audited %s, want %s", got, want)
	}
	if s, _ := json.Marshal(a.audit); strings.Contains(string(s), "hunter2") {
		t.Errorf("the audit log holds the credential: %s", s)
	}
}

func TestHandlers_Refusals(t *testing.T) {
	f := newFixture(t)
	a := newAPI(f)
	routes := [][2]string{{"GET", "alerts"}, {"POST", "alerts/x/dismiss"}, {"GET", "alert-deliveries"}, {"GET", "alert-rules"}, {"POST", "alert-rules"},
		{"POST", "alert-rules/preview"}, {"PUT", "alert-rules/x"}, {"DELETE", "alert-rules/x"}, {"GET", "alert-destination-types"}, {"GET", "alert-destinations"},
		{"POST", "alert-destinations"}, {"POST", "alert-destinations/test"}, {"PUT", "alert-destinations/x"}, {"DELETE", "alert-destinations/x"}}
	a.scope = nodescope.Of("n1")
	for _, r := range routes {
		if got := a.do(r[0], r[1], "{}", 403); !strings.Contains(fmt.Sprint(got["error"]), "whole fleet") {
			t.Errorf("%v: %v, want the reason", r, got)
		}
	}
	a.scope, a.denied = nodescope.Everything(), true
	for _, r := range routes {
		a.do(r[0], r[1], "{}", 403)
	}
}

func TestHandlers_AlertsDismissAndDeliveries(t *testing.T) {
	f, p, _ := started(t)
	a := newAPI(f)
	f.sync(p, map[string]bool{"n1": false, "n2": false})
	f.step()
	list := a.do("GET", "alerts", "", 200)
	item := list["items"].([]any)[0].(map[string]any)
	if item["state"] != StateUnconfirmed || item["unknownNodes"].(float64) != 2 {
		t.Errorf("alert = %v", item)
	}
	a.do("POST", "alerts/"+item["id"].(string)+"/dismiss", "", 200)
	a.do("POST", "alerts/"+item["id"].(string)+"/dismiss", "", 409)
	a.do("POST", "alerts/not-an-id/dismiss", "", 404)
	if got := a.do("GET", "alerts?state=ended", "", 200); got["total"].(float64) != 1 {
		t.Errorf("ended = %v", got)
	}
	if got := a.do("GET", "alert-deliveries?pageSize=2", "", 200); got["total"].(float64) != 6 || len(got["items"].([]any)) != 2 {
		t.Errorf("deliveries = %v", got)
	}
	if len(a.audit) != 1 || a.audit[0].Action != "vulnerability.alert.dismissed" {
		t.Errorf("audit = %v", a.audit)
	}
}

func TestDestination_CredentialsStayWithTheirServer(t *testing.T) {
	f := newFixture(t)
	f.store.types = Types()
	ctx := context.Background()
	config := func(host string) Config {
		return Config{"host": host, "from": "c@example.com", "to": "a@example.com", "username": "u"}
	}
	d, err := f.store.CreateDestination(ctx, DestinationInput{Type: ptr("email"), Name: ptr("m"), Config: config("mail.example.com"), Secrets: Secrets{"password": "hunter2"}})
	f.must(err)
	moved := DestinationInput{Config: config("elsewhere.example.com")}
	if _, _, err := f.store.UpdateDestination(ctx, d.ID, moved); err == nil || !strings.Contains(err.Error(), "password: enter it again") {
		t.Errorf("moving to another server = %v, want the password asked for", err)
	}
	if err := f.store.Test(ctx, d.ID, moved); err == nil || !strings.Contains(err.Error(), "enter it again") {
		t.Errorf("testing another server = %v, want the password asked for", err)
	}
	moved.Secrets = Secrets{"password": "hunter3"}
	_, _, err = f.store.UpdateDestination(ctx, d.ID, moved)
	f.must(err)
	// A server that needs no sign-in any more.
	c := config("elsewhere.example.com")
	delete(c, "username")
	_, after, err := f.store.UpdateDestination(ctx, d.ID, DestinationInput{Config: c, Secrets: Secrets{"password": ""}})
	f.must(err)
	if len(after.SecretFields) != 0 {
		t.Errorf("credentials still set: %v", after.SecretFields)
	}
}

// The page translates what the types say about their settings, for which
// the texts have to be in its source.
func TestFieldTextsAreInThePage(t *testing.T) {
	page, err := os.ReadFile("../../frontend/src/vulnerability-alerts.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range Types() {
		for _, field := range typ.Fields {
			texts := []string{field.Label, field.Help}
			for _, o := range field.Options {
				texts = append(texts, o.Label)
			}
			for _, text := range texts {
				if text != "" && !strings.Contains(string(page), "N_('"+text+"')") {
					t.Errorf("%s %s: %q is not in the page", typ.ID, field.Name, text)
				}
			}
		}
	}
}
