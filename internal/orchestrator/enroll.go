package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/voxpupuli/enterprise-console/internal/agentless"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// Enroll jobs (add-openvox-agent-migration) turn agentless targets into
// nodes of this console: the install script is run on each over SSH, the
// job waits for the node to connect, and the target is replaced by the
// node. They run on the batch runner patch and upgrade runs use.

// JobKindEnroll enrolls agentless targets as nodes.
const JobKindEnroll JobKind = "enroll"

// EnrollConnectWait is how long an enrolled node has to connect to the
// node transport after the install script finished.
const EnrollConnectWait = 10 * time.Minute

// Enrollment is what enroll jobs need of agentless targets.
// *agentless.Enroller is the real one.
type Enrollment interface {
	// Untrusted returns those of names whose host key is not trusted.
	Untrusted(ctx context.Context, names []string) ([]string, error)
	// Enroll runs the install script on a target.
	Enroll(ctx context.Context, name string) agentless.EnrollResult
	// Connected reports whether a node holds a node transport connection.
	Connected(certname string) bool
	// Replace replaces an enrolled target with its node.
	Replace(ctx context.Context, name, certname, actor string) ([]int64, error)
}

// EnrollOptions are an enroll job's options.
type EnrollOptions struct {
	BatchSize         int `json:"batchSize"`
	StopAfterFailures int `json:"stopAfterFailures"`
}

