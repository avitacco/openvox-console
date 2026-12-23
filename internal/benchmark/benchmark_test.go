package benchmark

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/leases"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/testdb"
)

var ctx = context.Background()

type fleet []string

func (f fleet) Nodes(context.Context) ([]openvoxdb.Node, error) {
	out := make([]openvoxdb.Node, len(f))
	for i, n := range f {
		out[i] = openvoxdb.Node{Certname: n}
	}
	return out, nil
}

type groupsOf map[int64][]string

func (g groupsOf) members(_ context.Context, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	for _, id := range ids {
		if m, ok := g[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func result(digest, version string, outcomes map[string]string) orchestrator.BenchmarkResult {
	return orchestrator.BenchmarkResult{Scanner: "1.3.10", Content: orchestrator.BenchmarkContent{File: "ssg-rl9-ds.xml", Digest: digest, Version: version}, Outcomes: outcomes}
}

func save(t *testing.T, s *Store, node string, r orchestrator.BenchmarkResult) {
	t.Helper()
	if err := s.SaveResult(ctx, 0, node, "cis", r); err != nil {
		t.Fatal(err)
	}
}

func has(t *testing.T, s *Store, node string, profiles ...string) {
	t.Helper()
	n := orchestrator.BenchmarkNode{OS: "rocky 9", Scanner: "1.3.10"}
	for _, p := range profiles {
		n.Profiles = append(n.Profiles, orchestrator.BenchmarkProfile{Name: p, Title: "Title of " + p})
	}
	if err := s.SaveNode(ctx, node, n); err != nil {
		t.Fatal(err)
	}
}

func outcomes(n map[string]int) map[string]string {
	out := map[string]string{}
	for outcome, count := range n {
		for i := range count {
			out[fmt.Sprintf("%s_%d", outcome, i)] = outcome
		}
	}
	return out
}

func percent(p *float64) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprintf("%.4g", *p)
}

func TestCount_GapsAreNeverPasses(t *testing.T) {
	c, failed, gaps := count(outcomes(map[string]int{"pass": 88, "fixed": 2, "fail": 10, "notchecked": 15, "error": 2, "unknown": 1, "odd": 1, "notapplicable": 5, "informational": 3}))
	if want := (Counts{Passed: 90, Failed: 10, Errors: 2, Unknown: 2, NotChecked: 15, NotApplicable: 5, Other: 3}); c != want {
		t.Errorf("counts = %+v, want %+v", c, want)
	}
	if len(failed) != 10 || len(gaps) != 19 || percent(Percent(c.Passed, c.Failed, 0)) != "90" {
		t.Errorf("failed %d, gaps %d, percent %s", len(failed), len(gaps), percent(Percent(c.Passed, c.Failed, 0)))
	}
	if Percent(0, 0, 0) != nil || Percent(0, 3, 3) != nil {
		t.Error("nothing to judge by was given a percentage")
	}
}

func TestException_EndDates(t *testing.T) {
	now := time.Date(2026, 12, 23, 23, 30, 0, 0, time.UTC)
	for end, ok := range map[string]bool{"": false, "soon": false, "2026-12-22": false, "2026-12-23": true, "2027-12-23": true, "2027-12-24": false} {
		e := Exception{Profile: "cis", Rule: "r", Certname: "n", Reason: "why", EndDate: end}
		err := e.check(now)
		var bad *InvalidError
		if (err == nil) != ok || !ok && (!errors.As(err, &bad) || bad.Field != "endDate") {
			t.Errorf("end %q: %v", end, err)
		}
		if ok && !e.ExpiresAt.After(now) {
			t.Errorf("end %q has ended already: %s", end, e.ExpiresAt)
		}
	}
	for name, e := range map[string]Exception{
		"no reason": {Profile: "cis", Rule: "r", Certname: "n", Reason: "  ", EndDate: "2027-01-01"},
		"both":      {Profile: "cis", Rule: "r", Certname: "n", GroupID: 1, Reason: "why", EndDate: "2027-01-01"},
		"neither":   {Profile: "cis", Rule: "r", Reason: "why", EndDate: "2027-01-01"},
		"no rule":   {Profile: "cis", Certname: "n", Reason: "why", EndDate: "2027-01-01"},
	} {
		if e.check(now) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestStore_AFailedScanKeepsTheResultsBefore(t *testing.T) {
	t.Parallel()
	s := NewStore(testdb.ScratchPool(t))
	save(t, s, "n1", result("d1", "1", outcomes(map[string]int{"pass": 3, "fail": 1})))
	if err := s.RecordFailure(ctx, 0, "n1", "cis", "the agent restarted"); err != nil {
		t.Fatal(err)
	}
	svc := NewService(s, fleet{"n1"}, groupsOf{}.members, nil, nil)
	snap := must(svc.snapshot(ctx, nodescope.Everything().Allows))(t)
	n := must(svc.views(ctx, snap, "cis", nil))(t)["cis"].nodes[0]
	if n.Result == nil || n.Result.Passed != 3 || n.Reason != ReasonFailed || n.Error != "the agent restarted" || n.TriedAt == nil {
		t.Errorf("node = %+v", n)
	}
	save(t, s, "n1", result("d1", "1", outcomes(map[string]int{"pass": 4})))
	snap = must(svc.snapshot(ctx, nodescope.Everything().Allows))(t)
	if n = must(svc.views(ctx, snap, "cis", nil))(t)["cis"].nodes[0]; n.Result.Passed != 4 || n.Reason != "" || n.Error != "" {
		t.Errorf("after a new scan: %+v", n)
	}
}

func TestStore_RulesAreStoredOnce(t *testing.T) {
	t.Parallel()
	s := NewStore(testdb.ScratchPool(t))
	rule := func(title string) []orchestrator.BenchmarkRule {
		return []orchestrator.BenchmarkRule{{ID: "r", Title: title, Severity: "dire"}, {ID: "r", Title: "again"}, {Title: "no id"}}
	}
	if must(s.HasRules(ctx, "d1", "cis"))(t) {
		t.Error("rules known before any")
	}
	for _, title := range []string{"first", "second"} {
		if err := s.SaveRules(ctx, "d1", "cis", rule(title)); err != nil {
			t.Fatal(err)
		}
	}
	got := must(s.Rules(ctx, "d1", "cis"))(t)
	if len(got) != 1 || got["r"].Title != "first" || got["r"].Severity != "unknown" || !must(s.HasRules(ctx, "d1", "cis"))(t) || must(s.HasRules(ctx, "d1", "stig"))(t) {
		t.Errorf("rules = %+v", got)
	}
}

func TestExpire(t *testing.T) {
	t.Parallel()
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	for _, n := range []string{"old", "new"} {
		save(t, s, n, result("d"+n, "1", outcomes(map[string]int{"pass": 1})))
		has(t, s, n, "cis")
		if err := s.SaveRules(ctx, "d"+n, "cis", nil); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, pool, `UPDATE benchmark_results SET scanned_at = now() - interval '14 months' WHERE certname = 'old'`)
	exec(t, pool, `UPDATE benchmark_scans SET scanned_at = now() - interval '14 months' WHERE certname = 'old'`)
	exec(t, pool, `UPDATE benchmark_attempts SET attempted_at = now() - interval '14 months' WHERE certname = 'old'`)
	exec(t, pool, `UPDATE benchmark_nodes SET checked_at = now() - interval '14 months' WHERE certname = 'old'`)
	exec(t, pool, `UPDATE benchmark_rule_sets SET stored_at = now() - interval '14 months'`)
	if err := s.Expire(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"benchmark_results", "benchmark_scans", "benchmark_attempts", "benchmark_nodes", "benchmark_rule_sets"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s has %d rows, want the new one's (%v)", table, n, err)
		}
	}
}

// Automatic scans.

// starter records the jobs a scheduler starts, and can finish them.
type starter struct {
	mu    sync.Mutex
	nodes map[string][]string // by profile, every start
	fail  bool
}

func (s *starter) start(_ context.Context, req orchestrator.BenchmarkRequest) (orchestrator.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return orchestrator.Job{}, errors.New("no")
	}
	var o struct{ Profile string }
	_ = json.Unmarshal(req.Options, &o)
	if s.nodes == nil {
		s.nodes = map[string][]string{}
	}
	if !req.Automatic || req.Actor != TriggeredBy {
		return orchestrator.Job{}, errors.New("not marked as automatic")
	}
	s.nodes[o.Profile] = append(s.nodes[o.Profile], req.Target.Nodes...)
	return orchestrator.Job{}, nil
}

func (s *starter) take(profile string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.nodes[profile]
	delete(s.nodes, profile)
	slices.Sort(out)
	return out
}

func newGroup(t *testing.T, pool *pgxpool.Pool, name string, priority int) int64 {
	t.Helper()
	return must(classifier.NewStore(pool).CreateGroup(ctx, classifier.Group{Name: name, Priority: priority}))(t).ID
}

func assign(t *testing.T, s *Store, group int64, profile string, days int) Assignment {
	t.Helper()
	return must(s.CreateAssignment(ctx, Assignment{GroupID: group, Profile: profile, IntervalDays: days, UpdatedBy: "ann"}))(t)
}

func TestScheduler_IntervalOfflineAndReleasedNodes(t *testing.T) {
	t.Parallel()
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	web, all := newGroup(t, pool, "web", 1), newGroup(t, pool, "all", 2)
	groups := groupsOf{web: {"a", "b"}, all: {"a", "b", "off", "lacks", "none"}}
	assign(t, s, web, "cis", 7)
	assign(t, s, all, "cis", 30)
	for _, n := range []string{"a", "b", "off"} {
		has(t, s, n, "cis")
	}
	has(t, s, "lacks", "stig")
	if err := s.SaveNode(ctx, "none", orchestrator.BenchmarkNode{Reason: orchestrator.BenchmarkNoScanner}); err != nil {
		t.Fatal(err)
	}
	offline := map[string]bool{"off": true}
	jobs := &starter{}
	sched := NewScheduler(SchedulerConfig{Store: s, Nodes: fleet{"a", "b", "off", "lacks", "none"}, Members: groups.members,
		Connected: func(n string) bool { return !offline[n] }, Start: jobs.start,
		Ask: func(context.Context, string) error { t.Error("a node was asked again too soon"); return nil }})
	pass := func(want ...string) {
		t.Helper()
		if err := sched.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if got := jobs.take("cis"); !slices.Equal(got, want) {
			t.Errorf("scanned %v, want %v", got, want)
		}
	}
	jobs.fail = true
	pass() // could not start: tried again next time
	jobs.fail = false
	pass("a", "b")
	pass()
	offline = nil
	pass("off")

	// b was busy; a finished.
	save(t, s, "a", result("d", "1", outcomes(map[string]int{"pass": 1})))
	if err := s.Release(ctx, "cis", "b"); err != nil {
		t.Fatal(err)
	}
	pass("b")
	pass()

	ago := func(node, age string) {
		t.Helper()
		exec(t, pool, `UPDATE benchmark_attempts SET attempted_at = now() - $2::text::interval WHERE certname = $1`, node, age)
	}
	save(t, s, "off", result("d", "1", outcomes(map[string]int{"pass": 1})))
	ago("a", "6 days 23 hours")
	ago("off", "8 days")
	pass()
	ago("a", "7 days")
	pass("a") // the shorter of its two intervals
	ago("off", "30 days")
	pass("off")

	// One whose scan failed, or was never heard of again, is tried the
	// next day.
	if err := s.RecordFailure(ctx, 0, "b", "cis", "why"); err != nil {
		t.Fatal(err)
	}
	ago("b", "23 hours")
	ago("a", "25 hours")
	pass("a")
	ago("b", "24 hours")
	pass("b")

	// A released node keeps the date of its last scan.
	if err := s.Release(ctx, "cis", "a"); err != nil {
		t.Fatal(err)
	}
	pass()
}

func TestScheduler_SeveralInstancesScanANodeOnce(t *testing.T) {
	t.Parallel()
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	group := newGroup(t, pool, "all", 1)
	var names fleet
	for i := range 40 {
		names = append(names, fmt.Sprintf("n%02d", i))
		has(t, s, names[i], "cis", "stig")
	}
	assign(t, s, group, "cis", 1)
	assign(t, s, group, "stig", 1)
	jobs := &starter{}
	run := func(l *leases.Leases) {
		var wg sync.WaitGroup
		for range 4 {
			sched := NewScheduler(SchedulerConfig{Store: s, Leases: l, Nodes: names, Members: groupsOf{group: names}.members, Start: jobs.start,
				Ask: func(context.Context, string) error { return nil }, Logger: slog.New(slog.DiscardHandler)})
			wg.Go(func() {
				for range 12 {
					if err := sched.pass(ctx); err != nil {
						t.Error(err)
					}
				}
			})
		}
		wg.Wait()
	}
	// Without the lease, which is the worse case: the claims alone keep
	// each node to one scan.
	run(nil)
	for _, p := range []string{"cis", "stig"} {
		if got := jobs.take(p); !slices.Equal(got, names) {
			t.Errorf("%s: scanned %d nodes, want each of 40 once: %v", p, len(got), got)
		}
	}
	exec(t, pool, `DELETE FROM benchmark_attempts`)
	run(leases.New(pool, time.Minute))
	for _, p := range []string{"cis", "stig"} {
		if got := jobs.take(p); len(slices.Compact(slices.Clone(got))) != len(got) || len(got) == 0 {
			t.Errorf("%s with a lease: %v", p, got)
		}
	}
}

func TestScheduler_SpreadsAndTakesANodeForOneProfile(t *testing.T) {
	t.Parallel()
	if n := perPass(5, DefaultTick, 7*24*time.Hour); n != 10 {
		t.Errorf("a small fleet: %d a pass", n)
	}
	// 10000 nodes every 7 days are 14.9 a quarter of an hour.
	if n := perPass(10000, DefaultTick, 7*24*time.Hour); n != 30 {
		t.Errorf("a large fleet: %d a pass", n)
	}
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	group := newGroup(t, pool, "all", 1)
	assign(t, s, group, "cis", 1)
	assign(t, s, group, "stig", 1)
	has(t, s, "a", "cis", "stig")
	jobs := &starter{}
	sched := NewScheduler(SchedulerConfig{Store: s, Nodes: fleet{"a"}, Members: groupsOf{group: {"a"}}.members, Start: jobs.start})
	for _, want := range [][2]int{{1, 0}, {0, 1}, {0, 0}} {
		if err := sched.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if got := [2]int{len(jobs.take("cis")), len(jobs.take("stig"))}; got != want {
			t.Errorf("a pass scanned %v, want %v", got, want)
		}
	}
}

func TestScheduler_AsksNodesWhatTheyHave(t *testing.T) {
	t.Parallel()
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	has(t, s, "fresh", "cis")
	has(t, s, "stale", "cis")
	for _, n := range []string{"lacks", "lacked"} {
		if err := s.SaveNode(ctx, n, orchestrator.BenchmarkNode{Reason: orchestrator.BenchmarkNoContent}); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, pool, `UPDATE benchmark_nodes SET checked_at = now() - interval '25 hours' WHERE certname = 'stale'`)
	exec(t, pool, `UPDATE benchmark_nodes SET checked_at = now() - interval '61 minutes' WHERE certname = 'lacked'`)
	var mu sync.Mutex
	var asked []string
	sched := NewScheduler(SchedulerConfig{Store: s, Nodes: fleet{"fresh", "stale", "lacks", "lacked", "new", "off"}, Members: groupsOf{}.members,
		Connected: func(n string) bool { return n != "off" },
		Ask: func(_ context.Context, n string) error {
			mu.Lock()
			defer mu.Unlock()
			asked = append(asked, n)
			return errors.New("busy")
		}})
	if err := sched.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"lacked", "new", "stale"}) {
		t.Errorf("asked %v", asked)
	}
}

