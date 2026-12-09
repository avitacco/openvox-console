package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/agentless"
	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// fakeEnrollment scripts each target's enrollment.
type fakeEnrollment struct {
	mu         sync.Mutex
	untrusted  []string
	results    map[string]agentless.EnrollResult
	connected  map[string]bool
	replaceErr error
	enrolled   []string
	replaced   map[string]string
}

func (f *fakeEnrollment) Untrusted(_ context.Context, names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		if slices.Contains(f.untrusted, n) {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeEnrollment) Enroll(_ context.Context, name string) agentless.EnrollResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enrolled = append(f.enrolled, name)
	return f.results[name]
}

func (f *fakeEnrollment) Connected(certname string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connected[certname]
}

func (f *fakeEnrollment) Replace(_ context.Context, name, certname, _ string) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.replaceErr != nil {
		return nil, f.replaceErr
	}
	if f.replaced == nil {
		f.replaced = map[string]string{}
	}
	f.replaced[name] = certname
	return []int64{7}, nil
}

func (f *fakeEnrollment) wasEnrolled(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.enrolled, name)
}

func newEnrollCoordinator(t *testing.T, f *fakeEnrollment) (*EnrollCoordinator, *Store) {
	t.Helper()
	s := testStore(t)
	c := NewEnrollCoordinator(s, f, nil)
	c.pollEvery, c.connectWait = 5*time.Millisecond, 50*time.Millisecond
	return c, s
}

