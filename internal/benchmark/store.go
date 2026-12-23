package benchmark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

// Store keeps benchmark data in Postgres.
type Store struct{ pool *pgxpool.Pool }

// NewStore builds a Store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ orchestrator.BenchmarkResults = (*Store)(nil)

func collect[T any](rows pgx.Rows, err error, what string, scan func(pgx.CollectableRow) (T, error)) ([]T, error) {
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// Assignments.

const selectAssignments = `
	SELECT a.id, a.group_id, g.name, a.profile, a.interval_days, a.created_by, a.updated_by, a.created_at, a.updated_at
	  FROM benchmark_assignments a JOIN node_groups g ON g.id = a.group_id`

func scanAssignment(row pgx.CollectableRow) (Assignment, error) {
	var a Assignment
	return a, row.Scan(&a.ID, &a.GroupID, &a.GroupName, &a.Profile, &a.IntervalDays, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt)
}

// Assignments returns every assignment, by profile and group name.
func (s *Store) Assignments(ctx context.Context) ([]Assignment, error) {
	rows, err := s.pool.Query(ctx, selectAssignments+` ORDER BY a.profile, lower(g.name), a.id`)
	return collect(rows, err, "list benchmark assignments", scanAssignment)
}

// Assignment returns one assignment, or ErrNotFound.
func (s *Store) Assignment(ctx context.Context, id int64) (Assignment, error) {
	rows, err := s.pool.Query(ctx, selectAssignments+` WHERE a.id = $1`, id)
	return one(rows, err, "get benchmark assignment", scanAssignment)
}

func one[T any](rows pgx.Rows, err error, what string, scan func(pgx.CollectableRow) (T, error)) (T, error) {
	var zero T
	list, err := collect(rows, err, what, scan)
	if err != nil {
		return zero, err
	}
	if len(list) == 0 {
		return zero, ErrNotFound
	}
	return list[0], nil
}

// writeFailed turns a constraint's refusal into one about the field.
func writeFailed(what string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.TableName == "benchmark_assignments":
			return invalid("groupId", "this group is already scanned for this profile")
		case pgErr.Code == "23503":
			return invalid("groupId", "the chosen node group no longer exists")
		}
	}
	return fmt.Errorf("%s: %w", what, err)
}

// CreateAssignment stores a, recording UpdatedBy as its creator too.
func (s *Store) CreateAssignment(ctx context.Context, a Assignment) (Assignment, error) {
	if err := a.check(); err != nil {
		return a, err
	}
	var id int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO benchmark_assignments (group_id, profile, interval_days, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4) RETURNING id`, a.GroupID, a.Profile, a.IntervalDays, a.UpdatedBy).Scan(&id); err != nil {
		return a, writeFailed("save benchmark assignment", err)
	}
	return s.Assignment(ctx, id)
}

// UpdateAssignment replaces the assignment with a's id.
func (s *Store) UpdateAssignment(ctx context.Context, a Assignment) (Assignment, error) {
	if err := a.check(); err != nil {
		return a, err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE benchmark_assignments SET group_id = $2, profile = $3, interval_days = $4, updated_by = $5, updated_at = now()
		 WHERE id = $1`, a.ID, a.GroupID, a.Profile, a.IntervalDays, a.UpdatedBy)
	if err != nil {
		return a, writeFailed("save benchmark assignment", err)
	}
	if tag.RowsAffected() == 0 {
		return a, ErrNotFound
	}
	return s.Assignment(ctx, a.ID)
}

// DeleteAssignment stops the scans. Their results are kept.
func (s *Store) DeleteAssignment(ctx context.Context, id int64) error {
	return s.remove(ctx, `DELETE FROM benchmark_assignments WHERE id = $1`, id)
}

