package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/sealer"
	"github.com/voxpupuli/enterprise-console/internal/testdb"
	"github.com/voxpupuli/enterprise-console/internal/vulnerability"
)

// recorder is a destination that keeps what it is sent, by destination name.
type recorder struct {
	mu   sync.Mutex
	got  map[string][]Message
	fail func(name string, m Message) error
}

func (r *recorder) take(name string) []Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.got[name]
	delete(r.got, name)
	return out
}

type recordingSender struct {
	r    *recorder
	name string
}

func (s recordingSender) Send(ctx context.Context, m Message) error {
	s.r.mu.Lock()
	fail := s.r.fail
	s.r.mu.Unlock()
	if fail != nil {
		if err := fail(s.name, m); err != nil {
			return err
		}
	}
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.r.got[s.name] = append(s.r.got[s.name], m)
	return nil
}

type fixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	store    *Store
	engine   *vulnerability.Engine
	rec      *recorder
	clock    time.Time
	groups   map[int64][]string
	groupErr error
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Parallel()
	pool := testdb.ScratchPool(t)
	f := &fixture{t: t, pool: pool, rec: &recorder{got: map[string][]Message{}}, groups: map[int64][]string{},
		clock: time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)}
	now := func() time.Time { return f.clock }
	f.engine = vulnerability.NewEngineWithClock(pool, now)
	seal, err := sealer.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	fake := func(id string, incidents bool) Type {
		return Type{ID: id, DisplayName: id, Incidents: incidents,
			Fields: []Field{{Name: "name", Required: true}, {Name: "key", Secret: true}},
			New: func(c Config, s Secrets, d Deps) (Sender, error) {
				return recordingSender{f.rec, c["name"]}, nil
			}}
	}
	f.store = NewStore(pool, []Type{fake("chat", false), fake("pager", true)}, seal, func(_ context.Context, ids []int64) (bool, []string, error) {
		if f.groupErr != nil {
			return false, nil, f.groupErr
		}
		var nodes []string
		for _, id := range ids {
			nodes = append(nodes, f.groups[id]...)
		}
		return false, nodes, nil
	}, Deps{ConsoleURL: "https://console.example/"})
	f.store.now = now
	return f
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) destination(kind, name string) string {
	f.t.Helper()
	d, err := f.store.CreateDestination(context.Background(), DestinationInput{Type: &kind, Name: &name, Config: Config{"name": name}})
	f.must(err)
	return d.ID
}

func (f *fixture) rule(name string, in RuleInput, destinations ...string) Rule {
	f.t.Helper()
	in.Name, in.Destinations = &name, &destinations
	r, err := f.store.CreateRule(context.Background(), in)
	f.must(err)
	return r
}

func (f *fixture) provider(name string) string {
	f.t.Helper()
	id := uuid.NewString()
	_, err := f.pool.Exec(context.Background(), `INSERT INTO vulnerability_providers (id, type, name, enabled, sync_interval_seconds, created_at, updated_at)
		VALUES ($1, 'fake', $2, true, 3600, $3, $3)`, id, name, f.clock)
	f.must(err)
	return id
}

type sighting struct {
	node, vuln, severity string
	fix                  bool
}

// sync applies a complete collection: nodes maps every node to whether it
// is assessed.
func (f *fixture) sync(provider string, nodes map[string]bool, seen ...sighting) {
	f.t.Helper()
	inv := vulnerability.Inventory{}
	c := vulnerability.Collection{Complete: true, Coverage: []vulnerability.Coverage{}}
	for n, ok := range nodes {
		inv.Nodes = append(inv.Nodes, vulnerability.Node{Certname: n})
		reason := ""
		if !ok {
			reason = "no_package_data"
		}
		c.Coverage = append(c.Coverage, vulnerability.Coverage{Certname: n, Assessed: ok, Reason: reason})
	}
	for _, s := range seen {
		fixed := ""
		if s.fix {
			fixed = "2.0"
		}
		c.Observations = append(c.Observations, vulnerability.Observation{
			ObservationKey: vulnerability.ObservationKey{Certname: s.node, VulnID: s.vuln, Package: "pkg"},
			RecordID:       s.vuln, FixedVersion: fixed, FixAvailable: s.fix, Severity: vulnerability.Severity(s.severity)})
	}
	f.must(f.engine.Apply(context.Background(), provider, inv, c))
}

