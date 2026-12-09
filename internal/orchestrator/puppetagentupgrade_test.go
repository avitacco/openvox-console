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

	"github.com/voxpupuli/enterprise-console/internal/agentpackage"
	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodetransport"
)

// memPackages is PuppetAgentPackages in memory.
type memPackages struct {
	mu      sync.Mutex
	target  *agentpackage.Target
	reports map[string]agentpackage.Report
}

func newMemPackages(target *agentpackage.Target, reports ...agentpackage.Report) *memPackages {
	m := &memPackages{target: target, reports: map[string]agentpackage.Report{}}
	for _, r := range reports {
		m.reports[r.Certname] = r
	}
	return m
}

func (m *memPackages) Target(context.Context) (*agentpackage.Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.target == nil {
		return nil, nil
	}
	t := *m.target
	return &t, nil
}

func (m *memPackages) Report(_ context.Context, c string) (*agentpackage.Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.reports[c]; ok {
		return &r, nil
	}
	return nil, nil
}

func (m *memPackages) RecordReport(_ context.Context, r agentpackage.Report) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reports[r.Certname] = r
	return nil
}

// upgradeNode says how one fake node answers puppet_agent_upgrade.
type upgradeNode struct {
	tooOld   bool
	statuses []puppetAgentUpgradeStatus
	next     int
	params   *puppetAgentUpgradeParams
}

type fakeUpgradeFleet struct {
	mu    sync.Mutex
	nodes map[string]*upgradeNode
}

func (f *fakeUpgradeFleet) Dispatch(_ context.Context, certname string, payload []byte, _ time.Duration) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[certname]
	if !ok {
		return nil, nodetransport.ErrNodeNotConnected
	}
	var req requestData
	_ = json.Unmarshal(payload, &req)
	if n.tooOld {
		return json.Marshal(map[string]string{"error": "unsupported action: " + req.Action})
	}
	reply := func(st puppetAgentUpgradeStatus) ([]byte, error) {
		return json.Marshal(map[string]any{"result": map[string]any{"puppet_agent_upgrade": st}})
	}
	switch req.Action {
	case actionPuppetAgentUpgrade:
		var p puppetAgentUpgradeParams
		_ = json.Unmarshal(req.Params, &p)
		n.params = &p
		return reply(puppetAgentUpgradeStatus{State: agentBatchRunning})
	case actionPuppetAgentUpgradeStatus:
		i := min(n.next, len(n.statuses)-1)
		n.next++
		return reply(n.statuses[i])
	}
	return nil, errors.New("unexpected action " + req.Action)
}

func (f *fakeUpgradeFleet) asked(certname string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[certname]
	return ok && n.params != nil
}

var (
	pePackage   = &puppetAgentPackageWire{Name: agentpackage.PuppetAgent, Version: "7.34.0", Collection: 7}
	vox8Package = &puppetAgentPackageWire{Name: agentpackage.OpenvoxAgent, Version: "8.24.1", Collection: 8}
	swapped     = puppetAgentUpgradeStatus{State: agentBatchDone, Before: pePackage, After: vox8Package,
		CertificatePresent: true, PuppetVersion: "8.24.1", ServiceBefore: "enabled,active", ServiceAfter: "enabled,active", Backup: "/var/lib/x"}
)

func swapNode() *upgradeNode {
	return &upgradeNode{statuses: []puppetAgentUpgradeStatus{{State: agentBatchRunning, Phase: "installing"}, swapped}}
}

func newUpgradeCoordinator(t *testing.T, fleet Transport, packages PuppetAgentPackages) (*PuppetAgentUpgradeCoordinator, *Store) {
	t.Helper()
	s := testStore(t)
	c := NewPuppetAgentUpgradeCoordinator(s, fleet, packages, nil)
	c.pollEvery, c.startTimeout, c.pollTimeout = 5*time.Millisecond, time.Second, time.Second
	c.silence, c.maxPerNode = time.Hour, time.Hour
	return c, s
}

