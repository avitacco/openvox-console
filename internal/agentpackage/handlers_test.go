package agentpackage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// memStore is Store in memory.
type memStore struct {
	mu      sync.Mutex
	reports map[string]Report
	target  *Target
}

func newMemStore(reports ...Report) *memStore {
	s := &memStore{reports: map[string]Report{}}
	for _, r := range reports {
		s.reports[r.Certname] = r
	}
	return s
}

func (s *memStore) RecordReport(_ context.Context, r Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[r.Certname] = r
	return nil
}

func (s *memStore) Reports(context.Context) ([]Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Report, 0, len(s.reports))
	for _, r := range s.reports {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Certname < out[j].Certname })
	return out, nil
}

func (s *memStore) Report(_ context.Context, certname string) (*Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.reports[certname]; ok {
		return &r, nil
	}
	return nil, nil
}

func (s *memStore) Target(context.Context) (*Target, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.target == nil {
		return nil, nil
	}
	t := *s.target
	return &t, nil
}

func (s *memStore) SetTarget(_ context.Context, t Target) error {
	if err := t.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.target = &t
	return nil
}

// The spec's mixed fleet: one of each, plus a node only openvoxdb knows.
func mixedFleet() *memStore {
	return newMemStore(
		Report{Certname: "pe01", Package: PuppetAgent, Version: "7.34.0", Collection: 7},
		Report{Certname: "old01", Package: OpenvoxAgent, Version: "8.20.0", Collection: 8},
		Report{Certname: "cur01", Package: OpenvoxAgent, Version: "8.24.1", Collection: 8},
		Report{Certname: "unk01", Reason: ReasonClientTooOld},
	)
}

type testHandlers struct {
	*Handlers
	audits   []auditlog.Event
	activity []string
}

func newTestHandlers(store Store, known []string, scope nodescope.Func) *testHandlers {
	th := &testHandlers{}
	th.Handlers = NewHandlers(Config{
		Store:      store,
		KnownNodes: func(context.Context) ([]string, error) { return known, nil },
		Audit:      func(_ *http.Request, e auditlog.Event) { th.audits = append(th.audits, e) },
		Activity:   func(_ *http.Request, action, summary string) { th.activity = append(th.activity, action+": "+summary) },
		Actor:      func(*http.Request) string { return "admin" },
	})
	if scope != nil {
		th.SetScope(scope)
	}
	return th
}

func TestFleet_MixedFleet(t *testing.T) {
	store := mixedFleet()
	store.target = &Target{Collection: 8, Version: "8.24.1"}
	h := newTestHandlers(store, []string{"pe01", "cur01", "never01"}, nil)

	rec := httptest.NewRecorder()
	h.fleet(rec, httptest.NewRequest(http.MethodGet, "/api/v1/puppet-agents", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var fs FleetStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &fs); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{StatePuppetAgent: 1, StateOther: 1, StateCurrent: 1, StateUnknown: 2}
	for state, n := range want {
		if fs.Counts[state] != n {
			t.Errorf("%s = %d, want %d (counts %v)", state, fs.Counts[state], n, fs.Counts)
		}
	}
	byName := map[string]NodeState{}
	for _, n := range fs.Nodes {
		byName[n.Certname] = n
	}
	if n := byName["pe01"]; n.State != StatePuppetAgent || !n.CollectionChange {
		t.Errorf("pe01 = %+v, want puppet-agent with a collection change", n)
	}
	if n := byName["never01"]; n.State != StateUnknown || n.Reason != ReasonNeverReported {
		t.Errorf("never01 = %+v", n)
	}
	if n := byName["unk01"]; n.State != StateUnknown || n.Reason != ReasonClientTooOld {
		t.Errorf("unk01 = %+v", n)
	}
	if n := byName["old01"]; n.State != StateOther || n.CollectionChange {
		t.Errorf("old01 = %+v", n)
	}
}

func TestFleet_Scoped(t *testing.T) {
	scoped := func(*http.Request) (nodescope.Scope, error) { return nodescope.Of("pe01", "cur01"), nil }
	h := newTestHandlers(mixedFleet(), nil, scoped)
	rec := httptest.NewRecorder()
	h.fleet(rec, httptest.NewRequest(http.MethodGet, "/api/v1/puppet-agents", nil))
	var fs FleetStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &fs)
	if len(fs.Nodes) != 2 || fs.Nodes[0].Certname != "cur01" || fs.Nodes[1].Certname != "pe01" {
		t.Errorf("scoped caller sees %+v", fs.Nodes)
	}
}

