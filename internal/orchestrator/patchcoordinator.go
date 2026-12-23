package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// The patch actions. The node agent has the counterpart; the JSON is
// the contract, as for every other action.
const (
	actionPatchApply  = "patch_apply"
	actionPatchStatus = "patch_status"
)

// Agent run states, as patch_status reports them.
const (
	agentPatchRunning     = agentBatchRunning
	agentPatchDone        = agentBatchDone
	agentPatchFailed      = agentBatchFailed
	agentPatchInterrupted = agentBatchInterrupted
)

// patchAgentParams is patch_apply's parameters.
type patchAgentParams struct {
	Scope    string   `json:"scope"`
	Packages []string `json:"packages,omitempty"`
	DryRun   bool     `json:"dry_run,omitempty"`
	Reboot   bool     `json:"reboot,omitempty"`
}

// PatchPackage is one package's outcome on one node: what a patch run
// did with it. Outcome is upgraded, would_upgrade, not_upgraded or
// nothing_to_apply.
type PatchPackage struct {
	Name     string `json:"name"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Security bool   `json:"security,omitempty"`
	Outcome  string `json:"outcome"`
}

// PatchPending is one update still pending after a run.
type PatchPending struct {
	Name      string `json:"name"`
	Installed string `json:"installed,omitempty"`
	Available string `json:"available"`
	Security  bool   `json:"security"`
}

// PatchScan is the pending-update scan an agent reports.
type PatchScan struct {
	Manager        string         `json:"manager,omitempty"`
	Unsupported    bool           `json:"unsupported,omitempty"`
	RebootRequired bool           `json:"reboot_required"`
	Updates        []PatchPending `json:"updates"`
}

// patchAgentStatus is the agent's patch_apply acceptance and
// patch_status answer.
type patchAgentStatus struct {
	State          string         `json:"state"`
	Phase          string         `json:"phase,omitempty"`
	Manager        string         `json:"manager,omitempty"`
	Packages       []PatchPackage `json:"packages,omitempty"`
	ExitCode       int            `json:"exit_code"`
	Output         string         `json:"output,omitempty"`
	Error          string         `json:"error,omitempty"`
	RebootRequired bool           `json:"reboot_required"`
	Rebooting      bool           `json:"rebooting,omitempty"`
	Scan           *PatchScan     `json:"scan,omitempty"`
}

type patchAgentResponse struct {
	Result *struct {
		PatchRun *patchAgentStatus `json:"patch_run"`
	} `json:"result"`
	Error string `json:"error"`
}

// PatchResult is what a patch target stores as its result.
type PatchResult struct {
	Manager        string         `json:"manager,omitempty"`
	DryRun         bool           `json:"dryRun,omitempty"`
	Packages       []PatchPackage `json:"packages"`
	RebootRequired bool           `json:"rebootRequired"`
	Rebooted       bool           `json:"rebooted,omitempty"`
}

// PatchInventory is what patch runs need of the patch inventory: to
// record the scan a finished run took, and to scan a node again once it
// has rebooted.
type PatchInventory interface {
	SaveScan(ctx context.Context, certname string, scan PatchScan) error
	// Rescan scans the node and stores the answer. reached is false when
	// the node is not connected, which is not a failure to scan.
	Rescan(ctx context.Context, certname string) (reached bool, err error)
	RecordScanFailure(ctx context.Context, certname, message string) error
}

// Messages recorded against a patch target.
const (
	patchAgentTooOld = "this node's agent client is too old to patch; upgrade it and run again. Nothing was installed."
	patchNotStopped  = "not started: the run stopped after %d failed node(s)"
)

// PatchCoordinator carries a patch run through its batches, on the
// batch runner it shares with Puppet agent upgrade runs (batchrun.go).
type PatchCoordinator struct {
	*batchRunner
	inventory PatchInventory
}

// NewPatchCoordinator builds a PatchCoordinator. logger may be nil.
func NewPatchCoordinator(store *Store, transport Transport, logger *slog.Logger) *PatchCoordinator {
	return &PatchCoordinator{batchRunner: newBatchRunner(store, transport, logger)}
}

// SetInventory lets a finished run refresh the patch inventory.
func (c *PatchCoordinator) SetInventory(i PatchInventory) { c.inventory = i }

// Start records the run as triggered and follows it in the background.
func (c *PatchCoordinator) Start(job Job) {
	opts := PatchOptions{}
	if job.PatchOptions != nil {
		opts = *job.PatchOptions
	}
	if c.recorder != nil {
		c.recorder("patch.triggered", job.TriggeredBy, fmt.Sprintf("triggered a patch run (%s) against %s%s",
			opts.describe(), strings.Join(targetNames(job.Targets), ", "), job.originNote()))
	}
	c.audit("patch.triggered", job, map[string]any{
		"scope": opts.Scope, "packages": opts.Packages, "dryRun": opts.DryRun, "reboot": opts.Reboot,
		"batchSize": opts.BatchSize, "stopAfterFailures": opts.StopAfterFailures, "nodes": len(job.Targets),
		"source": job.TargetSource, "overrideReason": job.OverrideReason, "leftOut": job.LeftOut,
	})
	c.launch(job, patchKind{c: c, opts: opts})
}

// patchKind is a patch run as a batchKind.
type patchKind struct {
	c    *PatchCoordinator
	opts PatchOptions
}

func (patchKind) label() string        { return "patch" }
func (patchKind) runNoun() string      { return "patch run" }
func (patchKind) verb() string         { return "patching" }
func (k patchKind) work() heldWork     { return k.opts.work() }
func (k patchKind) stopAfter() int     { return k.opts.StopAfterFailures }
func (patchKind) startAction() string  { return actionPatchApply }
func (patchKind) statusAction() string { return actionPatchStatus }

func (k patchKind) prepare(context.Context, Job, string) (json.RawMessage, bool, bool) {
	params, _ := json.Marshal(patchAgentParams{Scope: k.opts.Scope, Packages: k.opts.Packages, DryRun: k.opts.DryRun, Reboot: k.opts.Reboot})
	return params, false, false
}

func (patchKind) decode(raw []byte) (*batchProgress, string) {
	var resp patchAgentResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Sprintf("invalid response: %v", err)
	}
	if resp.Error != "" {
		if strings.Contains(resp.Error, "unsupported action") && strings.Contains(resp.Error, "patch_") {
			return nil, patchAgentTooOld
		}
		return nil, resp.Error
	}
	if resp.Result == nil || resp.Result.PatchRun == nil {
		return nil, "response carried no patch run status"
	}
	st := resp.Result.PatchRun
	return &batchProgress{State: st.State, Error: st.Error, status: st}, ""
}

func (patchKind) interrupted(p *batchProgress) string {
	return "the node agent restarted while patching; the packages may be partly installed. " + p.Error
}

func (k patchKind) finish(ctx context.Context, job Job, certname string, p *batchProgress) bool {
	return k.c.finishNode(ctx, job, k.opts, certname, p.status.(*patchAgentStatus))
}

// finishNode records a node's final result, refreshes its inventory and,
// for a node that is rebooting, scans it again when it returns.
func (c *PatchCoordinator) finishNode(ctx context.Context, job Job, opts PatchOptions, certname string, st *patchAgentStatus) bool {
	result := PatchResult{Manager: st.Manager, DryRun: opts.DryRun, Packages: st.Packages, RebootRequired: st.RebootRequired, Rebooted: st.Rebooting}
	if result.Packages == nil {
		result.Packages = []PatchPackage{}
	}
	raw, _ := json.Marshal(result)
	status, detail := StatusSucceeded, ""
	if st.State == agentPatchFailed {
		status, detail = StatusFailed, st.Error
		if detail == "" {
			detail = "the patch run failed"
		}
	}
	exit := st.ExitCode
	if err := c.store.RecordTaskResult(ctx, job.ID, certname, status, &exit, st.Output, detail, raw); err != nil {
		c.logger.Error("failed to record patch result", "error", err, "jobID", job.ID, "certname", certname)
	}
	if c.inventory != nil && st.Scan != nil {
		if err := c.inventory.SaveScan(ctx, certname, *st.Scan); err != nil {
			c.logger.Warn("failed to refresh the patch inventory", "error", err, "certname", certname)
		}
	}
	if st.Rebooting && c.inventory != nil {
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			c.rescanAfterReboot(ctx, certname)
		}()
	}
	return status == StatusSucceeded
}

// rescanAfterReboot scans a node that is rebooting once it is back,
// waiting up to rebootWait for it. A node that does not return has its
// snapshot say the scan failed.
func (c *PatchCoordinator) rescanAfterReboot(ctx context.Context, certname string) {
	wait := func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
	if !wait(c.rebootSettle) {
		return
	}
	deadline := time.Now().Add(c.rebootWait)
	for {
		reached, err := c.inventory.Rescan(ctx, certname)
		if reached && err == nil {
			return
		}
		if time.Now().After(deadline) {
			msg := fmt.Sprintf("the node did not come back within %s of rebooting, so its updates were not scanned again", c.rebootWait)
			if err != nil {
				msg += ": " + err.Error()
			}
			if rerr := c.inventory.RecordScanFailure(ctx, certname, msg); rerr != nil {
				c.logger.Warn("failed to record the scan failure", "error", rerr, "certname", certname)
			}
			return
		}
		if !wait(c.rebootPollEvery) {
			return
		}
	}
}