func (s *Store) remove(ctx context.Context, sql string, id int64) error {
	tag, err := s.pool.Exec(ctx, sql, id)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Exceptions.

const selectExceptions = `
	SELECT e.id, e.profile, e.rule,
	       COALESCE((SELECT r.title FROM benchmark_rules r JOIN benchmark_rule_sets s USING (content_digest, profile)
	                  WHERE r.profile = e.profile AND r.rule = e.rule ORDER BY s.stored_at DESC LIMIT 1), ''),
	       COALESCE(e.group_id, 0), COALESCE(g.name, ''), COALESCE(e.certname, ''), e.reason,
	       to_char((e.expires_at AT TIME ZONE 'UTC') - interval '1 day', 'YYYY-MM-DD'), e.expires_at, e.expires_at <= now(),
	       e.created_by, e.created_at
	  FROM benchmark_exceptions e LEFT JOIN node_groups g ON g.id = e.group_id`

func scanException(row pgx.CollectableRow) (Exception, error) {
	var e Exception
	return e, row.Scan(&e.ID, &e.Profile, &e.Rule, &e.RuleTitle, &e.GroupID, &e.GroupName, &e.Certname, &e.Reason,
		&e.EndDate, &e.ExpiresAt, &e.Ended, &e.CreatedBy, &e.CreatedAt)
}

// Exceptions returns exceptions, those ending first at the top and ended
// ones last: a profile's, or every one for "".
func (s *Store) Exceptions(ctx context.Context, profile string) ([]Exception, error) {
	rows, err := s.pool.Query(ctx, selectExceptions+`
		 WHERE $1 = '' OR e.profile = $1
		 ORDER BY e.expires_at <= now(), CASE WHEN e.expires_at <= now() THEN NULL ELSE e.expires_at END, e.expires_at DESC, e.id`, profile)
	return collect(rows, err, "list benchmark exceptions", scanException)
}

// Exception returns one exception, or ErrNotFound.
func (s *Store) Exception(ctx context.Context, id int64) (Exception, error) {
	rows, err := s.pool.Query(ctx, selectExceptions+` WHERE e.id = $1`, id)
	return one(rows, err, "get benchmark exception", scanException)
}

// CreateException stores e. The rule must be one a scan for the profile
// has reported.
func (s *Store) CreateException(ctx context.Context, e Exception, now time.Time) (Exception, error) {
	if err := e.check(now); err != nil {
		return e, err
	}
	var known bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM benchmark_rules WHERE profile = $1 AND rule = $2)
		    OR EXISTS (SELECT 1 FROM benchmark_results WHERE profile = $1 AND outcomes ? $2)`, e.Profile, e.Rule).Scan(&known); err != nil {
		return e, fmt.Errorf("look up benchmark rule: %w", err)
	}
	if !known {
		return e, invalid("rule", "no scan for %s has reported a rule %q", e.Profile, e.Rule)
	}
	var id int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO benchmark_exceptions (profile, rule, group_id, certname, reason, expires_at, created_by)
		VALUES ($1, $2, NULLIF($3::bigint, 0), NULLIF($4, ''), $5, $6, $7) RETURNING id`,
		e.Profile, e.Rule, e.GroupID, e.Certname, e.Reason, e.ExpiresAt, e.CreatedBy).Scan(&id); err != nil {
		return e, writeFailed("save benchmark exception", err)
	}
	return s.Exception(ctx, id)
}

// DeleteException ends an exception now.
func (s *Store) DeleteException(ctx context.Context, id int64) error {
	return s.remove(ctx, `DELETE FROM benchmark_exceptions WHERE id = $1`, id)
}

// What the scans store: orchestrator.BenchmarkResults.