func TestAssess(t *testing.T) {
	latest8 := &Target{Collection: 8}
	exact := &Target{Collection: 8, Version: "8.20.0"}
	cases := []struct {
		name   string
		report Report
		target *Target
		want   NodeState
	}{
		{"latest target, any 8 matches", Report{Package: OpenvoxAgent, Version: "8.9.0", Collection: 8}, latest8,
			NodeState{State: StateCurrent, Package: OpenvoxAgent, Version: "8.9.0", Collection: 8}},
		{"7 against latest 8", Report{Package: OpenvoxAgent, Version: "7.37.2", Collection: 7}, latest8,
			NodeState{State: StateOther, Package: OpenvoxAgent, Version: "7.37.2", Collection: 7, CollectionChange: true}},
		{"ahead of an exact target", Report{Package: OpenvoxAgent, Version: "8.24.1", Collection: 8}, exact,
			NodeState{State: StateOther, Package: OpenvoxAgent, Version: "8.24.1", Collection: 8, Newer: true}},
		{"8.9.0 is behind 8.20.0", Report{Package: OpenvoxAgent, Version: "8.9.0", Collection: 8}, exact,
			NodeState{State: StateOther, Package: OpenvoxAgent, Version: "8.9.0", Collection: 8}},
		{"no target", Report{Package: OpenvoxAgent, Version: "8.24.1", Collection: 8}, nil,
			NodeState{State: StateOther, Package: OpenvoxAgent, Version: "8.24.1", Collection: 8}},
		{"not packaged", Report{Reason: "not installed by a package"}, latest8,
			NodeState{State: StateUnknown, Reason: "not installed by a package"}},
	}
	for _, tc := range cases {
		got := Assess("n", &tc.report, tc.target)
		tc.want.Certname = "n"
		if got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func putTarget(h *testHandlers, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.setTarget(rec, httptest.NewRequest(http.MethodPut, "/api/v1/puppet-agents/target", strings.NewReader(body)))
	return rec
}

func TestSetTarget(t *testing.T) {
	store := newMemStore()
	h := newTestHandlers(store, nil, nil)

	rec := putTarget(h, `{"collection":8,"version":"8.24.1"}`)
	if rec.Code != http.StatusOK || store.target == nil || store.target.Version != "8.24.1" || store.target.UpdatedBy != "admin" {
		t.Fatalf("%d %s, stored %+v", rec.Code, rec.Body, store.target)
	}
	if len(h.audits) != 1 || h.audits[0].Action != "puppet_agent.target.set" || h.audits[0].Before != nil {
		t.Errorf("audit = %+v", h.audits)
	}
	if len(h.activity) != 1 || !strings.Contains(h.activity[0], "8.24.1") {
		t.Errorf("activity = %v", h.activity)
	}

	if rec := putTarget(h, `{"collection":8}`); rec.Code != http.StatusOK || store.target.Version != "" {
		t.Fatalf("latest in 8: %d %s", rec.Code, rec.Body)
	}
	if len(h.audits) != 2 || h.audits[1].Before == nil {
		t.Errorf("second audit has no before: %+v", h.audits)
	}
	if !strings.Contains(h.activity[1], "latest in collection 8") {
		t.Errorf("activity = %v", h.activity)
	}
}

func TestSetTarget_Invalid(t *testing.T) {
	for _, body := range []string{`{"collection":9}`, `{"collection":8,"version":"8.24"}`, `{"collection":8,"version":"7.37.2"}`, `not json`} {
		store := newMemStore()
		h := newTestHandlers(store, nil, nil)
		if rec := putTarget(h, body); rec.Code != http.StatusBadRequest || store.target != nil || len(h.audits) != 0 {
			t.Errorf("%s: %d %s, stored %+v", body, rec.Code, rec.Body, store.target)
		}
	}
}

func TestSetTarget_ScopedWriterRefused(t *testing.T) {
	store := newMemStore()
	scoped := func(*http.Request) (nodescope.Scope, error) { return nodescope.Of("web01"), nil }
	h := newTestHandlers(store, nil, scoped)
	if rec := putTarget(h, `{"collection":8}`); rec.Code != http.StatusForbidden || store.target != nil || len(h.audits) != 0 {
		t.Errorf("%d %s, stored %+v", rec.Code, rec.Body, store.target)
	}
}

func TestNodeEndpoint_Scope(t *testing.T) {
	scoped := func(*http.Request) (nodescope.Scope, error) { return nodescope.Of("pe01"), nil }
	h := newTestHandlers(mixedFleet(), nil, scoped)
	get := func(name string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/nodes/"+name+"/puppet-agent", nil)
		req.SetPathValue("name", name)
		rec := httptest.NewRecorder()
		h.node(rec, req)
		return rec
	}
	if rec := get("pe01"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"puppet-agent"`) {
		t.Errorf("in scope: %d %s", rec.Code, rec.Body)
	}
	if rec := get("cur01"); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "cur01") {
		t.Errorf("out of scope: %d %s", rec.Code, rec.Body)
	}
}