func runUpgrade(t *testing.T, c *PuppetAgentUpgradeCoordinator, s *Store, opts PuppetAgentUpgradeOptions, nodes ...string) Job {
	t.Helper()
	params, _ := json.Marshal(opts)
	job, err := s.createBatchedJob(context.Background(), JobKindPuppetAgentUpgrade, params, opts.BatchSize, nodes, "tester", JobOrigin{})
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

func targetResult(t *testing.T, job Job, certname string) (JobTarget, PuppetAgentUpgradeResult) {
	t.Helper()
	for _, tg := range job.Targets {
		if tg.Certname == certname {
			var r PuppetAgentUpgradeResult
			if len(tg.Result) > 0 {
				if err := json.Unmarshal(tg.Result, &r); err != nil {
					t.Fatal(err)
				}
			}
			return tg, r
		}
	}
	t.Fatalf("no target %s in %+v", certname, job.Targets)
	return JobTarget{}, PuppetAgentUpgradeResult{}
}

func latest8() PuppetAgentUpgradeOptions {
	return PuppetAgentUpgradeOptions{Collection: 8, BatchSize: 10, StopAfterFailures: 3, ConfirmCollectionChange: true}
}

func TestPuppetAgentUpgrade_SwapsAndVerifies(t *testing.T) {
	a := uniq("pau-a")
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{a: swapNode()}}
	pkgs := newMemPackages(&agentpackage.Target{Collection: 8},
		agentpackage.Report{Certname: a, Package: agentpackage.PuppetAgent, Version: "7.34.0", Collection: 7})
	c, s := newUpgradeCoordinator(t, fleet, pkgs)
	var audits []string
	c.SetAuditRecorder(func(e auditlog.Event) { audits = append(audits, e.Action) })
	var activity []string
	c.SetActivityRecorder(func(action, _, summary string) { activity = append(activity, action+": "+summary) })

	job := runUpgrade(t, c, s, latest8(), a)
	if job.Status != StatusSucceeded || job.Kind != JobKindPuppetAgentUpgrade || job.PuppetAgentUpgradeOptions == nil {
		t.Fatalf("job = %+v", job)
	}
	tg, r := targetResult(t, job, a)
	if tg.Status != StatusSucceeded || r.Outcome != UpgradeOutcomeUpgraded || r.Before.Package != "puppet-agent" ||
		r.After.Package != "openvox-agent" || r.After.Version != "8.24.1" || !r.CollectionChange || !r.Certificate {
		t.Errorf("target %+v result %+v", tg, r)
	}
	if p := fleet.nodes[a].params; p == nil || p.Collection != 8 || p.Version != "" {
		t.Errorf("node was asked %+v", p)
	}
	if got := pkgs.reports[a]; got.Package != agentpackage.OpenvoxAgent || got.Version != "8.24.1" {
		t.Errorf("the package after was not recorded: %+v", got)
	}
	if len(audits) != 2 || audits[0] != "puppet_agent_upgrade.triggered" || audits[1] != "puppet_agent_upgrade.succeeded" {
		t.Errorf("audits = %v", audits)
	}
	if len(activity) != 2 || !strings.Contains(activity[0], "openvox-agent latest in collection 8") {
		t.Errorf("activity = %v", activity)
	}
}

func TestPuppetAgentUpgrade_VerificationFailsAnUnconfirmedSwap(t *testing.T) {
	cases := map[string]puppetAgentUpgradeStatus{
		"still puppet-agent": {State: agentBatchDone, Before: pePackage, After: pePackage, CertificatePresent: true, PuppetVersion: "7.34.0"},
		"no certificate":     {State: agentBatchDone, Before: pePackage, After: vox8Package, PuppetVersion: "8.24.1"},
		"puppet broken":      {State: agentBatchDone, Before: pePackage, After: vox8Package, CertificatePresent: true},
		"node failed":        {State: agentBatchFailed, Before: pePackage, After: pePackage, Error: "no openvox-agent 8.30.0 in the repository", ExitCode: 100},
	}
	for name, st := range cases {
		t.Run(name, func(t *testing.T) {
			a := uniq("pau-v")
			fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{a: {statuses: []puppetAgentUpgradeStatus{st}}}}
			c, s := newUpgradeCoordinator(t, fleet, newMemPackages(nil))
			job := runUpgrade(t, c, s, latest8(), a)
			tg, r := targetResult(t, job, a)
			if job.Status != StatusFailed || tg.Status != StatusFailed || r.Outcome != UpgradeOutcomeFailed || tg.ErrorDetail == "" {
				t.Errorf("job %s, target %+v, result %+v", job.Status, tg, r)
			}
		})
	}
}