// SaveNode keeps what a node says it can be scanned for.
func (s *Store) SaveNode(ctx context.Context, certname string, n orchestrator.BenchmarkNode) error {
	profiles := n.Profiles
	if profiles == nil {
		profiles = []orchestrator.BenchmarkProfile{}
	}
	raw, err := json.Marshal(profiles)
	if err != nil {
		return err
	}
	content := orchestrator.BenchmarkContent{}
	if n.Content != nil {
		content = *n.Content
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO benchmark_nodes (certname, reason, os, expected, scanner, content_file, content_digest, profiles, checked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		ON CONFLICT (certname) DO UPDATE SET reason = EXCLUDED.reason, os = EXCLUDED.os, expected = EXCLUDED.expected,
		    scanner = EXCLUDED.scanner, content_file = EXCLUDED.content_file, content_digest = EXCLUDED.content_digest,
		    profiles = EXCLUDED.profiles, checked_at = EXCLUDED.checked_at`,
		certname, n.Reason, n.OS, n.Expected, n.Scanner, content.File, content.Digest, raw); err != nil {
		return fmt.Errorf("save what a node can be scanned for: %w", err)
	}
	return nil
}

// SaveResult replaces a node's results for a profile, and adds the scan to
// the trend.
func (s *Store) SaveResult(ctx context.Context, jobID int64, certname, profile string, r orchestrator.BenchmarkResult) error {
	c, failed, gaps := count(r.Outcomes)
	sort.Strings(failed)
	outcomes, err := json.Marshal(r.Outcomes)
	if err != nil {
		return err
	}
	rawGaps, err := json.Marshal(gaps)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO benchmark_results (certname, profile, job_id, scanned_at, scanner, content_file, content_version, content_digest,
			    passed, failed, errors, unknown, not_checked, not_applicable, other, score, failed_rules, gaps, outcomes)
			VALUES ($1, $2, NULLIF($3::bigint, 0), now(), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			ON CONFLICT (certname, profile) DO UPDATE SET job_id = EXCLUDED.job_id, scanned_at = EXCLUDED.scanned_at, scanner = EXCLUDED.scanner,
			    content_file = EXCLUDED.content_file, content_version = EXCLUDED.content_version, content_digest = EXCLUDED.content_digest,
			    passed = EXCLUDED.passed, failed = EXCLUDED.failed, errors = EXCLUDED.errors, unknown = EXCLUDED.unknown,
			    not_checked = EXCLUDED.not_checked, not_applicable = EXCLUDED.not_applicable, other = EXCLUDED.other, score = EXCLUDED.score,
			    failed_rules = EXCLUDED.failed_rules, gaps = EXCLUDED.gaps, outcomes = EXCLUDED.outcomes`,
			certname, profile, jobID, r.Scanner, r.Content.File, r.Content.Version, r.Content.Digest,
			c.Passed, c.Failed, c.Errors, c.Unknown, c.NotChecked, c.NotApplicable, c.Other, r.Score, failed, rawGaps, outcomes); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO benchmark_scans (certname, profile, scanned_at, content_version, content_digest, passed, failed, gaps)
			VALUES ($1, $2, now(), $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
			certname, profile, r.Content.Version, r.Content.Digest, c.Passed, c.Failed, len(gaps)); err != nil {
			return err
		}
		return attempt(ctx, tx, jobID, certname, profile, "done", "")
	})
	if err != nil {
		return fmt.Errorf("save benchmark results: %w", err)
	}
	return nil
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func attempt(ctx context.Context, q execer, jobID int64, certname, profile, state, reason string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO benchmark_attempts (certname, profile, attempted_at, state, job_id, error)
		VALUES ($1, $2, now(), $3, NULLIF($4::bigint, 0), $5)
		ON CONFLICT (certname, profile) DO UPDATE SET attempted_at = EXCLUDED.attempted_at, state = EXCLUDED.state,
		    job_id = EXCLUDED.job_id, error = EXCLUDED.error`, certname, profile, state, jobID, reason)
	return err
}

// RecordFailure keeps why a node gave no result; earlier results stand.
func (s *Store) RecordFailure(ctx context.Context, jobID int64, certname, profile, reason string) error {
	if err := attempt(ctx, s.pool, jobID, certname, profile, "failed", reason); err != nil {
		return fmt.Errorf("save why a node was not scanned: %w", err)
	}
	return nil
}

// HasRules reports whether a content's texts for a profile are known.
func (s *Store) HasRules(ctx context.Context, digest, profile string) (bool, error) {
	var known bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM benchmark_rule_sets WHERE content_digest = $1 AND profile = $2)`,
		digest, profile).Scan(&known); err != nil {
		return false, fmt.Errorf("look up benchmark rules: %w", err)
	}
	return known, nil
}