// step moves the clock, compares, and delivers everything due.
func (f *fixture) step() {
	f.t.Helper()
	f.clock = f.clock.Add(time.Minute)
	f.must(f.store.Compare(context.Background()))
	f.deliver()
}

func (f *fixture) deliver() {
	f.t.Helper()
	due, err := f.store.dueDestinations(context.Background())
	f.must(err)
	for _, id := range due {
		f.must(f.store.deliver(context.Background(), id, slog.New(slog.DiscardHandler)))
	}
}

// want checks what a destination was sent, as "type subject detail".
func (f *fixture) want(name string, want ...string) []Message {
	f.t.Helper()
	msgs := f.rec.take(name)
	got := []string{}
	for _, m := range msgs {
		switch {
		case m.Summary != nil:
			got = append(got, fmt.Sprintf("%s %d", m.Type, m.Summary.Total))
		case m.Alert.Kind == KindProvider:
			got = append(got, strings.TrimSpace(fmt.Sprintf("%s %s %s", m.Type, m.Alert.Provider.Name, m.Alert.EndReason)))
		case m.Type == TypeEnded:
			got = append(got, fmt.Sprintf("%s %s %s", m.Type, m.Alert.Vulnerability, m.Alert.EndReason))
		default:
			got = append(got, fmt.Sprintf("%s %s %s %d", m.Type, m.Alert.Vulnerability, m.Alert.Severity, m.Alert.AffectedNodes))
		}
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("%s was sent %q, want %q", name, got, want)
	}
	return msgs
}

func (f *fixture) alerts(ended bool) []AlertView {
	f.t.Helper()
	out, _, err := f.store.Alerts(context.Background(), ended, 0, 1000)
	f.must(err)
	return out
}

// started is the usual beginning: a rule with nothing to summarize, and
// one critical vulnerability on n1 and n2 that both destinations heard of.
func started(t *testing.T) (f *fixture, provider string, r Rule) {
	t.Helper()
	f = newFixture(t)
	chat, page := f.destination("chat", "chat"), f.destination("pager", "pager")
	r = f.rule("critical", RuleInput{}, chat, page)
	f.step()
	provider = f.provider("osv")
	f.sync(provider, both, crit("n1"), crit("n2"))
	f.step()
	f.want("chat", "alert.started CVE-1 critical 2")
	f.want("pager", "alert.started CVE-1 critical 2")
	return f, provider, r
}

var both = map[string]bool{"n1": true, "n2": true}

func crit(node string) sighting { return sighting{node, "CVE-1", "critical", true} }

func TestCompare_StartFixEnd(t *testing.T) {
	f, p, _ := started(t)
	f.sync(p, both, crit("n1"), crit("n2"))
	f.step()
	f.want("chat")
	f.sync(p, both, crit("n1"))
	f.step()
	f.want("chat")
	if a := f.alerts(false); len(a) != 1 || a[0].AffectedNodes != 1 || a[0].State != StateActive {
		t.Errorf("alerts = %+v, want one active with one node", a)
	}
	f.sync(p, both)
	f.step()
	f.want("chat", "alert.ended CVE-1 fixed")
	f.want("pager", "alert.ended CVE-1 fixed")

	// Back again: a new alert.
	f.sync(p, both, crit("n1"))
	f.step()
	f.want("chat", "alert.started CVE-1 critical 1")
	if len(f.alerts(false)) != 1 || len(f.alerts(true)) != 1 {
		t.Error("want one open alert and one in the past")
	}
}

func TestCompare_MessageContents(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	f.step()
	nodes := map[string]bool{}
	var seen []sighting
	for i := range 200 {
		n := fmt.Sprintf("n%03d", i)
		nodes[n] = true
		seen = append(seen, crit(n))
	}
	f.sync(f.provider("osv"), nodes, seen...)
	f.step()
	m := f.want("chat", "alert.started CVE-1 critical 200")[0]
	if len(m.Alert.Nodes) != 10 || m.Alert.Nodes[0] != "n000" || !m.Alert.FixAvailable || m.Rule.Name != "r" ||
		!slices.Equal(m.Alert.Packages, []PackageInfo{{"pkg", "2.0"}}) || m.URL != "https://console.example/vulnerability.html?id=CVE-1" {
		t.Errorf("message = %+v, alert %+v", m, m.Alert)
	}
}

