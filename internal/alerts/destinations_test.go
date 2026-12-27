package alerts

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- PagerDuty ---

// fakePagerDuty refuses whatever PagerDuty's documentation does not allow,
// and keeps incidents as it does: by routing and deduplication key.
type fakePagerDuty struct {
	t      *testing.T
	mu     sync.Mutex
	hosts  []string
	open   map[string]pagerDutyEvent
	log    []string
	status []int // answers to give before working
}

func (p *fakePagerDuty) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	answer := func(code int) (*http.Response, error) {
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	}
	p.hosts = append(p.hosts, r.URL.String())
	lost := false
	if len(p.status) > 0 {
		code := p.status[0]
		p.status = p.status[1:]
		if code != 0 {
			return answer(code)
		}
		lost = true
	}
	if err := checkPagerDutyEvent(body); err != nil {
		p.t.Errorf("request is not as documented: %v\n%s", err, body)
		return answer(400)
	}
	var e pagerDutyEvent
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil || r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || len(body) > 512<<10 {
		p.t.Errorf("request is not as documented: %v %s", err, body)
		return answer(400)
	}
	if len(e.RoutingKey) != 32 || e.DedupKey == "" || len(e.DedupKey) > 255 {
		p.t.Errorf("keys are not as documented: %+v", e)
	}
	key := e.RoutingKey + e.DedupKey
	switch e.Action {
	case "trigger":
		if e.Payload == nil || e.Payload.Summary == "" || len([]rune(e.Payload.Summary)) > 1024 || e.Payload.Source == "" ||
			!slices.Contains([]string{"critical", "error", "warning", "info"}, e.Payload.Severity) {
			p.t.Errorf("payload is not as documented: %+v", e.Payload)
		}
		if _, ok := p.open[key]; ok {
			p.log = append(p.log, "updated "+e.Payload.Severity)
		} else {
			p.log = append(p.log, "opened "+e.Payload.Severity)
		}
		p.open[key] = e
	case "resolve":
		if _, ok := p.open[key]; ok {
			p.log = append(p.log, "resolved")
			delete(p.open, key)
		}
	default:
		p.t.Errorf("action %q", e.Action)
	}
	if lost {
		return nil, errors.New("connection reset")
	}
	return answer(202)
}

// checkPagerDutyEvent checks the JSON itself, by the names PagerDuty
// documents and not by our own struct, which would agree with its own typos:
// https://docs.pagerduty.com/developer/send-alert-event
// https://github.com/PagerDuty/api-schema/blob/main/reference/events-v2/openapiv3.json
func checkPagerDutyEvent(body []byte) error {
	var event map[string]any
	if err := json.Unmarshal(body, &event); err != nil {
		return err
	}
	text := func(limit int, allowed ...string) func(any) error {
		return func(v any) error {
			s, ok := v.(string)
			if !ok || s == "" || (limit > 0 && len([]rune(s)) > limit) || (len(allowed) > 0 && !slices.Contains(allowed, s)) {
				return fmt.Errorf("value %v is not allowed", v)
			}
			return nil
		}
	}
	address := func(v any) error {
		s, _ := v.(string)
		if u, err := url.Parse(s); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return fmt.Errorf("%v is not a URL", v)
		}
		return nil
	}
	object := func(fields map[string]func(any) error, required ...string) func(any) error {
		return func(v any) error {
			o, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%v is not an object", v)
			}
			for _, name := range required {
				if _, ok := o[name]; !ok {
					return fmt.Errorf("%s is missing", name)
				}
			}
			for name, value := range o {
				check, ok := fields[name]
				if !ok {
					return fmt.Errorf("%s is not a documented field", name)
				}
				if err := check(value); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			return nil
		}
	}
	link := object(map[string]func(any) error{"href": address, "text": text(0)}, "href")
	fields := map[string]func(any) error{
		"routing_key":  text(32),
		"event_action": text(0, "trigger", "acknowledge", "resolve"),
		"dedup_key":    text(255),
	}
	required := []string{"routing_key", "event_action", "dedup_key"}
	if event["event_action"] == "trigger" {
		required = append(required, "payload")
		fields["client"], fields["client_url"] = text(0), address
		fields["links"] = func(v any) error {
			list, ok := v.([]any)
			if !ok {
				return errors.New("not a list")
			}
			for _, l := range list {
				if err := link(l); err != nil {
					return err
				}
			}
			return nil
		}
		fields["payload"] = object(map[string]func(any) error{
			"summary":   text(1024),
			"source":    text(0),
			"severity":  text(0, "critical", "error", "warning", "info"),
			"component": text(0),
			"group":     text(0),
			"class":     text(0),
			"timestamp": func(v any) error {
				s, _ := v.(string)
				_, err := time.Parse(time.RFC3339, s)
				return err
			},
			"custom_details": func(v any) error {
				if _, ok := v.(map[string]any); !ok {
					return errors.New("not an object")
				}
				return nil
			},
		}, "summary", "source", "severity")
	}
	return object(fields, required...)(event)
}

