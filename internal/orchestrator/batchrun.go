package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodetransport"
)

// Agent states, as a batched kind's status request reports them. Patch
// runs and Puppet agent upgrades use the same words.
const (
	agentBatchRunning     = "running"
	agentBatchDone        = "done"
	agentBatchFailed      = "failed"
	agentBatchInterrupted = "interrupted"
)

// batchKind is what one kind of batched job - a patch run, a Puppet
// agent upgrade run - tells the batch runner: how to start a node, how
// to read its progress, and how to record its result. Everything else -
// batches, the stop threshold, polling, silence and the per-node bound,
// heartbeats - is the runner's, and the same for every kind.
type batchKind interface {
	// label prefixes the activity and audit actions: "patch".
	label() string
	// runNoun names one job in messages: "patch run".
	runNoun() string
	// verb is what a node is doing while it runs: "patching".
	verb() string
	stopAfter() int
	// work is the job as maintenance windows see it.
	work() heldWork
	startAction() string
	statusAction() string
	// prepare returns the start request's parameters. When it has
	// decided the node's outcome without asking it, it records that
	// outcome itself and returns done, with whether it is a success.
	prepare(ctx context.Context, job Job, certname string) (params json.RawMessage, done, ok bool)
	// decode reads a node's answer to either request. A non-empty
	// reason says why there is no usable answer, in words for the
	// target.
	decode(raw []byte) (*batchProgress, string)
	// interrupted is the reason recorded for a node whose agent
	// restarted mid-run.
	interrupted(p *batchProgress) string
	// finish records a node's final result and reports its success.
	finish(ctx context.Context, job Job, certname string, p *batchProgress) bool
}

// selfRunningKind is a batchKind that carries a node through itself
// rather than through a node agent's start and status requests - an
// enroll job, which works over SSH. The runner still starts the target,
// heartbeats it while run is going, and counts the result; run records
// the target's outcome.
type selfRunningKind interface {
	run(ctx context.Context, job Job, certname string) bool
}

// refusalKind is a batchKind that is told why a node gave no result, for
// every reason the runner itself finds. finish covers the rest.
type refusalKind interface {
	refused(ctx context.Context, job Job, certname, reason string)
}

// quietKind is a batchKind whose end may leave no activity or audit entry.
type quietKind interface{ quiet() bool }

// agentNotConnected is the reason for a node that is away.
const agentNotConnected = "agent not connected"

// batchProgress is a node's answer: its state and, for finish, the
// kind's own status.
type batchProgress struct {
	State  string
	Error  string
	status any
}

// batchRunner carries a batched job through its batches. Each batch is
// run at once and in full before the next begins; within a batch every
// node is asked to start, then asked for its status at a regular
// interval until it has finished, each answer being a heartbeat.
//
// A job is followed by the instance that started it. If that instance
// stops, nothing follows it and the reaper fails the job once its
// heartbeat is stale.
type batchRunner struct {
	store     *Store
	transport Transport
	logger    *slog.Logger
	// windows is asked before each batch - see openInBatch. Optional.
	windows WindowSource

	recorder      ActivityRecorder
	auditRecorder AuditRecorder

	// Timing, overridable in tests.
	pollEvery       time.Duration // between status requests
	startTimeout    time.Duration // for the request that starts a node
	pollTimeout     time.Duration // for one status request
	silence         time.Duration // a node unheard of this long has failed
	maxPerNode      time.Duration // a node still running after this has failed
	rebootSettle    time.Duration // before the first scan of a rebooted node
	rebootWait      time.Duration // how long a rebooted node has to return
	rebootPollEvery time.Duration

	mu     sync.Mutex
	runCtx context.Context
	wg     sync.WaitGroup
}

func newBatchRunner(store *Store, transport Transport, logger *slog.Logger) *batchRunner {
	if logger == nil {
		logger = slog.Default()
	}
	return &batchRunner{
		store: store, transport: transport, logger: logger,
		pollEvery: 15 * time.Second, startTimeout: 2 * time.Minute, pollTimeout: 30 * time.Second,
		silence: 10 * time.Minute, maxPerNode: 4 * time.Hour,
		rebootSettle: time.Minute, rebootWait: 10 * time.Minute, rebootPollEvery: 15 * time.Second,
		runCtx: context.Background(),
	}
}

