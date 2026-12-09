// Package agentpackage knows which Puppet agent package each node runs
// (puppet-agent or openvox-agent), holds the console-wide target
// openvox-agent version, and assesses the fleet against it. See
// openspec/specs/openvox-agent-management and design.md in
// add-openvox-agent-migration.
package agentpackage

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The packages a node's Puppet agent can come from.
const (
	PuppetAgent  = "puppet-agent"
	OpenvoxAgent = "openvox-agent"
)

// ReasonClientTooOld is recorded for a node whose agent client cannot
// report its Puppet agent package.
const ReasonClientTooOld = "its agent client must be upgraded before it can report its Puppet agent package"

// Report is the Puppet agent package a node last reported. Package is
// empty when it is unknown, and Reason then says why.
type Report struct {
	Certname   string    `json:"certname"`
	Package    string    `json:"package,omitempty"`
	Version    string    `json:"version,omitempty"`
	Collection int       `json:"collection,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	ReportedAt time.Time `json:"reportedAt"`
}

// Target is the openvox-agent version the fleet should run. An empty
// Version is the latest the collection's repository offers.
type Target struct {
	Collection int       `json:"collection"`
	Version    string    `json:"version,omitempty"`
	UpdatedBy  string    `json:"updatedBy,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt,omitzero"`
}

var exactVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// ErrInvalidTarget is a target the console refuses to store.
var ErrInvalidTarget = errors.New("invalid target")

// Validate checks t the way the spec says: an exact MAJOR.MINOR.PATCH
// version, or none for "latest", in collection 7 or 8.
func (t Target) Validate() error {
	if t.Collection != 7 && t.Collection != 8 {
		return fmt.Errorf("%w: the collection must be 7 or 8", ErrInvalidTarget)
	}
	if t.Version == "" {
		return nil
	}
	if !exactVersion.MatchString(t.Version) {
		return fmt.Errorf("%w: %q is not a version of the form MAJOR.MINOR.PATCH, such as 8.24.1", ErrInvalidTarget, t.Version)
	}
	if CollectionOf(t.Version) != t.Collection {
		return fmt.Errorf("%w: openvox-agent %s is not in collection %d", ErrInvalidTarget, t.Version, t.Collection)
	}
	return nil
}

// CollectionOf is a version's release collection: its major number, or
// 0 when it has none.
func CollectionOf(version string) int {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// Label is the target as a person reads it: "8.24.1", or "latest in
// collection 8".
func (t Target) Label() string {
	if t.Version != "" {
		return t.Version
	}
	return "latest in collection " + strconv.Itoa(t.Collection)
}

// Store keeps the reports and the target. *PgStore is the real one.
type Store interface {
	RecordReport(ctx context.Context, r Report) error
	Reports(ctx context.Context) ([]Report, error)
	Report(ctx context.Context, certname string) (*Report, error)
	Target(ctx context.Context) (*Target, error)
	SetTarget(ctx context.Context, t Target) error
}

// PgStore is Store on Postgres.
type PgStore struct {
	pool *pgxpool.Pool
}

// NewStore builds a PgStore.
func NewStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// RecordReport stores what a node reported, replacing the previous one.
func (s *PgStore) RecordReport(ctx context.Context, r Report) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO node_puppet_agents (certname, package, version, collection, reason, reported_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (certname) DO UPDATE SET
			package = EXCLUDED.package, version = EXCLUDED.version, collection = EXCLUDED.collection,
			reason = EXCLUDED.reason, reported_at = EXCLUDED.reported_at`,
		r.Certname, r.Package, r.Version, r.Collection, r.Reason)
	return err
}

const reportColumns = `certname, package, version, collection, reason, reported_at`

func scanReport(row pgx.Row) (Report, error) {
	var r Report
	err := row.Scan(&r.Certname, &r.Package, &r.Version, &r.Collection, &r.Reason, &r.ReportedAt)
	return r, err
}

// Reports returns every node's report, by certname.
func (s *PgStore) Reports(ctx context.Context) ([]Report, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+reportColumns+` FROM node_puppet_agents ORDER BY certname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Report
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Report returns one node's report, or nil when it has none.
func (s *PgStore) Report(ctx context.Context, certname string) (*Report, error) {
	r, err := scanReport(s.pool.QueryRow(ctx, `SELECT `+reportColumns+` FROM node_puppet_agents WHERE certname = $1`, certname))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Target returns the target, or nil when none has been set.
func (s *PgStore) Target(ctx context.Context) (*Target, error) {
	var t Target
	err := s.pool.QueryRow(ctx, `SELECT collection, version, updated_by, updated_at FROM puppet_agent_target`).
		Scan(&t.Collection, &t.Version, &t.UpdatedBy, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// SetTarget stores t, which must be valid.
func (s *PgStore) SetTarget(ctx context.Context, t Target) error {
	if err := t.Validate(); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO puppet_agent_target (id, collection, version, updated_by, updated_at)
		VALUES (TRUE, $1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE SET collection = EXCLUDED.collection, version = EXCLUDED.version,
			updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		t.Collection, t.Version, t.UpdatedBy)
	return err
}