const testRoutingKey = "0123456789abcdef0123456789abcdef"

func TestPagerDuty_StartRiseRepeatEnd(t *testing.T) {
	f := newFixture(t)
	fake := &fakePagerDuty{t: t, open: map[string]pagerDutyEvent{}}
	f.store.types = Types()
	f.store.deps.HTTPClient = &http.Client{Transport: fake}
	d, err := f.store.CreateDestination(context.Background(), DestinationInput{Type: ptr("pagerduty"), Name: ptr("pd"),
		Config: Config{"region": "eu"}, Secrets: Secrets{"routingKey": testRoutingKey}})
	f.must(err)
	f.rule("high", RuleInput{MinSeverity: ptr("high")}, d.ID)
	f.step()
	p := f.provider("osv")
	f.sync(p, both, sighting{"n1", "CVE-1", "high", true})
	fake.status = []int{0} // arrives, but the answer is lost
	f.step()
	f.clock = f.clock.Add(time.Minute)
	f.deliver()
	f.sync(p, both, crit("n1"))
	f.step()
	f.sync(p, both)
	f.step()
	if want := []string{"opened error", "updated error", "updated critical", "resolved"}; !slices.Equal(fake.log, want) {
		t.Errorf("PagerDuty saw %q, want %q", fake.log, want)
	}
	for _, h := range fake.hosts {
		if h != "https://events.eu.pagerduty.com/v2/enqueue" {
			t.Errorf("sent to %s", h)
		}
	}
	if len(fake.open) != 0 {
		t.Error("an incident is still open")
	}
	if err := f.store.Test(context.Background(), d.ID, DestinationInput{}); err != nil {
		t.Errorf("Test() = %v", err)
	}
	if n := len(fake.log); fake.log[n-2] != "opened info" || fake.log[n-1] != "resolved" {
		t.Errorf("test did %q, want an incident opened and resolved", fake.log[4:])
	}
}

// Every message type, with and without a known console address.
func TestPagerDuty_EveryMessageIsAsDocumented(t *testing.T) {
	alert := &AlertInfo{Kind: KindVulnerability, Vulnerability: "CVE-1", Severity: "high", PreviousSeverity: "low", AffectedNodes: 12,
		Nodes: []string{"n1", "n2"}, Packages: []PackageInfo{{Name: "curl", FixedVersion: "8.1"}}, EndReason: EndRecovered}
	summary := &Summary{Total: 21, BySeverity: map[string]int{"critical": 1, "low": 20}, MostSevere: []AlertInfo{*alert}}
	for typ, action := range map[string]string{
		TypeStarted: "trigger", TypeChanged: "trigger", TypeUnconfirmed: "trigger", TypeEnded: "resolve",
		TypeManyStarted: "trigger", TypeManyChanged: "trigger", TypeManyUnconfirmed: "trigger", TypeManyEnded: "resolve",
		TypeTest: "trigger resolve",
	} {
		for _, address := range []string{"", "https://console.example.com"} {
			var actions []string
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				body, _ := io.ReadAll(r.Body)
				t.Logf("%s: %s", typ, body)
				if err := checkPagerDutyEvent(body); err != nil {
					t.Errorf("%s: %v\n%s", typ, err, body)
				}
				var e struct {
					Action string `json:"event_action"`
				}
				_ = json.Unmarshal(body, &e)
				actions = append(actions, e.Action)
				return &http.Response{StatusCode: 202, Body: http.NoBody}, nil
			})}
			s, err := PagerDuty.New(Config{"region": "us"}, Secrets{"routingKey": testRoutingKey}, Deps{HTTPClient: client, ConsoleURL: address})
			if err != nil {
				t.Fatal(err)
			}
			m := Message{Type: typ, IncidentKey: "k", OccurredAt: time.Now(), Rule: &RuleRef{Name: "r"}, URL: address}
			if strings.HasPrefix(typ, "alerts.") {
				m.Summary = summary
			} else if typ != TypeTest {
				m.Alert = alert
			}
			if err := s.Send(context.Background(), m); err != nil {
				t.Errorf("%s: %v", typ, err)
			}
			if got := strings.Join(actions, " "); got != action {
				t.Errorf("%s sent %q, want %q", typ, got, action)
			}
		}
	}
}