// SaveRules keeps a content's texts for a profile, all or none of them.
func (s *Store) SaveRules(ctx context.Context, digest, profile string, rules []orchestrator.BenchmarkRule) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO benchmark_rule_sets (content_digest, profile) VALUES ($1, $2) ON CONFLICT DO NOTHING`, digest, profile)
		if err != nil || tag.RowsAffected() == 0 {
			return err // another instance has just stored them
		}
		seen := map[string]bool{}
		var rows [][]any
		for _, r := range rules {
			if r.ID == "" || seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			rows = append(rows, []any{digest, profile, r.ID, r.Title, severity(r.Severity), r.Description, r.Rationale})
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"benchmark_rules"},
			[]string{"content_digest", "profile", "rule", "title", "severity", "description", "rationale"}, pgx.CopyFromRows(rows))
		return err
	})
	if err != nil {
		return fmt.Errorf("save benchmark rules: %w", err)
	}
	return nil
}

// Automatic scans.

// NodeState is what is known of a node besides its results.
type NodeState struct {
	Certname  string
	Reason    string
	OS        string
	Expected  string
	Profiles  []orchestrator.BenchmarkProfile
	CheckedAt time.Time
}

func (n NodeState) has(profile string) bool {
	for _, p := range n.Profiles {
		if p.Name == profile {
			return true
		}
	}
	return false
}

// NodeStates returns what every node has said it can be scanned for.
func (s *Store) NodeStates(ctx context.Context) (map[string]NodeState, error) {
	rows, err := s.pool.Query(ctx, `SELECT certname, reason, os, expected, profiles, checked_at FROM benchmark_nodes`)
	list, err := collect(rows, err, "list what nodes can be scanned for", func(row pgx.CollectableRow) (NodeState, error) {
		var n NodeState
		var raw []byte
		if err := row.Scan(&n.Certname, &n.Reason, &n.OS, &n.Expected, &raw, &n.CheckedAt); err != nil {
			return n, err
		}
		return n, json.Unmarshal(raw, &n.Profiles)
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]NodeState, len(list))
	for _, n := range list {
		out[n.Certname] = n
	}
	return out, nil
}

// retryAfter is how long after a scan that failed, or was never heard of
// again, a node is tried again. It is never longer than an interval.
const retryAfter = 24 * time.Hour

// Claim takes up to limit of certnames that are due a scan for profile,
// the ones waiting longest first, and returns them. A node is due when its
// last scan is interval old. A node taken is not due for anyone else.
func (s *Store) Claim(ctx context.Context, profile string, certnames []string, interval time.Duration, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
		    SELECT n.certname FROM unnest($2::text[]) AS n (certname)
		      LEFT JOIN benchmark_attempts a ON a.certname = n.certname AND a.profile = $1
		     WHERE a.certname IS NULL OR a.attempted_at <= now() - (CASE a.state WHEN 'done' THEN $3::bigint ELSE $4::bigint END) * interval '1 second'
		     ORDER BY a.attempted_at NULLS FIRST, n.certname LIMIT $5)
		INSERT INTO benchmark_attempts AS a (certname, profile, attempted_at, state)
		SELECT certname, $1, now(), 'started' FROM due ORDER BY certname
		ON CONFLICT (certname, profile) DO UPDATE SET attempted_at = now(), state = 'started', job_id = NULL, error = ''
		 WHERE a.attempted_at <= now() - (CASE a.state WHEN 'done' THEN $3::bigint ELSE $4::bigint END) * interval '1 second'
		RETURNING a.certname`, profile, certnames, int64(interval/time.Second), int64(min(interval, retryAfter)/time.Second), limit)
	out, err := collect(rows, err, "choose nodes to scan", pgx.RowTo[string])
	sort.Strings(out)
	return out, err
}

