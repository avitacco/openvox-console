package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/windows"
)

// WindowSource says which nodes are closed. *windows.Service is one.
type WindowSource interface {
	Snapshot(ctx context.Context) (*windows.Snapshot, error)
}

// WindowOverride is a caller's request to start a job although a
// maintenance window or blackout holds some of its nodes.
type WindowOverride struct {
	Reason string
	// Scope is where the caller holds windows:override.
	Scope nodescope.Scope
}

// MaxOverrideReason is the longest reason kept.
const MaxOverrideReason = 500

// WindowClosedError refuses a job because of its nodes' windows. Closed
// are the closed ones: every node of a query or group when All is set.
type WindowClosedError struct {
	Closed []windows.Closed
	All    bool
}

func (e *WindowClosedError) Error() string {
	prefix := "not allowed to change now: "
	if e.All {
		prefix = "every matching node is closed: "
	}
	return prefix + windows.Describe(e.Closed)
}

// OverrideNotPermittedError refuses an override the caller may not make.
type OverrideNotPermittedError struct{ Nodes []string }

func (e *OverrideNotPermittedError) Error() string {
	if len(e.Nodes) == 0 {
		return "overriding a maintenance window needs windows:override"
	}
	return "overriding a maintenance window needs windows:override, which you do not hold for: " + strings.Join(e.Nodes, ", ")
}

// InvalidOverrideError refuses an override for its reason.
type InvalidOverrideError struct{ Reason string }

func (e *InvalidOverrideError) Error() string { return e.Reason }

// WindowsUnknownError refuses a job because it cannot be said whether its
// nodes are open. It is a failure of what the console depends on, not of
// the request.
type WindowsUnknownError struct{ Err error }

func (e *WindowsUnknownError) Error() string {
	return "maintenance windows could not be checked, so nothing was started: " + e.Err.Error()
}
func (e *WindowsUnknownError) Unwrap() error { return e.Err }

// heldWork is what a job does, as far as windows are concerned.
type heldWork struct {
	// patching is a patch run, which windows limited to patching hold.
	patching bool
	// exempt is a job that changes nothing.
	exempt bool
	// batched jobs are judged again before each batch.
	batched bool
}

func runWork(o RunOptions) heldWork { return heldWork{exempt: o.Noop} }

// planWork is held unless every step is a no-op run. A task is always
// held: whether one only reads cannot be known.
func planWork(steps []PlanStep) heldWork {
	for _, step := range steps {
		var o RunOptions
		if step.Kind == JobKindRun && len(step.Options) > 0 {
			_ = json.Unmarshal(step.Options, &o)
		}
		if !o.Noop {
			return heldWork{}
		}
	}
	return heldWork{exempt: true}
}

// hold is the one place a job is held to its nodes' maintenance windows
// and blackouts, and every Start method goes through it, last before the
// job is recorded. It returns the nodes to start on and the job's origin.
//
// Nodes named one by one are refused whole when any is closed. A query
// or group is narrowed to its open nodes, with those left out recorded,
// and refused when none is open - as node scope treats the two.
func (s *Starter) hold(ctx context.Context, req StartRequest, certnames []string, source *TargetSource, work heldWork) ([]string, JobOrigin, error) {
	origin := JobOrigin{Source: source, Schedule: req.Schedule, Agent: req.Agent}
	override := req.Override
	if override != nil {
		// Neither a schedule nor an agent request can carry one.
		if req.Schedule != nil || req.Agent != nil {
			return nil, origin, &OverrideNotPermittedError{}
		}
		reason := strings.TrimSpace(override.Reason)
		switch {
		case reason == "":
			return nil, origin, &InvalidOverrideError{Reason: "give a reason for overriding the maintenance window"}
		case len([]rune(reason)) > MaxOverrideReason:
			return nil, origin, &InvalidOverrideError{Reason: fmt.Sprintf("the reason may be at most %d characters", MaxOverrideReason)}
		case !override.Scope.All() && len(override.Scope.Certnames()) == 0:
			return nil, origin, &OverrideNotPermittedError{}
		}
		override = &WindowOverride{Reason: reason, Scope: override.Scope}
	}
	if s.windows == nil || work.exempt {
		return certnames, origin, nil
	}
	snap, err := s.windows.Snapshot(ctx)
	if err != nil {
		return nil, origin, &WindowsUnknownError{Err: err}
	}
	at := req.JudgedAt
	if at.IsZero() {
		at = snap.Now
	}
	closed := snap.Closed(certnames, work.patching, at)
	names := make([]string, len(closed))
	for i, c := range closed {
		names[i] = c.Certname
	}
	if override != nil {
		if outside := override.Scope.Outside(names); len(outside) > 0 {
			return nil, origin, &OverrideNotPermittedError{Nodes: outside}
		}
		// A batched job may outlast an open window, so its override
		// counts even when nothing is closed yet.
		if len(closed) > 0 || work.batched {
			origin.OverrideReason, origin.overrides = override.Reason, override.Scope
		}
		return certnames, origin, nil
	}
	if len(closed) == 0 {
		return certnames, origin, nil
	}
	if source == nil || len(closed) == len(certnames) {
		return nil, origin, &WindowClosedError{Closed: closed, All: source != nil}
	}
	origin.LeftOut = closed
	shut := nodescope.Of(names...)
	return shut.Outside(certnames), origin, nil
}