func TestCompare_SeverityRises(t *testing.T) {
	f := newFixture(t)
	f.rule("high", RuleInput{MinSeverity: ptr("high")}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	f.step()
	p := f.provider("osv")
	f.sync(p, both, sighting{"n1", "CVE-1", "high", true})
	f.step()
	f.want("chat", "alert.started CVE-1 high 1")
	first := f.want("pager", "alert.started CVE-1 high 1")[0]
	f.sync(p, both, crit("n1"))
	f.step()
	if m := f.want("chat", "alert.changed CVE-1 critical 1"); len(m) == 1 && m[0].Alert.PreviousSeverity != "high" {
		t.Errorf("previous severity = %q", m[0].Alert.PreviousSeverity)
	}
	if m := f.want("pager", "alert.changed CVE-1 critical 1"); len(m) == 1 && m[0].IncidentKey != first.IncidentKey {
		t.Error("the change goes to another incident than the start")
	}
	// Falling is not worth a message.
	f.sync(p, both, sighting{"n1", "CVE-1", "high", true})
	f.step()
	f.want("chat")
}

func TestCompare_Unconfirmed(t *testing.T) {
	t.Run("not assessed, then fixed", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, map[string]bool{"n1": false, "n2": true})
		f.step()
		f.want("chat", "alert.unconfirmed CVE-1 critical 0")
		f.want("pager", "alert.unconfirmed CVE-1 critical 0")
		f.step()
		f.want("chat")
		f.sync(p, both)
		f.step()
		f.want("chat", "alert.ended CVE-1 fixed")
		f.want("pager", "alert.ended CVE-1 fixed")
	})
	t.Run("provider disabled, then reported again", func(t *testing.T) {
		f, p, _ := started(t)
		_, err := f.pool.Exec(context.Background(), `UPDATE vulnerability_providers SET enabled = false`)
		f.must(err)
		f.must(f.engine.Withdraw(context.Background(), p))
		f.step()
		f.want("chat", "alert.unconfirmed CVE-1 critical 0")
		id := f.alerts(false)[0].ID
		_, err = f.pool.Exec(context.Background(), `UPDATE vulnerability_providers SET enabled = true`)
		f.must(err)
		f.sync(p, both, crit("n1"))
		f.step()
		f.want("chat")
		if a := f.alerts(false); len(a) != 1 || a[0].ID != id || a[0].State != StateActive {
			t.Errorf("alerts = %+v, want the same one active", a)
		}
	})
	t.Run("one node fixed, the other unknown while another still has it", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, map[string]bool{"n1": false, "n2": true}, crit("n2"))
		f.step()
		f.want("chat")
		f.sync(p, map[string]bool{"n1": false, "n2": true})
		f.step()
		f.want("chat", "alert.unconfirmed CVE-1 critical 0")
	})
	t.Run("old findings purged", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, map[string]bool{"n1": false, "n2": false})
		f.step()
		f.want("chat", "alert.unconfirmed CVE-1 critical 0")
		_, err := f.pool.Exec(context.Background(), `DELETE FROM vulnerability_findings`)
		f.must(err)
		f.step()
		f.want("chat")
		if a := f.alerts(false); len(a) != 1 || a[0].State != StateUnconfirmed {
			t.Errorf("alerts = %+v, want it still unconfirmed", a)
		}
	})
	t.Run("the unassessed node is removed", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, map[string]bool{"n1": false, "n2": true})
		f.step()
		f.want("chat", "alert.unconfirmed CVE-1 critical 0")
		f.sync(p, map[string]bool{"n2": true})
		f.step()
		f.want("chat", "alert.ended CVE-1 node_removed")
	})
}

