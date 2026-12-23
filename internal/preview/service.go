package preview

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
)

const (
	// MaxNodes is the most nodes one preview covers.
	MaxNodes = 2000
	// checkNodes is how many nodes are compiled twice in the base, to
	// find the parameters that differ without any change.
	checkNodes = 5
	// maxExtraChecks is how many more nodes are compiled again in the base
	// because no node before them had the same difference: what differs on
	// one kind of node only need not show on the first few.
	maxExtraChecks = 50
	// giveUpAfter is how many nodes in a row the Puppet server may fail to
	// answer for before the preview is given up.
	giveUpAfter = 5
)

// PuppetServer is what a preview needs of openvoxserver.
// *taskcatalog.Client is one.
type PuppetServer interface {
	Environments(ctx context.Context) ([]string, error)
	CheckCatalogAccess(ctx context.Context) error
	Catalog(ctx context.Context, req taskcatalog.CatalogRequest) (*taskcatalog.Catalog, error)
	FileMetadata(ctx context.Context, environment, path string) (taskcatalog.FileMetadata, error)
}

// Resolver turns a target into nodes. *orchestrator.TargetResolver is one.
type Resolver interface {
	Resolve(ctx context.Context, target orchestrator.Target, scope nodescope.Scope) ([]string, *orchestrator.TargetSource, error)
}

// Config is what a Service is built from.
type Config struct {
	Store *Store
	// Server is nil when the console has no Puppet server configured.
	Server  PuppetServer
	Targets Resolver
	// Facts returns a node's facts, trusted facts among them as "trusted",
	// or none for a node that never reported.
	Facts func(ctx context.Context, certname string) (map[string]any, error)
	// GroupSets returns, for each node given, a value two nodes share when
	// they match the same node groups.
	GroupSets func(ctx context.Context, certnames []string) (map[string]string, error)
	// Concurrency is how many catalogs are compiled at once.
	Concurrency int
	Activity    func(action, actor, summary string)
	Audit       func(auditlog.Event)
	Logger      *slog.Logger
}

// Service starts, runs and reads previews.
type Service struct {
	cfg Config

	// Timing, lowered in tests.
	claimEvery time.Duration
	beatEvery  time.Duration

	mu      sync.Mutex
	runCtx  context.Context
	cancels map[int64]context.CancelFunc
	wg      sync.WaitGroup
}

// NewService builds a Service. Its previews run under ctx.
func NewService(ctx context.Context, cfg Config) *Service {
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 1
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Activity == nil {
		cfg.Activity = func(string, string, string) {}
	}
	if cfg.Audit == nil {
		cfg.Audit = func(auditlog.Event) {}
	}
	return &Service{cfg: cfg, claimEvery: 2 * time.Second, beatEvery: 2 * time.Second, runCtx: ctx, cancels: map[int64]context.CancelFunc{}}
}

// Wait waits for the previews this instance is running to stop, once its
// context has ended.
func (s *Service) Wait() { s.wg.Wait() }

// Reasons a request is refused, for a caller to act on.
const (
	ReasonUnavailable = "unavailable"
	ReasonForbidden   = "not_allowed"
	ReasonEnvironment = "environment"
	ReasonTarget      = "target"
	ReasonTooMany     = "too_many_nodes"
)

// RefusedError is a preview that was not started.
type RefusedError struct {
	Reason  string
	Message string
}

func (e *RefusedError) Error() string { return e.Message }

func refused(reason, format string, args ...any) error {
	return &RefusedError{Reason: reason, Message: fmt.Sprintf(format, args...)}
}

// available reports why no preview can be run, or nil.
func (s *Service) available(ctx context.Context) error {
	if s.cfg.Server == nil {
		return refused(ReasonUnavailable, "change previews need a Puppet server, and none is configured (CONSOLE_PUPPET_SERVER_URL)")
	}
	err := s.cfg.Server.CheckCatalogAccess(ctx)
	var forbidden *taskcatalog.ForbiddenError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &forbidden):
		return refused(ReasonForbidden, "the Puppet server does not allow the console to compile catalogs")
	default:
		return refused(ReasonUnavailable, "%v", err)
	}
}

