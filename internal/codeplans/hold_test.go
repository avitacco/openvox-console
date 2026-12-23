package codeplans

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/windows/windowstest"
)

const twoSteps = `
parameters:
  targets: {type: TargetSpec}
  later: {type: String, default: ""}
steps:
  - task: mod::echo
    targets: $targets
  - task: mod::other
    targets: $later
`

func TestStart_HeldToWindows(t *testing.T) {
	open, shut := uniq("cph-open"), uniq("cph-shut")
	r := newRig(t, memSource{"ops::two": twoSteps})
	r.handlers.SetWindows(windowstest.New(shut), nil)

	// A closed node given to the plan: refused before a job exists.
	_, err := r.start(r.request("ops::two", map[string]any{"targets": []any{open, shut}, "later": open}))
	var closed *orchestrator.WindowClosedError
	if !errors.As(err, &closed) || len(r.tr.askedNodes()) != 0 {
		t.Fatalf("error = %v, asked %v; want it refused", err, r.tr.askedNodes())
	}
	if _, err := r.co.Check(t.Context(), r.request("ops::two", map[string]any{"targets": []any{shut}, "later": open})); err != nil {
		t.Errorf("Check() = %v; a request checked now may start later", err)
	}

	// One only a later step names: the plan fails there, naming it.
	job, err := r.start(r.request("ops::two", map[string]any{"targets": []any{open}, "later": shut}))
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != orchestrator.StatusFailed || states(job) != "1:succeeded 2:failed" || !strings.Contains(job.Error, shut) || !strings.Contains(job.Error, "freeze") {
		t.Errorf("job = %s %s: %s", job.Status, states(job), job.Error)
	}

	// Overridden: both steps run, and the plan and each step say why.
	req := r.request("ops::two", map[string]any{"targets": []any{shut}, "later": shut})
	req.Start.Override = &orchestrator.WindowOverride{Reason: "outage", Scope: nodescope.Everything()}
	if job, err = r.start(req); err != nil || job.Status != orchestrator.StatusSucceeded || job.OverrideReason != "outage" {
		t.Fatalf("overridden = %+v, %v", job, err)
	}
	step, err := r.store.GetJob(t.Context(), *job.Trace[1].JobID)
	if err != nil || step.OverrideReason != "outage" {
		t.Errorf("step job = %+v, %v", step, err)
	}
}

func TestStart_AGroupLeavesClosedNodesOut(t *testing.T) {
	open, shut := uniq("cph-open"), uniq("cph-shut")
	r := newRig(t, memSource{"ops::one": "parameters:\n  targets: {type: TargetSpec}\nsteps:\n  - task: mod::echo\n    targets: $targets\n"})
	r.handlers.SetWindows(windowstest.New(shut), nil)
	r.handlers.SetTargetSources(nil, groupOf(open, shut))
	job, err := r.start(r.request("ops::one", map[string]any{"targets": map[string]any{"group": json.Number("7")}}))
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != orchestrator.StatusSucceeded || len(job.LeftOut) != 1 || job.LeftOut[0].Certname != shut || strings.Join(r.tr.askedNodes(), " ") != open {
		t.Errorf("job = %+v, asked %v", job, r.tr.askedNodes())
	}
}

// A window that closes while a plan from code runs stops no later step.
func TestStart_JudgedAsOfItsStart(t *testing.T) {
	n := uniq("cph-n")
	r := newRig(t, memSource{"ops::two": twoSteps})
	w := windowstest.New(n).At(windowstest.Before)
	r.handlers.SetWindows(w, nil)
	r.tr.hold = make(chan struct{})
	go func() {
		for len(r.tr.askedNodes()) == 0 {
			time.Sleep(time.Millisecond)
		}
		w.At(windowstest.During)
		close(r.tr.hold)
	}()
	job, err := r.start(r.request("ops::two", map[string]any{"targets": []any{n}, "later": n}))
	if err != nil || job.Status != orchestrator.StatusSucceeded || len(r.tr.askedNodes()) != 2 {
		t.Errorf("job = %s: %s, %v; want both steps run", job.Status, job.Error, err)
	}
}

func groupOf(certnames ...string) orchestrator.GroupLookup {
	return func(context.Context, int64) (string, []string, error) { return "Web", certnames, nil }
}