func runEnroll(t *testing.T, c *EnrollCoordinator, s *Store, opts EnrollOptions, names ...string) Job {
	t.Helper()
	params, _ := json.Marshal(opts)
	job, err := s.createBatchedJob(context.Background(), JobKindEnroll, params, opts.BatchSize, names, "tester", JobOrigin{})
	if err != nil {
		t.Fatal(err)
	}
	c.Start(job)
	c.Wait()
	got, err := s.GetJob(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func enrollTarget(t *testing.T, job Job, name string) (JobTarget, EnrollResult) {
	t.Helper()
	for _, tg := range job.Targets {
		if tg.Certname == name {
			var r EnrollResult
			_ = json.Unmarshal(tg.Result, &r)
			return tg, r
		}
	}
	t.Fatalf("no target %s", name)
	return JobTarget{}, EnrollResult{}
}

func TestEnroll_Outcomes(t *testing.T) {
	ok, failing, silent, stuck := uniq("en-ok"), uniq("en-fail"), uniq("en-silent"), uniq("en-stuck")
	f := &fakeEnrollment{
		results: map[string]agentless.EnrollResult{
			ok:      {Certname: "web01.example.com", Output: "Installing node-agent-client..."},
			failing: {Certname: "db01", Output: "E: broken", ExitCode: 100, Reason: "the install script exited with status 100"},
			silent:  {Certname: "app01", Output: "done"},
			stuck:   {Certname: "app02", Output: "done"},
		},
		connected:  map[string]bool{"web01.example.com": true, "app02": true},
		replaceErr: nil,
	}
	c, s := newEnrollCoordinator(t, f)
	var audits []string
	c.SetAuditRecorder(func(e auditlog.Event) { audits = append(audits, e.Action) })

	job := runEnroll(t, c, s, EnrollOptions{BatchSize: 10}, ok, failing, silent)
	if job.Status != StatusFailed || job.Kind != JobKindEnroll || job.EnrollOptions == nil {
		t.Fatalf("job %+v", job)
	}
	tg, r := enrollTarget(t, job, ok)
	if tg.Status != StatusSucceeded || r.Outcome != EnrollOutcomeEnrolled || r.Certname != "web01.example.com" || !slices.Equal(r.PinnedIn, []int64{7}) || !strings.Contains(tg.Output, "node-agent-client") {
		t.Errorf("enrolled target %+v %+v", tg, r)
	}
	if f.replaced[ok] != "web01.example.com" {
		t.Errorf("replaced = %v", f.replaced)
	}
	tg, _ = enrollTarget(t, job, failing)
	if tg.Status != StatusFailed || !strings.Contains(tg.ErrorDetail, "status 100") || !strings.Contains(tg.ErrorDetail, "target is kept") || tg.Output != "E: broken" || tg.ExitCode == nil || *tg.ExitCode != 100 {
		t.Errorf("failed target %+v", tg)
	}
	tg, _ = enrollTarget(t, job, silent)
	if tg.Status != StatusFailed || !strings.Contains(tg.ErrorDetail, "did not connect") {
		t.Errorf("silent target %+v", tg)
	}
	if _, gone := f.replaced[failing]; gone {
		t.Error("a failed target was replaced")
	}
	if _, gone := f.replaced[silent]; gone {
		t.Error("a target whose node never connected was replaced")
	}
	if len(audits) != 2 || audits[0] != "enroll.triggered" || audits[1] != "enroll.failed" {
		t.Errorf("audits = %v", audits)
	}

	// The node connects, but replacing the target fails.
	f.replaceErr = errors.New("database is down")
	job = runEnroll(t, c, s, EnrollOptions{BatchSize: 10}, stuck)
	if tg, _ := enrollTarget(t, job, stuck); tg.Status != StatusFailed || !strings.Contains(tg.ErrorDetail, "could not be replaced") {
		t.Errorf("replace failure %+v", tg)
	}
}

func TestEnroll_StopsAfterFailures(t *testing.T) {
	p := uniq("en-stop")
	f := &fakeEnrollment{results: map[string]agentless.EnrollResult{
		p + "-1": {Reason: "the install script exited with status 1", ExitCode: 1},
		p + "-2": {Certname: "two"},
	}, connected: map[string]bool{"two": true}}
	c, s := newEnrollCoordinator(t, f)
	job := runEnroll(t, c, s, EnrollOptions{BatchSize: 1, StopAfterFailures: 1}, p+"-1", p+"-2")
	tg, _ := enrollTarget(t, job, p+"-2")
	if job.Status != StatusFailed || f.wasEnrolled(p+"-2") || !strings.Contains(tg.ErrorDetail, "not started") {
		t.Errorf("job %s, second %+v", job.Status, tg)
	}
}

func enrollHandlers(t *testing.T, f *fakeEnrollment, agentlessTargets ...string) *Handlers {
	t.Helper()
	h := realHandlers(t)
	c := NewEnrollCoordinator(h.store, f, nil)
	c.pollEvery, c.connectWait = 5*time.Millisecond, 50*time.Millisecond
	h.SetAgentless(agentlessNames(agentlessTargets...))
	h.SetEnrollments(c, func(*http.Request) (nodescope.Scope, error) { return nodescope.Everything(), nil }, "puppet.example.com")
	t.Cleanup(c.Wait)
	return h
}

func TestTriggerEnroll(t *testing.T) {
	a, b, node := uniq("enh-a"), uniq("enh-b"), uniq("enh-node")

	t.Run("starts", func(t *testing.T) {
		f := &fakeEnrollment{results: map[string]agentless.EnrollResult{a: {Certname: a}}, connected: map[string]bool{a: true}}
		h := enrollHandlers(t, f, a)
		rec := post(h.triggerEnroll, map[string]any{"targets": []string{a}, "options": map[string]any{"batchSize": 2}})
		var job Job
		_ = json.Unmarshal(rec.Body.Bytes(), &job)
		if rec.Code != http.StatusOK || job.Kind != JobKindEnroll || job.EnrollOptions == nil || job.EnrollOptions.BatchSize != 2 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
	refused := func(t *testing.T, h *Handlers, body map[string]any, code int, want string, names ...string) {
		t.Helper()
		rec := post(h.triggerEnroll, body)
		if rec.Code != code || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
		for _, n := range names {
			if jobsNaming(t, h, n) != 0 {
				t.Errorf("a refused request created a job for %s", n)
			}
		}
	}
	t.Run("not agentless", func(t *testing.T) {
		a := uniq("enh-na")
		refused(t, enrollHandlers(t, &fakeEnrollment{}, a), map[string]any{"targets": []string{a, node}}, http.StatusBadRequest, node, a)
	})
	t.Run("untrusted host key", func(t *testing.T) {
		a := uniq("enh-ut")
		refused(t, enrollHandlers(t, &fakeEnrollment{untrusted: []string{b}}, a, b), map[string]any{"targets": []string{a, b}}, http.StatusBadRequest, "untrusted-host-key", a, b)
	})
	t.Run("a query", func(t *testing.T) {
		refused(t, enrollHandlers(t, &fakeEnrollment{}, a), map[string]any{"query": "nodes{}"}, http.StatusBadRequest, "name the agentless targets")
	})
	t.Run("outside nodes:manage", func(t *testing.T) {
		a := uniq("enh-onm")
		h := enrollHandlers(t, &fakeEnrollment{}, a)
		h.SetScope(scopedTo("elsewhere"))
		refused(t, h, map[string]any{"targets": []string{a}}, http.StatusForbidden, "", a)
	})
	t.Run("outside agentless:manage", func(t *testing.T) {
		a := uniq("enh-oam")
		h := enrollHandlers(t, &fakeEnrollment{}, a)
		h.SetEnrollments(h.starter.enrollments, func(*http.Request) (nodescope.Scope, error) { return nodescope.Of("elsewhere"), nil }, "")
		refused(t, h, map[string]any{"targets": []string{a}}, http.StatusForbidden, "", a)
	})
	t.Run("already being enrolled", func(t *testing.T) {
		busy := uniq("enh-busy")
		h := enrollHandlers(t, &fakeEnrollment{}, busy)
		params, _ := json.Marshal(EnrollOptions{BatchSize: 1})
		open, err := h.store.createBatchedJob(context.Background(), JobKindEnroll, params, 1, []string{busy}, "tester", JobOrigin{})
		if err != nil {
			t.Fatal(err)
		}
		closeAfter(t, h.store, open.ID)
		rec := post(h.triggerEnroll, map[string]any{"targets": []string{busy}})
		if rec.Code != http.StatusConflict || jobsNaming(t, h, busy) != 1 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		h := realHandlers(t)
		if rec := post(h.triggerEnroll, map[string]any{"targets": []string{a}}); rec.Code != http.StatusBadGateway {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
}