func TestPuppetAgentUpgrade_LeavesCurrentAndNewerNodesAlone(t *testing.T) {
	cur, ahead := uniq("pau-cur"), uniq("pau-new")
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{cur: swapNode(), ahead: swapNode()}}
	pkgs := newMemPackages(nil,
		agentpackage.Report{Certname: cur, Package: agentpackage.OpenvoxAgent, Version: "8.20.0", Collection: 8},
		agentpackage.Report{Certname: ahead, Package: agentpackage.OpenvoxAgent, Version: "8.24.1", Collection: 8})
	c, s := newUpgradeCoordinator(t, fleet, pkgs)
	opts := latest8()
	opts.Version = "8.20.0"
	job := runUpgrade(t, c, s, opts, cur, ahead)
	if job.Status != StatusSucceeded {
		t.Fatalf("job %s", job.Status)
	}
	if _, r := targetResult(t, job, cur); r.Outcome != UpgradeOutcomeUnchanged {
		t.Errorf("current node: %+v", r)
	}
	if _, r := targetResult(t, job, ahead); r.Outcome != UpgradeOutcomeSkipped || r.Reason != reasonNewerThanTarget {
		t.Errorf("newer node: %+v", r)
	}
	if fleet.asked(cur) || fleet.asked(ahead) {
		t.Error("a node already at or past the target was sent an upgrade")
	}
}

func TestPuppetAgentUpgrade_DryRun(t *testing.T) {
	a := uniq("pau-dry")
	dl := true
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{a: {statuses: []puppetAgentUpgradeStatus{
		{State: agentBatchDone, DryRun: true, Before: pePackage, After: pePackage, Candidate: "8.24.1", Downloadable: &dl}}}}}
	pkgs := newMemPackages(nil)
	c, s := newUpgradeCoordinator(t, fleet, pkgs)
	opts := latest8()
	opts.DryRun = true
	job := runUpgrade(t, c, s, opts, a)
	_, r := targetResult(t, job, a)
	if job.Status != StatusSucceeded || r.Outcome != UpgradeOutcomeWouldUpgrade || r.To == nil || r.To.Version != "8.24.1" || !r.DryRun {
		t.Errorf("job %s result %+v", job.Status, r)
	}
	if !fleet.nodes[a].params.DryRun {
		t.Error("the node was not asked for a dry run")
	}
	if _, ok := pkgs.reports[a]; ok {
		t.Error("a dry run recorded a package")
	}
}

func TestPuppetAgentUpgrade_TooOldClientChangesNothing(t *testing.T) {
	a := uniq("pau-old")
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{a: {tooOld: true}}}
	c, s := newUpgradeCoordinator(t, fleet, newMemPackages(nil))
	job := runUpgrade(t, c, s, latest8(), a)
	tg, _ := targetResult(t, job, a)
	if tg.Status != StatusFailed || tg.ErrorDetail != puppetAgentClientTooOld {
		t.Errorf("target %+v", tg)
	}
}

func TestPuppetAgentUpgrade_StopsAfterFailures(t *testing.T) {
	p := uniq("pau-stop")
	failing := func() *upgradeNode {
		return &upgradeNode{statuses: []puppetAgentUpgradeStatus{{State: agentBatchFailed, Error: "broken", Before: pePackage, After: pePackage}}}
	}
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{p + "-1": failing(), p + "-2": swapNode()}}
	c, s := newUpgradeCoordinator(t, fleet, newMemPackages(nil))
	opts := latest8()
	opts.BatchSize, opts.StopAfterFailures = 1, 1
	job := runUpgrade(t, c, s, opts, p+"-1", p+"-2")
	tg, _ := targetResult(t, job, p+"-2")
	if job.Status != StatusFailed || fleet.asked(p+"-2") || !strings.Contains(tg.ErrorDetail, "stopped") {
		t.Errorf("job %s, second target %+v", job.Status, tg)
	}
}

func TestBusyCheck_SpansPatchAndUpgradeRuns(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, b := uniq("busy-a"), uniq("busy-b")
	params, _ := json.Marshal(latest8())
	up, err := s.createBatchedJob(ctx, JobKindPuppetAgentUpgrade, params, 10, []string{a}, "tester", JobOrigin{})
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, s, up.ID)
	_, err = s.CreatePatchJob(ctx, patchOptions(10), []string{a, b}, "tester", JobOrigin{})
	var busy *NodesBeingPatchedError
	if !errors.As(err, &busy) || len(busy.Upgrading) != 1 || busy.Upgrading[0] != a || !strings.Contains(err.Error(), "Puppet agent upgraded") {
		t.Fatalf("patch over an upgrade: %v", err)
	}
	patch, err := s.CreatePatchJob(ctx, patchOptions(10), []string{b}, "tester", JobOrigin{})
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, s, patch.ID)
	_, err = s.createBatchedJob(ctx, JobKindPuppetAgentUpgrade, params, 10, []string{b}, "tester", JobOrigin{})
	if !errors.As(err, &busy) || len(busy.Nodes) != 1 || busy.Nodes[0] != b {
		t.Fatalf("upgrade over a patch run: %v", err)
	}
}

