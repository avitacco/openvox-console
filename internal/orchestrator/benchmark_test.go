package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/nodetransport"
)

// memBenchmarks is BenchmarkResults in memory.
type memBenchmarks struct {
	mu       sync.Mutex
	results  map[string]BenchmarkResult
	failures map[string]string
	released []string
	rules    map[string][]BenchmarkRule
	nodes    map[string]BenchmarkNode
}

func newMemBenchmarks() *memBenchmarks {
	return &memBenchmarks{results: map[string]BenchmarkResult{}, failures: map[string]string{}, rules: map[string][]BenchmarkRule{}, nodes: map[string]BenchmarkNode{}}
}

func (m *memBenchmarks) SaveResult(_ context.Context, _ int64, c, p string, r BenchmarkResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results[c+"|"+p] = r
	return nil
}
func (m *memBenchmarks) RecordFailure(_ context.Context, _ int64, c, p, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failures[c+"|"+p] = reason
	return nil
}
func (m *memBenchmarks) Release(_ context.Context, _ string, names ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.released = append(m.released, names...)
	return nil
}
func (m *memBenchmarks) HasRules(_ context.Context, d, p string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.rules[d+"|"+p]
	return ok, nil
}
func (m *memBenchmarks) SaveRules(_ context.Context, d, p string, rules []BenchmarkRule) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rules[d+"|"+p] = rules
	return nil
}
func (m *memBenchmarks) SaveNode(_ context.Context, c string, n BenchmarkNode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nodes[c] = n
	return nil
}

// benchNode says how one fake node answers. Each entry of statuses is the
// answer to one poll, the last one repeating.
type benchNode struct {
	refuse    string
	statuses  []string
	polls     int
	started   string
	ruleParts int
	ruleBusy  int
	ruleAsks  int
}

type benchFleet struct {
	mu    sync.Mutex
	nodes map[string]*benchNode
}

const benchDone = `{"state":"done","profile":"cis","result":{"scanner":"1.3.10","content":{"file":"ssg-rl9-ds.xml","digest":"d1","version":"0.1.83"},"outcomes":{"a":"pass","b":"fail"},"score":50}}`

func (f *benchFleet) Dispatch(_ context.Context, certname string, payload []byte, _ time.Duration) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.nodes[certname]
	if n == nil {
		return nil, nodetransport.ErrNodeNotConnected
	}
	var req requestData
	_ = json.Unmarshal(payload, &req)
	if n.refuse != "" {
		return json.Marshal(map[string]string{"error": strings.ReplaceAll(n.refuse, "ACTION", req.Action)})
	}
	switch req.Action {
	case actionBenchmarkScan:
		var p struct {
			Profile string `json:"profile"`
		}
		_ = json.Unmarshal(req.Params, &p)
		n.started = p.Profile
		return []byte(`{"result":{"benchmark":{"state":"running"}}}`), nil
	case actionBenchmarkStatus:
		s := n.statuses[min(n.polls, len(n.statuses)-1)]
		n.polls++
		return []byte(`{"result":{"benchmark":` + s + `}}`), nil
	case actionBenchmarkRules:
		var p struct {
			Digest, Profile string
			Part            int
		}
		_ = json.Unmarshal(req.Params, &p)
		n.ruleAsks++
		if n.ruleBusy > 0 {
			n.ruleBusy--
			return []byte(`{"error":"node-agent is busy executing another request"}`), nil
		}
		return json.Marshal(map[string]any{"result": map[string]any{"benchmark_rules": map[string]any{
			"part": p.Part, "parts": max(1, n.ruleParts), "rules": []BenchmarkRule{{ID: string(rune('a' + p.Part)), Title: "T", Severity: "high"}},
		}}})
	case actionBenchmarkProfiles:
		return []byte(`{"result":{"benchmark_profiles":{"os":"rocky 9","scanner":"1.3.10","profiles":[{"name":"cis","title":"CIS"}]}}}`), nil
	}
	return nil, errors.New("unexpected action " + req.Action)
}

func newBenchCoordinator(t *testing.T, fleet Transport, m BenchmarkResults) (*BenchmarkCoordinator, *Starter, *Store) {
	t.Helper()
	s := testStore(t)
	c := NewBenchmarkCoordinator(s, fleet, m, nil)
	c.pollEvery, c.startTimeout, c.pollTimeout = 5*time.Millisecond, time.Second, time.Second
	c.silence, c.maxPerNode = time.Hour, time.Hour
	return c, &Starter{store: s, benchmarks: c, targets: NewTargetResolver(nil, nil)}, s
}