func TestTrend(t *testing.T) {
	t.Parallel()
	pool := testdb.ScratchPool(t)
	s := NewStore(pool)
	svc := NewService(s, fleet{"a", "b"}, groupsOf{}.members, nil, nil)
	svc.now = func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) }
	if got := must(svc.Trend(ctx, "cis", svc.now().AddDate(0, 0, -90), nil))(t); len(got) != 0 {
		t.Errorf("a trend of nothing: %v", got)
	}
	for _, r := range []struct {
		node, at, version, digest string
		passed, failed            int
	}{
		{"a", "2026-11-01 08:00Z", "1", "d1", 5, 5},
		{"b", "2026-11-03 08:00Z", "1", "d1", 9, 1},
		{"a", "2026-11-05 01:00Z", "1", "d1", 6, 4},
		{"a", "2026-11-05 23:00Z", "2", "d2", 8, 2},
		{"b", "2026-12-23 08:00Z", "2", "d2", 10, 0},
	} {
		exec(t, pool, `INSERT INTO benchmark_scans (certname, profile, scanned_at, content_version, content_digest, passed, failed, gaps)
			VALUES ($1, 'cis', $2::text::timestamptz, $3, $4, $5, $6, 0)`, r.node, r.at, r.version, r.digest, r.passed, r.failed)
	}
	days := must(svc.Trend(ctx, "cis", svc.now().AddDate(0, 0, -90), nil))(t)
	got := map[string]string{}
	for i, d := range days {
		got[d.Day] = fmt.Sprintf("%d %s %v", d.Nodes, percent(d.Percent), d.Content)
		if i > 0 && days[i-1].Day >= d.Day {
			t.Errorf("days out of order: %s after %s", d.Day, days[i-1].Day)
		}
	}
	if len(days) != 53 {
		t.Errorf("%d days, want each from November 1 to December 23", len(days))
	}
	for day, want := range map[string]string{
		"2026-11-01": "1 50 []", "2026-11-02": "1 50 []", "2026-11-03": "2 70 []",
		"2026-11-05": "2 85 [2]", "2026-11-06": "2 85 []", "2026-12-07": "2 85 []",
		"2026-12-08": "1 80 []",   // b's scan is 35 days old
		"2026-12-10": "0 none []", // and a's
		"2026-12-23": "1 100 []",
	} {
		if got[day] != want {
			t.Errorf("%s = %q, want %q", day, got[day], want)
		}
	}
	// What came before the days asked for still counts on them.
	if days = must(svc.Trend(ctx, "cis", time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC), []string{"a"}))(t); days[0].Day != "2026-11-06" || days[0].Nodes != 1 || percent(days[0].Percent) != "80" {
		t.Errorf("a's trend begins %+v", days[0])
	}
	if days = must(svc.Trend(ctx, "cis", svc.now().AddDate(0, 0, -90), []string{}))(t); len(days) != 0 {
		t.Errorf("no nodes gave %v", days)
	}
}

