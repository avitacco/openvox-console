package benchmark

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/leases"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

// SchedulerLease is the lease an instance holds while it makes a pass.
const SchedulerLease = "benchmark-scan"

// TriggeredBy is an automatic scan's recorded actor. A username cannot
// contain a colon, so it is no one's.
const TriggeredBy = "system:benchmark-scan"

const (
	// DefaultTick is how often nodes that are due are looked for.
	DefaultTick = 15 * time.Minute
	// firstPass is how long after a start the first pass comes, by when
	// the nodes have connected again.
	firstPass = time.Minute
	// minPerPass is how many nodes a pass scans for a profile however
	// long the interval, so that a small fleet is done at once.
	minPerPass = 10

	// What a node can be scanned for is asked once a day, and of a node
	// that lacks something once an hour, for it may just have been
	// installed.
	askEvery        = 24 * time.Hour
	askAgainEvery   = time.Hour
	askAtOnce       = 20
	maxAskedPerPass = 2000

	expireEvery = 24 * time.Hour
)

// NodeSource lists the fleet. *openvoxdb.Client is one.
type NodeSource interface {
	Nodes(ctx context.Context) ([]openvoxdb.Node, error)
}

// Members returns the nodes in each group; one that does not exist is
// left out. *groupnodes.Resolver's is one.
type Members func(ctx context.Context, ids []int64) (map[int64][]string, error)

// SchedulerConfig is what a Scheduler needs.
type SchedulerConfig struct {
	Store *Store
	// Leases may be nil in tests: passes then run without one.
	Leases  *leases.Leases
	Nodes   NodeSource
	Members Members
	// Connected reports whether a node is connected now. Nil is not
	// known, and every node is tried.
	Connected func(certname string) bool
	// Ask has a node's profiles refreshed, and Start starts a scan.
	Ask   func(ctx context.Context, certname string) error
	Start func(ctx context.Context, req orchestrator.BenchmarkRequest) (orchestrator.Job, error)
	// Logger may be nil.
	Logger *slog.Logger
}

// Scheduler scans the nodes of each assignment on its interval.
type Scheduler struct {
	cfg        SchedulerConfig
	tick       time.Duration
	now        func() time.Time
	lastExpire time.Time
}

// NewScheduler builds a Scheduler.
func NewScheduler(cfg SchedulerConfig) *Scheduler {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	return &Scheduler{cfg: cfg, tick: DefaultTick, now: time.Now}
}

// Run makes a pass soon and then every tick until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	timer := time.NewTimer(firstPass)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		timer.Reset(s.tick)
		if err := s.pass(ctx); err != nil && ctx.Err() == nil {
			s.cfg.Logger.Warn("benchmark scan pass failed", "error", err)
		}
	}
}

func (s *Scheduler) pass(ctx context.Context) error {
	if s.cfg.Leases == nil {
		return s.RunOnce(ctx)
	}
	_, err := s.cfg.Leases.Hold(ctx, SchedulerLease, s.RunOnce)
	return err
}

// RunOnce is one pass: it refreshes what nodes can be scanned for, then
// starts a job for each profile with nodes that are due.
func (s *Scheduler) RunOnce(ctx context.Context) error {
	now := s.now()
	if now.Sub(s.lastExpire) >= expireEvery {
		if err := s.cfg.Store.Expire(ctx, now); err != nil {
			s.cfg.Logger.Error("could not remove old benchmark data", "error", err)
		} else {
			s.lastExpire = now
		}
	}
	nodes, err := s.cfg.Nodes.Nodes(ctx)
	if err != nil {
		return err
	}
	connected := map[string]bool{}
	for _, n := range nodes {
		if s.cfg.Connected == nil || s.cfg.Connected(n.Certname) {
			connected[n.Certname] = true
		}
	}
	states, err := s.cfg.Store.NodeStates(ctx)
	if err != nil {
		return err
	}
	if s.ask(ctx, connected, states) > 0 {
		if states, err = s.cfg.Store.NodeStates(ctx); err != nil {
			return err
		}
	}
	return s.scan(ctx, connected, states)
}