func scanJob(t *testing.T, c *BenchmarkCoordinator, st *Starter, s *Store, automatic bool, nodes ...string) Job {
	t.Helper()
	job, err := st.StartBenchmark(context.Background(), BenchmarkRequest{
		StartRequest: StartRequest{Target: Target{Nodes: nodes}, Scope: nodescope.Everything(), Actor: "tester"},
		Options:      json.RawMessage(`{"profile":"cis"}`), Automatic: automatic,
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Wait()
	if job, err = s.GetJob(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}
	return job
}

func TestBenchmarkScan_StoresResultsAndFetchesRulesOnce(t *testing.T) {
	a, b := uniq("bm-a"), uniq("bm-b")
	fleet := &benchFleet{nodes: map[string]*benchNode{
		a: {statuses: []string{`{"state":"running"}`, benchDone}, ruleParts: 3, ruleBusy: 1},
		b: {statuses: []string{benchDone}, ruleParts: 3, ruleBusy: 1},
	}}
	m := newMemBenchmarks()
	c, st, s := newBenchCoordinator(t, fleet, m)
	var audits, activity []string
	c.SetAuditRecorder(func(e auditlog.Event) { audits = append(audits, e.Action) })
	c.SetActivityRecorder(func(action, _, _ string) { activity = append(activity, action) })
	job := scanJob(t, c, st, s, false, a, b)
	if job.Status != StatusSucceeded || job.Kind != JobKindBenchmark || job.BenchmarkOptions == nil || job.BenchmarkOptions.Profile != "cis" || job.BenchmarkOptions.BatchSize != 10 {
		t.Fatalf("job = %+v", job)
	}
	if fleet.nodes[a].started != "cis" || m.results[a+"|cis"].Outcomes["b"] != "fail" || *m.results[b+"|cis"].Score != 50 {
		t.Errorf("results = %+v", m.results)
	}
	// One of them sent the texts, in three parts, after one busy answer.
	if got := fleet.nodes[a].ruleAsks + fleet.nodes[b].ruleAsks; got != 4 || len(m.rules["d1|cis"]) != 3 {
		t.Errorf("rule texts were asked for %d times, got %+v", got, m.rules)
	}
	for _, tg := range job.Targets {
		if strings.Contains(string(tg.Result), "fail") || !strings.Contains(string(tg.Result), "0.1.83") {
			t.Errorf("the job says how the node did, or not what it was scanned with: %s", tg.Result)
		}
	}
	// A scan by hand also learns what the node has now, for its page.
	if m.nodes[a].OS != "rocky 9" {
		t.Errorf("the node was not asked what it has: %+v", m.nodes)
	}
	if strings.Join(audits, " ") != "benchmark.triggered benchmark.succeeded" || len(activity) != 2 {
		t.Errorf("audits %v, activity %v", audits, activity)
	}
}

func TestBenchmarkScan_WhyANodeGaveNoResult(t *testing.T) {
	old, none, lost, wrong, empty, failed := uniq("bm-old"), uniq("bm-none"), uniq("bm-lost"), uniq("bm-wrong"), uniq("bm-empty"), uniq("bm-failed")
	fleet := &benchFleet{nodes: map[string]*benchNode{
		old:    {refuse: "unsupported action: ACTION"},
		none:   {refuse: "OpenSCAP (oscap) is not installed on this node"},
		lost:   {statuses: []string{`{"state":"interrupted"}`}},
		wrong:  {statuses: []string{strings.Replace(benchDone, `"cis"`, `"stig"`, 1)}},
		empty:  {statuses: []string{`{"state":"done","profile":"cis","result":{"content":{"digest":"d1"},"outcomes":{}}}`}},
		failed: {statuses: []string{`{"state":"failed","profile":"cis","error":"oscap ended with 1"}`}},
	}}
	m := newMemBenchmarks()
	c, st, s := newBenchCoordinator(t, fleet, m)
	job := scanJob(t, c, st, s, false, old, none, lost, wrong, empty, failed)
	if job.Status != StatusFailed || len(m.results) != 0 {
		t.Fatalf("status %s, results %v", job.Status, m.results)
	}
	for name, want := range map[string]string{old: "too old to scan", none: "not installed", lost: "restarted", wrong: "another profile", empty: "without results", failed: "oscap ended with 1"} {
		if !strings.Contains(m.failures[name+"|cis"], want) {
			t.Errorf("%s was recorded as %q, want %q", name, m.failures[name+"|cis"], want)
		}
		for _, tg := range job.Targets {
			if tg.Certname == name && (tg.Status != StatusFailed || !strings.Contains(tg.ErrorDetail, want)) {
				t.Errorf("target %s = %s %q", name, tg.Status, tg.ErrorDetail)
			}
		}
	}
}

// A node that is away or busy is not a failed scan: an automatic one gives
// it back for the next pass, and leaves no activity or audit entry.
func TestBenchmarkScan_AwayAndBusyNodes(t *testing.T) {
	away, busy := uniq("bm-away"), uniq("bm-busy")
	fleet := &benchFleet{nodes: map[string]*benchNode{busy: {refuse: "node-agent is busy executing another request"}}}
	m := newMemBenchmarks()
	c, st, s := newBenchCoordinator(t, fleet, m)
	recorded := 0
	c.SetAuditRecorder(func(auditlog.Event) { recorded++ })
	c.SetActivityRecorder(func(_, _, _ string) { recorded++ })
	if job := scanJob(t, c, st, s, true, away, busy); job.Status != StatusFailed || !job.BenchmarkOptions.Automatic {
		t.Fatalf("job = %+v", job)
	}
	if len(m.released) != 2 || len(m.failures) != 0 || recorded != 0 {
		t.Errorf("released %v, failures %v, recorded %d", m.released, m.failures, recorded)
	}
	m.released = nil
	scanJob(t, c, st, s, false, away, busy)
	if len(m.released) != 0 || len(m.failures) != 0 || recorded != 4 {
		t.Errorf("a scan someone asked for: released %v, failures %v, recorded %d", m.released, m.failures, recorded)
	}
}

func TestBenchmarkScan_Refusals(t *testing.T) {
	_, st, _ := newBenchCoordinator(t, &benchFleet{}, newMemBenchmarks())
	for name, options := range map[string]string{
		"nothing": ``, "no profile": `{}`, "a path": `{"profile":"../x"}`, "an argument": `{"profile":"--remediate"}`,
		"no batch": `{"profile":"cis","batchSize":0}`, "a field it does not know": `{"profile":"cis","remediate":true}`,
		"automatic": `{"profile":"cis","automatic":true}`,
	} {
		_, err := st.StartBenchmark(context.Background(), BenchmarkRequest{
			StartRequest: StartRequest{Target: Target{Nodes: []string{"n"}}, Scope: nodescope.Everything()}, Options: json.RawMessage(options)})
		var bad *InvalidBenchmarkError
		if status, _ := RefusalResponse(err); !errors.As(err, &bad) || !IsRefusal(err) || status != http.StatusBadRequest {
			t.Errorf("%s: %v (%d)", name, err, status)
		}
	}
	_, err := st.StartBenchmark(context.Background(), BenchmarkRequest{
		StartRequest: StartRequest{Target: Target{Nodes: []string{"n"}}, Scope: nodescope.Of("other")}, Options: json.RawMessage(`{"profile":"cis"}`)})
	var outside *OutOfScopeError
	if !errors.As(err, &outside) {
		t.Errorf("a node out of scope: %v", err)
	}
}

func TestBenchmarkRefresh(t *testing.T) {
	fleet := &benchFleet{nodes: map[string]*benchNode{"new": {}, "old": {refuse: "unsupported action: ACTION"}, "busy": {refuse: "node-agent is busy executing another request"}}}
	m := newMemBenchmarks()
	c, _, _ := newBenchCoordinator(t, fleet, m)
	for name, wantErr := range map[string]bool{"new": false, "old": false, "busy": true, "away": true} {
		if err := c.Refresh(context.Background(), name); (err != nil) != wantErr {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(m.nodes) != 2 || m.nodes["old"].Reason != BenchmarkOldAgent || len(m.nodes["new"].Profiles) != 1 {
		t.Errorf("nodes = %+v", m.nodes)
	}
}