// The API.

type api struct {
	t      *testing.T
	pool   *pgxpool.Pool
	store  *Store
	svc    *Service
	mux    *http.ServeMux
	scope  nodescope.Scope
	manage []int64 // nil manages every group
	events []auditlog.Event
	groups groupsOf
	web    int64
	db     int64
}

func newAPI(t *testing.T) *api {
	pool := testdb.ScratchPool(t)
	a := &api{t: t, pool: pool, store: NewStore(pool), scope: nodescope.Everything(), mux: http.NewServeMux()}
	a.web, a.db = newGroup(t, pool, "web", 1), newGroup(t, pool, "db", 2)
	a.groups = groupsOf{a.web: {"w1", "w2", "w3"}, a.db: {"d1"}}
	record := func(e auditlog.Event) { a.events = append(a.events, e) }
	a.svc = NewService(a.store, fleet{"w1", "w2", "w3", "d1"}, a.groups.members, nil, record)
	h := NewHandlers(HandlersConfig{Service: a.svc, Actor: func(*http.Request) string { return "ann" },
		Scope:   func(*http.Request) (nodescope.Scope, error) { return a.scope, nil },
		Managed: func(*http.Request) ([]int64, bool) { return a.manage, a.manage == nil },
		Groups:  classifier.NewStore(pool),
		ResolveGroup: func(_ *http.Request, id int64) ([]string, error) {
			if m, ok := a.groups[id]; ok {
				return m, nil
			}
			return nil, ErrGroupNotFound
		},
		AuditRead: func(_ *http.Request, e auditlog.Event) { record(e) }})
	h.Register(a.mux, func(p string, next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			want := "compliance:read"
			if r.Method != http.MethodGet {
				want = "compliance:manage"
			}
			if p != want {
				t.Errorf("%s %s needs %s", r.Method, r.URL.Path, p)
			}
			next(w, r)
		}
	})
	for _, n := range []string{"w1", "w2", "d1"} {
		has(t, a.store, n, "cis")
	}
	if err := a.store.SaveNode(ctx, "w3", orchestrator.BenchmarkNode{Reason: orchestrator.BenchmarkNoScanner}); err != nil {
		t.Fatal(err)
	}
	save(t, a.store, "w1", result("d1", "0.1.83", map[string]string{"r1": "pass", "r2": "fail", "r3": "fail", "r4": "notchecked"}))
	save(t, a.store, "w2", result("d1", "0.1.83", map[string]string{"r1": "pass", "r2": "fail", "r3": "pass", "r4": "pass"}))
	save(t, a.store, "d1", result("d1", "0.1.83", map[string]string{"r1": "fail", "r2": "pass", "r3": "pass", "r4": "error"}))
	if err := a.store.SaveRules(ctx, "d1", "cis", []orchestrator.BenchmarkRule{
		{ID: "r1", Title: "One", Severity: "low", Description: "What one is", Rationale: "Why one"}, {ID: "r2", Title: "=Two", Severity: "medium"},
		{ID: "r3", Title: "Three", Severity: "high"}, {ID: "r4", Title: "Four", Severity: "high"}}); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *api) do(method, path string, body any, want int, into any) string {
	a.t.Helper()
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/compliance/benchmarks"+path, strings.NewReader(string(raw))))
	if rec.Code != want {
		a.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec.Body.String()
}

type profilePage struct {
	Summary profileSummary
	Nodes   struct {
		Items      []NodeFigures
		TotalItems int
	}
}

func near(a *float64, b float64) bool { return a != nil && math.Abs(*a-b) < 0.01 }

func TestAPI_FiguresWithAndWithoutAnExceptionUntilItEnds(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.do("POST", "/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 7}, 201, nil)
	var p profilePage
	a.do("GET", "/results/cis", nil, 200, &p)
	// 6 pass and 4 fail; w3 has no scanner.
	if s := p.Summary; s.Nodes != 4 || s.Scanned != 3 || s.Passed != 6 || s.Failed != 4 || s.NotChecked != 1 || s.Errors != 1 || !near(s.Percent, 60) || !near(s.PercentAccepted, 60) ||
		s.Reasons["no_scanner"] != 1 || s.Title != "Title of cis" {
		t.Fatalf("summary = %+v", s)
	}

	end := a.svc.now().UTC().AddDate(0, 0, 30)
	var e Exception
	a.do("POST", "/exceptions", map[string]any{"profile": "cis", "rule": "r2", "groupId": a.web, "reason": "Legacy", "endDate": end.Format(time.DateOnly)}, 201, &e)
	if e.RuleTitle != "=Two" || e.GroupName != "web" || e.CreatedBy != "ann" || e.EndDate != end.Format(time.DateOnly) {
		t.Errorf("exception = %+v", e)
	}
	a.do("GET", "/results/cis", nil, 200, &p)
	if s := p.Summary; s.Failed != 4 || s.Accepted != 2 || !near(s.Percent, 60) || !near(s.PercentAccepted, 75) {
		t.Errorf("with an exception: %+v", s)
	}
	var rules struct {
		Scanned int
		Items   []RuleRow
	}
	a.do("GET", "/results/cis/rules", nil, 200, &rules)
	if rules.Scanned != 3 || len(rules.Items) != 4 || rules.Items[0].Rule != "r3" || rules.Items[1].Rule != "r2" || rules.Items[1].Failed != 2 || rules.Items[1].Accepted != 2 || rules.Items[3].Rule != "r4" || rules.Items[3].Gaps != 2 {
		t.Errorf("rules = %+v", rules)
	}
	var rule struct {
		Rule     orchestrator.BenchmarkRule
		Outcomes map[string]int
		Nodes    struct{ Items []RuleNode }
	}
	a.do("GET", "/results/cis/rules/r2", nil, 200, &rule)
	if len(rule.Nodes.Items) != 2 || rule.Nodes.Items[0].Outcome != "fail" || rule.Nodes.Items[0].Exception == nil || rule.Nodes.Items[0].Exception.Reason != "Legacy" || rule.Outcomes["pass"] != 1 {
		t.Errorf("rule = %+v", rule)
	}
	var node struct {
		Node  NodeFigures
		Items []NodeRule
	}
	a.do("GET", "/nodes/w1/cis", nil, 200, &node)
	if len(node.Items) != 4 || node.Items[0].Rule != "r3" || node.Items[0].Exception != nil || node.Items[1].Exception == nil || node.Items[2].Outcome != "notchecked" || node.Node.Accepted != 1 {
		t.Errorf("node = %+v", node)
	}

	// The moment it ends the rule is an ordinary failure again.
	a.svc.now = func() time.Time { return e.ExpiresAt.Add(-time.Second) }
	if a.do("GET", "/results/cis", nil, 200, &p); p.Summary.Accepted != 2 {
		t.Errorf("a second before it ends: %+v", p.Summary)
	}
	a.svc.now = func() time.Time { return e.ExpiresAt }
	if a.do("GET", "/results/cis", nil, 200, &p); p.Summary.Accepted != 0 || !near(p.Summary.PercentAccepted, 60) {
		t.Errorf("when it has ended: %+v", p.Summary)
	}
	if a.do("GET", "/results/cis/rules/r2", nil, 200, &rule); rule.Nodes.Items[0].Outcome != "fail" {
		t.Errorf("rule after = %+v", rule)
	}
	a.do("DELETE", fmt.Sprintf("/exceptions/%d", e.ID), nil, 204, nil)

	var made []string
	for _, ev := range a.events {
		if ev.Actor != "" {
			made = append(made, ev.Action)
		}
	}
	if strings.Join(made, " ") != "benchmark.assignment.created benchmark.exception.created benchmark.exception.deleted" {
		t.Errorf("changes audited: %v", made)
	}
}

func TestAPI_ListsAndFilters(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.do("POST", "/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 7}, 201, nil)
	a.do("POST", "/assignments", map[string]any{"groupId": a.db, "profile": "stig", "intervalDays": 7}, 201, nil)
	var over struct {
		Items       []profileSummary
		Assignments []assignmentRow
	}
	a.do("GET", "", nil, 200, &over)
	if len(over.Items) != 2 || over.Items[1].Reasons["no_profile"] != 1 || len(over.Assignments) != 2 || over.Assignments[0].Scanned != 2 || over.Assignments[0].Figures.Nodes != 3 {
		t.Errorf("overview = %+v", over)
	}
	var p profilePage
	for show, want := range map[string]int{"": 4, "failing": 3, "scanned": 3, "not_scanned": 1} {
		if a.do("GET", "/results/cis?show="+show, nil, 200, &p); len(p.Nodes.Items) != want {
			t.Errorf("show %q: %d nodes, want %d", show, len(p.Nodes.Items), want)
		}
	}
	a.do("GET", "/results/cis?show=odd", nil, 400, nil)
	if a.do("GET", fmt.Sprintf("/results/cis?group=%d", a.web), nil, 200, &p); p.Summary.Nodes != 3 || p.Summary.Passed != 4 {
		t.Errorf("web's = %+v", p.Summary)
	}
	a.do("GET", "/results/cis?group=99999", nil, 404, nil)
	a.do("GET", "/results/other", nil, 404, nil)
	a.do("GET", "/nodes/nobody", nil, 404, nil)
	a.do("GET", "/nodes/w3/cis", nil, 404, nil)
	var have struct {
		Nodes int
		Items []struct {
			Name  string
			Nodes int
		}
		Reasons map[string]int
	}
	if a.do("GET", fmt.Sprintf("/profiles?group=%d", a.web), nil, 200, &have); have.Nodes != 3 || have.Items[0].Nodes != 2 || have.Reasons["no_scanner"] != 1 {
		t.Errorf("profiles = %+v", have)
	}
	var trend struct{ Days []TrendDay }
	if a.do("GET", "/results/cis/trend", nil, 200, &trend); len(trend.Days) != 1 || trend.Days[0].Nodes != 3 {
		t.Errorf("trend = %+v", trend)
	}
	a.do("GET", "/results/cis/trend?days=401", nil, 400, nil)
}

func TestAPI_ExportHasARowForEachNodeAndRule(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.do("POST", "/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 7}, 201, nil)
	end := a.svc.now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	a.do("POST", "/exceptions", map[string]any{"profile": "cis", "rule": "r2", "certname": "w1", "reason": "=cmd", "endDate": end}, 201, nil)
	rows, err := csv.NewReader(strings.NewReader(a.do("GET", fmt.Sprintf("/results/cis/export?group=%d", a.web), nil, 200, nil))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1+4+4+1 {
		t.Fatalf("%d rows: %v", len(rows), rows)
	}
	r := rows[2]
	if r[0] != "w1" || r[2] != "r2" || r[3] != "'=Two" || r[4] != "medium" || r[5] != "fail" || r[6] != "'=cmd" || r[7] != end || r[8] == "" || r[10] != "0.1.83" {
		t.Errorf("w1's r2 = %q", r)
	}
	if r = rows[6]; r[0] != "w2" || r[2] != "r2" || r[6] != "" {
		t.Errorf("w2's r2 = %q", r)
	}
	if r = rows[9]; r[0] != "w3" || r[5] != "not scanned" || !strings.Contains(r[11], "OpenSCAP is not installed") {
		t.Errorf("w3 = %q", r)
	}
	if last := a.events[len(a.events)-1]; last.Action != "benchmark.exported" || last.ResourceID != "cis" {
		t.Errorf("audited %+v", last)
	}
}

func TestAPI_ScopedReaderAndManager(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	var webly, dbly Assignment
	a.do("POST", "/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 7}, 201, &webly)
	a.do("POST", "/assignments", map[string]any{"groupId": a.db, "profile": "cis", "intervalDays": 7}, 201, &dbly)
	end := a.svc.now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	exception := func(rule string, group int64, node string) map[string]any {
		return map[string]any{"profile": "cis", "rule": rule, "groupId": group, "certname": node, "reason": "db secret", "endDate": end}
	}
	var onNode, onGroup Exception
	a.do("POST", "/exceptions", exception("r1", 0, "d1"), 201, &onNode)
	a.do("POST", "/exceptions", exception("r1", a.db, ""), 201, &onGroup)

	a.scope, a.manage = nodescope.Of("w1", "w2", "w3"), []int64{a.web}
	for _, path := range []string{"", "/results/cis", "/results/cis/rules", "/results/cis/rules/r1", "/results/cis/trend", "/results/cis/export", "/exceptions", "/profiles",
		fmt.Sprintf("/results/cis?group=%d", a.db)} {
		if body := a.do("GET", path, nil, 200, nil); strings.Contains(body, `"d1"`) || strings.Contains(body, "db") {
			t.Errorf("GET %s told of a node outside the scope: %s", path, body)
		}
	}
	var p profilePage
	if a.do("GET", "/results/cis", nil, 200, &p); p.Summary.Nodes != 3 || p.Summary.Passed != 4 {
		t.Errorf("figures = %+v", p.Summary)
	}
	a.do("GET", "/nodes/d1", nil, 404, nil)
	a.do("GET", "/nodes/d1/cis", nil, 404, nil)

	for _, req := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/assignments", map[string]any{"groupId": a.db, "profile": "stig", "intervalDays": 7}},
		{"PUT", fmt.Sprintf("/assignments/%d", dbly.ID), map[string]any{"groupId": a.web, "profile": "stig", "intervalDays": 7}},
		{"PUT", fmt.Sprintf("/assignments/%d", webly.ID), map[string]any{"groupId": a.db, "profile": "stig", "intervalDays": 7}},
		{"DELETE", fmt.Sprintf("/assignments/%d", dbly.ID), nil},
		{"POST", "/exceptions", exception("r2", 0, "d1")},
		{"POST", "/exceptions", exception("r2", 0, "nobody")},
		{"POST", "/exceptions", exception("r2", a.db, "")},
		{"DELETE", fmt.Sprintf("/exceptions/%d", onNode.ID), nil},
		{"DELETE", fmt.Sprintf("/exceptions/%d", onGroup.ID), nil},
	} {
		a.do(req.method, req.path, req.body, 403, nil)
	}
	a.do("PUT", fmt.Sprintf("/assignments/%d", webly.ID), map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 1}, 200, nil)
	a.do("DELETE", fmt.Sprintf("/assignments/%d", webly.ID), nil, 204, nil)
	a.do("POST", "/exceptions", exception("r2", 0, "w1"), 201, nil)
	// The results outlive the assignment.
	a.do("GET", "/results/cis", nil, 200, nil)
}

func TestAPI_Refusals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.do("POST", "/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 7}, 201, nil)
	for name, tc := range map[string]struct {
		path  string
		body  map[string]any
		field string
	}{
		"twice":             {"/assignments", map[string]any{"groupId": a.web, "profile": "cis", "intervalDays": 1}, "groupId"},
		"no group":          {"/assignments", map[string]any{"profile": "cis", "intervalDays": 1}, "groupId"},
		"a group not there": {"/assignments", map[string]any{"groupId": 99999, "profile": "cis", "intervalDays": 1}, "groupId"},
		"a path":            {"/assignments", map[string]any{"groupId": a.web, "profile": "a/b", "intervalDays": 1}, "profile"},
		"31 days":           {"/assignments", map[string]any{"groupId": a.web, "profile": "stig", "intervalDays": 31}, "intervalDays"},
		"no end date":       {"/exceptions", map[string]any{"profile": "cis", "rule": "r2", "certname": "w1", "reason": "x"}, "endDate"},
		"unknown rule":      {"/exceptions", map[string]any{"profile": "cis", "rule": "r9", "certname": "w1", "reason": "x", "endDate": a.svc.now().UTC().Format(time.DateOnly)}, "rule"},
	} {
		var got struct{ Field string }
		if body := a.do("POST", tc.path, tc.body, 400, &got); got.Field != tc.field {
			t.Errorf("%s: %s", name, body)
		}
	}
	a.do("DELETE", "/assignments/99999", nil, 404, nil)
	a.do("DELETE", "/exceptions/99999", nil, 404, nil)
}
