package compliance

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/leases"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/testdb"
)

var (
	t0    = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	quiet = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func ptr[T any](v T) *T { return &v }

// report is a node whose last run ended age ago.
func report(name, status string, age time.Duration) openvoxdb.Node {
	return openvoxdb.Node{Certname: name, LatestReportStatus: &status, ReportTimestamp: ptr(t0.Add(-age)),
		LatestReportNoop: ptr(false), LatestReportNoopPending: ptr(false)}
}

func noop(n openvoxdb.Node, whole, pending *bool) openvoxdb.Node {
	n.LatestReportNoop, n.LatestReportNoopPending = whole, pending
	return n
}

func TestJudge(t *testing.T) {
	t.Parallel()
	yes, no := ptr(true), ptr(false)
	flagged := report("n", "changed", time.Hour)
	flagged.LatestReportCorrectiveChange = yes
	unflagged := report("n", "changed", time.Hour)
	unflagged.LatestReportCorrectiveChange = no
	for name, tc := range map[string]struct {
		node              openvoxdb.Node
		corrected, events bool
		state             State
		reason            Reason
	}{
		"unchanged":                             {node: report("n", "unchanged", time.Hour), state: Compliant, reason: ReasonUnchanged},
		"new code was applied":                  {node: report("n", "changed", time.Hour), events: true, state: Compliant, reason: ReasonChanged},
		"drift":                                 {node: report("n", "changed", time.Hour), events: true, corrected: true, state: Corrected, reason: ReasonCorrected},
		"drift, by the flag":                    {node: flagged, state: Corrected, reason: ReasonCorrected},
		"no drift, by the flag":                 {node: unflagged, state: Compliant, reason: ReasonChanged},
		"changed, with its events gone":         {node: report("n", "changed", time.Hour), state: Compliant, reason: ReasonDriftUnknown},
		"failed":                                {node: report("n", "failed", time.Hour), state: Failed, reason: ReasonFailed},
		"failed, having corrected":              {node: report("n", "failed", time.Hour), events: true, corrected: true, state: Failed, reason: ReasonFailed},
		"a stale failure":                       {node: report("n", "failed", 72*time.Hour), state: NotReporting, reason: ReasonStale},
		"exactly at the limit":                  {node: report("n", "unchanged", 24*time.Hour), state: Compliant, reason: ReasonUnchanged},
		"just past the limit":                   {node: report("n", "unchanged", 24*time.Hour+time.Second), state: NotReporting, reason: ReasonStale},
		"never reported":                        {node: openvoxdb.Node{Certname: "n"}, state: NotReporting, reason: ReasonNeverReported},
		"no-op, with changes":                   {node: noop(report("n", "unchanged", time.Hour), yes, yes), state: Pending, reason: ReasonNoopPending},
		"no-op, nothing to change":              {node: noop(report("n", "unchanged", time.Hour), yes, no), state: Compliant, reason: ReasonNoopClean},
		"no-op, not saying what it found":       {node: noop(report("n", "unchanged", time.Hour), yes, nil), state: Pending, reason: ReasonNoopPending},
		"one resource no-op":                    {node: noop(report("n", "unchanged", time.Hour), no, yes), state: Pending, reason: ReasonPartialPending},
		"one resource no-op, another corrected": {node: noop(report("n", "changed", time.Hour), no, yes), events: true, corrected: true, state: Pending, reason: ReasonPartialPending},
		"an agent that says nothing of no-op":   {node: noop(report("n", "unchanged", time.Hour), nil, nil), state: Compliant, reason: ReasonUnchanged},
	} {
		state, reason := judge(tc.node, map[string]bool{"n": tc.corrected}, map[string]bool{"n": tc.events}, 24*time.Hour, t0)
		if state != tc.state || reason != tc.reason {
			t.Errorf("%s: %s (%s), want %s (%s)", name, state, reason, tc.state, tc.reason)
		}
		if reasonText[reason] == "" {
			t.Errorf("%s has no words", reason)
		}
	}
}

// fakeSource is an openvoxdb.
type fakeSource struct {
	nodes       []openvoxdb.Node
	corrected   map[string]bool
	corrections []openvoxdb.Correction
	reports     []openvoxdb.CorrectionReport
	err         map[string]error
	mu          sync.Mutex
	reads       int
}

func (f *fakeSource) Nodes(context.Context) ([]openvoxdb.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.nodes, f.err["nodes"]
}
func (f *fakeSource) CorrectedNodes(context.Context) (map[string]bool, error) {
	return f.corrected, f.err["corrected"]
}
func (f *fakeSource) NodesWithEvents(context.Context) (map[string]bool, error) {
	return f.corrected, f.err["events"]
}
func (f *fakeSource) Corrections(context.Context, time.Time) ([]openvoxdb.Correction, error) {
	return f.corrections, f.err["corrections"]
}
func (f *fakeSource) CorrectionReports(_ context.Context, kind, title string, _ time.Time, names []string) ([]openvoxdb.CorrectionReport, error) {
	return f.reports, f.err["reports"]
}

func newStore(t *testing.T) *Store { return NewStore(testdb.ScratchPool(t)) }

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func mustRecord(t *testing.T, s *Store, on string, states map[string]State) {
	t.Helper()
	if ok, err := s.Record(context.Background(), day(on), states); err != nil || !ok {
		t.Fatalf("record %s = %v, %v", on, ok, err)
	}
}

func TestStore_TrendShowsGaps(t *testing.T) {
	t.Parallel()
	s, ctx := newStore(t), context.Background()
	if days, first, err := s.Trend(ctx, t0.AddDate(0, 0, -30), t0, nil); err != nil || first != nil || len(days) != 0 {
		t.Fatalf("with no history: %v, %v, %v", days, first, err)
	}
	mustRecord(t, s, "2026-12-19", map[string]State{"a": Compliant, "b": Failed})
	mustRecord(t, s, "2026-12-20", map[string]State{"a": Corrected, "b": Compliant})
	mustRecord(t, s, "2026-12-22", map[string]State{"a": Compliant})
	mustRecord(t, s, "2026-12-23", nil)
	if ok, err := s.Record(ctx, day("2026-12-22"), map[string]State{"a": Failed}); ok || err != nil {
		t.Fatalf("a second record of a day = %v, %v", ok, err)
	}

	days, first, err := s.Trend(ctx, t0.AddDate(0, 0, -30), t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || !first.Equal(day("2026-12-19")) {
		t.Errorf("first = %v", first)
	}
	zero := map[State]int{Compliant: 0, Corrected: 0, Pending: 0, Failed: 0, NotReporting: 0}
	with := func(set map[State]int) map[State]int {
		out := map[State]int{}
		for k, v := range zero {
			out[k] = v
		}
		for k, v := range set {
			out[k] = v
		}
		return out
	}
	want := []Day{ // from the first day recorded, not 30 days ago
		{"2026-12-19", with(map[State]int{Compliant: 1, Failed: 1})},
		{"2026-12-20", with(map[State]int{Compliant: 1, Corrected: 1})},
		{"2026-12-21", nil}, // a gap, which is not the same as no nodes
		{"2026-12-22", with(map[State]int{Compliant: 1})},
		{"2026-12-23", zero},
	}
	if !reflect.DeepEqual(days, want) {
		t.Errorf("trend =\n%v\nwant\n%v", days, want)
	}

	days, _, err = s.Trend(ctx, day("2026-12-20"), t0, []string{"b"})
	if err != nil || len(days) != 4 || days[0].Counts[Compliant] != 1 || days[0].Counts[Corrected] != 0 || days[1].Counts != nil || days[2].Counts[Compliant] != 0 {
		t.Errorf("trend of b = %v, %v", days, err)
	}
	if days, _, err = s.Trend(ctx, day("2026-12-20"), t0, []string{}); err != nil || days[0].Counts[Compliant] != 0 {
		t.Errorf("a caller who may see no node was shown some: %v, %v", days, err)
	}
}

func TestStore_ExpireDropsWholeMonths(t *testing.T) {
	t.Parallel()
	s, ctx := newStore(t), context.Background()
	// 13 months before 2026-12-23 is 2025-11-23.
	for _, d := range []string{"2025-09-30", "2025-10-31", "2025-11-01", "2025-11-23", "2026-12-23"} {
		mustRecord(t, s, d, map[string]State{"a": Compliant})
	}
	if n, err := s.Expire(ctx, t0); err != nil || n != 2 {
		t.Fatalf("Expire = %d, %v, want two months", n, err)
	}
	if n, err := s.Expire(ctx, t0); err != nil || n != 0 {
		t.Errorf("a second Expire = %d, %v", n, err)
	}
	days, first, err := s.Trend(ctx, day("2020-01-01"), t0, nil)
	if err != nil || first == nil || !first.Equal(day("2025-11-23")) || days[0].Date != "2025-11-23" {
		t.Errorf("history starts %v, %v", first, err)
	}
	var kept []string
	if err := s.History(ctx, day("2020-01-01"), t0, nil, "", func(d time.Time, _ string, _ State) error {
		kept = append(kept, d.Format(time.DateOnly))
		return nil
	}); err != nil || !reflect.DeepEqual(kept, []string{"2025-11-23", "2026-12-23"}) {
		t.Errorf("history holds %v, %v", kept, err)
	}
}

func TestRecorder_ManyInstancesRecordOnce(t *testing.T) {
	t.Parallel()
	pool, ctx := testdb.ScratchPool(t), context.Background()
	src := &fakeSource{nodes: []openvoxdb.Node{report("a", "unchanged", time.Hour), report("b", "changed", time.Hour), report("c", "failed", time.Hour)},
		corrected: map[string]bool{"b": true}}
	now := t0
	recorders := make([]*Recorder, 3)
	for i := range recorders {
		// Leases of their own, as separate instances have.
		recorders[i] = NewRecorder(NewStore(pool), src, leases.New(pool, time.Minute), quiet)
		recorders[i].now = func() time.Time { return now }
	}
	round := func(run func(r *Recorder) error) {
		t.Helper()
		var wg sync.WaitGroup
		for _, r := range recorders {
			wg.Go(func() {
				if err := run(r); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
	count := func(want int) {
		t.Helper()
		var rows int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM policy_compliance_states`).Scan(&rows); err != nil || rows != want {
			t.Fatalf("%d states recorded, %v, want %d", rows, err, want)
		}
	}
	round(func(r *Recorder) error { return r.pass(ctx) })
	count(3)
	if src.reads != 1 {
		t.Errorf("the fleet was read %d times", src.reads)
	}
	// Later the same day nothing more is recorded.
	now = t0.Add(10 * time.Hour)
	round(func(r *Recorder) error { return r.pass(ctx) })
	count(3)
	// The next day begins at midnight UTC. Even with no lease between
	// them, as when one expires, only one records it.
	now = time.Date(2026, 12, 24, 0, 0, 30, 0, time.UTC)
	round(func(r *Recorder) error { return r.record(ctx) })
	count(6)

	// openvoxdb being away records nothing, and the day is still taken once
	// it is back.
	now = now.AddDate(0, 0, 1)
	src.err = map[string]error{"corrected": errors.New("openvoxdb unreachable")}
	if err := recorders[0].pass(ctx); err == nil {
		t.Error("a day was recorded without openvoxdb")
	}
	count(6)
	src.err = nil
	now = now.Add(15 * time.Hour)
	if err := recorders[1].pass(ctx); err != nil {
		t.Fatal(err)
	}
	count(9)
}

func TestStore_Limit(t *testing.T) {
	t.Parallel()
	s, ctx := newStore(t), context.Background()
	if h, err := s.LimitHours(ctx); err != nil || h != 24 {
		t.Fatalf("the limit is %d, %v", h, err)
	}
	for _, bad := range []int{0, -1, 721} {
		if err := s.SetLimitHours(ctx, bad); !errors.Is(err, ErrLimit) {
			t.Errorf("%d hours: %v", bad, err)
		}
	}
	for _, good := range []int{1, 720} {
		if err := s.SetLimitHours(ctx, good); err != nil {
			t.Errorf("%d hours: %v", good, err)
		}
	}
}

type api struct {
	t      *testing.T
	h      *Handlers
	src    *fakeSource
	scope  nodescope.Scope
	groups map[int64][]string
	audit  []string
}

func newAPI(t *testing.T) *api {
	a := &api{t: t, scope: nodescope.Everything(), groups: map[int64][]string{7: {"web1", "=web2", "elsewhere"}}}
	a.src = &fakeSource{
		nodes: []openvoxdb.Node{
			report("web1", "unchanged", time.Hour), report("=web2", "changed", time.Hour), report("db1", "failed", time.Hour),
			report("db2", "failed", 72*time.Hour), noop(report("db3", "unchanged", time.Hour), ptr(true), ptr(true)),
			report("db4", "changed", time.Hour), {Certname: "db5"},
		},
		corrected: map[string]bool{"=web2": true},
	}
	record := func(_ *http.Request, e auditlog.Event) { a.audit = append(a.audit, e.Action) }
	a.h = NewHandlers(Config{
		Store: newStore(t), Source: a.src, AuditRead: record, AuditWrite: record,
		Scope: func(*http.Request) (nodescope.Scope, error) { return a.scope, nil },
		Unmanaged: func(_ context.Context, names []string) (map[string]bool, error) {
			out := map[string]bool{}
			for _, n := range names {
				if n == "db5" || n == "web1" {
					out[n] = true
				}
			}
			return out, a.src.err["unmanaged"]
		},
		ResolveGroup: func(_ *http.Request, id int64) ([]string, error) {
			if id == 9 {
				return nil, ErrGroupForbidden
			}
			names, ok := a.groups[id]
			if !ok {
				return nil, ErrGroupNotFound
			}
			return names, nil
		},
	})
	a.h.now = func() time.Time { return t0 }
	return a
}

func (a *api) do(method, path, body string, out any) *httptest.ResponseRecorder {
	a.t.Helper()
	mux := http.NewServeMux()
	a.h.Register(mux, func(permission string, next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Permission", permission)
			next(w, r)
		}
	})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/compliance/policy"+path, strings.NewReader(body)))
	if out != nil {
		if w.Code != http.StatusOK {
			a.t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			a.t.Fatal(err)
		}
	}
	return w
}

func names(rows []NodeRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Certname)
	}
	return strings.Join(out, " ")
}

func TestOverview(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	var o Overview
	a.do("GET", "", "", &o)
	want := map[State]int{Compliant: 2, Corrected: 1, Pending: 1, Failed: 1, NotReporting: 2}
	if !reflect.DeepEqual(o.Counts, want) || o.Total != 7 || o.Matching != 3 || o.Unmanaged != 2 || o.DriftUnknown != 1 || o.LimitHours != 24 {
		t.Errorf("overview = %+v", o)
	}
	sum := 0
	for _, n := range o.Counts {
		sum += n
	}
	if sum != o.Total {
		t.Errorf("the states sum to %d of %d nodes", sum, o.Total)
	}
	if got := names(o.Nodes.Items); got != "=web2 db1 db2 db3 db4 db5 web1" {
		t.Errorf("nodes = %s", got)
	}

	// A filter by state narrows the list and not the figures.
	a.do("GET", "?state=not_reporting", "", &o)
	if o.Total != 7 || o.Nodes.Total != 2 || names(o.Nodes.Items) != "db2 db5" {
		t.Errorf("not reporting = %+v", o)
	}
	a.do("GET", "?unmanaged=true", "", &o)
	if names(o.Nodes.Items) != "db5 web1" || !o.Nodes.Items[0].Unmanaged {
		t.Errorf("unmanaged = %+v", o.Nodes)
	}
	a.do("GET", "?pageSize=3&page=3", "", &o)
	if names(o.Nodes.Items) != "web1" || o.Nodes.Total != 7 {
		t.Errorf("page 3 = %+v", o.Nodes)
	}
	a.do("GET", "?page=9223372036854775807", "", &o)
	if len(o.Nodes.Items) != 0 {
		t.Errorf("a page past the end = %+v", o.Nodes)
	}

	// A group narrows both, and a limited caller sees only their own.
	a.do("GET", "?group=7", "", &o)
	if o.Total != 2 || o.Counts[Corrected] != 1 || o.Unmanaged != 1 {
		t.Errorf("group = %+v", o)
	}
	a.scope = nodescope.Of("=web2", "db1")
	o = Overview{}
	a.do("GET", "", "", &o)
	if o.Total != 2 || o.Counts[Failed] != 1 || o.Counts[NotReporting] != 0 || o.Unmanaged != 0 || o.DriftUnknown != 0 {
		t.Errorf("limited caller = %+v", o)
	}
	a.do("GET", "?group=7", "", &o)
	if o.Total != 1 || names(o.Nodes.Items) != "=web2" {
		t.Errorf("limited caller, group = %+v", o)
	}
	for path, code := range map[string]int{"?group=x": 400, "?group=9": 403, "?group=8": 404, "?state=fine": 400} {
		if w := a.do("GET", path, "", nil); w.Code != code {
			t.Errorf("%s = %d: %s", path, w.Code, w.Body)
		}
	}
}

func TestNoPartialFigures(t *testing.T) {
	t.Parallel()
	for _, part := range []string{"nodes", "corrected", "events", "unmanaged"} {
		a := newAPI(t)
		a.src.err = map[string]error{part: errors.New("openvoxdb unreachable")}
		for _, path := range []string{"", "/export/nodes"} {
			w := a.do("GET", path, "", nil)
			if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "web1") || strings.Contains(w.Body.String(), "counts") {
				t.Errorf("%s with %s unreadable = %d: %s", path, part, w.Code, w.Body)
			}
		}
	}
}

func TestDrift(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	at := func(h int) time.Time { return t0.Add(-time.Duration(h) * time.Hour) }
	for i := range 30 {
		a.src.corrections = append(a.src.corrections, openvoxdb.Correction{ResourceType: "File", ResourceTitle: "/etc/motd", Certname: fmt.Sprintf("n%02d", i), Count: 2, Last: at(i + 1)})
	}
	a.src.corrections = append(a.src.corrections,
		openvoxdb.Correction{ResourceType: "Service", ResourceTitle: "ntp", Certname: "n00", Count: 300, Last: at(5)},
		openvoxdb.Correction{ResourceType: "File", ResourceTitle: "/etc/secret", Certname: "db1", Count: 1, Last: at(5)})
	a.src.reports = []openvoxdb.CorrectionReport{{Certname: "n00", Report: "old", At: at(9)}, {Certname: "n00", Report: "new", At: at(1)}, {Certname: "n01", Report: "r1", At: at(2)}}
	var got struct {
		Total int
		Items []DriftedResource
	}
	a.do("GET", "/drift", "", &got)
	if got.Total != 3 || got.Items[0].Title != "/etc/motd" || got.Items[0].Nodes != 30 || got.Items[0].Times != 60 || !got.Items[0].Last.Equal(at(1)) {
		t.Errorf("drift = %+v", got)
	}
	// Ranked by nodes, so one node correcting often does not lead.
	if got.Items[1].Title != "ntp" || got.Items[1].Nodes != 1 {
		t.Errorf("second = %+v", got.Items[1])
	}
	var on struct {
		Total int
		Items []DriftedNode
	}
	q := "/drift/nodes?" + url.Values{"type": {"File"}, "title": {"/etc/motd"}}.Encode()
	a.do("GET", q, "", &on)
	if on.Total != 30 || on.Items[0].Certname != "n00" || on.Items[0].Report != "new" || on.Items[1].Report != "r1" {
		t.Errorf("nodes = %+v", on)
	}

	a.scope = nodescope.Of("n01", "n02")
	a.do("GET", "/drift", "", &got)
	if got.Total != 1 || got.Items[0].Nodes != 2 {
		t.Errorf("limited caller = %+v", got)
	}
	a.do("GET", q, "", &on)
	if on.Total != 2 {
		t.Errorf("limited caller's nodes = %+v", on)
	}
	if w := a.do("GET", "/drift/nodes?type=File", "", nil); w.Code != http.StatusBadRequest {
		t.Errorf("no title = %d", w.Code)
	}
	a.src.err = map[string]error{"corrections": errors.New("openvoxdb unreachable")}
	if w := a.do("GET", "/drift", "", nil); w.Code != http.StatusBadGateway {
		t.Errorf("openvoxdb away = %d", w.Code)
	}
}

func rows(t *testing.T, w *httptest.ResponseRecorder) [][]string {
	t.Helper()
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export = %d %v: %s", w.Code, w.Header(), w.Body)
	}
	out, err := csv.NewReader(w.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExport(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	// One row per node in the group, with a name like a formula as text.
	got := rows(t, a.do("GET", "/export/nodes?group=7", "", nil))
	want := [][]string{
		{"node", "state", "last report", "reason", "managed"},
		{"'=web2", "drift corrected", "2026-12-23T08:00:00Z", reasonText[ReasonCorrected], "yes"},
		{"web1", "compliant", "2026-12-23T08:00:00Z", reasonText[ReasonUnchanged], "no"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("export = %v", got)
	}
	if got := rows(t, a.do("GET", "/export/nodes?state=failed", "", nil)); len(got) != 2 || got[1][0] != "db1" {
		t.Errorf("failed only = %v", got)
	}

	// With no history there is a header and nothing else.
	if got := rows(t, a.do("GET", "/export/history", "", nil)); len(got) != 1 {
		t.Errorf("no history = %v", got)
	}
	mustRecord(t, a.h.store, "2026-12-01", map[string]State{"web1": Failed, "=web2": Compliant, "db1": Failed})
	mustRecord(t, a.h.store, "2026-12-23", map[string]State{"web1": NotReporting, "=web2": Compliant, "db1": Failed})
	if got := rows(t, a.do("GET", "/export/history", "", nil)); len(got) != 7 {
		t.Errorf("history = %v", got)
	}
	got = rows(t, a.do("GET", "/export/history?group=7&days=7", "", nil))
	want = [][]string{{"date", "node", "state"}, {"2026-12-23", "'=web2", "compliant"}, {"2026-12-23", "web1", "not reporting"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a group's week = %v", got)
	}
	a.scope = nodescope.Of("db1")
	if got := rows(t, a.do("GET", "/export/history?state=failed", "", nil)); len(got) != 3 || got[1][1] != "db1" || got[2][1] != "db1" {
		t.Errorf("limited caller = %v", got)
	}
	a.scope = nodescope.Of()
	for _, path := range []string{"/export/history", "/export/nodes"} {
		if got := rows(t, a.do("GET", path, "", nil)); len(got) != 1 {
			t.Errorf("a caller with no nodes was sent %v", got)
		}
	}
	if w := a.do("GET", "/export/history?unmanaged=true", "", nil); w.Code != http.StatusBadRequest {
		t.Errorf("unmanaged history = %d", w.Code)
	}
}

// brokenAfter fails once n bytes are written, as a reader who left does.
type brokenAfter struct {
	*httptest.ResponseRecorder
	left int
}

func (b *brokenAfter) Write(p []byte) (int, error) {
	if b.left -= len(p); b.left < 0 {
		return 0, errors.New("connection reset")
	}
	return b.ResponseRecorder.Write(p)
}

func TestExportHistory_BrokenOffIsNotPassedOffAsWhole(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	states := map[string]State{}
	for i := range 2000 {
		states[fmt.Sprintf("node-%04d", i)] = Compliant
	}
	mustRecord(t, a.h.store, "2026-12-23", states)
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("a broken export ended as though it were complete")
		}
	}()
	a.h.exportHistory(&brokenAfter{httptest.NewRecorder(), 10000}, httptest.NewRequest("GET", "/", nil))
}

func TestCell(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "", "web1": "web1", "=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@x": "'@x", "\tx": "'\tx", "a=b": "a=b"} {
		if got := cell(in); got != want {
			t.Errorf("cell(%q) = %q", in, got)
		}
	}
}

func TestTrendAndSettings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	var tr TrendResponse
	a.do("GET", "/trend", "", &tr)
	if tr.Since != "" || tr.Today != "2026-12-23" || len(tr.Days) != 0 {
		t.Errorf("before the first record = %+v", tr)
	}
	mustRecord(t, a.h.store, "2026-12-23", map[string]State{"web1": Compliant, "db1": Failed})
	a.do("GET", "/trend?group=7", "", &tr)
	if tr.Since != tr.Today || len(tr.Days) != 1 || tr.Days[0].Counts[Compliant] != 1 || tr.Days[0].Counts[Failed] != 0 {
		t.Errorf("trend = %+v", tr)
	}
	for _, bad := range []string{"0", "401", "x"} {
		if w := a.do("GET", "/trend?days="+bad, "", nil); w.Code != http.StatusBadRequest {
			t.Errorf("days=%s = %d", bad, w.Code)
		}
	}

	a.audit = nil
	if w := a.do("PUT", "/settings", `{"limitHours":721}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("721 hours = %d", w.Code)
	}
	w := a.do("PUT", "/settings", `{"limitHours":96}`, nil)
	if w.Code != http.StatusOK || w.Header().Get("X-Permission") != "nodes:manage" || !reflect.DeepEqual(a.audit, []string{"compliance.settings.updated"}) {
		t.Errorf("96 hours = %d %v %v", w.Code, w.Header(), a.audit)
	}
	var o Overview
	a.do("GET", "", "", &o)
	if o.LimitHours != 96 || o.Counts[NotReporting] != 1 || o.Counts[Failed] != 2 {
		t.Errorf("with a limit of four days = %+v", o)
	}
}