func upgradeHandlers(t *testing.T, fleet Transport, pkgs PuppetAgentPackages) *Handlers {
	t.Helper()
	h := realHandlers(t)
	c := NewPuppetAgentUpgradeCoordinator(h.store, fleet, pkgs, nil)
	c.pollEvery = 5 * time.Millisecond
	h.SetPuppetAgentUpgrades(c)
	t.Cleanup(c.Wait)
	return h
}

func TestTriggerPuppetAgentUpgrade_Refusals(t *testing.T) {
	a := uniq("pauh-a")
	pe := agentpackage.Report{Certname: a, Package: agentpackage.PuppetAgent, Version: "7.34.0", Collection: 7}

	t.Run("no target", func(t *testing.T) {
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(nil, pe))
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "no-target") || jobsNaming(t, h, a) != 0 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unconfirmed collection change", func(t *testing.T) {
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(&agentpackage.Target{Collection: 8}, pe))
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "confirmCollectionChange") || jobsNaming(t, h, a) != 0 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unknown option", func(t *testing.T) {
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(&agentpackage.Target{Collection: 8}, pe))
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}, "options": map[string]any{"version": "8.0.0"}})
		if rec.Code != http.StatusBadRequest || jobsNaming(t, h, a) != 0 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("out of scope", func(t *testing.T) {
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(&agentpackage.Target{Collection: 8}, pe))
		h.SetScope(scopedTo("elsewhere"))
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}, "options": map[string]any{"confirmCollectionChange": true}})
		if rec.Code != http.StatusForbidden || jobsNaming(t, h, a) != 0 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("agentless target", func(t *testing.T) {
		l := uniq("pauh-agentless")
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(&agentpackage.Target{Collection: 8}))
		h.SetAgentless(agentlessNames(l))
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a, l}})
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), l) || jobsNaming(t, h, a) != 0 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("node already in a patch run", func(t *testing.T) {
		busy := uniq("pauh-busy")
		h := upgradeHandlers(t, &fakeUpgradeFleet{}, newMemPackages(&agentpackage.Target{Collection: 8}))
		open, err := h.store.CreatePatchJob(context.Background(), patchOptions(1), []string{busy}, "tester", JobOrigin{})
		if err != nil {
			t.Fatal(err)
		}
		closeAfter(t, h.store, open.ID)
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{busy}})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), busy) || jobsNaming(t, h, busy) != 1 {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		h := realHandlers(t)
		rec := post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}})
		if rec.Code != http.StatusBadGateway {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
}

func TestTriggerPuppetAgentUpgrade_PreviewThenStart(t *testing.T) {
	a := uniq("pauh-b")
	fleet := &fakeUpgradeFleet{nodes: map[string]*upgradeNode{a: swapNode()}}
	pkgs := newMemPackages(&agentpackage.Target{Collection: 8},
		agentpackage.Report{Certname: a, Package: agentpackage.PuppetAgent, Version: "7.34.0", Collection: 7})
	h := upgradeHandlers(t, fleet, pkgs)

	rec := post(h.previewPuppetAgentUpgrade, map[string]any{"targets": []string{a}})
	var preview PuppetAgentUpgradePreview
	_ = json.Unmarshal(rec.Body.Bytes(), &preview)
	if rec.Code != http.StatusOK || preview.CollectionChange != 1 || len(preview.Nodes) != 1 || preview.Nodes[0].State != agentpackage.StatePuppetAgent {
		t.Fatalf("preview %d %s", rec.Code, rec.Body)
	}
	if jobsNaming(t, h, a) != 0 {
		t.Error("the preview started a job")
	}

	rec = post(h.triggerPuppetAgentUpgrade, map[string]any{"targets": []string{a}, "options": map[string]any{"confirmCollectionChange": true, "batchSize": 5}})
	var job Job
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	if rec.Code != http.StatusOK || job.Kind != JobKindPuppetAgentUpgrade || job.PuppetAgentUpgradeOptions == nil ||
		job.PuppetAgentUpgradeOptions.Collection != 8 || job.PuppetAgentUpgradeOptions.BatchSize != 5 {
		t.Fatalf("start %d %s", rec.Code, rec.Body)
	}
}
