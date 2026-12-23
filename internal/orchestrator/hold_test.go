package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/agentpackage"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/windows/windowstest"
)

// Every Start method must go through hold. One that does not would start
// jobs whatever a window says, and nothing else would notice.
func TestEveryStartMethodIsHeldToWindows(t *testing.T) {
	exempt := map[string]string{
		"StartEnroll": "enrolling adds a node to the console; windows hold changes to nodes already in it",
	}
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, file := range pkgs["orchestrator"].Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !strings.HasPrefix(fn.Name.Name, "Start") {
				continue
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok || star.X.(*ast.Ident).Name != "Starter" {
				continue
			}
			held := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "hold" {
						held = true
					}
				}
				return true
			})
			found[fn.Name.Name] = true
			if _, ok := exempt[fn.Name.Name]; held == ok {
				t.Errorf("%s: goes through hold = %v, exempt = %v; a method that starts a job must go through hold or be listed here with the reason", fn.Name.Name, held, ok)
			}
		}
	}
	if len(found) < 6 {
		t.Fatalf("found only %v: this test no longer finds the start methods", found)
	}
}

// heldHarness is a console that can start every kind of job, on nodes
// that answer, held to w.
func heldHarness(t *testing.T, w WindowSource, group []string, nodes ...string) *taskHarness {
	t.Helper()
	h := planHarness(t, &fakeSources{groups: map[int64][]string{7: group}, rows: certRows(group...)}, okResponse)
	fleet := &fakePatchFleet{nodes: map[string]*patchNodeScript{}}
	upgrades := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{}}
	var reports []agentpackage.Report
	for _, n := range nodes {
		fleet.nodes[n] = okNode()
		upgrades.nodes[n] = &upgradeNode{statuses: []puppetAgentUpgradeStatus{{State: agentBatchDone, Before: vox8Package, After: vox8Package}}}
		reports = append(reports, agentpackage.Report{Certname: n, Package: agentpackage.OpenvoxAgent, Version: "8.0.0", Collection: 8})
	}
	patches := NewPatchCoordinator(h.store, fleet, nil)
	agents := NewPuppetAgentUpgradeCoordinator(h.store, upgrades, newMemPackages(&agentpackage.Target{Collection: 8}, reports...), nil)
	patches.pollEvery, agents.pollEvery = 5_000_000, 5_000_000
	h.handlers.SetPatches(patches)
	h.handlers.SetPuppetAgentUpgrades(agents)
	h.handlers.SetWindows(w, scopedTo())
	t.Cleanup(patches.Wait)
	t.Cleanup(agents.Wait)
	return h
}

