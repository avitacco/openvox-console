package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Benchmark scans (add-benchmark-scans): evaluate nodes against a security
// benchmark with the OpenSCAP installed on them, in batches, on the runner
// patch runs use (batchrun.go). A scan changes nothing on a node, so it is
// not held to maintenance windows.

// JobKindBenchmark scans nodes for a benchmark profile.
const JobKindBenchmark JobKind = "benchmark"

// The node agent's actions.
const (
	actionBenchmarkProfiles = "benchmark_profiles"
	actionBenchmarkScan     = "benchmark_scan"
	actionBenchmarkStatus   = "benchmark_status"
	actionBenchmarkRules    = "benchmark_rules"
)

const (
	// DefaultBenchmarkBatchSize is how many nodes scan at once.
	DefaultBenchmarkBatchSize = 10
	benchmarkAgentTooOld      = "this node's agent client is too old to scan for benchmarks: let it upgrade itself (or re-run the install script), then scan again."
	// agentBusy is in the refusal of a node agent that is doing something
	// else.
	agentBusy = "node-agent is busy"
	// maxBenchmarkParts bounds how much rule text one node can send.
	maxBenchmarkParts = 100
)

var benchmarkProfileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)

// ValidBenchmarkProfile reports whether name can be a profile's name.
func ValidBenchmarkProfile(name string) bool { return benchmarkProfileName.MatchString(name) }

// BenchmarkOptions are a scan's options as stored.
type BenchmarkOptions struct {
	Profile   string `json:"profile"`
	BatchSize int    `json:"batchSize"`
	// Automatic is a scan an assignment's interval started.
	Automatic bool `json:"automatic,omitempty"`
}

// BenchmarkContent is the SCAP content a node was scanned with.
type BenchmarkContent struct {
	File    string `json:"file"`
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
}

// BenchmarkProfile is a profile a node's content has.
type BenchmarkProfile struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// Why a node cannot be scanned: the agent's words, and one for an agent
// that does not know the question.
const (
	BenchmarkUnsupportedOS = "unsupported_os"
	BenchmarkNoScanner     = "no_scanner"
	BenchmarkNoContent     = "no_content"
	BenchmarkOldAgent      = "old_agent"
)

// BenchmarkNode is what a node can be scanned for.
type BenchmarkNode struct {
	Reason   string             `json:"reason,omitempty"`
	OS       string             `json:"os,omitempty"`
	Expected string             `json:"expected,omitempty"`
	Scanner  string             `json:"scanner,omitempty"`
	Content  *BenchmarkContent  `json:"content,omitempty"`
	Profiles []BenchmarkProfile `json:"profiles,omitempty"`
}

// BenchmarkResult is a finished scan as the agent reports it.
type BenchmarkResult struct {
	Scanner  string            `json:"scanner"`
	Content  BenchmarkContent  `json:"content"`
	Outcomes map[string]string `json:"outcomes"`
	Score    *float64          `json:"score,omitempty"`
}

