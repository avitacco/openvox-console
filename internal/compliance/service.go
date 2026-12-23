package compliance

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/leases"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

// SnapshotLease is the lease an instance holds while it records a day.
const SnapshotLease = "policy-compliance-snapshot"

// DefaultTick is how often the recorder looks for a day to record.
const DefaultTick = time.Minute

// DriftWindow is how far back corrected resources are counted.
const DriftWindow = 7 * 24 * time.Hour

// Source is the subset of *openvoxdb.Client this package needs.
type Source interface {
	Nodes(ctx context.Context) ([]openvoxdb.Node, error)
	CorrectedNodes(ctx context.Context) (map[string]bool, error)
	NodesWithEvents(ctx context.Context) (map[string]bool, error)
	Corrections(ctx context.Context, since time.Time) ([]openvoxdb.Correction, error)
	CorrectionReports(ctx context.Context, resourceType, resourceTitle string, since time.Time, certnames []string) ([]openvoxdb.CorrectionReport, error)
}

// Node is one node and its state.
type Node struct {
	Certname   string     `json:"certname"`
	State      State      `json:"state"`
	Reason     Reason     `json:"reason"`
	ReportedAt *time.Time `json:"reportedAt,omitempty"`
}

// judgeFleet gives every node its state, sorted by name. Anything
// openvoxdb cannot answer fails the whole: part of a fleet must never
// pass for all of it.
func judgeFleet(ctx context.Context, src Source, limit time.Duration, now time.Time) ([]Node, error) {
	var (
		nodes             []openvoxdb.Node
		corrected, events map[string]bool
		errs              [3]error
		wg                sync.WaitGroup
	)
	wg.Go(func() { nodes, errs[0] = src.Nodes(ctx) })
	wg.Go(func() { corrected, errs[1] = src.CorrectedNodes(ctx) })
	wg.Go(func() { events, errs[2] = src.NodesWithEvents(ctx) })
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	out := make([]Node, len(nodes))
	for i, n := range nodes {
		state, reason := judge(n, corrected, events, limit, now)
		out[i] = Node{Certname: n.Certname, State: state, Reason: reason, ReportedAt: n.ReportTimestamp}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Certname < out[j].Certname })
	return out, nil
}

// Recorder records every node's state once a day.
type Recorder struct {
	store  *Store
	source Source
	leases *leases.Leases
	logger *slog.Logger
	tick   time.Duration
	now    func() time.Time
}

// NewRecorder builds a Recorder.
func NewRecorder(store *Store, source Source, leases *leases.Leases, logger *slog.Logger) *Recorder {
	return &Recorder{store: store, source: source, leases: leases, logger: logger, tick: DefaultTick, now: time.Now}
}

// Run records today now, if nobody has, and each day as it begins (UTC),
// until ctx is cancelled. A day that fails is tried again on the next
// tick, for as long as it is still that day: afterwards it is a gap.
func (r *Recorder) Run(ctx context.Context) {
	ticker := time.NewTicker(r.tick)
	defer ticker.Stop()
	for {
		if err := r.pass(ctx); err != nil && ctx.Err() == nil {
			r.logger.Warn("failed to record today's compliance; trying again", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *Recorder) pass(ctx context.Context) error {
	done, err := r.store.Recorded(ctx, r.now())
	if err != nil || done {
		return err
	}
	_, err = r.leases.Hold(ctx, SnapshotLease, r.record)
	return err
}

func (r *Recorder) record(ctx context.Context) error {
	now := r.now()
	hours, err := r.store.LimitHours(ctx)
	if err != nil {
		return err
	}
	nodes, err := judgeFleet(ctx, r.source, time.Duration(hours)*time.Hour, now)
	if err != nil {
		return err
	}
	states := make(map[string]State, len(nodes))
	for _, n := range nodes {
		states[n.Certname] = n.State
	}
	recorded, err := r.store.Record(ctx, now, states)
	if err != nil || !recorded {
		return err
	}
	r.logger.Info("recorded compliance", "day", date(now).Format(time.DateOnly), "nodes", len(states))
	dropped, err := r.store.Expire(ctx, now)
	if dropped > 0 {
		r.logger.Info("dropped old compliance history", "months", dropped)
	}
	return err
}