func TestHold_EachKindOnANamedClosedNode(t *testing.T) {
	noop := map[string]any{"noop": true}
	run, noopRun := map[string]any{"kind": "run"}, map[string]any{"kind": "run", "options": noop}
	task := map[string]any{"kind": "task", "taskName": "mod::echo"}
	for name, tt := range map[string]struct {
		handler   func(*Handlers) http.HandlerFunc
		body      map[string]any
		held      bool
		patchOnly bool
	}{
		"run":                      {func(h *Handlers) http.HandlerFunc { return h.triggerRun }, nil, true, false},
		"no-op run":                {func(h *Handlers) http.HandlerFunc { return h.triggerRun }, map[string]any{"options": noop}, false, false},
		"task":                     {func(h *Handlers) http.HandlerFunc { return h.triggerTask }, map[string]any{"task": "mod::echo"}, true, false},
		"plan":                     {func(h *Handlers) http.HandlerFunc { return h.triggerPlan }, map[string]any{"steps": []any{noopRun, run}}, true, false},
		"plan with a task":         {func(h *Handlers) http.HandlerFunc { return h.triggerPlan }, map[string]any{"steps": []any{noopRun, task}}, true, false},
		"plan of no-op runs":       {func(h *Handlers) http.HandlerFunc { return h.triggerPlan }, map[string]any{"steps": []any{noopRun, noopRun}}, false, false},
		"patch run":                {func(h *Handlers) http.HandlerFunc { return h.triggerPatch }, nil, true, false},
		"patch dry run":            {func(h *Handlers) http.HandlerFunc { return h.triggerPatch }, map[string]any{"options": map[string]any{"dryRun": true}}, false, false},
		"agent upgrade":            {func(h *Handlers) http.HandlerFunc { return h.triggerPuppetAgentUpgrade }, nil, true, false},
		"agent upgrade dry run":    {func(h *Handlers) http.HandlerFunc { return h.triggerPuppetAgentUpgrade }, map[string]any{"options": map[string]any{"dryRun": true}}, false, false},
		"patching only: patch run": {func(h *Handlers) http.HandlerFunc { return h.triggerPatch }, nil, true, true},
		"patching only: run":       {func(h *Handlers) http.HandlerFunc { return h.triggerRun }, nil, false, true},
		"patching only: upgrade":   {func(h *Handlers) http.HandlerFunc { return h.triggerPuppetAgentUpgrade }, nil, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			open, shut := uniq("hold-open"), uniq("hold-shut")
			w := windowstest.New(shut)
			if tt.patchOnly {
				w.PatchOnly()
			}
			h := heldHarness(t, w, nil, open, shut)
			body := map[string]any{"targets": []string{open, shut}, "name": "p"}
			for k, v := range tt.body {
				body[k] = v
			}
			rec := h.post(t, tt.handler(h.handlers), body)
			if !tt.held {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d: %s; want it started", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), shut) || !strings.Contains(rec.Body.String(), "freeze") ||
				!strings.Contains(rec.Body.String(), "2026-12-21 13:00 UTC") || !strings.Contains(rec.Body.String(), `"reason":"window-closed"`) {
				t.Errorf("status = %d: %s; want 409 naming the node, the window and when it opens", rec.Code, rec.Body)
			}
			if n := jobsNaming(t, h.handlers, open); n != 0 {
				t.Errorf("a refused request created %d job(s)", n)
			}
			// The same request once the window has passed.
			w.At(windowstest.After)
			if rec := h.post(t, tt.handler(h.handlers), body); rec.Code != http.StatusOK {
				t.Errorf("after the blackout = %d: %s", rec.Code, rec.Body)
			}
		})
	}
}