func TestPagerDuty_LongNamesFit(t *testing.T) {
	fake := &fakePagerDuty{t: t, open: map[string]pagerDutyEvent{}}
	s, err := PagerDuty.New(Config{"region": "us"}, Secrets{"routingKey": testRoutingKey}, Deps{HTTPClient: &http.Client{Transport: fake}})
	if err != nil {
		t.Fatal(err)
	}
	m := Message{Type: TypeStarted, ID: "x", IncidentKey: "k", OccurredAt: time.Now(), Rule: &RuleRef{Name: "r"},
		Alert: &AlertInfo{Kind: KindProvider, Severity: "high", Provider: &ProviderHealth{Name: strings.Repeat("é", 3000), LastError: strings.Repeat("x", 1<<20)}}}
	if err := s.Send(context.Background(), m); err != nil {
		t.Error(err)
	}
}

// --- HTTP answers ---

func TestPost_Answers(t *testing.T) {
	var perm *PermanentError
	var after *RetryAfterError
	for code, permanentWanted := range map[int]bool{400: true, 401: true, 403: true, 404: true, 410: true, 302: true, 408: false, 429: false, 500: false, 503: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/elsewhere" {
				t.Error("the redirect was followed")
			}
			w.Header().Set("Location", "/elsewhere")
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(code)
			_, _ = io.WriteString(w, "internal details")
		}))
		err := post(context.Background(), srv.Client(), srv.URL+"/hook?token=s3cret", nil, []byte("{}"))
		srv.Close()
		if err == nil || errors.As(err, &perm) != permanentWanted {
			t.Errorf("%d: error = %v, want permanent %v", code, err, permanentWanted)
			continue
		}
		if strings.Contains(err.Error(), "internal details") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%d: error gives away too much: %v", code, err)
		}
		if !permanentWanted && (!errors.As(err, &after) || after.After != 7*time.Second) {
			t.Errorf("%d: Retry-After was not used: %v", code, err)
		}
	}
	srv := httptest.NewServer(nil)
	address := srv.URL + "/hook?token=s3cret"
	srv.Close()
	err := post(context.Background(), nil, address, nil, nil)
	if err == nil || errors.As(err, &perm) || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("unreachable: %v, want a passing error without the address", err)
	}
	if got := retryAfter("99999999999999", time.Now()); got != 24*time.Hour {
		t.Errorf("huge Retry-After = %v", got)
	}
}

// --- webhook ---

func TestWebhook_SignatureAndBody(t *testing.T) {
	const secret = "a-long-enough-secret"
	var body []byte
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header
	}))
	defer srv.Close()
	s, err := Webhook.New(Config{"url": srv.URL}, Secrets{"secret": secret}, Deps{})
	if err != nil {
		t.Fatal(err)
	}
	m := Message{Version: 1, ID: "event-1", Type: TypeStarted, OccurredAt: time.Now(), IncidentKey: "internal", Alert: &AlertInfo{Kind: KindVulnerability, Vulnerability: "CVE-1"}}
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	valid := func(timestamp string, body []byte) bool {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(timestamp + "." + string(body)))
		return hmac.Equal([]byte("v1="+hex.EncodeToString(mac.Sum(nil))), []byte(header.Get("X-OpenVox-Signature")))
	}
	ts := header.Get("X-OpenVox-Timestamp")
	if !valid(ts, body) {
		t.Error("a genuine request does not pass")
	}
	if valid(ts+"0", body) || valid(ts, append(slices.Clone(body), ' ')) {
		t.Error("a changed request passes")
	}
	if n, err := strconv.ParseInt(ts, 10, 64); err != nil || time.Since(time.Unix(n, 0)) > time.Minute {
		t.Errorf("timestamp = %q", ts)
	}
	if header.Get("X-OpenVox-Event-Id") != "event-1" || strings.Contains(string(body), "internal") {
		t.Errorf("header %v, body %s", header, body)
	}
}