// Availability is whether previews can be run, and what to choose from.
type Availability struct {
	Available bool `json:"available"`
	// Reason is ReasonUnavailable or ReasonForbidden.
	Reason       string   `json:"reason,omitempty"`
	Message      string   `json:"message,omitempty"`
	Environments []string `json:"environments"`
	MaxNodes     int      `json:"maxNodes"`
}

// Availability asks the Puppet server.
func (s *Service) Availability(ctx context.Context) Availability {
	out := Availability{Environments: []string{}, MaxNodes: MaxNodes}
	err := s.available(ctx)
	if err == nil {
		out.Environments, err = s.cfg.Server.Environments(ctx)
		if err != nil {
			err = refused(ReasonUnavailable, "%v", err)
		}
	}
	var r *RefusedError
	if errors.As(err, &r) {
		out.Reason, out.Message, out.Environments = r.Reason, r.Message, []string{}
		return out
	}
	out.Available = true
	return out
}

// Request is a preview to start.
type Request struct {
	Base, Candidate string
	Target          orchestrator.Target
	// Sample compiles one node of each distinct set of node groups.
	Sample bool
	Actor  string
	Scope  nodescope.Scope
}

// Selection is the nodes a request means.
type Selection struct {
	Nodes  []string
	Sample []string
	Source *orchestrator.TargetSource
}

// Select resolves a target to nodes and takes the sample of them.
func (s *Service) Select(ctx context.Context, target orchestrator.Target, scope nodescope.Scope) (Selection, error) {
	nodes, source, err := s.cfg.Targets.Resolve(ctx, target, scope)
	if err != nil {
		return Selection{}, err
	}
	if len(nodes) == 0 {
		return Selection{Nodes: []string{}, Sample: []string{}, Source: source}, nil
	}
	sort.Strings(nodes)
	sets, err := s.cfg.GroupSets(ctx, nodes)
	if err != nil {
		return Selection{}, fmt.Errorf("match nodes to node groups: %w", err)
	}
	seen := map[string]bool{}
	var sample []string
	for _, n := range nodes {
		if set := sets[n]; !seen[set] {
			seen[set] = true
			sample = append(sample, n)
		}
	}
	return Selection{Nodes: nodes, Sample: sample, Source: source}, nil
}

// Start checks a request, records the preview and follows it in the
// background.
func (s *Service) Start(ctx context.Context, req Request) (Preview, error) {
	// Whom the request reaches is settled first, as for a job.
	sel, err := s.Select(ctx, req.Target, req.Scope)
	if err != nil {
		return Preview{}, err
	}
	if err := s.available(ctx); err != nil {
		return Preview{}, err
	}
	if req.Base == req.Candidate {
		return Preview{}, refused(ReasonEnvironment, "the two environments are the same")
	}
	deployed, err := s.cfg.Server.Environments(ctx)
	if err != nil {
		return Preview{}, refused(ReasonUnavailable, "%v", err)
	}
	for _, env := range []string{req.Base, req.Candidate} {
		found := false
		for _, d := range deployed {
			found = found || d == env
		}
		if !found {
			return Preview{}, refused(ReasonEnvironment, "the environment %q is not on the Puppet server; deploy it first", env)
		}
	}
	n := New{Base: req.Base, Candidate: req.Candidate, CreatedBy: req.Actor, Nodes: sel.Nodes}
	if len(sel.Nodes) == 0 {
		return Preview{}, refused(ReasonTarget, "no nodes matched")
	}
	if req.Sample {
		n.Nodes, n.SampledFrom = sel.Sample, len(sel.Nodes)
	}
	if len(n.Nodes) > MaxNodes {
		if req.Sample {
			return Preview{}, refused(ReasonTooMany, "even the sample is %d nodes, and a preview covers up to %d; choose fewer nodes", len(n.Nodes), MaxNodes)
		}
		return Preview{}, refused(ReasonTooMany, "%d nodes match, and a preview covers up to %d; take a sample, or choose fewer nodes", len(n.Nodes), MaxNodes)
	}
	if sel.Source != nil {
		n.Source = &Source{Kind: sel.Source.Kind, Query: sel.Source.Query, GroupID: sel.Source.GroupID, GroupName: sel.Source.GroupName}
	}
	p, err := s.cfg.Store.Create(ctx, n)
	if err != nil {
		return Preview{}, err
	}
	s.record("started", p, req.Actor, fmt.Sprintf("started change preview %d: %s against %s on %d node(s)", p.ID, p.Candidate, p.Base, len(n.Nodes)))

	// The nodes that differ most from each other first: they are the ones
	// checked for parameters that change by themselves.
	s.follow(p, sampleFirst(n.Nodes, sel.Sample))
	return p, nil
}