func TestDismiss(t *testing.T) {
	f, p, _ := started(t)
	ctx := context.Background()
	id := f.alerts(false)[0].ID
	if _, err := f.store.Dismiss(ctx, id); !errors.Is(err, ErrNotUnconfirmed) {
		t.Errorf("Dismiss(active) = %v, want ErrNotUnconfirmed", err)
	}
	if _, err := f.store.Dismiss(ctx, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Dismiss(unknown) = %v, want ErrNotFound", err)
	}
	f.sync(p, map[string]bool{"n1": false, "n2": false})
	f.step()
	f.rec.take("chat")
	f.rec.take("pager")
	a, err := f.store.Dismiss(ctx, id)
	f.must(err)
	if a.State != StateEnded || *a.EndReason != EndDismissed {
		t.Errorf("dismissed alert = %+v", a)
	}
	f.deliver()
	f.want("chat", "alert.ended CVE-1 dismissed")
	f.want("pager", "alert.ended CVE-1 dismissed")
	f.step()
	f.want("chat")
}

func TestCompare_EndReasons(t *testing.T) {
	t.Run("removed wins over fixed", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, map[string]bool{"n2": true})
		f.step()
		f.want("chat", "alert.ended CVE-1 node_removed")
	})
	t.Run("the rule is narrowed", func(t *testing.T) {
		f := newFixture(t)
		r := f.rule("high", RuleInput{MinSeverity: ptr("high")}, f.destination("chat", "chat"))
		f.step()
		f.sync(f.provider("osv"), both, sighting{"n1", "CVE-1", "high", true})
		f.step()
		f.want("chat", "alert.started CVE-1 high 1")
		_, _, err := f.store.UpdateRule(context.Background(), r.ID, RuleInput{MinSeverity: ptr("critical")})
		f.must(err)
		f.step()
		f.want("chat", "alert.ended CVE-1 no_longer_matches")
	})
	t.Run("the fix is withdrawn", func(t *testing.T) {
		f, p, _ := started(t)
		f.sync(p, both, sighting{"n1", "CVE-1", "critical", false})
		f.step()
		f.want("chat", "alert.ended CVE-1 no_longer_matches")
	})
	t.Run("the rule is disabled", func(t *testing.T) {
		f, _, r := started(t)
		_, _, err := f.store.UpdateRule(context.Background(), r.ID, RuleInput{Enabled: ptr(false)})
		f.must(err)
		f.step()
		f.want("chat", "alert.ended CVE-1 no_longer_matches")
	})
	t.Run("the rule is deleted", func(t *testing.T) {
		f, _, r := started(t)
		_, err := f.store.DeleteRule(context.Background(), r.ID)
		f.must(err)
		f.deliver()
		f.want("chat", "alert.ended CVE-1 no_longer_matches")
		f.want("pager", "alert.ended CVE-1 no_longer_matches")
		if a := f.alerts(true); len(a) != 1 || a[0].RuleID != nil || a[0].RuleName != "critical" {
			t.Errorf("history = %+v, want the alert with its rule's name", a)
		}
	})
	t.Run("a destination is taken off the rule", func(t *testing.T) {
		f, p, r := started(t)
		_, _, err := f.store.UpdateRule(context.Background(), r.ID, RuleInput{Destinations: ptr(r.Destinations[:1])})
		f.must(err)
		gone, kept := "pager", "chat"
		if d, err := f.store.Destination(context.Background(), r.Destinations[0]); err != nil {
			t.Fatal(err)
		} else if d.Name == "pager" {
			gone, kept = kept, gone
		}
		f.deliver()
		f.want(gone, "alert.ended CVE-1 no_longer_matches")
		f.want(kept)
		f.sync(p, both)
		f.step()
		f.want(gone)
		f.want(kept, "alert.ended CVE-1 fixed")
	})
}

func TestMatch_SeverityFixAndGroups(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	p := f.provider("osv")
	f.groups[1], f.groups[2] = []string{"n1"}, []string{}
	f.sync(p, both,
		sighting{"n1", "CVE-crit", "critical", true}, sighting{"n2", "CVE-crit-nofix", "critical", false},
		sighting{"n1", "CVE-high", "high", true}, sighting{"n2", "CVE-unknown", "unknown", true})
	for _, tt := range []struct {
		name string
		in   RuleInput
		want int
	}{
		{"default", RuleInput{}, 1},
		{"without a fix too", RuleInput{RequireFix: ptr(false)}, 2},
		{"high", RuleInput{MinSeverity: ptr("high")}, 2},
		{"low leaves out unknown", RuleInput{MinSeverity: ptr("low"), RequireFix: ptr(false)}, 3},
		{"unknown", RuleInput{MinSeverity: ptr("unknown"), RequireFix: ptr(false)}, 4},
		{"one group", RuleInput{MinSeverity: ptr("unknown"), RequireFix: ptr(false), NodeGroups: ptr([]int64{1})}, 2},
		{"an empty group is not everything", RuleInput{MinSeverity: ptr("unknown"), RequireFix: ptr(false), NodeGroups: ptr([]int64{2})}, 0},
	} {
		got, err := f.store.Preview(ctx, "", tt.in)
		f.must(err)
		if got.Total != tt.want {
			t.Errorf("%s: matches %d, want %d", tt.name, got.Total, tt.want)
		}
	}
	var verr *ValidationError
	if _, err := f.store.Preview(ctx, "", RuleInput{MinSeverity: ptr("awful")}); !errors.As(err, &verr) {
		t.Errorf("Preview(bad severity) = %v, want a ValidationError", err)
	}
}