func TestFields_Validate(t *testing.T) {
	for _, tt := range []struct {
		typ         Type
		field, good string
		bad         []string
	}{
		{Webhook, "url", "http://receiver.internal:8080/x", []string{"ftp://x", "receiver", "https://user:pw@x/"}},
		{Webhook, "secret", "sixteen-chars-ok", []string{"short"}},
		{PagerDuty, "routingKey", testRoutingKey, []string{"short", testRoutingKey + "0"}},
		{Email, "host", "mail.example.com", []string{"mail.example.com:25", "https://mail"}},
		{Email, "port", "465", []string{"0", "x", "70000"}},
		{Email, "from", "Console <c@example.com>", []string{"nobody", "a@b.c\r\nBcc: x@y.z"}},
		{Email, "to", "a@example.com, B <b@example.com>", []string{"a@example.com; b@example.com"}},
		{Email, "digestTime", "23:59", []string{"24:00", "8am"}},
		{Email, "timeZone", "America/New_York", []string{"Mars/Olympus", "Local"}},
	} {
		f, ok := tt.typ.field(tt.field)
		if !ok {
			t.Fatalf("%s has no field %s", tt.typ.ID, tt.field)
		}
		if err := f.Validate(tt.good); err != nil {
			t.Errorf("%s %q: %v", tt.field, tt.good, err)
		}
		for _, bad := range tt.bad {
			if f.Validate(bad) == nil {
				t.Errorf("%s accepts %q", tt.field, bad)
			}
		}
	}
}

// --- email ---

type mailServer struct {
	tls       *tls.Config
	implicit  bool
	startTLS  bool
	auth      string // methods offered
	refuse    string // command answered with a 550
	mu        sync.Mutex
	mails     []string
	passwords []string
	plaintext bool // a password came in unencrypted
}

func (s *mailServer) start(t *testing.T) (host, port string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	_, port, _ = net.SplitHostPort(ln.Addr().String())
	return "127.0.0.1", port
}