// HoldPlanTargets holds the nodes a plan from code is given to its
// windows, as any other plan's are when it starts. The plan's own steps
// are held as they start, judged at the time returned by PlanStart.
func (s *Starter) HoldPlanTargets(ctx context.Context, req StartRequest, certnames []string, source *TargetSource) ([]string, JobOrigin, error) {
	return s.hold(ctx, req, certnames, source, heldWork{})
}

// PlanStart is the moment a plan starting now is judged at throughout,
// on the clock windows are judged by.
func (s *Starter) PlanStart(ctx context.Context) (time.Time, error) {
	if s.windows == nil {
		return time.Now(), nil
	}
	snap, err := s.windows.Snapshot(ctx)
	if err != nil {
		return time.Time{}, &WindowsUnknownError{Err: err}
	}
	return snap.Now, nil
}

// FutureStart is a job to be started later, for asking when it would not
// be.
type FutureStart struct {
	StartRequest
	Kind    JobKind
	Options json.RawMessage
	Steps   []PlanStep
}

// FirstSkipped is the first of starts within a year at which req would
// not start because its nodes, as they are now, are closed. It is nil
// when every one would.
func (s *Starter) FirstSkipped(ctx context.Context, req FutureStart, starts func(yield func(time.Time) bool)) (*windows.Skipped, error) {
	if s.windows == nil {
		return nil, nil
	}
	work := heldWork{}
	switch req.Kind {
	case JobKindRun:
		o, err := decodeRunOptions(req.Options)
		if err != nil {
			return nil, err
		}
		work = runWork(o)
	case JobKindPatch:
		o, err := decodePatchOptions(req.Options)
		if err != nil {
			return nil, err
		}
		work = o.work()
	case JobKindPlan:
		work = planWork(req.Steps)
	}
	if work.exempt {
		return nil, nil
	}
	snap, err := s.windows.Snapshot(ctx)
	if err != nil {
		return nil, &WindowsUnknownError{Err: err}
	}
	certnames, source, err := s.targets.Resolve(ctx, req.Target, req.Scope)
	if err != nil {
		return nil, err
	}
	return snap.FirstSkipped(certnames, source == nil, work.patching, starts), nil
}

// windowAudit is what a job's audit entry says about maintenance windows,
// or nil when they had nothing to do with it.
func windowAudit(job Job) any {
	if job.OverrideReason == "" && len(job.LeftOut) == 0 {
		return nil
	}
	return map[string]any{"overrideReason": job.OverrideReason, "leftOut": job.LeftOut}
}

// SetWindows holds every job started from now on to maintenance windows
// and blackouts: at its start and, for batched jobs, before each batch.
// It is called after SetPatches and SetPuppetAgentUpgrades.
func (h *Handlers) SetWindows(source WindowSource, override nodescope.Func) {
	h.starter.windows = source
	h.overrideScope = override
	if h.starter.patches != nil {
		h.starter.patches.windows = source
	}
	if h.starter.puppetAgents != nil {
		h.starter.puppetAgents.windows = source
	}
}

const notStartedWindow = "not started: "

// openInBatch is those of a batch that are open now. The others are
// recorded as not started, with the window as the reason. A node the
// job's override covers is always open. When windows cannot be read no
// node is taken to be open.
func (c *batchRunner) openInBatch(ctx context.Context, job Job, kind batchKind, batch []string) []string {
	work := kind.work()
	if c.windows == nil || work.exempt {
		return batch
	}
	held := job.overrides.Outside(batch)
	if len(held) == 0 {
		return batch
	}
	shut := map[string]string{}
	if snap, err := c.windows.Snapshot(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		for _, name := range held {
			shut[name] = "maintenance windows could not be checked: " + err.Error()
		}
	} else {
		for _, closed := range snap.Closed(held, work.patching, snap.Now) {
			shut[closed.Certname] = closed.String()
		}
	}
	open := make([]string, 0, len(batch))
	for _, name := range batch {
		reason, closed := shut[name]
		if !closed {
			open = append(open, name)
			continue
		}
		if err := c.store.CloseTargetNotStarted(ctx, job.ID, name, notStartedWindow+reason); err != nil {
			c.logger.Error("failed to close a target its window holds", "error", err, "jobID", job.ID, "certname", name)
		}
	}
	return open
}
