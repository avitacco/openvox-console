package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// Statuses of a preview.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusFinished  = "finished"
	StatusCancelled = "cancelled"
	StatusFailed    = "failed"
)

// Outcomes of a node.
const (
	OutcomePending   = "pending"
	OutcomeBroken    = "broken"
	OutcomeChanged   = "changed"
	OutcomeRepaired  = "repaired"
	OutcomeFailing   = "failing"
	OutcomeError     = "error"
	OutcomeUnchanged = "unchanged"
)

// Retention is how long a preview is kept.
const Retention = 30 * 24 * time.Hour

// silentAfter is how long a preview may go without a heartbeat before
// the instance following it is taken to have stopped.
const silentAfter = 10 * time.Minute

const silentReason = "the console instance running this preview stopped before it finished"

// ErrNotFound is a preview that does not exist, or that a reader sees no
// node of: the two read alike.
var ErrNotFound = errors.New("preview not found")

// Source is the query or node group a preview's nodes were chosen by.
type Source struct {
	Kind      string `json:"kind"`
	Query     string `json:"query,omitempty"`
	GroupID   int64  `json:"groupId,omitempty"`
	GroupName string `json:"groupName,omitempty"`
}

// Counts is how many of the nodes a reader may see ended each way.
type Counts struct {
	Broken    int `json:"broken"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
	Repaired  int `json:"repaired"`
	Failing   int `json:"failing"`
	Error     int `json:"notCompared"`
	Pending   int `json:"pending"`
	Total     int `json:"total"`
}

func (c *Counts) add(outcome string, n int) {
	c.Total += n
	switch outcome {
	case OutcomeBroken:
		c.Broken += n
	case OutcomeChanged:
		c.Changed += n
	case OutcomeUnchanged:
		c.Unchanged += n
	case OutcomeRepaired:
		c.Repaired += n
	case OutcomeFailing:
		c.Failing += n
	case OutcomeError:
		c.Error += n
	default:
		c.Pending += n
	}
}

// Preview is one preview, as a reader may see it.
type Preview struct {
	ID        int64   `json:"id"`
	Base      string  `json:"base"`
	Candidate string  `json:"candidate"`
	Source    *Source `json:"source,omitempty"`
	// SampledFrom is, for a sample, how many nodes it stands for.
	SampledFrom int        `json:"sampledFrom,omitempty"`
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	CreatedBy   string     `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	Counts      Counts     `json:"counts"`
	// NodesHidden is set when the preview also covered nodes outside the
	// reader's node groups. They are in no count here.
	NodesHidden bool `json:"nodesHidden,omitempty"`

	nodeCount int
}

// Group is the nodes with one outcome and one difference.
type Group struct {
	Outcome string   `json:"outcome"`
	Digest  string   `json:"digest,omitempty"`
	Nodes   []string `json:"nodes"`
	// Resources is how many resources the difference holds.
	Resources int `json:"resources,omitempty"`
	// Error is the message of a node that does not compile or could not
	// be compared.
	Error string `json:"error,omitempty"`
}

// Detail is a preview with its results.
type Detail struct {
	Preview
	// Groups are ordered by what matters: broken nodes first.
	Groups []Group `json:"groups"`
	// EnvironmentOnly is how many parameters differ only by the name of
	// the environment, over all nodes.
	EnvironmentOnly int        `json:"environmentOnly,omitempty"`
	Unstable        []Unstable `json:"unstable,omitempty"`
	// ContentsNotCompared are recursively served directories, and files
	// whose contents could not be read.
	ContentsNotCompared []string `json:"contentsNotCompared,omitempty"`
}

// NodeResult is one node's outcome, to be stored.
type NodeResult struct {
	Certname        string
	Outcome         string
	Diff            *Diff
	EnvironmentOnly int
	Unstable        []Unstable
	NotCompared     []string
}

// Store keeps previews in Postgres.
type Store struct {
	pool *pgxpool.Pool
	// silent is silentAfter, lowered in tests.
	silent time.Duration
}

// NewStore builds a Store over pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, silent: silentAfter} }

// New is a preview to create.
type New struct {
	Base, Candidate string
	Source          *Source
	SampledFrom     int
	CreatedBy       string
	Nodes           []string
}

