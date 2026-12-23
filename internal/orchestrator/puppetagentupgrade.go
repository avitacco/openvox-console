package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/agentpackage"
	"github.com/voxpupuli/enterprise-console/internal/windows"
)

// Puppet agent upgrade runs (add-openvox-agent-migration): replace
// puppet-agent with openvox-agent, or upgrade openvox-agent, on chosen
// nodes in batches, to the console's target version. They run on the
// batch runner patch runs use (batchrun.go), and a node is in at most
// one patch or upgrade run at a time.

// The node agent's actions. Named for the Puppet agent because
// agent_upgrade is node-agent-client's own upgrade.
const (
	actionPuppetAgentUpgrade       = "puppet_agent_upgrade"
	actionPuppetAgentUpgradeStatus = "puppet_agent_upgrade_status"
)

// Outcomes recorded per node.
const (
	UpgradeOutcomeUpgraded     = "upgraded"
	UpgradeOutcomeWouldUpgrade = "would_upgrade"
	UpgradeOutcomeUnchanged    = "unchanged"
	UpgradeOutcomeSkipped      = "skipped"
	UpgradeOutcomeFailed       = "failed"
)

// Messages recorded against a target.
const (
	puppetAgentClientTooOld = "this node's agent client is too old to upgrade the Puppet agent: let it upgrade itself (or re-run the install script), then run again. Nothing was changed."
	reasonNewerThanTarget   = "newer than the target"
	reasonAlreadyCurrent    = "already runs the target"
)

// PuppetAgentUpgradeOptions are an upgrade run's options as stored: the
// target it was started with included, so changing the console's target
// never changes a run.
type PuppetAgentUpgradeOptions struct {
	Collection int    `json:"collection"`
	Version    string `json:"version,omitempty"`
	DryRun     bool   `json:"dryRun,omitempty"`
	// BatchSize is how many nodes are upgraded at once.
	BatchSize int `json:"batchSize"`
	// StopAfterFailures is how many failed nodes end the run. Zero never
	// stops.
	StopAfterFailures int `json:"stopAfterFailures"`
	// ConfirmCollectionChange is the user's confirmation that nodes may
	// move to another release collection, such as 7 to 8.
	ConfirmCollectionChange bool `json:"confirmCollectionChange,omitempty"`
}

func (o PuppetAgentUpgradeOptions) target() agentpackage.Target {
	return agentpackage.Target{Collection: o.Collection, Version: o.Version}
}

func (o PuppetAgentUpgradeOptions) work() heldWork {
	return heldWork{exempt: o.DryRun, batched: true}
}

func (o PuppetAgentUpgradeOptions) describe() string {
	parts := []string{"to openvox-agent " + o.target().Label()}
	if o.DryRun {
		parts = append(parts, "dry run")
	}
	parts = append(parts, fmt.Sprintf("batches of %d", o.BatchSize))
	if o.StopAfterFailures > 0 {
		parts = append(parts, fmt.Sprintf("stop after %d failed", o.StopAfterFailures))
	}
	return strings.Join(parts, ", ")
}