func sampleFirst(nodes, sample []string) []string {
	first := make(map[string]bool, len(sample))
	for _, n := range sample {
		first[n] = true
	}
	out := append(make([]string, 0, len(nodes)), sample...)
	for _, n := range nodes {
		if !first[n] {
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) record(what string, p Preview, actor, summary string) {
	s.cfg.Activity("preview."+what, actor, summary)
	s.cfg.Audit(auditlog.Event{Action: "preview." + what, Actor: actor, ResourceType: "preview", ResourceID: strconv.FormatInt(p.ID, 10),
		After: map[string]any{"base": p.Base, "candidate": p.Candidate}})
}

// ErrNotYours refuses a cancel by someone who neither started the preview
// nor sees every node of it.
var ErrNotYours = errors.New("only who started this preview, or someone who may see all of its nodes, can cancel it")

// Cancel stops a preview. What it has found so far is kept.
func (s *Service) Cancel(ctx context.Context, id int64, actor string, scope nodescope.Scope) error {
	p, err := s.cfg.Store.Get(ctx, id, scope)
	if err != nil {
		return err
	}
	if p.NodesHidden && p.CreatedBy != actor {
		return ErrNotYours
	}
	ended, err := s.cfg.Store.End(ctx, id, StatusCancelled, "")
	if err != nil || !ended {
		return err
	}
	// Another instance may be running it; it finds out for itself.
	s.mu.Lock()
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.record("cancelled", p.Preview, actor, fmt.Sprintf("cancelled change preview %d", id))
	return nil
}

// Tidy fails the previews whose instance stopped and deletes old ones.
func (s *Service) Tidy(ctx context.Context) error {
	if _, err := s.cfg.Store.Reap(ctx); err != nil {
		return err
	}
	_, err := s.cfg.Store.Prune(ctx)
	return err
}

func (s *Service) follow(p Preview, nodes []string) {
	ctx, cancel := context.WithCancel(s.runCtx)
	s.mu.Lock()
	s.cancels[p.ID] = cancel
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.cancels, p.ID)
			s.mu.Unlock()
		}()
		s.run(ctx, cancel, p, nodes)
	}()
}

// run waits for the preview's turn, compares its nodes and closes it.
func (s *Service) run(ctx context.Context, cancel context.CancelFunc, p Preview, nodes []string) {
	reason := ""
	if s.waitTurn(ctx, p.ID) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.beat(ctx, cancel, p.ID)
		}()
		r := &runner{s: s, p: p, server: s.cfg.Server, files: map[fileKey]*fileResult{}, seen: map[string]bool{}}
		reason = r.compareAll(ctx, nodes)
		if ctx.Err() == nil {
			// Closed before the heartbeat ends, or a slow close could be
			// taken for a preview nobody follows.
			s.close(ctx, p, reason)
		}
		cancel()
		<-done
		if s.runCtx.Err() == nil {
			return
		}
	}
	if s.runCtx.Err() != nil {
		// The console is stopping. Said now, or the next preview would wait
		// ten minutes for this one.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := s.cfg.Store.End(ctx, p.ID, StatusFailed, silentReason); err != nil {
			s.cfg.Logger.Warn("failed to close a preview while stopping", "error", err, "previewID", p.ID)
		}
	}
}

func (s *Service) close(ctx context.Context, p Preview, reason string) {
	status := StatusFinished
	if reason != "" {
		status = StatusFailed
	}
	ended, err := s.cfg.Store.End(ctx, p.ID, status, reason)
	if err != nil {
		s.cfg.Logger.Error("failed to close a preview", "error", err, "previewID", p.ID)
		return
	}
	if !ended {
		return
	}
	summary := fmt.Sprintf("change preview %d failed: %s", p.ID, reason)
	if reason == "" {
		summary = fmt.Sprintf("change preview %d finished", p.ID)
		if d, err := s.cfg.Store.Get(ctx, p.ID, nodescope.Everything()); err == nil {
			c := d.Counts
			summary = fmt.Sprintf("change preview %d finished: %d broken, %d changed, %d unchanged of %d node(s)", p.ID, c.Broken, c.Changed, c.Unchanged, c.Total)
		}
	}
	s.record(status, p, p.CreatedBy, summary)
}