// SetActivityRecorder records a job's start and end in the activity log.
func (c *batchRunner) SetActivityRecorder(r ActivityRecorder) { c.recorder = r }

// SetAuditRecorder records a job's start and end as audit events.
func (c *batchRunner) SetAuditRecorder(r AuditRecorder) { c.auditRecorder = r }

// Run holds ctx as the context every job is followed under, until it
// ends: a job outlives the request that started it.
func (c *batchRunner) Run(ctx context.Context) {
	c.mu.Lock()
	c.runCtx = ctx
	c.mu.Unlock()
	<-ctx.Done()
}

// Wait waits for every job, and everything a job set off, started so
// far.
func (c *batchRunner) Wait() { c.wg.Wait() }

func (c *batchRunner) context() context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runCtx
}

func (c *batchRunner) audit(action string, job Job, after any) {
	if c.auditRecorder == nil {
		return
	}
	c.auditRecorder(auditlog.Event{
		Action: action, Actor: job.TriggeredBy, ResourceType: "job", ResourceID: strconv.FormatInt(job.ID, 10), After: after,
	})
}

// launch follows job in the background.
func (c *batchRunner) launch(job Job, kind batchKind) {
	ctx := c.context()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.follow(ctx, job, kind)
	}()
}

// follow runs the batches of one job to the end.
func (c *batchRunner) follow(ctx context.Context, job Job, kind batchKind) {
	batches := map[int][]string{}
	var order []int
	for _, t := range job.Targets {
		b := 1
		if t.Batch != nil {
			b = *t.Batch
		}
		if _, ok := batches[b]; !ok {
			order = append(order, b)
		}
		batches[b] = append(batches[b], t.Certname)
	}

	stopAfter := kind.stopAfter()
	failed := 0
	stopped := false
	shut := 0
	for _, b := range order {
		if ctx.Err() != nil {
			return // shutting down: the reaper fails what is left
		}
		if stopAfter > 0 && failed >= stopAfter {
			stopped = true
			break
		}
		if cur, err := c.store.GetJob(ctx, job.ID); err != nil || cur.Status != StatusRunning {
			return // the reaper already failed it, or it is gone
		}
		open := c.openInBatch(ctx, job, kind, batches[b])
		if ctx.Err() != nil {
			return
		}
		shut += len(batches[b]) - len(open)
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, certname := range open {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if !c.runNode(ctx, job, kind, certname) {
					mu.Lock()
					failed++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if ctx.Err() != nil {
			return
		}
		if err := c.store.TouchJob(ctx, job.ID); err != nil {
			c.logger.Warn("failed to record job heartbeat", "error", err, "jobID", job.ID)
		}
	}

	if stopped {
		if _, err := c.store.CloseNotStarted(ctx, job.ID, fmt.Sprintf(patchNotStopped, stopAfter)); err != nil {
			c.logger.Error("failed to close targets not started", "error", err, "jobID", job.ID)
		}
	}
	status := StatusSucceeded
	if failed > 0 || stopped || shut > 0 {
		status = StatusFailed
	}
	if cur, err := c.store.GetJob(ctx, job.ID); err != nil || cur.Status != StatusRunning {
		return
	}
	if err := c.store.CompleteJob(ctx, job.ID, status); err != nil {
		c.logger.Error("failed to complete job", "error", err, "jobID", job.ID, "kind", job.Kind)
		return
	}
	summary := fmt.Sprintf("%s %s: %d of %d node(s) failed", kind.runNoun(), status, failed, len(job.Targets))
	if shut > 0 {
		summary += fmt.Sprintf(", %d not started because their maintenance window closed", shut)
	}
	if stopped {
		summary += ", stopped before the last batch"
	}
	if q, ok := kind.(quietKind); ok && q.quiet() {
		return
	}
	if c.recorder != nil {
		c.recorder(kind.label()+"."+status, job.TriggeredBy, summary)
	}
	c.audit(kind.label()+"."+status, job, nil)
}

// failNode records a node as failed, with reason and an optional result.
func (c *batchRunner) failNode(ctx context.Context, job Job, certname, reason string, result any) bool {
	var raw json.RawMessage
	if result != nil {
		raw, _ = json.Marshal(result)
	}
	if err := c.store.RecordTaskResult(ctx, job.ID, certname, StatusFailed, nil, "", reason, raw); err != nil {
		c.logger.Error("failed to record a node's failure", "error", err, "jobID", job.ID, "certname", certname)
	}
	return false
}

// runNode runs one node and records its result. It returns whether the
// node succeeded. A node ends failed with a reason, whatever goes wrong;
// only the console shutting down leaves it open.
func (c *batchRunner) runNode(ctx context.Context, job Job, kind batchKind, certname string) bool {
	if err := c.store.StartPatchTarget(ctx, job.ID, certname); err != nil {
		c.logger.Error("failed to start target", "error", err, "jobID", job.ID, "certname", certname)
		return false
	}
	if self, ok := kind.(selfRunningKind); ok {
		return c.runSelf(ctx, job, self, certname)
	}
	params, done, ok := kind.prepare(ctx, job, certname)
	if done {
		return ok
	}
	fail := func(reason string) bool {
		if k, ok := kind.(refusalKind); ok {
			k.refused(ctx, job, certname, reason)
		}
		return c.failNode(ctx, job, certname, reason, nil)
	}

	p, reason := c.ask(ctx, certname, kind, kind.startAction(), params, c.startTimeout)
	if ctx.Err() != nil {
		return false
	}
	if reason != "" {
		return fail(reason)
	}
	if p.State != agentBatchRunning {
		return fail(fmt.Sprintf("the node did not accept the %s (state %q)", kind.runNoun(), p.State))
	}

	begun := time.Now()
	lastHeard := begun
	ticker := time.NewTicker(c.pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
		if time.Since(begun) > c.maxPerNode {
			return fail(fmt.Sprintf("the node had not finished %s after %s", kind.verb(), c.maxPerNode))
		}
		p, reason := c.ask(ctx, certname, kind, kind.statusAction(), nil, c.pollTimeout)
		if ctx.Err() != nil {
			return false
		}
		if reason != "" {
			if time.Since(lastHeard) > c.silence {
				return fail(fmt.Sprintf("the node stopped answering: no answer for %s (%s)", c.silence, reason))
			}
			continue
		}
		lastHeard = time.Now()
		switch p.State {
		case agentBatchRunning:
			if err := c.store.TouchTarget(ctx, job.ID, certname); err != nil {
				c.logger.Warn("failed to record target heartbeat", "error", err, "jobID", job.ID)
			}
		case agentBatchDone, agentBatchFailed:
			return kind.finish(ctx, job, certname, p)
		case agentBatchInterrupted:
			return fail(kind.interrupted(p))
		default:
			return fail(fmt.Sprintf("the node agent has no record of this run (state %q)", p.State))
		}
	}
}

// ask sends one request to a node and reads the answer.
func (c *batchRunner) ask(ctx context.Context, certname string, kind batchKind, action string, params json.RawMessage, timeout time.Duration) (*batchProgress, string) {
	payload, _ := json.Marshal(requestData{Module: moduleNamePuppet, Action: action, Params: params})
	raw, err := c.transport.Dispatch(ctx, certname, payload, timeout)
	switch {
	case errors.Is(err, nodetransport.ErrNodeNotConnected):
		return nil, agentNotConnected
	case err != nil:
		return nil, fmt.Sprintf("dispatch failed: %v", err)
	}
	return kind.decode(raw)
}

// runSelf runs a self-running kind's node, heartbeating it meanwhile.
func (c *batchRunner) runSelf(ctx context.Context, job Job, kind selfRunningKind, certname string) bool {
	stop := make(chan struct{})
	beat := make(chan struct{})
	go func() {
		defer close(beat)
		ticker := time.NewTicker(c.pollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := c.store.TouchTarget(ctx, job.ID, certname); err != nil {
					c.logger.Warn("failed to record target heartbeat", "error", err, "jobID", job.ID)
				}
			}
		}
	}()
	ok := kind.run(ctx, job, certname)
	close(stop)
	<-beat
	return ok
}