func startedJob(t *testing.T, h *taskHarness, body []byte) Job {
	t.Helper()
	var job Job
	if err := json.Unmarshal(body, &job); err != nil {
		t.Fatal(err)
	}
	job, err := h.store.GetJob(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestHold_AGroupIsNarrowedAndSaysWhoWasLeftOut(t *testing.T) {
	a, b, shut := uniq("hold-a"), uniq("hold-b"), uniq("hold-shut")
	w := windowstest.New(shut)
	h := heldHarness(t, w, []string{a, shut, b})
	for name, target := range map[string]map[string]any{"group": {"group": 7}, "query": {"query": "nodes[certname] { }"}} {
		rec := h.post(t, h.handlers.triggerRun, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d: %s", name, rec.Code, rec.Body)
		}
		job := startedJob(t, h, rec.Body.Bytes())
		if len(job.Targets) != 2 || hasTarget(job, shut) || len(job.LeftOut) != 1 || job.LeftOut[0].Certname != shut || job.LeftOut[0].Window != "freeze" || job.LeftOut[0].OpensAt == nil {
			t.Errorf("%s: targets %v, left out %+v", name, jobTargets(job), job.LeftOut)
		}
		// A reader who may not see the node left out is not told of it,
		// nor shown a query that may name it.
		scoped, err := h.store.GetJobInScope(context.Background(), job.ID, []string{a, b})
		if err != nil || len(scoped.LeftOut) != 0 || scoped.TargetSource.Query != "" {
			t.Errorf("%s: scoped read = %+v, %v", name, scoped, err)
		}
		listed, _, err := h.store.ListJobs(context.Background(), 1, 10, JobFilter{TriggeredBy: h.actor, Certnames: []string{a, b}})
		if err != nil || len(listed) == 0 || listed[0].TargetSource.Query != "" {
			t.Errorf("%s: scoped list = %+v, %v", name, listed, err)
		}
	}

	// None open: refused, and nothing recorded.
	h = heldHarness(t, w, []string{shut})
	rec := h.post(t, h.handlers.triggerRun, map[string]any{"group": 7})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "every matching node is closed") || jobsNaming(t, h.handlers, shut) != 0 {
		t.Errorf("a wholly closed group = %d: %s", rec.Code, rec.Body)
	}
}

func hasTarget(job Job, certname string) bool { return target(job, certname).Certname != "" }

func TestHold_Override(t *testing.T) {
	shut, other := uniq("hold-shut"), uniq("hold-other")
	w := windowstest.New(shut, other)
	h := heldHarness(t, w, []string{shut, other}, shut, other)
	try := func(reason string, body map[string]any) (int, string) {
		body["overrideReason"] = reason
		rec := h.post(t, h.handlers.triggerRun, body)
		return rec.Code, rec.Body.String()
	}
	named := func() map[string]any { return map[string]any{"targets": []string{shut}} }

	// No permission, wherever: forbidden, whether or not a node is closed.
	if code, body := try("urgent", named()); code != http.StatusForbidden || !strings.Contains(body, "windows:override") {
		t.Errorf("without the permission = %d %s", code, body)
	}
	h.handlers.SetWindows(w, scopedTo(shut))
	if code, body := try("urgent", map[string]any{"group": 7}); code != http.StatusForbidden || !strings.Contains(body, other) {
		t.Errorf("without the permission for one closed node = %d %s", code, body)
	}
	for _, reason := range []string{"", "  ", strings.Repeat("x", MaxOverrideReason+1)} {
		if code, body := try(reason, named()); code != http.StatusBadRequest || !strings.Contains(body, `"field":"overrideReason"`) {
			t.Errorf("reason of %d characters = %d %s", len(reason), code, body)
		}
	}
	if jobsNaming(t, h.handlers, shut) != 0 {
		t.Fatal("a refused override started a job")
	}

	code, body := try("  CVE-2026-1 is being exploited ", named())
	if code != http.StatusOK {
		t.Fatalf("override = %d %s", code, body)
	}
	job := startedJob(t, h, []byte(body))
	if job.OverrideReason != "CVE-2026-1 is being exploited" {
		t.Errorf("reason on the job = %q", job.OverrideReason)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	encoded, _ := json.Marshal(h.audit)
	if !strings.Contains(string(encoded), "CVE-2026-1 is being exploited") || !strings.Contains(strings.Join(h.activity, "\n"), "CVE-2026-1") {
		t.Errorf("the reason is in neither or only one log: audit %s, activity %v", encoded, h.activity)
	}
}

func TestHold_SchedulesAndAgentsCannotOverride(t *testing.T) {
	n := uniq("hold-shut")
	h := heldHarness(t, windowstest.New(n), nil, n)
	everywhere := &WindowOverride{Reason: "because", Scope: nodescope.Everything()}
	for name, req := range map[string]StartRequest{
		"schedule": {Schedule: &ScheduleRef{Name: "s"}}, "agent": {Agent: &AgentRef{Token: "bot"}},
	} {
		req.Target, req.Scope, req.Override = Target{Nodes: []string{n}}, nodescope.Everything(), everywhere
		_, err := h.handlers.starter.StartRun(context.Background(), RunRequest{StartRequest: req})
		var refused *OverrideNotPermittedError
		if !errors.As(err, &refused) || !IsRefusal(err) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestHold_FailsClosed(t *testing.T) {
	n := uniq("hold-any")
	h := heldHarness(t, windowstest.New().Fail(errors.New("openvoxdb is down")), nil, n)
	rec := h.post(t, h.handlers.triggerRun, map[string]any{"targets": []string{n}})
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "windows could not be checked") || jobsNaming(t, h.handlers, n) != 0 {
		t.Errorf("status = %d: %s", rec.Code, rec.Body)
	}
	if rec := h.post(t, h.handlers.triggerRun, map[string]any{"targets": []string{n}, "options": map[string]any{"noop": true}}); rec.Code != http.StatusOK {
		t.Errorf("a no-op run = %d: %s; want it started", rec.Code, rec.Body)
	}
}

func TestHold_PreviewSaysWhatIsClosed(t *testing.T) {
	a, shut := uniq("hold-a"), uniq("hold-shut")
	h := heldHarness(t, windowstest.New(shut).PatchOnly(), []string{a, shut})
	var got resolveTargetsResponse
	rec := h.post(t, h.handlers.resolveTargets, map[string]any{"group": 7, "patching": true})
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Count != 2 || len(got.Closed) != 1 || got.Closed[0].Certname != shut {
		t.Errorf("preview of a patch run = %s", rec.Body)
	}
	if rec := h.post(t, h.handlers.resolveTargets, map[string]any{"group": 7}); strings.Contains(rec.Body.String(), "closed") {
		t.Errorf("preview of a run, which the window does not hold = %s", rec.Body)
	}
}

// A plan is judged once: a window that closes while it runs stops no
// later step.
func TestHold_APlanFinishesAfterItsWindowCloses(t *testing.T) {
	n := uniq("hold-plan")
	w := windowstest.New(n).At(windowstest.Before)
	h := heldHarness(t, w, nil)
	h.transport.respond = func(req requestData) ([]byte, error) {
		w.At(windowstest.During)
		return okResponse(req)
	}
	rec := h.post(t, h.handlers.triggerPlan, map[string]any{"targets": []string{n}, "name": "p", "steps": []any{map[string]any{"kind": "run"}, map[string]any{"kind": "run"}, map[string]any{"kind": "run"}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	job := waitForJobStatus(t, h.store, startedJob(t, h, rec.Body.Bytes()).ID, StatusSucceeded)
	if len(sentRequests(h)) != 3 {
		t.Errorf("plan %s after %d requests; want all three steps run", job.Status, len(sentRequests(h)))
	}
}

// closingFleet closes the window as soon as a node is asked to patch.
type closingFleet struct {
	*fakePatchFleet
	w *windowstest.Fake
}

func (f closingFleet) Dispatch(ctx context.Context, certname string, payload []byte, timeout time.Duration) ([]byte, error) {
	out, err := f.fakePatchFleet.Dispatch(ctx, certname, payload, timeout)
	f.w.At(windowstest.During)
	return out, err
}

func TestHold_APatchRunStopsWhenItsWindowCloses(t *testing.T) {
	for name, tt := range map[string]struct {
		override nodescope.Scope
		started  []bool // of a, b, c
	}{
		"held":                         {started: []bool{true, false, false}},
		"overridden":                   {override: nodescope.Everything(), started: []bool{true, true, true}},
		"overridden for one node only": {override: nodescope.Of("hw-b"), started: []bool{true, true, false}},
	} {
		t.Run(name, func(t *testing.T) {
			names := []string{"hw-a", "hw-b", "hw-c"}
			w := windowstest.New(names...).At(windowstest.Before)
			fleet := &fakePatchFleet{nodes: map[string]*patchNodeScript{}}
			for _, n := range names {
				fleet.nodes[n] = okNode()
			}
			c, s := newCoordinator(t, fleet)
			c.transport, c.windows = closingFleet{fleet, w}, w
			opts := PatchOptions{Scope: PatchScopeAll, BatchSize: 1, StopAfterFailures: 1}
			job, err := s.CreatePatchJob(context.Background(), opts, names, "tester", JobOrigin{})
			if err != nil {
				t.Fatal(err)
			}
			job.overrides = tt.override
			c.Start(job)
			c.Wait()
			got, _ := s.GetJob(context.Background(), job.ID)
			all := true
			for i, n := range names {
				all = all && tt.started[i]
				if fleet.started(n) != tt.started[i] {
					t.Errorf("%s started = %v, want %v", n, fleet.started(n), tt.started[i])
				}
				tg := target(got, n)
				if want := map[bool]string{true: StatusSucceeded, false: StatusFailed}[tt.started[i]]; tg.Status != want {
					t.Errorf("%s = %s (%s), want %s", n, tg.Status, tg.ErrorDetail, want)
				}
				if !tt.started[i] && (!strings.Contains(tg.ErrorDetail, "not started") || !strings.Contains(tg.ErrorDetail, "freeze") || tg.StartedAt != nil) {
					t.Errorf("%s = %+v; want it recorded as not started because of the window", n, tg)
				}
			}
			if (got.Status == StatusSucceeded) != all {
				t.Errorf("job = %s", got.Status)
			}
		})
	}
}

func TestHold_ABatchWhoseWindowsCannotBeReadIsNotStarted(t *testing.T) {
	fleet := &fakePatchFleet{nodes: map[string]*patchNodeScript{"hf-a": okNode()}}
	c, s := newCoordinator(t, fleet)
	c.windows = windowstest.New().Fail(errors.New("openvoxdb is down"))
	job := runPatch(t, c, s, PatchOptions{Scope: PatchScopeAll, BatchSize: 1}, "hf-a")
	if fleet.started("hf-a") || !strings.Contains(target(job, "hf-a").ErrorDetail, "could not be checked") {
		t.Errorf("target = %+v", target(job, "hf-a"))
	}
}