// decodePuppetAgentUpgradeOptions reads a request's options, refusing
// any it does not know, and fills in the defaults. The target comes
// from the console's setting, not the request.
func decodePuppetAgentUpgradeOptions(raw json.RawMessage) (PuppetAgentUpgradeOptions, error) {
	var in struct {
		DryRun                  bool `json:"dryRun"`
		BatchSize               *int `json:"batchSize"`
		StopAfterFailures       *int `json:"stopAfterFailures"`
		ConfirmCollectionChange bool `json:"confirmCollectionChange"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return PuppetAgentUpgradeOptions{}, &InvalidPatchOptionsError{Reason: "invalid upgrade options: " + err.Error()}
		}
	}
	o := PuppetAgentUpgradeOptions{DryRun: in.DryRun, ConfirmCollectionChange: in.ConfirmCollectionChange,
		BatchSize: DefaultPatchBatchSize, StopAfterFailures: DefaultStopAfter}
	if in.BatchSize != nil {
		if *in.BatchSize < 1 || *in.BatchSize > MaxPatchBatchSize {
			return o, &InvalidPatchOptionsError{Field: "batchSize", Reason: fmt.Sprintf("the batch size must be between 1 and %d", MaxPatchBatchSize)}
		}
		o.BatchSize = *in.BatchSize
	}
	if in.StopAfterFailures != nil {
		if *in.StopAfterFailures < 0 || *in.StopAfterFailures > MaxStopAfter {
			return o, &InvalidPatchOptionsError{Field: "stopAfterFailures", Reason: fmt.Sprintf("the stop threshold must be between 0 and %d", MaxStopAfter)}
		}
		o.StopAfterFailures = *in.StopAfterFailures
	}
	return o, nil
}

// setPuppetAgentUpgradeOptions derives the options from a job's params.
func (j *Job) setPuppetAgentUpgradeOptions() {
	if j.Kind != JobKindPuppetAgentUpgrade || len(j.Params) == 0 {
		return
	}
	var o PuppetAgentUpgradeOptions
	if err := json.Unmarshal(j.Params, &o); err == nil {
		j.PuppetAgentUpgradeOptions = &o
	}
}

// ErrNoPuppetAgentTarget refuses a run before any target version is set.
var ErrNoPuppetAgentTarget = errors.New("set a target openvox-agent version first")

// CollectionChangeError refuses a run that would move nodes to another
// release collection when the user has not confirmed it.
type CollectionChangeError struct {
	Nodes      []string
	Collection int
}

func (e *CollectionChangeError) Error() string {
	return fmt.Sprintf("%d node(s) would move to openvox-agent collection %d, a major upgrade: confirm the collection change to start the run", len(e.Nodes), e.Collection)
}

// PuppetAgentPackages is what upgrade runs need of internal/agentpackage:
// the target, each node's last report, and recording the package a node
// reports after its upgrade. *agentpackage.PgStore is the real one.
type PuppetAgentPackages interface {
	Target(ctx context.Context) (*agentpackage.Target, error)
	Report(ctx context.Context, certname string) (*agentpackage.Report, error)
	RecordReport(ctx context.Context, r agentpackage.Report) error
}

// PuppetAgentUpgradeRequest is a request to upgrade nodes' Puppet agent.
type PuppetAgentUpgradeRequest struct {
	StartRequest
	// Options is the request's options as JSON - see
	// decodePuppetAgentUpgradeOptions.
	Options json.RawMessage
}

// PuppetAgentUpgradePreview is what a run would do, node by node.
type PuppetAgentUpgradePreview struct {
	Target           agentpackage.Target      `json:"target"`
	Nodes            []agentpackage.NodeState `json:"nodes"`
	CollectionChange int                      `json:"collectionChange"`
	// Busy are nodes already in a patch or upgrade run.
	Busy []string `json:"busy,omitempty"`
	// Closed are nodes a maintenance window or blackout holds now.
	Closed []windows.Closed `json:"closed,omitempty"`
}

func (s *Starter) preparePuppetAgentUpgrade(ctx context.Context, req PuppetAgentUpgradeRequest, allowEmpty bool) ([]string, *TargetSource, PuppetAgentUpgradeOptions, []agentpackage.NodeState, error) {
	certnames, source, err := s.resolveTargets(ctx, req.StartRequest, allowEmpty)
	if err != nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, err
	}
	if err := s.refuseAgentless(ctx, certnames, "a Puppet agent upgrade run"); err != nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, err
	}
	options, err := decodePuppetAgentUpgradeOptions(req.Options)
	if err != nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, err
	}
	if s.puppetAgents == nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, errors.New("Puppet agent upgrades are not available on this console instance")
	}
	target, err := s.puppetAgents.packages.Target(ctx)
	if err != nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, err
	}
	if target == nil {
		return nil, nil, PuppetAgentUpgradeOptions{}, nil, ErrNoPuppetAgentTarget
	}
	options.Collection, options.Version = target.Collection, target.Version
	states := make([]agentpackage.NodeState, 0, len(certnames))
	for _, c := range certnames {
		report, err := s.puppetAgents.packages.Report(ctx, c)
		if err != nil {
			return nil, nil, PuppetAgentUpgradeOptions{}, nil, err
		}
		states = append(states, agentpackage.Assess(c, report, target))
	}
	return certnames, source, options, states, nil
}

func collectionChanges(states []agentpackage.NodeState) []string {
	var out []string
	for _, n := range states {
		if n.CollectionChange {
			out = append(out, n.Certname)
		}
	}
	return out
}

// PreviewPuppetAgentUpgrade reports what req would do, without starting
// it: each node against the target, and how many change collection.
func (s *Starter) PreviewPuppetAgentUpgrade(ctx context.Context, req PuppetAgentUpgradeRequest) (PuppetAgentUpgradePreview, error) {
	certnames, _, options, states, err := s.preparePuppetAgentUpgrade(ctx, req, true)
	if err != nil {
		return PuppetAgentUpgradePreview{}, err
	}
	busy, err := s.store.NodesBeingPatched(ctx, certnames)
	if err != nil {
		return PuppetAgentUpgradePreview{}, err
	}
	preview := PuppetAgentUpgradePreview{Target: options.target(), Nodes: states, CollectionChange: len(collectionChanges(states)), Busy: busy}
	if s.windows != nil && !options.work().exempt {
		snap, err := s.windows.Snapshot(ctx)
		if err != nil {
			return PuppetAgentUpgradePreview{}, &WindowsUnknownError{Err: err}
		}
		preview.Closed = snap.Closed(certnames, false, snap.Now)
	}
	return preview, nil
}

// CheckPuppetAgentUpgrade reports whether req would be started, without
// starting it: everything StartPuppetAgentUpgrade refuses except a node
// that is busy now, which may be free by the time it starts.
func (s *Starter) CheckPuppetAgentUpgrade(ctx context.Context, req PuppetAgentUpgradeRequest) error {
	_, _, options, states, err := s.preparePuppetAgentUpgrade(ctx, req, true)
	if err != nil {
		return err
	}
	if changes := collectionChanges(states); len(changes) > 0 && !options.ConfirmCollectionChange {
		return &CollectionChangeError{Nodes: changes, Collection: options.Collection}
	}
	return nil
}

// StartPuppetAgentUpgrade checks req, records the run and follows it.
// Refusals are *OutOfScopeError, *InvalidTargetError,
// *AgentlessTargetsError, *InvalidPatchOptionsError, ErrNoPuppetAgentTarget,
// *CollectionChangeError and *NodesBeingPatchedError.
func (s *Starter) StartPuppetAgentUpgrade(ctx context.Context, req PuppetAgentUpgradeRequest) (Job, error) {
	certnames, source, options, states, err := s.preparePuppetAgentUpgrade(ctx, req, false)
	if err != nil {
		return Job{}, err
	}
	if changes := collectionChanges(states); len(changes) > 0 && !options.ConfirmCollectionChange {
		return Job{}, &CollectionChangeError{Nodes: changes, Collection: options.Collection}
	}
	params, err := json.Marshal(options)
	if err != nil {
		return Job{}, err
	}
	certnames, origin, err := s.hold(ctx, req.StartRequest, certnames, source, options.work())
	if err != nil {
		return Job{}, err
	}
	job, err := s.store.createBatchedJob(ctx, JobKindPuppetAgentUpgrade, params, options.BatchSize, certnames, req.Actor, origin)
	if err != nil {
		return Job{}, err
	}
	job.overrides = origin.overrides
	s.puppetAgents.Start(job)
	return job, nil
}

// PuppetAgentUpgradeCoordinator follows upgrade runs.
type PuppetAgentUpgradeCoordinator struct {
	*batchRunner
	packages PuppetAgentPackages
}

// NewPuppetAgentUpgradeCoordinator builds a coordinator. logger may be nil.
func NewPuppetAgentUpgradeCoordinator(store *Store, transport Transport, packages PuppetAgentPackages, logger *slog.Logger) *PuppetAgentUpgradeCoordinator {
	return &PuppetAgentUpgradeCoordinator{batchRunner: newBatchRunner(store, transport, logger), packages: packages}
}

// Start records the run as triggered and follows it in the background.
func (c *PuppetAgentUpgradeCoordinator) Start(job Job) {
	opts := PuppetAgentUpgradeOptions{}
	if job.PuppetAgentUpgradeOptions != nil {
		opts = *job.PuppetAgentUpgradeOptions
	}
	if c.recorder != nil {
		c.recorder("puppet_agent_upgrade.triggered", job.TriggeredBy, fmt.Sprintf("triggered a Puppet agent upgrade run (%s) against %s%s",
			opts.describe(), strings.Join(targetNames(job.Targets), ", "), job.originNote()))
	}
	c.audit("puppet_agent_upgrade.triggered", job, map[string]any{
		"collection": opts.Collection, "version": opts.Version, "dryRun": opts.DryRun,
		"batchSize": opts.BatchSize, "stopAfterFailures": opts.StopAfterFailures,
		"confirmCollectionChange": opts.ConfirmCollectionChange, "nodes": len(job.Targets), "source": job.TargetSource,
		"overrideReason": job.OverrideReason, "leftOut": job.LeftOut,
	})
	c.launch(job, puppetAgentUpgradeKind{c: c, opts: opts})
}

// puppetAgentUpgradeParams is puppet_agent_upgrade's parameters.
type puppetAgentUpgradeParams struct {
	Collection int    `json:"collection"`
	Version    string `json:"version,omitempty"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

// puppetAgentPackageWire is the node agent's puppetAgentPackage.
type puppetAgentPackageWire struct {
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	Collection int    `json:"collection,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// puppetAgentUpgradeStatus mirrors the node agent's status.
type puppetAgentUpgradeStatus struct {
	State              string                  `json:"state"`
	Phase              string                  `json:"phase,omitempty"`
	Manager            string                  `json:"manager,omitempty"`
	DryRun             bool                    `json:"dry_run,omitempty"`
	Before             *puppetAgentPackageWire `json:"before,omitempty"`
	After              *puppetAgentPackageWire `json:"after,omitempty"`
	Candidate          string                  `json:"candidate,omitempty"`
	Downloadable       *bool                   `json:"downloadable,omitempty"`
	Restored           []string                `json:"restored,omitempty"`
	ServiceBefore      string                  `json:"service_before,omitempty"`
	ServiceAfter       string                  `json:"service_after,omitempty"`
	CertificatePresent bool                    `json:"certificate_present"`
	PuppetVersion      string                  `json:"puppet_version,omitempty"`
	Backup             string                  `json:"backup,omitempty"`
	ExitCode           int                     `json:"exit_code"`
	Output             string                  `json:"output,omitempty"`
	Error              string                  `json:"error,omitempty"`
}

type puppetAgentUpgradeResponse struct {
	Result *struct {
		PuppetAgentUpgrade *puppetAgentUpgradeStatus `json:"puppet_agent_upgrade"`
	} `json:"result"`
	Error string `json:"error"`
}

// PuppetAgentPackageRef is a package and version, as a result shows it.
type PuppetAgentPackageRef struct {
	Package    string `json:"package"`
	Version    string `json:"version,omitempty"`
	Collection int    `json:"collection,omitempty"`
}

// PuppetAgentUpgradeResult is what an upgrade target stores as its
// result.
type PuppetAgentUpgradeResult struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
	DryRun  bool   `json:"dryRun,omitempty"`
	// Before and After are the node's Puppet agent package; To is what a
	// dry run would install.
	Before           *PuppetAgentPackageRef `json:"before,omitempty"`
	After            *PuppetAgentPackageRef `json:"after,omitempty"`
	To               *PuppetAgentPackageRef `json:"to,omitempty"`
	CollectionChange bool                   `json:"collectionChange,omitempty"`
	Downloadable     *bool                  `json:"downloadable,omitempty"`
	Restored         []string               `json:"restored,omitempty"`
	ServiceBefore    string                 `json:"serviceBefore,omitempty"`
	ServiceAfter     string                 `json:"serviceAfter,omitempty"`
	Certificate      bool                   `json:"certificate,omitempty"`
	PuppetVersion    string                 `json:"puppetVersion,omitempty"`
	Backup           string                 `json:"backup,omitempty"`
}

func refFromReport(r *agentpackage.Report) *PuppetAgentPackageRef {
	if r == nil || r.Package == "" {
		return nil
	}
	return &PuppetAgentPackageRef{Package: r.Package, Version: r.Version, Collection: r.Collection}
}

func refFromWire(w *puppetAgentPackageWire) *PuppetAgentPackageRef {
	if w == nil || w.Name == "" {
		return nil
	}
	return &PuppetAgentPackageRef{Package: w.Name, Version: w.Version, Collection: w.Collection}
}

// puppetAgentUpgradeKind is an upgrade run as a batchKind.
type puppetAgentUpgradeKind struct {
	c    *PuppetAgentUpgradeCoordinator
	opts PuppetAgentUpgradeOptions
}

func (puppetAgentUpgradeKind) label() string        { return "puppet_agent_upgrade" }
func (puppetAgentUpgradeKind) runNoun() string      { return "Puppet agent upgrade run" }
func (puppetAgentUpgradeKind) verb() string         { return "upgrading the Puppet agent" }
func (k puppetAgentUpgradeKind) work() heldWork     { return k.opts.work() }
func (k puppetAgentUpgradeKind) stopAfter() int     { return k.opts.StopAfterFailures }
func (puppetAgentUpgradeKind) startAction() string  { return actionPuppetAgentUpgrade }
func (puppetAgentUpgradeKind) statusAction() string { return actionPuppetAgentUpgradeStatus }

func (k puppetAgentUpgradeKind) record(ctx context.Context, job Job, certname, status, output, detail string, exit *int, result PuppetAgentUpgradeResult) {
	raw, _ := json.Marshal(result)
	if err := k.c.store.RecordTaskResult(ctx, job.ID, certname, status, exit, output, detail, raw); err != nil {
		k.c.logger.Error("failed to record a Puppet agent upgrade result", "error", err, "jobID", job.ID, "certname", certname)
	}
}

// prepare leaves alone a node already at the target, or ahead of an
// exact one, without sending it anything.
func (k puppetAgentUpgradeKind) prepare(ctx context.Context, job Job, certname string) (json.RawMessage, bool, bool) {
	target := k.opts.target()
	report, err := k.c.packages.Report(ctx, certname)
	if err != nil {
		k.c.logger.Warn("could not read a node's Puppet agent package before upgrading it", "error", err, "certname", certname)
	}
	if report != nil {
		state := agentpackage.Assess(certname, report, &target)
		switch {
		case state.State == agentpackage.StateCurrent:
			k.record(ctx, job, certname, StatusSucceeded, "", "", nil, PuppetAgentUpgradeResult{
				Outcome: UpgradeOutcomeUnchanged, Reason: reasonAlreadyCurrent, DryRun: k.opts.DryRun, Before: refFromReport(report), After: refFromReport(report)})
			return nil, true, true
		case state.Newer:
			k.record(ctx, job, certname, StatusSucceeded, "", "", nil, PuppetAgentUpgradeResult{
				Outcome: UpgradeOutcomeSkipped, Reason: reasonNewerThanTarget, DryRun: k.opts.DryRun, Before: refFromReport(report), After: refFromReport(report)})
			return nil, true, true
		}
	}
	params, _ := json.Marshal(puppetAgentUpgradeParams{Collection: k.opts.Collection, Version: k.opts.Version, DryRun: k.opts.DryRun})
	return params, false, false
}

func (puppetAgentUpgradeKind) decode(raw []byte) (*batchProgress, string) {
	var resp puppetAgentUpgradeResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Sprintf("invalid response: %v", err)
	}
	if resp.Error != "" {
		if strings.Contains(resp.Error, "unsupported action") && strings.Contains(resp.Error, "puppet_agent_upgrade") {
			return nil, puppetAgentClientTooOld
		}
		return nil, resp.Error
	}
	if resp.Result == nil || resp.Result.PuppetAgentUpgrade == nil {
		return nil, "response carried no Puppet agent upgrade status"
	}
	st := resp.Result.PuppetAgentUpgrade
	return &batchProgress{State: st.State, Error: st.Error, status: st}, ""
}

func (puppetAgentUpgradeKind) interrupted(p *batchProgress) string {
	return "the node agent restarted while upgrading the Puppet agent; check the node's Puppet agent package and certificate. " + p.Error
}

// finish verifies the node's answer before counting it upgraded: it must
// report openvox-agent at the target, its certificate present, and
// `puppet --version` working. A dry run counts when the new package
// downloaded.
func (k puppetAgentUpgradeKind) finish(ctx context.Context, job Job, certname string, p *batchProgress) bool {
	st := p.status.(*puppetAgentUpgradeStatus)
	target := k.opts.target()
	result := PuppetAgentUpgradeResult{
		DryRun: k.opts.DryRun, Before: refFromWire(st.Before), After: refFromWire(st.After),
		Downloadable: st.Downloadable, Restored: st.Restored, ServiceBefore: st.ServiceBefore, ServiceAfter: st.ServiceAfter,
		Certificate: st.CertificatePresent, PuppetVersion: st.PuppetVersion, Backup: st.Backup,
	}
	if result.Before != nil && result.Before.Collection != k.opts.Collection {
		result.CollectionChange = true
	}
	exit := st.ExitCode
	fail := func(reason string) bool {
		result.Outcome = UpgradeOutcomeFailed
		k.record(ctx, job, certname, StatusFailed, st.Output, reason, &exit, result)
		return false
	}

	if k.opts.DryRun {
		if st.State != agentBatchDone {
			return fail(orDefault(st.Error, "the dry run failed"))
		}
		result.Outcome = UpgradeOutcomeWouldUpgrade
		version := st.Candidate
		if version == "" {
			version = k.opts.Version
		}
		result.To = &PuppetAgentPackageRef{Package: agentpackage.OpenvoxAgent, Version: version, Collection: k.opts.Collection}
		k.record(ctx, job, certname, StatusSucceeded, st.Output, "", &exit, result)
		return true
	}

	// Whatever happened, the package the node now runs is what it is.
	if st.After != nil {
		report := agentpackage.Report{Certname: certname, Package: st.After.Name, Version: st.After.Version, Collection: st.After.Collection, Reason: st.After.Reason}
		if err := k.c.packages.RecordReport(ctx, report); err != nil {
			k.c.logger.Warn("could not record a node's Puppet agent package after its upgrade", "error", err, "certname", certname)
		}
	}
	if st.State != agentBatchDone {
		return fail(orDefault(st.Error, "the Puppet agent upgrade failed"))
	}
	switch {
	case st.After == nil || st.After.Name != agentpackage.OpenvoxAgent ||
		!agentpackage.Matches(agentpackage.Report{Package: st.After.Name, Version: st.After.Version, Collection: st.After.Collection}, target):
		return fail("the node does not report openvox-agent " + target.Label() + " after the upgrade")
	case !st.CertificatePresent:
		return fail("the node's Puppet certificate is missing after the upgrade")
	case st.PuppetVersion == "":
		return fail("`puppet --version` did not succeed on the node after the upgrade")
	}
	result.Outcome = UpgradeOutcomeUpgraded
	k.record(ctx, job, certname, StatusSucceeded, st.Output, "", &exit, result)
	return true
}

func orDefault(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