func TestCompare_GroupMembership(t *testing.T) {
	f := newFixture(t)
	f.groups[1] = []string{"n1"}
	f.rule("web", RuleInput{NodeGroups: ptr([]int64{1})}, f.destination("chat", "chat"))
	f.step()
	p := f.provider("osv")
	f.sync(p, both, crit("n2"))
	f.step()
	f.want("chat")
	f.groups[1] = []string{"n1", "n2"}
	f.step()
	f.want("chat", "alert.started CVE-1 critical 1")

	// Groups that cannot be read end nothing.
	f.groupErr = errors.New("openvoxdb is down")
	if err := f.store.Compare(context.Background()); err == nil {
		t.Error("Compare() reported no problem")
	}
	f.groupErr = nil
	f.want("chat")

	// It leaves the group while it still has the vulnerability.
	f.groups[1] = []string{"n1"}
	f.step()
	f.want("chat", "alert.ended CVE-1 no_longer_matches")
}

func TestCompare_FixReleasedLater(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	f.step()
	p := f.provider("osv")
	f.sync(p, both, sighting{"n1", "CVE-1", "critical", false})
	f.step()
	f.want("chat")
	f.sync(p, both, crit("n1"))
	f.step()
	f.want("chat", "alert.started CVE-1 critical 1")
}

func many(n int, severity string) []sighting {
	var out []sighting
	for i := range n {
		out = append(out, sighting{"n1", fmt.Sprintf("CVE-%s-%03d", severity, i), severity, true})
	}
	return out
}

func TestBaseline(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	p := f.provider("osv")
	seen := append(many(5, "critical"), many(3, "high")...)
	f.sync(p, both, seen...)
	r := f.rule("r", RuleInput{}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	f.step()
	m := f.want("chat", "rule.summary 5")[0]
	if m.Summary.BySeverity["critical"] != 5 {
		t.Errorf("summary = %+v", m.Summary)
	}
	f.want("pager")

	// The next new one is an alert.
	seen = append(seen, crit("n1"))
	f.sync(p, both, seen...)
	f.step()
	f.want("chat", "alert.started CVE-1 critical 1")
	f.want("pager", "alert.started CVE-1 critical 1")

	// Widened: only what is new to the rule is summarized.
	_, _, err := f.store.UpdateRule(ctx, r.ID, RuleInput{MinSeverity: ptr("high")})
	f.must(err)
	f.step()
	f.want("chat", "rule.summary 3")
	f.want("pager")

	// Renamed: no second look, and a finding since then is an alert.
	_, _, err = f.store.UpdateRule(ctx, r.ID, RuleInput{Name: ptr("renamed")})
	f.must(err)
	seen = append(seen, sighting{"n1", "CVE-2", "high", true})
	f.sync(p, both, seen...)
	f.step()
	f.want("chat", "alert.started CVE-2 high 1")
	f.want("pager", "alert.started CVE-2 high 1")

	// A baseline alert that ends is told to who heard of it.
	f.sync(p, both, seen[1:]...)
	f.step()
	f.want("chat", "alert.ended CVE-critical-000 fixed")
	f.want("pager")
}

func TestManyAlerts_AreOneMessageAndOneIncident(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	f.step()
	p := f.provider("new")
	seen := many(400, "critical")
	f.sync(p, both, seen...)
	f.step()
	m := f.want("chat", "alerts.started 400")[0]
	if len(m.Summary.MostSevere) != 10 || m.URL != "https://console.example/vulnerability-alerts.html" {
		t.Errorf("message = %+v", m)
	}
	start := f.want("pager", "alerts.started 400")[0]
	if start.IncidentKey == "" {
		t.Error("the group has no incident key")
	}
	if n := len(f.alerts(false)); n != 400 {
		t.Errorf("console lists %d alerts, want 400", n)
	}

	// A few end: the incident stays.
	f.sync(p, both, seen[3:]...)
	f.step()
	f.want("chat", "alert.ended CVE-critical-000 fixed", "alert.ended CVE-critical-001 fixed", "alert.ended CVE-critical-002 fixed")
	f.want("pager")
	f.sync(p, both)
	f.step()
	f.want("chat", "alerts.ended 397")
	end := f.want("pager", "alerts.ended 397")
	if len(end) == 1 && end[0].IncidentKey != start.IncidentKey {
		t.Error("another incident was resolved")
	}
}

func TestTwentyAlerts_AreTwentyMessages(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("pager", "pager"))
	f.step()
	f.sync(f.provider("osv"), both, many(20, "critical")...)
	f.step()
	if n := len(f.rec.take("pager")); n != 20 {
		t.Errorf("%d messages, want 20", n)
	}
}