// ask refreshes the nodes whose answer is old, the oldest first, and
// returns how many it asked.
func (s *Scheduler) ask(ctx context.Context, connected map[string]bool, states map[string]NodeState) int {
	var due []string
	for name := range connected {
		st, known := states[name]
		every := askEvery
		if st.Reason != "" {
			every = askAgainEvery
		}
		if !known || s.now().Sub(st.CheckedAt) >= every {
			due = append(due, name)
		}
	}
	sort.Slice(due, func(i, j int) bool {
		a, b := states[due[i]].CheckedAt, states[due[j]].CheckedAt
		if !a.Equal(b) {
			return a.Before(b)
		}
		return due[i] < due[j]
	})
	due = due[:min(len(due), maxAskedPerPass)]
	slots := make(chan struct{}, askAtOnce)
	var wg sync.WaitGroup
	for _, name := range due {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := s.cfg.Ask(ctx, name); err != nil {
				s.cfg.Logger.Debug("could not ask a node which benchmarks it has", "certname", name, "error", err)
			}
		})
	}
	wg.Wait()
	return len(due)
}

// perPass is how many of n nodes a pass may scan so that they are spread
// over the interval, with as much again to catch up.
func perPass(n int, tick, interval time.Duration) int {
	return max(minPerPass, int(math.Ceil(2*float64(n)*float64(tick)/float64(interval))))
}

func (s *Scheduler) scan(ctx context.Context, connected map[string]bool, states map[string]NodeState) error {
	assignments, err := s.cfg.Store.Assignments(ctx)
	if err != nil || len(assignments) == 0 {
		return err
	}
	members, err := s.cfg.Members(ctx, groupIDs(assignments))
	if err != nil {
		return err
	}
	// The interval of each profile's nodes: the shortest that applies.
	due := map[string]map[int][]string{}
	for profile, nodes := range intervals(assignments, members) {
		due[profile] = map[int][]string{}
		for name, days := range nodes {
			if connected[name] && states[name].Reason == "" && states[name].has(profile) {
				due[profile][days] = append(due[profile][days], name)
			}
		}
	}
	profiles := make([]string, 0, len(due))
	for profile := range due {
		profiles = append(profiles, profile)
	}
	sort.Strings(profiles)
	// A node does one thing at a time, so a pass takes it for one profile.
	taken := map[string]bool{}
	for _, profile := range profiles {
		var claimed []string
		for days, names := range due[profile] {
			free := make([]string, 0, len(names))
			for _, name := range names {
				if !taken[name] {
					free = append(free, name)
				}
			}
			interval := time.Duration(days) * 24 * time.Hour
			got, err := s.cfg.Store.Claim(ctx, profile, free, interval, perPass(len(names), s.tick, interval))
			if err != nil {
				return err
			}
			claimed = append(claimed, got...)
		}
		if len(claimed) == 0 {
			continue
		}
		for _, name := range claimed {
			taken[name] = true
		}
		options, _ := json.Marshal(map[string]any{"profile": profile})
		if _, err := s.cfg.Start(ctx, orchestrator.BenchmarkRequest{
			StartRequest: orchestrator.StartRequest{Target: orchestrator.Target{Nodes: claimed}, Scope: nodescope.Everything(), Actor: TriggeredBy},
			Options:      options, Automatic: true,
		}); err != nil {
			s.cfg.Logger.Error("could not start an automatic benchmark scan", "profile", profile, "nodes", len(claimed), "error", err)
			if err := s.cfg.Store.Release(context.WithoutCancel(ctx), profile, claimed...); err != nil {
				return err
			}
		}
	}
	return nil
}

func groupIDs(assignments []Assignment) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	for _, a := range assignments {
		if !seen[a.GroupID] {
			seen[a.GroupID] = true
			ids = append(ids, a.GroupID)
		}
	}
	return ids
}

// intervals returns, by profile, each assigned node and its interval in
// days: the shortest when several assignments give it the profile.
func intervals(assignments []Assignment, members map[int64][]string) map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, a := range assignments {
		if out[a.Profile] == nil {
			out[a.Profile] = map[string]int{}
		}
		for _, name := range members[a.GroupID] {
			if days, ok := out[a.Profile][name]; !ok || a.IntervalDays < days {
				out[a.Profile][name] = a.IntervalDays
			}
		}
	}
	return out
}