// Create records a queued preview and its nodes.
func (s *Store) Create(ctx context.Context, n New) (Preview, error) {
	var source any
	if n.Source != nil {
		raw, err := json.Marshal(n.Source)
		if err != nil {
			return Preview{}, fmt.Errorf("encode preview source: %w", err)
		}
		source = string(raw)
	}
	var sampled any
	if n.SampledFrom > 0 {
		sampled = n.SampledFrom
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Preview{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	p := Preview{Base: n.Base, Candidate: n.Candidate, Source: n.Source, SampledFrom: n.SampledFrom, Status: StatusQueued, CreatedBy: n.CreatedBy, nodeCount: len(n.Nodes)}
	if err := tx.QueryRow(ctx,
		`INSERT INTO change_previews (base, candidate, source, node_count, sampled_from, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
		n.Base, n.Candidate, source, len(n.Nodes), sampled, n.CreatedBy).Scan(&p.ID, &p.CreatedAt); err != nil {
		return Preview{}, fmt.Errorf("create preview: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO change_preview_nodes (preview_id, certname) SELECT $1, unnest($2::text[])`, p.ID, n.Nodes); err != nil {
		return Preview{}, fmt.Errorf("create preview nodes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Preview{}, fmt.Errorf("commit: %w", err)
	}
	p.Counts.add(OutcomePending, len(n.Nodes))
	return p, nil
}

// claimLock serializes claims, so that a waiting preview cannot pass an
// older one.
const claimLock int64 = 0x70726576 // "prev"

// Claim starts a queued preview when none is running and none older
// waits, and otherwise records that it is still waiting. It returns the
// status it has now.
func (s *Store) Claim(ctx context.Context, id int64) (string, error) {
	// One whose instance stopped would hold the rest up.
	if _, err := s.Reap(ctx); err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, claimLock); err != nil {
		return "", fmt.Errorf("lock preview queue: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE change_previews SET heartbeat_at = now() WHERE id = $1 AND status = 'queued'`, id); err != nil {
		return "", fmt.Errorf("record preview heartbeat: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE change_previews SET status = 'running', started_at = now()
		 WHERE id = $1 AND status = 'queued'
		   AND NOT EXISTS (SELECT 1 FROM change_previews WHERE status = 'running')
		   AND NOT EXISTS (SELECT 1 FROM change_previews WHERE status = 'queued' AND id < $1)`, id); err != nil {
		return "", fmt.Errorf("start preview: %w", err)
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM change_previews WHERE id = $1`, id).Scan(&status); err != nil {
		return "", fmt.Errorf("read preview status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return status, nil
}

// Running records that a preview is alive, and reports whether it is
// still to be run: not once it has been cancelled.
func (s *Store) Running(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE change_previews SET heartbeat_at = now() WHERE id = $1 AND status = 'running'`, id)
	if err != nil {
		return false, fmt.Errorf("record preview heartbeat: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Record stores a node's result, unless the preview no longer runs.
func (s *Store) Record(ctx context.Context, id int64, r NodeResult) error {
	var digest any
	var raw []byte
	resources := 0
	if r.Diff != nil {
		var sum string
		var err error
		raw, sum, err = r.Diff.Encode()
		if err != nil {
			return fmt.Errorf("encode preview result: %w", err)
		}
		digest, resources = sum, len(r.Diff.Resources)+r.Diff.Omitted
	}
	list := func(v any, empty bool) (any, error) {
		if empty {
			return nil, nil
		}
		b, err := json.Marshal(v)
		return string(b), err
	}
	unstable, err := list(r.Unstable, len(r.Unstable) == 0)
	if err != nil {
		return fmt.Errorf("encode preview result: %w", err)
	}
	notCompared, err := list(r.NotCompared, len(r.NotCompared) == 0)
	if err != nil {
		return fmt.Errorf("encode preview result: %w", err)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	if digest != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO change_preview_diffs (preview_id, digest, diff, resources, error) VALUES ($1, $2, $3, $4, NULLIF($5, '')) ON CONFLICT DO NOTHING`,
			id, digest, string(raw), resources, strings.ToValidUTF8(strings.ReplaceAll(r.Diff.Error, "\x00", ""), "\uFFFD")); err != nil {
			return fmt.Errorf("store preview difference: %w", err)
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE change_preview_nodes SET outcome = $3, digest = $4, environment_only = $5, unstable = $6, not_compared = $7
		 WHERE preview_id = $1 AND certname = $2
		   AND EXISTS (SELECT 1 FROM change_previews WHERE id = $1 AND status = 'running')`,
		id, r.Certname, r.Outcome, digest, r.EnvironmentOnly, unstable, notCompared); err != nil {
		return fmt.Errorf("store preview result: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// End closes a preview that is waiting or running, and reports whether it
// was.
func (s *Store) End(ctx context.Context, id int64, status, reason string) (bool, error) {
	var why any
	if reason != "" {
		why = reason
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE change_previews SET status = $2, error = $3, finished_at = now()
		 WHERE id = $1 AND status IN ('queued', 'running')`, id, status, why)
	if err != nil {
		return false, fmt.Errorf("end preview: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Reap fails the previews whose instance stopped.
func (s *Store) Reap(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE change_previews SET status = 'failed', error = $2, finished_at = now()
		 WHERE status IN ('queued', 'running') AND heartbeat_at < now() - $1 * interval '1 millisecond'`,
		s.silent.Milliseconds(), silentReason)
	if err != nil {
		return 0, fmt.Errorf("fail stale previews: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Prune deletes the previews older than Retention.
func (s *Store) Prune(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM change_previews WHERE status NOT IN ('queued', 'running') AND created_at < now() - $1 * interval '1 second'`,
		int64(Retention.Seconds()))
	if err != nil {
		return 0, fmt.Errorf("delete old previews: %w", err)
	}
	return tag.RowsAffected(), nil
}

const previewColumns = `p.id, p.base, p.candidate, p.source, p.node_count, COALESCE(p.sampled_from, 0), p.status, COALESCE(p.error, ''),
	p.created_by, p.created_at, p.started_at, p.finished_at`

func scanPreview(row pgx.Row) (Preview, error) {
	var p Preview
	var source []byte
	if err := row.Scan(&p.ID, &p.Base, &p.Candidate, &source, &p.nodeCount, &p.SampledFrom, &p.Status, &p.Error,
		&p.CreatedBy, &p.CreatedAt, &p.StartedAt, &p.FinishedAt); err != nil {
		return Preview{}, err
	}
	if len(source) > 0 {
		p.Source = &Source{}
		if err := json.Unmarshal(source, p.Source); err != nil {
			return Preview{}, fmt.Errorf("decode preview source: %w", err)
		}
	}
	return p, nil
}

// visible is the SQL condition for the nodes in scope, as parameters $1
// (everything) and $2 (the certnames).
const visible = `($1 OR n.certname = ANY($2))`

// limitTo takes out of p what a reader who is not shown every node may
// not know: a query can name nodes, and a sample's size counts them.
func (p *Preview) limitTo() {
	p.NodesHidden = p.Counts.Total < p.nodeCount
	if !p.NodesHidden {
		return
	}
	p.SampledFrom = 0
	if p.Source != nil {
		p.Source.Query = ""
	}
}

// List returns the newest previews with a node in scope, older than
// before when that is not 0.
func (s *Store) List(ctx context.Context, scope nodescope.Scope, before int64, limit int) ([]Preview, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+previewColumns+` FROM change_previews p
		 WHERE ($3 = 0 OR p.id < $3) AND EXISTS (SELECT 1 FROM change_preview_nodes n WHERE n.preview_id = p.id AND `+visible+`)
		 ORDER BY p.id DESC LIMIT $4`, scope.All(), scope.Certnames(), before, limit)
	if err != nil {
		return nil, fmt.Errorf("list previews: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Preview, error) { return scanPreview(row) })
	if err != nil {
		return nil, fmt.Errorf("list previews: %w", err)
	}
	at := make(map[int64]int, len(list))
	ids := make([]int64, len(list))
	for i, p := range list {
		at[p.ID], ids[i] = i, p.ID
	}
	counts, err := s.pool.Query(ctx,
		`SELECT n.preview_id, n.outcome, count(*) FROM change_preview_nodes n
		 WHERE n.preview_id = ANY($3) AND `+visible+` GROUP BY 1, 2`, scope.All(), scope.Certnames(), ids)
	if err != nil {
		return nil, fmt.Errorf("count preview nodes: %w", err)
	}
	defer counts.Close()
	for counts.Next() {
		var id int64
		var outcome string
		var n int
		if err := counts.Scan(&id, &outcome, &n); err != nil {
			return nil, fmt.Errorf("count preview nodes: %w", err)
		}
		list[at[id]].Counts.add(outcome, n)
	}
	if err := counts.Err(); err != nil {
		return nil, fmt.Errorf("count preview nodes: %w", err)
	}
	for i := range list {
		list[i].limitTo()
	}
	return list, nil
}

var outcomeOrder = map[string]int{OutcomeBroken: 0, OutcomeChanged: 1, OutcomeRepaired: 2, OutcomeFailing: 3, OutcomeError: 4, OutcomePending: 5, OutcomeUnchanged: 6}

// Get returns a preview with its results for the nodes in scope.
func (s *Store) Get(ctx context.Context, id int64, scope nodescope.Scope) (Detail, error) {
	p, err := scanPreview(s.pool.QueryRow(ctx, `SELECT `+previewColumns+` FROM change_previews p WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("read preview: %w", err)
	}
	d := Detail{Preview: p, Groups: []Group{}}
	rows, err := s.pool.Query(ctx,
		`SELECT n.outcome, COALESCE(n.digest, ''), array_agg(n.certname ORDER BY n.certname), sum(n.environment_only),
		        COALESCE(d.resources, 0), COALESCE(d.error, '')
		 FROM change_preview_nodes n LEFT JOIN change_preview_diffs d ON d.preview_id = n.preview_id AND d.digest = n.digest
		 WHERE n.preview_id = $3 AND `+visible+`
		 GROUP BY n.outcome, n.digest, d.resources, d.error`, scope.All(), scope.Certnames(), id)
	if err != nil {
		return Detail{}, fmt.Errorf("read preview results: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var g Group
		var envOnly int
		if err := rows.Scan(&g.Outcome, &g.Digest, &g.Nodes, &envOnly, &g.Resources, &g.Error); err != nil {
			return Detail{}, fmt.Errorf("read preview results: %w", err)
		}
		d.EnvironmentOnly += envOnly
		d.Counts.add(g.Outcome, len(g.Nodes))
		d.Groups = append(d.Groups, g)
	}
	if err := rows.Err(); err != nil {
		return Detail{}, fmt.Errorf("read preview results: %w", err)
	}
	if d.Counts.Total == 0 {
		return Detail{}, ErrNotFound
	}
	sort.Slice(d.Groups, func(i, j int) bool {
		a, b := d.Groups[i], d.Groups[j]
		if a.Outcome != b.Outcome {
			return outcomeOrder[a.Outcome] < outcomeOrder[b.Outcome]
		}
		if len(a.Nodes) != len(b.Nodes) {
			return len(a.Nodes) > len(b.Nodes)
		}
		return a.Nodes[0] < b.Nodes[0]
	})
	d.limitTo()
	if err := s.notes(ctx, &d, scope); err != nil {
		return Detail{}, err
	}
	return d, nil
}

// notes adds what could not be compared on the nodes in scope.
func (s *Store) notes(ctx context.Context, d *Detail, scope nodescope.Scope) error {
	rows, err := s.pool.Query(ctx,
		`SELECT n.unstable, n.not_compared FROM change_preview_nodes n
		 WHERE n.preview_id = $3 AND `+visible+` AND (n.unstable IS NOT NULL OR n.not_compared IS NOT NULL)`,
		scope.All(), scope.Certnames(), d.ID)
	if err != nil {
		return fmt.Errorf("read preview notes: %w", err)
	}
	defer rows.Close()
	unstable, titles := map[Unstable]bool{}, map[string]bool{}
	for rows.Next() {
		var rawUnstable, rawTitles []byte
		if err := rows.Scan(&rawUnstable, &rawTitles); err != nil {
			return fmt.Errorf("read preview notes: %w", err)
		}
		var us []Unstable
		var ts []string
		if len(rawUnstable) > 0 {
			if err := json.Unmarshal(rawUnstable, &us); err != nil {
				return fmt.Errorf("decode preview notes: %w", err)
			}
		}
		if len(rawTitles) > 0 {
			if err := json.Unmarshal(rawTitles, &ts); err != nil {
				return fmt.Errorf("decode preview notes: %w", err)
			}
		}
		for _, u := range us {
			if !unstable[u] {
				unstable[u] = true
				d.Unstable = append(d.Unstable, u)
			}
		}
		for _, t := range ts {
			if !titles[t] {
				titles[t] = true
				d.ContentsNotCompared = append(d.ContentsNotCompared, t)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read preview notes: %w", err)
	}
	sort.Slice(d.Unstable, func(i, j int) bool {
		a, b := d.Unstable[i], d.Unstable[j]
		return resourceKey(a.Type, a.Title)+a.Param < resourceKey(b.Type, b.Title)+b.Param
	})
	sort.Strings(d.ContentsNotCompared)
	return nil
}

// Diff returns one difference of a preview, when a node in scope has it.
func (s *Store) Diff(ctx context.Context, id int64, digest string, scope nodescope.Scope) (json.RawMessage, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT d.diff FROM change_preview_diffs d WHERE d.preview_id = $3 AND d.digest = $4
		   AND EXISTS (SELECT 1 FROM change_preview_nodes n WHERE n.preview_id = d.preview_id AND n.digest = d.digest AND `+visible+`)`,
		scope.All(), scope.Certnames(), id, digest).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read preview difference: %w", err)
	}
	return raw, nil
}