func TestTwoRulesOneDestination(t *testing.T) {
	f := newFixture(t)
	chat := f.destination("chat", "chat")
	f.rule("a", RuleInput{}, chat)
	f.rule("b", RuleInput{}, chat)
	f.step()
	f.sync(f.provider("osv"), both, crit("n1"))
	f.step()
	m := f.want("chat", "alert.started CVE-1 critical 1", "alert.started CVE-1 critical 1")
	if len(m) == 2 && m[0].Rule.Name == m[1].Rule.Name {
		t.Error("both messages name the same rule")
	}
}

func TestProviderAlerts(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	quiet := f.destination("chat", "quiet")
	f.rule("quiet", RuleInput{ReportSyncFailures: ptr(false)}, quiet)
	never, works, off := f.provider("never"), f.provider("works"), f.provider("off")
	_, err := f.pool.Exec(ctx, `UPDATE vulnerability_providers SET enabled = false WHERE id = $1`, off)
	f.must(err)
	f.sync(works, both)
	f.clock = f.clock.Add(23 * time.Hour)
	f.step()
	f.want("chat")

	f.sync(works, both)
	f.clock = f.clock.Add(2 * time.Hour)
	f.step()
	f.want("chat", "alert.started never")
	m := f.want("pager", "alert.started never")
	if len(m) == 1 && m[0].Alert.Provider.LastSuccess != nil {
		t.Error("a provider that never synced has a last success")
	}
	f.want("quiet")

	f.clock = f.clock.Add(24 * time.Hour)
	_, err = f.pool.Exec(ctx, `UPDATE vulnerability_provider_status SET last_error = 'boom' WHERE provider_id = $1`, works)
	f.must(err)
	f.step()
	m = f.want("chat", "alert.started works")
	if len(m) == 1 && (m[0].Alert.Provider.LastSuccess == nil || m[0].Alert.Provider.LastError != "boom") {
		t.Errorf("provider = %+v, want since when and the error", m[0].Alert.Provider)
	}

	f.sync(never, both)
	_, err = f.pool.Exec(ctx, `UPDATE vulnerability_providers SET enabled = false WHERE id = $1`, works)
	f.must(err)
	f.step()
	got := []string{}
	for _, m := range f.rec.take("chat") {
		got = append(got, m.Alert.Provider.Name+" "+m.Alert.EndReason)
	}
	slices.Sort(got)
	if want := []string{"never recovered", "works no_longer_matches"}; !slices.Equal(got, want) {
		t.Errorf("ended = %q, want %q", got, want)
	}

	// A long interval is given three of them.
	slow := f.provider("slow")
	_, err = f.pool.Exec(ctx, `UPDATE vulnerability_providers SET sync_interval_seconds = 86400 WHERE id = $1`, slow)
	f.must(err)
	f.sync(never, both)
	f.clock = f.clock.Add(48 * time.Hour)
	f.sync(never, both)
	f.step()
	f.want("chat")
	f.clock = f.clock.Add(25 * time.Hour)
	f.sync(never, both)
	f.step()
	f.want("chat", "alert.started slow")
}