func (s *mailServer) serve(conn net.Conn) {
	defer func() { conn.Close() }()
	secure := s.implicit
	if secure {
		conn = tls.Server(conn, s.tls)
	}
	r := bufio.NewReader(conn)
	say := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
	say("220 test")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		verb := strings.ToUpper(strings.Fields(line + " x")[0])
		if verb == s.refuse {
			say("550 no")
			continue
		}
		switch verb {
		case "EHLO":
			say("250-test")
			if s.startTLS && !secure {
				say("250-STARTTLS")
			}
			if s.auth != "" {
				say("250-AUTH " + s.auth)
			}
			say("250 ok")
		case "STARTTLS":
			say("220 go")
			conn = tls.Server(conn, s.tls)
			r, secure = bufio.NewReader(conn), true
		case "AUTH":
			f := strings.Fields(line)
			var user, password string
			decode := func(v string) string { b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(v)); return string(b) }
			if f[1] == "PLAIN" {
				parts := strings.Split(decode(f[2]), "\x00")
				user, password = parts[1], parts[2]
			} else {
				say("334 VXNlcm5hbWU6")
				u, _ := r.ReadString('\n')
				say("334 UGFzc3dvcmQ6")
				p, _ := r.ReadString('\n')
				user, password = decode(u), decode(p)
			}
			s.mu.Lock()
			s.passwords = append(s.passwords, password)
			s.plaintext = s.plaintext || !secure
			s.mu.Unlock()
			if user != "user" || password != "right-password" {
				say("535 " + password + " is wrong")
				continue
			}
			say("235 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.mails = append(s.mails, b.String())
			s.mu.Unlock()
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

// testTLS returns a server's certificate and a client that trusts it.
func testTLS(t *testing.T) (server, client *tls.Config) {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	return &tls.Config{Certificates: srv.TLS.Certificates}, &tls.Config{RootCAs: roots}
}

func newEmail(t *testing.T, c Config, password string, trust *tls.Config) *email {
	t.Helper()
	c["from"], c["to"] = "Console <console@example.com>", "a@example.com, b@example.com"
	s, err := Email.New(Email.withDefaults(c), Secrets{"password": password}, Deps{})
	if err != nil {
		t.Fatal(err)
	}
	e := s.(*email)
	e.tls = trust
	return e
}

func TestEmail_Encryption(t *testing.T) {
	server, trust := testTLS(t)
	message := Message{ID: "id-1", Type: TypeTest}
	var perm *PermanentError
	for _, tt := range []struct {
		name     string
		srv      *mailServer
		security string
		password string
		sent     bool
		says     string
		final    bool
	}{
		{"TLS", &mailServer{implicit: true, auth: "PLAIN"}, "tls", "right-password", true, "", false},
		{"STARTTLS", &mailServer{startTLS: true, auth: "PLAIN LOGIN"}, "starttls", "right-password", true, "", false},
		{"LOGIN only", &mailServer{startTLS: true, auth: "LOGIN"}, "starttls", "right-password", true, "", false},
		{"no STARTTLS offered", &mailServer{auth: "PLAIN"}, "starttls", "right-password", false, "does not offer STARTTLS", true},
		{"no encryption with a password", &mailServer{auth: "PLAIN"}, "none", "right-password", false, "password was not sent", true},
		{"no encryption, no password", &mailServer{}, "none", "", true, "", false},
		{"wrong password", &mailServer{startTLS: true, auth: "PLAIN"}, "starttls", "wrong-password", false, "refused the user name or password (535)", true},
		{"recipient refused", &mailServer{refuse: "RCPT"}, "none", "", false, "refused the recipient", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.srv.tls = server
			host, port := tt.srv.start(t)
			e := newEmail(t, Config{"host": host, "port": port, "security": tt.security, "username": "user"}, tt.password, trust)
			err := e.Send(context.Background(), message)
			if (err == nil) != tt.sent || len(tt.srv.mails) > 0 != tt.sent {
				t.Fatalf("Send() = %v, %d mails", err, len(tt.srv.mails))
			}
			if err != nil && (!strings.Contains(err.Error(), tt.says) || errors.As(err, &perm) != tt.final || strings.Contains(err.Error(), "wrong-password")) {
				t.Errorf("error = %v, want %q, permanent %v", err, tt.says, tt.final)
			}
			if tt.srv.plaintext {
				t.Error("the password was sent unencrypted")
			}
		})
	}
	t.Run("untrusted certificate", func(t *testing.T) {
		srv := &mailServer{tls: server, implicit: true, auth: "PLAIN"}
		host, port := srv.start(t)
		if err := newEmail(t, Config{"host": host, "port": port, "security": "tls", "username": "user"}, "right-password", nil).Send(context.Background(), message); err == nil || len(srv.passwords) > 0 {
			t.Errorf("Send() = %v, want a refusal before the password", err)
		}
	})
	t.Run("silent server", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if err := newEmail(t, Config{"host": "127.0.0.1", "port": port, "security": "none"}, "", nil).Send(ctx, message); err == nil {
			t.Error("Send() succeeded")
		}
	})
}

func TestEmail_CheckRefusesAnUnprotectedPassword(t *testing.T) {
	has := func(string) bool { return true }
	if p := Email.Check(Config{"security": "none", "username": "u"}, has); p["security"] == "" {
		t.Error("a password without encryption is accepted")
	}
}