// Release gives back nodes taken by Claim that were not scanned, so that
// the next pass tries them.
func (s *Store) Release(ctx context.Context, profile string, certnames ...string) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE benchmark_attempts a SET state = CASE WHEN r.certname IS NULL THEN 'failed' ELSE 'done' END,
		       attempted_at = COALESCE(r.scanned_at, '-infinity')
		  FROM unnest($2::text[]) AS n (certname) LEFT JOIN benchmark_results r ON r.certname = n.certname AND r.profile = $1
		 WHERE a.profile = $1 AND a.certname = n.certname AND a.state = 'started'`, profile, certnames); err != nil {
		return fmt.Errorf("give back nodes that were not scanned: %w", err)
	}
	return nil
}

// Expire removes the trend past KeepMonths, and what is known of nodes not
// heard of for as long.
func (s *Store) Expire(ctx context.Context, now time.Time) error {
	oldest := date(now).AddDate(0, -KeepMonths, 0)
	for _, sql := range []string{
		`DELETE FROM benchmark_scans WHERE scanned_at < $1`,
		`DELETE FROM benchmark_results WHERE scanned_at < $1`,
		`DELETE FROM benchmark_attempts WHERE attempted_at < $1 AND isfinite(attempted_at)`,
		`DELETE FROM benchmark_nodes WHERE checked_at < $1`,
		`DELETE FROM benchmark_rule_sets s WHERE stored_at < $1 AND NOT EXISTS (
		    SELECT 1 FROM benchmark_results r WHERE r.content_digest = s.content_digest AND r.profile = s.profile)`,
	} {
		if _, err := s.pool.Exec(ctx, sql, oldest); err != nil {
			return fmt.Errorf("remove old benchmark data: %w", err)
		}
	}
	return nil
}

// Reading.

// Result is a node's latest scan for a profile, without the outcomes.
type Result struct {
	Certname       string    `json:"certname"`
	Profile        string    `json:"profile"`
	JobID          int64     `json:"jobId,omitempty"`
	ScannedAt      time.Time `json:"scannedAt"`
	Scanner        string    `json:"scanner"`
	ContentFile    string    `json:"contentFile"`
	ContentVersion string    `json:"contentVersion"`
	Counts
	Score  *float64 `json:"score,omitempty"`
	Digest string   `json:"-"`
}

const selectResults = `SELECT certname, profile, COALESCE(job_id, 0), scanned_at, scanner, content_file, content_version, content_digest,
	passed, failed, errors, unknown, not_checked, not_applicable, other, score FROM benchmark_results`

func scanResult(row pgx.CollectableRow) (Result, error) {
	var r Result
	return r, row.Scan(&r.Certname, &r.Profile, &r.JobID, &r.ScannedAt, &r.Scanner, &r.ContentFile, &r.ContentVersion, &r.Digest,
		&r.Passed, &r.Failed, &r.Errors, &r.Unknown, &r.NotChecked, &r.NotApplicable, &r.Other, &r.Score)
}

// Results returns nodes' latest scans: for a profile, or for every one
// for "".
func (s *Store) Results(ctx context.Context, profile string, certnames []string) ([]Result, error) {
	rows, err := s.pool.Query(ctx, selectResults+` WHERE ($1 = '' OR profile = $1) AND certname = ANY($2) ORDER BY certname, profile`, profile, certnames)
	return collect(rows, err, "list benchmark results", scanResult)
}

// Attempt is the last time a node was tried for a profile.
type Attempt struct {
	Certname string
	Profile  string
	At       time.Time
	State    string
	Error    string
}

// Attempts returns nodes' last tries that gave no result, or are under
// way.
func (s *Store) Attempts(ctx context.Context, profile string, certnames []string) ([]Attempt, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT certname, profile, attempted_at, state, error FROM benchmark_attempts
		 WHERE ($1 = '' OR profile = $1) AND certname = ANY($2) AND state <> 'done' AND isfinite(attempted_at)`, profile, certnames)
	return collect(rows, err, "list benchmark attempts", func(row pgx.CollectableRow) (Attempt, error) {
		var a Attempt
		return a, row.Scan(&a.Certname, &a.Profile, &a.At, &a.State, &a.Error)
	})
}

// Failing returns which of certnames fail which of rules.
func (s *Store) Failing(ctx context.Context, profile string, certnames, rules []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(rules) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT certname, rule FROM benchmark_results, unnest(failed_rules) AS rule
		 WHERE profile = $1 AND certname = ANY($2) AND rule = ANY($3)`, profile, certnames, rules)
	pairs, err := collect(rows, err, "find failing nodes", func(row pgx.CollectableRow) ([2]string, error) {
		var p [2]string
		return p, row.Scan(&p[0], &p[1])
	})
	for _, p := range pairs {
		out[p[0]] = append(out[p[0]], p[1])
	}
	return out, err
}

// RuleCount is how many nodes fail a rule, or gave no answer for it.
type RuleCount struct {
	Rule   string
	Failed int
	Gaps   int
}

// RuleCounts returns the rules that did not pass somewhere in certnames.
func (s *Store) RuleCounts(ctx context.Context, profile string, certnames []string) ([]RuleCount, error) {
	rows, err := s.pool.Query(ctx, `
		WITH r AS (SELECT failed_rules, gaps FROM benchmark_results WHERE profile = $1 AND certname = ANY($2))
		SELECT rule, sum(f)::int, sum(g)::int FROM (
		    SELECT unnest(failed_rules) AS rule, 1 AS f, 0 AS g FROM r
		    UNION ALL SELECT jsonb_object_keys(gaps), 0, 1 FROM r) u
		 GROUP BY rule ORDER BY rule`, profile, certnames)
	return collect(rows, err, "count failing rules", func(row pgx.CollectableRow) (RuleCount, error) {
		var c RuleCount
		return c, row.Scan(&c.Rule, &c.Failed, &c.Gaps)
	})
}

// NodeOutcome is one node's outcome of a rule.
type NodeOutcome struct {
	Certname  string
	Outcome   string
	ScannedAt time.Time
}

// RuleOutcomes returns the nodes of certnames whose scan had the rule.
func (s *Store) RuleOutcomes(ctx context.Context, profile, rule string, certnames []string) ([]NodeOutcome, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT certname, outcomes ->> $2, scanned_at FROM benchmark_results
		 WHERE profile = $1 AND certname = ANY($3) AND outcomes ? $2 ORDER BY certname`, profile, rule, certnames)
	return collect(rows, err, "list a rule's nodes", func(row pgx.CollectableRow) (NodeOutcome, error) {
		var n NodeOutcome
		return n, row.Scan(&n.Certname, &n.Outcome, &n.ScannedAt)
	})
}