// BenchmarkRule is what a rule says.
type BenchmarkRule struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Description string `json:"description,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
}

type benchmarkStatus struct {
	State   string           `json:"state"`
	Profile string           `json:"profile,omitempty"`
	Error   string           `json:"error,omitempty"`
	Result  *BenchmarkResult `json:"result,omitempty"`
}

type benchmarkResponse struct {
	Result *struct {
		Benchmark *benchmarkStatus `json:"benchmark"`
		Profiles  *BenchmarkNode   `json:"benchmark_profiles"`
		Rules     *struct {
			Part  int             `json:"part"`
			Parts int             `json:"parts"`
			Rules []BenchmarkRule `json:"rules"`
		} `json:"benchmark_rules"`
	} `json:"result"`
	Error string `json:"error"`
}

// BenchmarkResults is where scans' results are kept. *benchmark.Store is
// the real one.
type BenchmarkResults interface {
	SaveResult(ctx context.Context, jobID int64, certname, profile string, r BenchmarkResult) error
	// RecordFailure keeps why a node gave no result. The one it had
	// before stands.
	RecordFailure(ctx context.Context, jobID int64, certname, profile, reason string) error
	// Release gives back nodes an interval had chosen that were not
	// scanned, so that the next pass tries them.
	Release(ctx context.Context, profile string, certnames ...string) error
	HasRules(ctx context.Context, digest, profile string) (bool, error)
	SaveRules(ctx context.Context, digest, profile string, rules []BenchmarkRule) error
	SaveNode(ctx context.Context, certname string, n BenchmarkNode) error
}

// BenchmarkRequest is a request to scan nodes.
type BenchmarkRequest struct {
	StartRequest
	// Options is the request's options as JSON: profile, which is
	// required, and batchSize.
	Options json.RawMessage
	// Automatic marks a scan an assignment's interval started.
	Automatic bool
}

// InvalidBenchmarkError refuses a scan for its options.
type InvalidBenchmarkError struct{ Field, Reason string }

func (e *InvalidBenchmarkError) Error() string { return e.Reason }

func decodeBenchmarkOptions(raw json.RawMessage) (BenchmarkOptions, error) {
	var in struct {
		Profile   string `json:"profile"`
		BatchSize *int   `json:"batchSize"`
	}
	o := BenchmarkOptions{BatchSize: DefaultBenchmarkBatchSize}
	if len(raw) > 0 && string(raw) != "null" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return o, &InvalidBenchmarkError{Reason: "invalid scan options: " + err.Error()}
		}
	}
	if !ValidBenchmarkProfile(in.Profile) {
		return o, &InvalidBenchmarkError{Field: "profile", Reason: "choose a benchmark profile to scan for"}
	}
	o.Profile = in.Profile
	if in.BatchSize != nil {
		if *in.BatchSize < 1 || *in.BatchSize > MaxPatchBatchSize {
			return o, &InvalidBenchmarkError{Field: "batchSize", Reason: fmt.Sprintf("the batch size must be between 1 and %d", MaxPatchBatchSize)}
		}
		o.BatchSize = *in.BatchSize
	}
	return o, nil
}

// setBenchmarkOptions derives the options from a job's params.
func (j *Job) setBenchmarkOptions() {
	if j.Kind != JobKindBenchmark || len(j.Params) == 0 {
		return
	}
	var o BenchmarkOptions
	if err := json.Unmarshal(j.Params, &o); err == nil {
		j.BenchmarkOptions = &o
	}
}

// StartBenchmark checks req, records the scan job and follows it. Refusals
// are *OutOfScopeError, *InvalidTargetError, *AgentlessTargetsError and
// *InvalidBenchmarkError.
func (s *Starter) StartBenchmark(ctx context.Context, req BenchmarkRequest) (Job, error) {
	certnames, source, err := s.resolveTargets(ctx, req.StartRequest, false)
	if err != nil {
		return Job{}, err
	}
	if err := s.refuseAgentless(ctx, certnames, "a benchmark scan"); err != nil {
		return Job{}, err
	}
	options, err := decodeBenchmarkOptions(req.Options)
	if err != nil {
		return Job{}, err
	}
	if s.benchmarks == nil {
		return Job{}, errors.New("benchmark scans are not available on this console instance")
	}
	options.Automatic = req.Automatic
	params, err := json.Marshal(options)
	if err != nil {
		return Job{}, err
	}
	certnames, origin, err := s.hold(ctx, req.StartRequest, certnames, source, heldWork{exempt: true})
	if err != nil {
		return Job{}, err
	}
	job, err := s.store.createBatchedJob(ctx, JobKindBenchmark, params, options.BatchSize, certnames, req.Actor, origin)
	if err != nil {
		return Job{}, err
	}
	s.benchmarks.Start(job)
	return job, nil
}

// BenchmarkCoordinator follows scans.
type BenchmarkCoordinator struct {
	*batchRunner
	results BenchmarkResults
	// fetching holds one lock for each content and profile whose rule
	// texts are being fetched, so that the nodes of a batch do not all
	// send the same ones.
	fetching sync.Map
}

// NewBenchmarkCoordinator builds a coordinator. logger may be nil.
func NewBenchmarkCoordinator(store *Store, transport Transport, results BenchmarkResults, logger *slog.Logger) *BenchmarkCoordinator {
	c := &BenchmarkCoordinator{batchRunner: newBatchRunner(store, transport, logger), results: results}
	// Many scans take seconds. The agent gives one up after an hour.
	c.pollEvery = 5 * time.Second
	c.maxPerNode = 90 * time.Minute
	return c
}

// Start records the scan as triggered and follows it in the background.
// One an interval started leaves no activity or audit entry: a scan of
// every node each week would drown the ones people made.
func (c *BenchmarkCoordinator) Start(job Job) {
	opts := BenchmarkOptions{}
	if job.BenchmarkOptions != nil {
		opts = *job.BenchmarkOptions
	}
	if !opts.Automatic {
		if c.recorder != nil {
			c.recorder("benchmark.triggered", job.TriggeredBy, fmt.Sprintf("started a benchmark scan (%s) of %s%s",
				opts.Profile, strings.Join(targetNames(job.Targets), ", "), job.originNote()))
		}
		c.audit("benchmark.triggered", job, map[string]any{
			"profile": opts.Profile, "batchSize": opts.BatchSize, "nodes": len(job.Targets), "source": job.TargetSource,
		})
	}
	c.launch(job, benchmarkKind{c: c, opts: opts})
}

// Refresh asks a node what it can be scanned for and keeps the answer. An
// error is that the node could not be asked now.
func (c *BenchmarkCoordinator) Refresh(ctx context.Context, certname string) error {
	resp, err := c.send(ctx, certname, actionBenchmarkProfiles, nil)
	var node BenchmarkNode
	switch {
	case errors.Is(err, errBenchmarkTooOld):
		node.Reason = BenchmarkOldAgent
	case err != nil:
		return err
	case resp.Result == nil || resp.Result.Profiles == nil:
		return errors.New("response carried no benchmark profiles")
	default:
		node = *resp.Result.Profiles
	}
	return c.results.SaveNode(ctx, certname, node)
}

var errBenchmarkTooOld = errors.New(benchmarkAgentTooOld)

// send asks a node something that is answered at once.
func (c *BenchmarkCoordinator) send(ctx context.Context, certname, action string, params any) (benchmarkResponse, error) {
	var raw json.RawMessage
	if params != nil {
		raw, _ = json.Marshal(params)
	}
	payload, _ := json.Marshal(requestData{Module: moduleNamePuppet, Action: action, Params: raw})
	answer, err := c.transport.Dispatch(ctx, certname, payload, c.startTimeout)
	if err != nil {
		return benchmarkResponse{}, err
	}
	return readBenchmarkResponse(answer)
}

func readBenchmarkResponse(raw []byte) (benchmarkResponse, error) {
	var resp benchmarkResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return resp, fmt.Errorf("invalid response: %w", err)
	}
	if resp.Error != "" {
		if strings.Contains(resp.Error, "unsupported action") && strings.Contains(resp.Error, "benchmark_") {
			return resp, errBenchmarkTooOld
		}
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// sendWhenFree is send to a node that has just finished something: it
// can be a moment before it takes the next request.
func (c *BenchmarkCoordinator) sendWhenFree(ctx context.Context, certname, action string, params any) (benchmarkResponse, error) {
	for try := 1; ; try++ {
		resp, err := c.send(ctx, certname, action, params)
		if err == nil || try == 5 || !strings.Contains(err.Error(), agentBusy) {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return resp, ctx.Err()
		case <-time.After(c.pollEvery / 5):
		}
	}
}

// storeRules fetches the texts of the rules a node was just scanned for,
// unless they are known.
func (c *BenchmarkCoordinator) storeRules(ctx context.Context, certname, digest, profile string) error {
	lock, _ := c.fetching.LoadOrStore(digest+"|"+profile, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	if known, err := c.results.HasRules(ctx, digest, profile); err != nil || known {
		return err
	}
	var rules []BenchmarkRule
	for part, parts := 0, 1; part < parts; part++ {
		resp, err := c.sendWhenFree(ctx, certname, actionBenchmarkRules, map[string]any{"digest": digest, "profile": profile, "part": part})
		if err != nil {
			return err
		}
		if resp.Result == nil || resp.Result.Rules == nil {
			return errors.New("response carried no rules")
		}
		if parts = resp.Result.Rules.Parts; parts > maxBenchmarkParts {
			return fmt.Errorf("the node would send %d parts", parts)
		}
		rules = append(rules, resp.Result.Rules.Rules...)
	}
	return c.results.SaveRules(ctx, digest, profile, rules)
}

// BenchmarkTargetResult is what a scan target stores as its result. A
// job's readers need not hold compliance:read, so it says that the node
// was scanned and not how it did.
type BenchmarkTargetResult struct {
	Profile        string `json:"profile"`
	Rules          int    `json:"rules"`
	ContentVersion string `json:"contentVersion,omitempty"`
}

// benchmarkKind is a scan as a batchKind.
type benchmarkKind struct {
	c    *BenchmarkCoordinator
	opts BenchmarkOptions
}

func (benchmarkKind) label() string        { return "benchmark" }
func (benchmarkKind) runNoun() string      { return "benchmark scan" }
func (benchmarkKind) verb() string         { return "scanning" }
func (benchmarkKind) stopAfter() int       { return 0 }
func (benchmarkKind) work() heldWork       { return heldWork{exempt: true} }
func (benchmarkKind) startAction() string  { return actionBenchmarkScan }
func (benchmarkKind) statusAction() string { return actionBenchmarkStatus }
func (k benchmarkKind) quiet() bool        { return k.opts.Automatic }

func (k benchmarkKind) prepare(context.Context, Job, string) (json.RawMessage, bool, bool) {
	params, _ := json.Marshal(map[string]string{"profile": k.opts.Profile})
	return params, false, false
}

func (benchmarkKind) decode(raw []byte) (*batchProgress, string) {
	resp, err := readBenchmarkResponse(raw)
	if err != nil {
		return nil, err.Error()
	}
	if resp.Result == nil || resp.Result.Benchmark == nil {
		return nil, "response carried no benchmark scan status"
	}
	st := resp.Result.Benchmark
	return &batchProgress{State: st.State, Error: st.Error, status: st}, ""
}

func (benchmarkKind) interrupted(*batchProgress) string {
	return "the node agent restarted during the scan. The node's previous results are kept."
}

// refused hears why a node gave no result. One that was away or busy is
// not recorded as a try: an automatic scan tries it again on its next pass.
func (k benchmarkKind) refused(ctx context.Context, job Job, certname, reason string) {
	if reason == agentNotConnected || strings.Contains(reason, agentBusy) {
		if k.opts.Automatic {
			if err := k.c.results.Release(ctx, k.opts.Profile, certname); err != nil {
				k.c.logger.Error("failed to give back a node that was not scanned", "error", err, "certname", certname)
			}
		}
		return
	}
	if err := k.c.results.RecordFailure(ctx, job.ID, certname, k.opts.Profile, reason); err != nil {
		k.c.logger.Error("failed to keep why a node was not scanned", "error", err, "jobID", job.ID, "certname", certname)
	}
	k.refresh(ctx, certname)
}

// refresh keeps what the node has now, for someone who scans it by hand may
// have just installed it. Automatic passes ask every node themselves.
func (k benchmarkKind) refresh(ctx context.Context, certname string) {
	if k.opts.Automatic {
		return
	}
	if err := k.c.Refresh(ctx, certname); err != nil {
		k.c.logger.Debug("could not ask a node which benchmarks it has", "certname", certname, "error", err)
	}
}

func (k benchmarkKind) finish(ctx context.Context, job Job, certname string, p *batchProgress) bool {
	st := p.status.(*benchmarkStatus)
	fail := func(reason string) bool {
		k.refused(ctx, job, certname, reason)
		return k.c.failNode(ctx, job, certname, reason, nil)
	}
	switch {
	case st.State != agentBatchDone:
		return fail(orDefault(st.Error, "the scan failed"))
	case st.Profile != k.opts.Profile:
		return fail(fmt.Sprintf("the node answered with a scan for another profile (%q)", st.Profile))
	case st.Result == nil || len(st.Result.Outcomes) == 0 || st.Result.Content.Digest == "":
		return fail("the node reported a finished scan without results")
	}
	if err := k.c.results.SaveResult(ctx, job.ID, certname, k.opts.Profile, *st.Result); err != nil {
		return fail("the results could not be stored: " + err.Error())
	}
	k.refresh(ctx, certname)
	detail := ""
	if err := k.c.storeRules(ctx, certname, st.Result.Content.Digest, k.opts.Profile); err != nil {
		// The results stand. The next scan asks again.
		k.c.logger.Warn("could not fetch the texts of a benchmark's rules", "error", err, "certname", certname, "profile", k.opts.Profile)
		detail = "The node was scanned, but what the rules say could not be fetched: " + err.Error()
	}
	raw, _ := json.Marshal(BenchmarkTargetResult{Profile: k.opts.Profile, Rules: len(st.Result.Outcomes), ContentVersion: st.Result.Content.Version})
	if err := k.c.store.RecordTaskResult(ctx, job.ID, certname, StatusSucceeded, nil, "", detail, raw); err != nil {
		k.c.logger.Error("failed to record a benchmark scan's result", "error", err, "jobID", job.ID, "certname", certname)
	}
	return true
}