func TestStore_DestinationsAndCredentials(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	d, err := f.store.CreateDestination(ctx, DestinationInput{Type: ptr("pager"), Name: ptr("p"), Config: Config{"name": "p"}, Secrets: Secrets{"key": "hunter2-hunter2"}})
	f.must(err)
	if !slices.Equal(d.SecretFields, []string{"key"}) || strings.Contains(fmt.Sprintf("%+v", d.Config), "hunter2") {
		t.Errorf("destination = %+v", d)
	}
	var raw string
	f.must(f.pool.QueryRow(ctx, `SELECT d::text || encode(secrets, 'escape') FROM alert_destinations d`).Scan(&raw))
	if strings.Contains(raw, "hunter2") {
		t.Error("the credential is stored readable")
	}
	// Left alone by an update that does not name it.
	_, d, err = f.store.UpdateDestination(ctx, d.ID, DestinationInput{Name: ptr("renamed")})
	f.must(err)
	if secrets, err := f.store.open(d.ID, d.sealed); err != nil || secrets["key"] != "hunter2-hunter2" {
		t.Errorf("credential after an update = %v, %v", secrets, err)
	}

	noKey := *f.store
	noKey.sealer = nil
	if _, err := noKey.CreateDestination(ctx, DestinationInput{Type: ptr("pager"), Name: ptr("q"), Config: Config{"name": "q"}, Secrets: Secrets{"key": "x"}}); !errors.Is(err, ErrSecretsKeyRequired) {
		t.Errorf("credential without a key = %v, want ErrSecretsKeyRequired", err)
	}
	if _, err := noKey.CreateDestination(ctx, DestinationInput{Type: ptr("pager"), Name: ptr("q"), Config: Config{"name": "q"}}); err != nil {
		t.Errorf("destination without a credential: %v", err)
	}

	var verr *ValidationError
	for name, in := range map[string]DestinationInput{
		"type":  {Type: ptr("fax"), Name: ptr("x")},
		"name":  {Type: ptr("chat"), Name: ptr("x")},
		"key":   {Type: ptr("chat"), Name: ptr("x"), Config: Config{"name": "x", "key": "not a setting"}},
		"other": {Type: ptr("chat"), Name: ptr("x"), Config: Config{"name": "x", "other": "y"}},
	} {
		if _, err := f.store.CreateDestination(ctx, in); !errors.As(err, &verr) || verr.Fields[name] == "" {
			t.Errorf("%s: error = %v, want a problem with that field", name, err)
		}
	}
	if _, err := f.store.CreateDestination(ctx, DestinationInput{Type: ptr("chat"), Name: ptr("renamed"), Config: Config{"name": "x"}}); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("second destination with a name = %v", err)
	}

	r := f.rule("uses it", RuleInput{}, d.ID)
	var inUse *InUseError
	if _, err := f.store.DeleteDestination(ctx, d.ID); !errors.As(err, &inUse) || !slices.Equal(inUse.Rules, []string{"uses it"}) {
		t.Errorf("deleting one in use = %v, want the rule named", err)
	}
	_, err = f.store.DeleteRule(ctx, r.ID)
	f.must(err)
	_, err = f.store.DeleteDestination(ctx, d.ID)
	f.must(err)
	if _, err := f.store.Destination(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after deleting = %v", err)
	}
}

func TestStore_RuleValidation(t *testing.T) {
	f := newFixture(t)
	chat := f.destination("chat", "chat")
	var verr *ValidationError
	for field, in := range map[string]RuleInput{
		"name":         {Name: ptr(" "), Destinations: ptr([]string{chat})},
		"destinations": {Name: ptr("a"), Destinations: ptr([]string{uuid.NewString()})},
		"minSeverity":  {Name: ptr("a"), Destinations: ptr([]string{chat}), MinSeverity: ptr("x")},
	} {
		if _, err := f.store.CreateRule(context.Background(), in); !errors.As(err, &verr) || verr.Fields[field] == "" {
			t.Errorf("%s: error = %v", field, err)
		}
	}
	r := f.rule("defaults", RuleInput{}, chat)
	if !r.Enabled || r.MinSeverity != "critical" || !r.RequireFix || !r.ReportSyncFailures {
		t.Errorf("new rule = %+v", r)
	}
}