// EachOutcomes calls each with every scan of certnames for a profile and
// its outcomes, by node name.
func (s *Store) EachOutcomes(ctx context.Context, profile string, certnames []string, each func(certname string, outcomes map[string]string) error) error {
	rows, err := s.pool.Query(ctx, `SELECT certname, outcomes FROM benchmark_results WHERE profile = $1 AND certname = ANY($2) ORDER BY certname`, profile, certnames)
	if err != nil {
		return fmt.Errorf("read benchmark outcomes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var certname string
		var raw []byte
		if err := rows.Scan(&certname, &raw); err != nil {
			return fmt.Errorf("read benchmark outcomes: %w", err)
		}
		var outcomes map[string]string
		if err := json.Unmarshal(raw, &outcomes); err != nil {
			return fmt.Errorf("read benchmark outcomes: %w", err)
		}
		if err := each(certname, outcomes); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read benchmark outcomes: %w", err)
	}
	return nil
}

func scanRule(row pgx.CollectableRow) (orchestrator.BenchmarkRule, error) {
	var r orchestrator.BenchmarkRule
	return r, row.Scan(&r.ID, &r.Title, &r.Severity, &r.Description, &r.Rationale)
}

func byID(list []orchestrator.BenchmarkRule) map[string]orchestrator.BenchmarkRule {
	out := make(map[string]orchestrator.BenchmarkRule, len(list))
	for _, r := range list {
		out[r.ID] = r
	}
	return out
}

// Rules returns the titles and severities a content gives a profile's
// rules.
func (s *Store) Rules(ctx context.Context, digest, profile string) (map[string]orchestrator.BenchmarkRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rule, title, severity, '', '' FROM benchmark_rules WHERE content_digest = $1 AND profile = $2`, digest, profile)
	list, err := collect(rows, err, "list benchmark rules", scanRule)
	return byID(list), err
}

// ProfileRules is Rules over every content, the newest known winning.
func (s *Store) ProfileRules(ctx context.Context, profile string) (map[string]orchestrator.BenchmarkRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (r.rule) r.rule, r.title, r.severity, '', '' FROM benchmark_rules r
		  JOIN benchmark_rule_sets s USING (content_digest, profile)
		 WHERE r.profile = $1 ORDER BY r.rule, s.stored_at DESC`, profile)
	list, err := collect(rows, err, "list benchmark rules", scanRule)
	return byID(list), err
}

// Rule returns a rule with its texts, from the newest content the nodes in
// certnames were scanned with. ErrNotFound when there is none.
func (s *Store) Rule(ctx context.Context, profile, rule string, certnames []string) (orchestrator.BenchmarkRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.rule, r.title, r.severity, r.description, r.rationale FROM benchmark_rules r
		  JOIN benchmark_rule_sets s USING (content_digest, profile)
		 WHERE r.profile = $1 AND r.rule = $2
		   AND r.content_digest IN (SELECT content_digest FROM benchmark_results WHERE profile = $1 AND certname = ANY($3))
		 ORDER BY s.stored_at DESC LIMIT 1`, profile, rule, certnames)
	return one(rows, err, "get benchmark rule", scanRule)
}

// Scan is one scan in the trend.
type Scan struct {
	Certname string
	At       time.Time
	Version  string
	Digest   string
	Passed   int
	Failed   int
}

// EachScan calls each with the scans for a profile from a moment on,
// oldest first. nil certnames is every node.
func (s *Store) EachScan(ctx context.Context, profile string, from time.Time, certnames []string, each func(Scan)) error {
	rows, err := s.pool.Query(ctx, `
		SELECT certname, scanned_at, content_version, content_digest, passed, failed FROM benchmark_scans
		 WHERE profile = $1 AND scanned_at >= $2 AND ($3::text[] IS NULL OR certname = ANY($3)) ORDER BY scanned_at, certname`,
		profile, from, certnames)
	if err != nil {
		return fmt.Errorf("read the benchmark trend: %w", err)
	}
	var sc Scan
	_, err = pgx.ForEachRow(rows, []any{&sc.Certname, &sc.At, &sc.Version, &sc.Digest, &sc.Passed, &sc.Failed}, func() error {
		each(sc)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read the benchmark trend: %w", err)
	}
	return nil
}