func decodeEnrollOptions(raw json.RawMessage) (EnrollOptions, error) {
	var in struct {
		BatchSize         *int `json:"batchSize"`
		StopAfterFailures *int `json:"stopAfterFailures"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return EnrollOptions{}, &InvalidPatchOptionsError{Reason: "invalid enroll options: " + err.Error()}
		}
	}
	o := EnrollOptions{BatchSize: DefaultPatchBatchSize, StopAfterFailures: DefaultStopAfter}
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

func (j *Job) setEnrollOptions() {
	if j.Kind != JobKindEnroll || len(j.Params) == 0 {
		return
	}
	var o EnrollOptions
	if err := json.Unmarshal(j.Params, &o); err == nil {
		j.EnrollOptions = &o
	}
}

// NotAgentlessError refuses an enroll request naming something that is
// not an agentless target.
type NotAgentlessError struct{ Names []string }

func (e *NotAgentlessError) Error() string {
	return "only agentless targets can be enrolled; these are not: " + strings.Join(e.Names, ", ")
}

// UntrustedHostKeysError refuses an enroll request naming targets whose
// host key has not been trusted.
type UntrustedHostKeysError struct{ Targets []string }

func (e *UntrustedHostKeysError) Error() string {
	return "these targets' host keys are not trusted: check each and accept its fingerprint first: " + strings.Join(e.Targets, ", ")
}

// TargetsBeingEnrolledError refuses an enroll request naming targets
// already in a running enroll job.
type TargetsBeingEnrolledError struct{ Targets []string }

func (e *TargetsBeingEnrolledError) Error() string {
	return "already being enrolled by another job: " + strings.Join(e.Targets, ", ")
}

func refuseTargetsBeingEnrolled(ctx context.Context, q querier, names []string) error {
	rows, err := q.Query(ctx,
		`SELECT DISTINCT t.certname FROM job_targets t JOIN jobs j ON j.id = t.job_id
		 WHERE j.kind = $1 AND j.status = $2 AND t.status IN ($3, $4) AND t.certname = ANY($5)
		 ORDER BY t.certname`,
		string(JobKindEnroll), StatusRunning, StatusPending, StatusRunning, names)
	if err != nil {
		return fmt.Errorf("find targets being enrolled: %w", err)
	}
	busy, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("find targets being enrolled: %w", err)
	}
	if len(busy) > 0 {
		return &TargetsBeingEnrolledError{Targets: busy}
	}
	return nil
}

// EnrollRequest is a request to enroll agentless targets. Manage is the
// caller's agentless:manage scope; StartRequest.Scope is their
// nodes:manage scope. A target must be in both.
type EnrollRequest struct {
	StartRequest
	Manage  nodescope.Scope
	Options json.RawMessage
}

// StartEnroll checks req, records the enroll job and follows it.
// Refusals are *OutOfScopeError, *InvalidTargetError, *NotAgentlessError,
// *UntrustedHostKeysError, *InvalidPatchOptionsError and
// *TargetsBeingEnrolledError.
func (s *Starter) StartEnroll(ctx context.Context, req EnrollRequest) (Job, error) {
	if s.enrollments == nil || s.agentless == nil {
		return Job{}, errors.New("enrolling agentless targets is not available on this console instance")
	}
	if req.Target.Query != "" || req.Target.Group != nil {
		return Job{}, &InvalidTargetError{Reason: "name the agentless targets to enroll"}
	}
	names, source, err := s.resolveTargets(ctx, req.StartRequest, false)
	if err != nil {
		return Job{}, err
	}
	if outside := req.Manage.Outside(names); len(outside) > 0 {
		return Job{}, &OutOfScopeError{Outside: outside}
	}
	agentlessNames := map[string]bool{}
	for _, n := range s.agentless(ctx, names) {
		agentlessNames[n] = true
	}
	var notAgentless []string
	for _, n := range names {
		if !agentlessNames[n] {
			notAgentless = append(notAgentless, n)
		}
	}
	if len(notAgentless) > 0 {
		return Job{}, &NotAgentlessError{Names: notAgentless}
	}
	untrusted, err := s.enrollments.enrollment.Untrusted(ctx, names)
	if err != nil {
		return Job{}, err
	}
	if len(untrusted) > 0 {
		return Job{}, &UntrustedHostKeysError{Targets: untrusted}
	}
	options, err := decodeEnrollOptions(req.Options)
	if err != nil {
		return Job{}, err
	}
	params, err := json.Marshal(options)
	if err != nil {
		return Job{}, err
	}
	job, err := s.store.createBatchedJob(ctx, JobKindEnroll, params, options.BatchSize, names, req.Actor, JobOrigin{Source: source, Schedule: req.Schedule, Agent: req.Agent})
	if err != nil {
		return Job{}, err
	}
	s.enrollments.Start(job)
	return job, nil
}

// EnrollCoordinator follows enroll jobs.
type EnrollCoordinator struct {
	*batchRunner
	enrollment  Enrollment
	connectWait time.Duration
}

// NewEnrollCoordinator builds a coordinator. logger may be nil.
func NewEnrollCoordinator(store *Store, enrollment Enrollment, logger *slog.Logger) *EnrollCoordinator {
	c := &EnrollCoordinator{batchRunner: newBatchRunner(store, nil, logger), enrollment: enrollment, connectWait: EnrollConnectWait}
	c.pollEvery = 5 * time.Second
	return c
}

// Start records the job as triggered and follows it in the background.
func (c *EnrollCoordinator) Start(job Job) {
	opts := EnrollOptions{}
	if job.EnrollOptions != nil {
		opts = *job.EnrollOptions
	}
	if c.recorder != nil {
		c.recorder("enroll.triggered", job.TriggeredBy, fmt.Sprintf("started enrolling %s (batches of %d)%s",
			strings.Join(targetNames(job.Targets), ", "), opts.BatchSize, job.originNote()))
	}
	c.audit("enroll.triggered", job, map[string]any{
		"targets": targetNames(job.Targets), "batchSize": opts.BatchSize, "stopAfterFailures": opts.StopAfterFailures,
	})
	c.launch(job, enrollKind{c: c, opts: opts})
}

// Enroll outcomes.
const (
	EnrollOutcomeEnrolled = "enrolled"
	EnrollOutcomeFailed   = "failed"
)

// EnrollResult is what an enroll target stores as its result.
type EnrollResult struct {
	Outcome  string `json:"outcome"`
	Certname string `json:"certname,omitempty"`
	// PinnedIn are the node groups whose pins moved to the node.
	PinnedIn []int64 `json:"pinnedIn,omitempty"`
}

type enrollKind struct {
	c    *EnrollCoordinator
	opts EnrollOptions
}

func (enrollKind) label() string        { return "enroll" }
func (enrollKind) runNoun() string      { return "enroll job" }
func (enrollKind) verb() string         { return "enrolling" }
func (enrollKind) work() heldWork       { return heldWork{exempt: true} }
func (k enrollKind) stopAfter() int     { return k.opts.StopAfterFailures }
func (enrollKind) startAction() string  { return "" }
func (enrollKind) statusAction() string { return "" }
func (enrollKind) prepare(context.Context, Job, string) (json.RawMessage, bool, bool) {
	return nil, false, false
}
func (enrollKind) decode([]byte) (*batchProgress, string) { return nil, "not used" }
func (enrollKind) interrupted(*batchProgress) string      { return "" }
func (enrollKind) finish(context.Context, Job, string, *batchProgress) bool {
	return false
}

func (k enrollKind) record(ctx context.Context, job Job, name, status, output, detail string, exit *int, result EnrollResult) bool {
	raw, _ := json.Marshal(result)
	if err := k.c.store.RecordTaskResult(ctx, job.ID, name, status, exit, output, detail, raw); err != nil {
		k.c.logger.Error("failed to record an enroll result", "error", err, "jobID", job.ID, "target", name)
	}
	return status == StatusSucceeded
}

// run enrolls one target: the script, then the wait for the node, then
// the replacement. A failure at any step keeps the target.
func (k enrollKind) run(ctx context.Context, job Job, name string) bool {
	res := k.c.enrollment.Enroll(ctx, name)
	if ctx.Err() != nil {
		return false
	}
	exit := res.ExitCode
	failed := EnrollResult{Outcome: EnrollOutcomeFailed, Certname: res.Certname}
	if res.Reason != "" {
		return k.record(ctx, job, name, StatusFailed, res.Output, res.Reason+"; the target is kept", &exit, failed)
	}

	deadline := time.Now().Add(k.c.connectWait)
	for !k.c.enrollment.Connected(res.Certname) {
		if time.Now().After(deadline) {
			return k.record(ctx, job, name, StatusFailed, res.Output,
				fmt.Sprintf("the install script succeeded, but node %s did not connect to the console within %s; the target is kept", res.Certname, k.c.connectWait), &exit, failed)
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(k.c.pollEvery):
		}
	}

	groups, err := k.c.enrollment.Replace(ctx, name, res.Certname, job.TriggeredBy)
	if err != nil {
		return k.record(ctx, job, name, StatusFailed, res.Output,
			fmt.Sprintf("node %s connected, but the target could not be replaced by it: %v", res.Certname, err), &exit, failed)
	}
	return k.record(ctx, job, name, StatusSucceeded, res.Output, "", &exit,
		EnrollResult{Outcome: EnrollOutcomeEnrolled, Certname: res.Certname, PinnedIn: groups})
}