// parts decodes a mail into its headers and text and HTML bodies.
func parts(t *testing.T, raw string) (mail.Header, []string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("not a mail: %v\n%s", err, raw)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	mr := multipart.NewReader(m.Body, params["boundary"])
	for {
		p, err := mr.NextRawPart()
		if err == io.EOF {
			return m.Header, out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
}

func TestEmail_NamesCannotAddHeadersOrMarkup(t *testing.T) {
	srv := &mailServer{}
	host, port := srv.start(t)
	e := newEmail(t, Config{"host": host, "port": port, "security": "none"}, "", nil)
	name := "évil\r\nBcc: x@example.com\r\n\r\n<script>alert(1)</script>"
	m := Message{ID: "id-1", Type: TypeStarted, Rule: &RuleRef{Name: name},
		Alert: &AlertInfo{Kind: KindProvider, Provider: &ProviderHealth{Name: name}}}
	if err := e.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	h, bodies := parts(t, srv.mails[0])
	if h.Get("Bcc") != "" || h.Get("Message-Id") != "<id-1@example.com>" {
		t.Errorf("headers = %v", h)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(h.Get("Subject"))
	if !strings.Contains(subject, "évil Bcc: x@example.com") {
		t.Errorf("subject = %q", subject)
	}
	if len(bodies) != 2 || strings.Contains(bodies[1], "<script>") || !strings.Contains(bodies[1], "&lt;script&gt;") {
		t.Errorf("bodies = %q", bodies)
	}
}

func TestNextDigest(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tt := range []struct{ name, clock, zone, now, want string }{
		{"later today", "08:00", "Europe/Amsterdam", "2026-06-01T05:00:00Z", "2026-06-01T06:00:00Z"},
		{"exactly now is tomorrow", "08:00", "Europe/Amsterdam", "2026-06-01T06:00:00Z", "2026-06-02T06:00:00Z"},
		{"across the change to winter time", "08:00", "Europe/Amsterdam", "2026-10-24T07:00:00Z", "2026-10-25T07:00:00Z"},
		{"across the change to summer time", "08:00", "Europe/Amsterdam", "2026-03-28T08:00:00Z", "2026-03-29T06:00:00Z"},
	} {
		if got := nextDigest(tt.clock, tt.zone, at(tt.now)); !got.Equal(at(tt.want)) {
			t.Errorf("%s: %v, want %v", tt.name, got.UTC(), tt.want)
		}
	}
	// 02:30 does not exist on 29 March and comes twice on 25 October.
	for _, start := range []string{"2026-03-27T12:00:00Z", "2026-10-23T12:00:00Z"} {
		zone, _ := time.LoadLocation("Europe/Amsterdam")
		days := map[string]int{}
		now := at(start)
		for range 4 {
			now = nextDigest("02:30", "Europe/Amsterdam", now)
			days[now.In(zone).Format(time.DateOnly)]++
		}
		if len(days) != 4 {
			t.Errorf("from %s: digests on %v, want one a day", start, days)
		}
	}
}

func TestDigest(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	srv := &mailServer{}
	host, port := srv.start(t)
	f.store.types = Types()
	d, err := f.store.CreateDestination(ctx, DestinationInput{Type: ptr("email"), Name: ptr("daily"), Config: Config{
		"host": host, "port": port, "security": "none", "from": "c@example.com", "to": "a@example.com",
		"schedule": "digest", "digestTime": "08:00", "timeZone": "Europe/Amsterdam"}})
	f.must(err)
	f.rule("r", RuleInput{}, d.ID)
	f.step()
	p := f.provider("osv")
	f.sync(p, both, many(2, "critical")...)
	f.step()
	f.sync(p, both, append(many(2, "critical"), crit("n1"))...)
	f.step()
	f.sync(p, both, crit("n1"))
	f.step()
	if len(srv.mails) != 0 {
		t.Fatalf("%d mails before the digest is due", len(srv.mails))
	}
	f.clock = time.Date(2026, 9, 2, 6, 0, 30, 0, time.UTC)
	f.deliver()
	if len(srv.mails) != 1 {
		t.Fatalf("%d mails, want one digest", len(srv.mails))
	}
	h, bodies := parts(t, srv.mails[0])
	for _, want := range []string{"Started: 3", "Ended: 2", "Still active: 1", "CVE-1 (critical) on 1 node (rule: r)", "CVE-critical-000 fixed"} {
		if !strings.Contains(bodies[0], want) {
			t.Errorf("digest lacks %q:\n%s", want, bodies[0])
		}
	}
	if !strings.Contains(h.Get("Subject"), "3 started, 2 ended, 1 still active") {
		t.Errorf("subject = %q", h.Get("Subject"))
	}
	// Nothing happened since.
	f.clock = f.clock.Add(24 * time.Hour)
	f.deliver()
	if len(srv.mails) != 1 {
		t.Error("an empty digest was sent")
	}
}

// --- send test ---

func TestSendTest(t *testing.T) {
	server, _ := testTLS(t)
	f := newFixture(t)
	ctx := context.Background()
	f.store.types = Types()
	pd := &fakePagerDuty{t: t, open: map[string]pagerDutyEvent{}}
	good := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer good.Close()
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer deny.Close()
	gone := httptest.NewServer(nil)
	gone.Close()
	host, port := (&mailServer{}).start(t)
	hostDeny, portDeny := (&mailServer{tls: server, startTLS: true, auth: "PLAIN"}).start(t)
	_, portGone, _ := net.SplitHostPort(strings.TrimPrefix(gone.URL, "http://"))
	mailTo := func(host, port, security string) Config {
		return Config{"host": host, "port": port, "security": security, "from": "c@example.com", "to": "a@example.com"}
	}
	const secret = "very-secret-credential"
	unreachable := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route to host") })}
	for _, tt := range []struct {
		name   string
		in     DestinationInput
		client *http.Client
		status int
		says   string
	}{
		{"webhook works", DestinationInput{Type: ptr("webhook"), Config: Config{"url": good.URL}, Secrets: Secrets{"secret": secret}}, nil, 0, ""},
		{"webhook refuses", DestinationInput{Type: ptr("webhook"), Config: Config{"url": deny.URL}, Secrets: Secrets{"secret": secret}}, nil, 0, "401"},
		{"webhook is gone", DestinationInput{Type: ptr("webhook"), Config: Config{"url": gone.URL}, Secrets: Secrets{"secret": secret}}, nil, 0, "could not connect"},
		{"PagerDuty works", DestinationInput{Type: ptr("pagerduty"), Secrets: Secrets{"routingKey": testRoutingKey}}, &http.Client{Transport: pd}, 0, ""},
		{"PagerDuty refuses", DestinationInput{Type: ptr("pagerduty"), Secrets: Secrets{"routingKey": testRoutingKey}}, &http.Client{Transport: pd}, 400, "400"},
		{"PagerDuty is gone", DestinationInput{Type: ptr("pagerduty"), Secrets: Secrets{"routingKey": testRoutingKey}}, unreachable, 0, "no route"},
		{"email works", DestinationInput{Type: ptr("email"), Config: mailTo(host, port, "none")}, nil, 0, ""},
		{"email is gone", DestinationInput{Type: ptr("email"), Config: mailTo("127.0.0.1", portGone, "none")}, nil, 0, "could not connect"},
		{"email certificate not trusted", DestinationInput{Type: ptr("email"), Secrets: Secrets{"password": secret},
			Config: func() Config { c := mailTo(hostDeny, portDeny, "starttls"); c["username"] = "user"; return c }()}, nil, 0, "TLS"},
	} {
		tt.in.Name = &tt.name
		f.store.deps.HTTPClient = tt.client
		check := func(how string, err error) {
			t.Helper()
			if (err == nil) != (tt.says == "") || err != nil && !strings.Contains(err.Error(), tt.says) {
				t.Errorf("%s, %s: %v, want %q", tt.name, how, err, tt.says)
			}
			if err != nil && (strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), testRoutingKey)) {
				t.Errorf("%s: the error holds the credential", tt.name)
			}
		}
		if tt.status != 0 {
			pd.status = []int{tt.status, tt.status}
		}
		check("not saved", f.store.Test(ctx, "", tt.in))
		d, err := f.store.CreateDestination(ctx, tt.in)
		f.must(err)
		check("saved", f.store.Test(ctx, d.ID, DestinationInput{}))
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDeliver_LogHoldsNoCredential(t *testing.T) {
	f := newFixture(t)
	f.store.types = Types()
	d, err := f.store.CreateDestination(context.Background(), DestinationInput{Type: ptr("webhook"), Name: ptr("w"),
		Config: Config{"url": "http://127.0.0.1:1/x?token=in-the-url"}, Secrets: Secrets{"secret": "very-secret-credential"}})
	f.must(err)
	f.rule("r", RuleInput{}, d.ID)
	f.step()
	f.sync(f.provider("osv"), both, crit("n1"))
	f.must(f.store.Compare(context.Background()))
	var log bytes.Buffer
	f.must(f.store.deliver(context.Background(), d.ID, slog.New(slog.NewTextHandler(&log, nil))))
	if !strings.Contains(log.String(), "could not be delivered") || strings.Contains(log.String(), "very-secret") || strings.Contains(log.String(), "in-the-url") {
		t.Errorf("log = %s", log.String())
	}
}