// waitTurn returns once the preview may run, or false when it may not
// any more.
func (s *Service) waitTurn(ctx context.Context, id int64) bool {
	for {
		status, err := s.cfg.Store.Claim(ctx, id)
		switch {
		case ctx.Err() != nil:
			return false
		case err != nil:
			s.cfg.Logger.Warn("failed to look for a preview's turn; will retry", "error", err, "previewID", id)
		case status == StatusRunning:
			return true
		case status != StatusQueued:
			return false
		}
		if !sleep(ctx, s.claimEvery) {
			return false
		}
	}
}

// beat keeps the preview's heartbeat and stops it once it is cancelled,
// on whichever instance that was asked.
func (s *Service) beat(ctx context.Context, cancel context.CancelFunc, id int64) {
	for sleep(ctx, s.beatEvery) {
		running, err := s.cfg.Store.Running(ctx, id)
		if err != nil {
			if ctx.Err() == nil {
				s.cfg.Logger.Warn("failed to record a preview's heartbeat", "error", err, "previewID", id)
			}
			continue
		}
		if !running {
			cancel()
			return
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

type fileKey struct{ environment, path string }

// fileResult is a file's checksum, asked for once however many nodes
// have the file.
type fileResult struct {
	once sync.Once
	meta taskcatalog.FileMetadata
	err  error
}

// runner is one preview being run.
type runner struct {
	s      *Service
	p      Preview
	server PuppetServer

	mu    sync.Mutex
	files map[fileKey]*fileResult
	// unstable is replaced, never changed, when more are found.
	unstable    map[Unstable]bool
	seen        map[string]bool // digests of differences
	extraChecks int
	// failures counts the nodes in a row the server did not answer for;
	// stopped is why the preview was given up.
	failures int
	stopped  string
}

// compareAll compares every node and returns why it gave up, or "".
func (r *runner) compareAll(ctx context.Context, nodes []string) string {
	// The first nodes are held until all of them have been compiled twice:
	// what one of them shows to be unstable applies to the others.
	first := nodes[:min(checkNodes, len(nodes))]
	checked := make([]*compiled, len(first))
	r.each(ctx, len(first), func(i int) { checked[i] = r.compile(ctx, first[i], true) })
	for _, c := range checked {
		if c != nil {
			r.markUnstable(c.unstable)
		}
	}
	for i, c := range checked {
		if c != nil {
			r.finish(ctx, c)
		}
		checked[i] = nil
	}
	rest := nodes[len(first):]
	r.each(ctx, len(rest), func(i int) {
		if c := r.compile(ctx, rest[i], false); c != nil {
			r.finish(ctx, c)
		}
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopped
}

// each calls do for 0..n-1, as many at once as catalogs may be compiled.
// A node's catalogs are compiled one after the other, so that is also how
// many compiles there are.
func (r *runner) each(ctx context.Context, n int, do func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(r.s.cfg.Concurrency, n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				do(i)
			}
		}()
	}
	for i := range n {
		if ctx.Err() != nil || r.gaveUp() {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
}

func (r *runner) gaveUp() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopped != ""
}

func (r *runner) giveUp(reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped == "" {
		r.stopped = reason
	}
}

// compiled is a node's catalogs, or why there are none.
type compiled struct {
	certname        string
	facts, trusted  map[string]any
	base, candidate *taskcatalog.Catalog
	baseErr         *taskcatalog.CompileError
	candErr         *taskcatalog.CompileError
	notCompared     string
	// checked is set once the base has been compiled twice.
	checked  bool
	unstable []Unstable
}

// compile compiles a node on both sides, and the base twice when check is
// set. It returns nil when the preview is over.
func (r *runner) compile(ctx context.Context, certname string, check bool) *compiled {
	c := &compiled{certname: certname}
	facts, err := r.s.cfg.Facts(ctx, certname)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		c.notCompared = "its facts could not be read: " + err.Error()
		return c
	}
	if len(facts) == 0 {
		c.notCompared = "openvoxdb has no facts for this node"
		return c
	}
	sent := make(map[string]any, len(facts))
	for name, value := range facts {
		if name != "trusted" {
			sent[name] = value
		}
	}
	c.facts, c.trusted = sent, trustedFacts(certname, facts)
	var ok bool
	if c.base, c.baseErr, ok = r.catalog(ctx, c, r.p.Base); !ok {
		return nil
	}
	if check && c.base != nil && !r.check(ctx, c) {
		return nil
	}
	if c.candidate, c.candErr, ok = r.catalog(ctx, c, r.p.Candidate); !ok {
		return nil
	}
	return c
}

// trustedFacts is a node's trusted facts, out of its facts. A set without
// the node's name was not made by an agent's run; the server takes what
// it is sent, and code relies on the name, so it is replaced.
func trustedFacts(certname string, facts map[string]any) map[string]any {
	trusted, _ := facts["trusted"].(map[string]any)
	if name, _ := trusted["certname"].(string); name != "" {
		return trusted
	}
	return map[string]any{"authenticated": "remote", "certname": certname, "extensions": map[string]any{}, "external": map[string]any{}}
}

// catalog compiles one of a node's catalogs. ok is false when the preview
// is over.
func (r *runner) catalog(ctx context.Context, c *compiled, environment string) (_ *taskcatalog.Catalog, _ *taskcatalog.CompileError, ok bool) {
	if c.notCompared != "" {
		return nil, nil, true
	}
	// A preview cancelled a moment ago, on any instance, must compile
	// nothing more.
	if running, err := r.s.cfg.Store.Running(ctx, r.p.ID); ctx.Err() != nil || (err == nil && !running) || r.gaveUp() {
		return nil, nil, false
	}
	catalog, err := r.server.Catalog(ctx, taskcatalog.CatalogRequest{Certname: c.certname, Environment: environment, Facts: c.facts, Trusted: c.trusted})
	if ctx.Err() != nil {
		return nil, nil, false
	}
	var broken *taskcatalog.CompileError
	if err == nil || errors.As(err, &broken) {
		r.mu.Lock()
		r.failures = 0
		r.mu.Unlock()
		return catalog, broken, true
	}
	return nil, nil, r.noAnswer(c, err)
}

// check compiles a node's base again, to find what differs by itself. It
// returns false when the preview is over.
func (r *runner) check(ctx context.Context, c *compiled) bool {
	c.checked = true
	again, _, ok := r.catalog(ctx, c, r.p.Base)
	if ok && again != nil {
		c.unstable = FindUnstable(c.base, again)
	}
	return ok
}

func (r *runner) markUnstable(found []Unstable) {
	if len(found) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	all := make(map[Unstable]bool, len(r.unstable)+len(found))
	for u := range r.unstable {
		all[u] = true
	}
	for _, u := range found {
		all[u] = true
	}
	r.unstable = all
}

func (r *runner) isUnstable() map[Unstable]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unstable
}

// worthChecking reports whether c's difference is one no node has had, on
// a node that was not checked, while there are checks left.
func (r *runner) worthChecking(c *compiled, digest string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	fresh := !r.seen[digest]
	r.seen[digest] = true
	if c.checked || !fresh || r.extraChecks >= maxExtraChecks {
		return false
	}
	r.extraChecks++
	return true
}

// noAnswer decides what an error that says nothing about the code means:
// this node cannot be compared, or the preview cannot go on (false).
func (r *runner) noAnswer(c *compiled, err error) bool {
	var forbidden *taskcatalog.ForbiddenError
	var missing *taskcatalog.NotFoundError
	switch {
	case errors.As(err, &forbidden):
		r.giveUp("the Puppet server no longer allows the console to compile catalogs")
		return false
	case errors.As(err, &missing):
		r.giveUp(fmt.Sprintf("the environment %q is no longer on the Puppet server", missing.Name))
		return false
	case errors.Is(err, context.DeadlineExceeded):
		c.notCompared = "its catalog did not compile in the time allowed"
		return true
	}
	c.notCompared = err.Error()
	var large *taskcatalog.CatalogTooLargeError
	if errors.As(err, &large) {
		return true
	}
	r.mu.Lock()
	r.failures++
	over := r.failures >= giveUpAfter
	r.mu.Unlock()
	if over {
		r.giveUp("the Puppet server stopped answering: " + err.Error())
	}
	return true
}

// finish compares a node's catalogs and stores the result.
func (r *runner) finish(ctx context.Context, c *compiled) {
	if ctx.Err() != nil {
		return
	}
	result := NodeResult{Certname: c.certname}
	failure := func(outcome, message string, other *taskcatalog.Catalog) {
		d := FailureDiff(message, other)
		result.Outcome, result.Diff = outcome, &d
	}
	switch {
	case c.notCompared != "":
		failure(OutcomeError, c.notCompared, nil)
	case c.baseErr != nil && c.candErr != nil:
		failure(OutcomeFailing, c.candErr.Message, nil)
	case c.candErr != nil:
		failure(OutcomeBroken, c.candErr.Message, c.base)
	case c.baseErr != nil:
		failure(OutcomeRepaired, c.baseErr.Message, c.candidate)
	default:
		r.compare(ctx, c, &result)
		if result.Diff != nil {
			_, digest, err := result.Diff.Encode()
			if err == nil && r.worthChecking(c, digest) {
				if !r.check(ctx, c) {
					return
				}
				// A check that got no answer leaves the difference standing.
				c.notCompared = ""
				if len(c.unstable) > 0 {
					r.markUnstable(c.unstable)
					result = NodeResult{Certname: c.certname}
					r.compare(ctx, c, &result)
				}
			}
		}
	}
	if c.base != nil {
		result.Unstable = Show(c.unstable, c.base)
	}
	if ctx.Err() != nil {
		return // the contents may not have been read
	}
	if err := r.s.cfg.Store.Record(ctx, r.p.ID, result); err != nil && ctx.Err() == nil {
		r.s.cfg.Logger.Error("failed to store a preview result", "error", err, "previewID", r.p.ID, "certname", c.certname)
		r.giveUp("a result could not be stored")
	}
}

// compare fills in result for a node that compiles on both sides.
func (r *runner) compare(ctx context.Context, c *compiled, result *NodeResult) {
	cmp := Compare(c.base, c.candidate, r.isUnstable())
	for _, s := range cmp.Served {
		how, compared := r.contents(ctx, s)
		if how != "" {
			cmp.Contents(s, how)
		}
		if !compared {
			result.NotCompared = append(result.NotCompared, cmp.Title(s))
		}
	}
	result.EnvironmentOnly, result.Outcome = cmp.EnvironmentOnly, OutcomeUnchanged
	if cmp.Changed() {
		d := cmp.Diff()
		result.Outcome, result.Diff = OutcomeChanged, &d
	}
}

// contents compares a file the Puppet server serves on both sides. A
// directory served recursively is not compared.
func (r *runner) contents(ctx context.Context, s Served) (how string, compared bool) {
	base, baseErr := r.firstFile(ctx, r.p.Base, s.Base)
	candidate, candErr := r.firstFile(ctx, r.p.Candidate, s.Candidate)
	var missing *taskcatalog.NotFoundError
	if baseErr != nil && !errors.As(baseErr, &missing) || candErr != nil && !errors.As(candErr, &missing) {
		return "", false
	}
	switch {
	case baseErr != nil && candErr != nil:
		return "", true
	case candErr != nil:
		return ContentsMissing, true
	case base.Type == "directory" || (baseErr != nil && candidate.Type == "directory"):
		return "", !s.Recursive
	case base != candidate:
		return ChangeChanged, true
	}
	return "", true
}

// firstFile is the first of paths that exists, which is the one an agent
// uses.
func (r *runner) firstFile(ctx context.Context, environment string, paths []string) (taskcatalog.FileMetadata, error) {
	var err error
	for _, path := range paths {
		var meta taskcatalog.FileMetadata
		if meta, err = r.file(ctx, environment, path); err == nil {
			return meta, nil
		}
		var missing *taskcatalog.NotFoundError
		if !errors.As(err, &missing) {
			break
		}
	}
	return taskcatalog.FileMetadata{}, err
}

func (r *runner) file(ctx context.Context, environment, path string) (taskcatalog.FileMetadata, error) {
	key := fileKey{environment, strings.TrimRight(path, "/")}
	r.mu.Lock()
	f := r.files[key]
	if f == nil {
		f = &fileResult{}
		r.files[key] = f
	}
	r.mu.Unlock()
	f.once.Do(func() { f.meta, f.err = r.server.FileMetadata(ctx, key.environment, key.path) })
	return f.meta, f.err
}
