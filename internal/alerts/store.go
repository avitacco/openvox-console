package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/sealer"
)

// Groups answers which nodes are in any of the node groups ids, or that
// every node is.
type Groups func(ctx context.Context, ids []int64) (everyNode bool, certnames []string, err error)

// Store keeps rules, destinations, alerts and deliveries.
type Store struct {
	pool   *pgxpool.Pool
	types  []Type
	sealer *sealer.Sealer // nil when CONSOLE_SECRETS_KEY_FILE is unset
	groups Groups
	deps   Deps
	now    func() time.Time
}

// NewStore builds a Store. s may be nil: destinations that need no
// credential still work.
func NewStore(pool *pgxpool.Pool, types []Type, s *sealer.Sealer, groups Groups, deps Deps) *Store {
	deps.ConsoleURL = strings.TrimSuffix(deps.ConsoleURL, "/")
	return &Store{pool: pool, types: types, sealer: s, groups: groups, deps: deps, now: time.Now}
}

// --- destinations ---

// Destination is a destination as the API shows it: never with credential
// values.
type Destination struct {
	ID           string    `json:"id"`
	Type         string    `json:"type"`
	Name         string    `json:"name"`
	Enabled      bool      `json:"enabled"`
	Config       Config    `json:"config"`
	SecretFields []string  `json:"credentialsSet"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`

	sealed []byte
}

// DestinationInput creates or updates a destination. In an update, a nil
// field is left alone, Config replaces the settings, and Secrets replaces
// only the credentials it names; an empty one is removed.
type DestinationInput struct {
	Type    *string `json:"type"`
	Name    *string `json:"name"`
	Enabled *bool   `json:"enabled"`
	Config  Config  `json:"config"`
	Secrets Secrets `json:"credentials"`
}

const destinationColumns = `id::text, type, name, enabled, config, secret_fields, created_at, updated_at, secrets`

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func scanDestination(row pgx.CollectableRow) (Destination, error) {
	var d Destination
	err := row.Scan(&d.ID, &d.Type, &d.Name, &d.Enabled, &d.Config, &d.SecretFields, &d.CreatedAt, &d.UpdatedAt, &d.sealed)
	if d.Config == nil {
		d.Config = Config{}
	}
	return d, err
}

func queryDestinations(ctx context.Context, q queryer, where string, args ...any) ([]Destination, error) {
	rows, err := q.Query(ctx, `SELECT `+destinationColumns+` FROM alert_destinations d `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("load destinations: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanDestination)
	if err != nil {
		return nil, fmt.Errorf("load destinations: %w", err)
	}
	return out, nil
}

// Destinations lists every destination by name.
func (s *Store) Destinations(ctx context.Context) ([]Destination, error) {
	return queryDestinations(ctx, s.pool, `ORDER BY name`)
}

// Destination returns one destination.
func (s *Store) Destination(ctx context.Context, id string) (Destination, error) {
	return getDestination(ctx, s.pool, id, "")
}

func getDestination(ctx context.Context, q queryer, id, lock string) (Destination, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Destination{}, ErrNotFound
	}
	found, err := queryDestinations(ctx, q, `WHERE id = $1 `+lock, id)
	if err != nil {
		return Destination{}, err
	}
	if len(found) == 0 {
		return Destination{}, ErrNotFound
	}
	return found[0], nil
}

// resolve applies in to d (zero for a new one) and returns the result with
// its credentials decrypted, validated.
func (s *Store) resolve(d Destination, in DestinationInput) (Destination, Secrets, error) {
	if in.Type != nil {
		if d.ID != "" && *in.Type != d.Type {
			return d, nil, &ValidationError{Fields: map[string]string{"type": "cannot be changed"}}
		}
		d.Type = *in.Type
	}
	typ, ok := lookupType(s.types, d.Type)
	if !ok {
		return d, nil, &ValidationError{Fields: map[string]string{"type": fmt.Sprintf("unsupported destination type %q", d.Type)}}
	}
	if in.Name != nil {
		d.Name = strings.TrimSpace(*in.Name)
	}
	if in.Enabled != nil {
		d.Enabled = *in.Enabled
	}
	config := d.Config
	if in.Config != nil || d.ID == "" {
		config = in.Config
	}
	problems := map[string]string{}
	if d.Name == "" {
		problems["name"] = "is required"
	}
	for name := range config {
		if f, ok := typ.field(name); !ok || f.Secret {
			problems[name] = "is not a setting of this destination type"
		}
	}
	for name := range in.Secrets {
		if f, ok := typ.field(name); !ok || !f.Secret {
			problems[name] = "is not a credential of this destination type"
		}
	}
	before := d.Config
	d.Config = typ.withDefaults(config)

	secrets := Secrets{}
	if len(d.sealed) > 0 {
		var err error
		if secrets, err = s.open(d.ID, d.sealed); err != nil {
			return d, nil, err
		}
	}
	// A saved credential must not follow the destination to another server:
	// that would show it to whoever runs that one.
	if typ.CredentialsFor != "" && d.ID != "" && before[typ.CredentialsFor] != d.Config[typ.CredentialsFor] {
		for name := range secrets {
			if _, again := in.Secrets[name]; !again {
				problems[name] = "enter it again, because the server changed"
			}
		}
	}
	for name, value := range in.Secrets {
		if value == "" {
			delete(secrets, name)
		} else {
			secrets[name] = value
		}
	}
	for _, f := range typ.Fields {
		if problems[f.Name] != "" {
			continue
		}
		value := d.Config[f.Name]
		if f.Secret {
			value = secrets[f.Name]
		}
		switch {
		case value == "" && f.Required:
			problems[f.Name] = "is required"
		case value == "":
		case len(f.Options) > 0 && !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == value }):
			problems[f.Name] = "is not one of the choices"
		case f.Validate != nil:
			if err := f.Validate(value); err != nil {
				problems[f.Name] = err.Error()
			}
		}
	}
	if typ.Check != nil && len(problems) == 0 {
		for name, problem := range typ.Check(d.Config, func(n string) bool { return secrets[n] != "" }) {
			problems[name] = problem
		}
	}
	if len(problems) > 0 {
		return d, nil, &ValidationError{Fields: problems}
	}
	d.SecretFields = []string{}
	for name := range secrets {
		d.SecretFields = append(d.SecretFields, name)
	}
	sort.Strings(d.SecretFields)
	return d, secrets, nil
}

// CreateDestination validates and stores a destination.
func (s *Store) CreateDestination(ctx context.Context, in DestinationInput) (Destination, error) {
	d, secrets, err := s.resolve(Destination{Enabled: true}, in)
	if err != nil {
		return Destination{}, err
	}
	d.ID = uuid.NewString()
	sealed, err := s.seal(d.ID, secrets)
	if err != nil {
		return Destination{}, err
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO alert_destinations (id, type, name, enabled, config, secrets, secret_fields) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		d.ID, d.Type, d.Name, d.Enabled, map[string]string(d.Config), sealed, d.SecretFields); err != nil {
		return Destination{}, writeFailed("destination", err)
	}
	return s.Destination(ctx, d.ID)
}

// UpdateDestination changes a destination, returning it as it was too.
// Messages still waiting follow the new settings; disabling drops them.
func (s *Store) UpdateDestination(ctx context.Context, id string, in DestinationInput) (before, after Destination, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if before, err = getDestination(ctx, tx, id, "FOR UPDATE"); err != nil {
			return err
		}
		d, secrets, err := s.resolve(before, in)
		if err != nil {
			return err
		}
		sealed := before.sealed
		if len(in.Secrets) > 0 {
			if sealed, err = s.seal(id, secrets); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE alert_destinations SET name = $2, enabled = $3, config = $4, secrets = $5, secret_fields = $6, updated_at = now() WHERE id = $1`,
			id, d.Name, d.Enabled, map[string]string(d.Config), sealed, d.SecretFields); err != nil {
			return writeFailed("destination", err)
		}
		if !d.Enabled {
			_, err = tx.Exec(ctx, `UPDATE alert_deliveries SET status = 'dropped', finished_at = $2, last_error = 'the destination was turned off'
				WHERE destination_id = $1 AND status = 'pending'`, id, s.now())
			return err
		}
		typ, _ := lookupType(s.types, d.Type)
		_, err = tx.Exec(ctx, `UPDATE alert_deliveries SET next_attempt_at = $2 WHERE destination_id = $1 AND status = 'pending'`,
			id, typ.holdUntil(d.Config, s.now()))
		return err
	})
	if err != nil {
		return Destination{}, Destination{}, err
	}
	after, err = s.Destination(ctx, id)
	return before, after, err
}

// DeleteDestination deletes a destination no rule uses.
func (s *Store) DeleteDestination(ctx context.Context, id string) (Destination, error) {
	d, err := s.Destination(ctx, id)
	if err != nil {
		return Destination{}, err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM alert_destinations WHERE id = $1`, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		rows, err := s.pool.Query(ctx, `SELECT r.name FROM alert_rules r JOIN alert_rule_destinations rd ON rd.rule_id = r.id
			WHERE rd.destination_id = $1 ORDER BY r.name`, id)
		if err != nil {
			return Destination{}, fmt.Errorf("find the rules using a destination: %w", err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return Destination{}, fmt.Errorf("find the rules using a destination: %w", err)
		}
		return Destination{}, &InUseError{Rules: names}
	}
	if err != nil {
		return Destination{}, fmt.Errorf("delete destination: %w", err)
	}
	return d, nil
}

// sender builds the Sender of a stored destination.
func (s *Store) sender(d Destination) (Sender, error) {
	typ, ok := lookupType(s.types, d.Type)
	if !ok {
		return nil, fmt.Errorf("destination type %q is not supported by this console", d.Type)
	}
	secrets := Secrets{}
	if len(d.sealed) > 0 {
		var err error
		if secrets, err = s.open(d.ID, d.sealed); err != nil {
			return nil, err
		}
	}
	return typ.New(d.Config, secrets, s.deps)
}

// Test sends a test message to a destination as it would be with in
// applied: a stored one when id is given, else one not saved.
func (s *Store) Test(ctx context.Context, id string, in DestinationInput) error {
	d := Destination{Enabled: true}
	if id != "" {
		var err error
		if d, err = s.Destination(ctx, id); err != nil {
			return err
		}
	}
	d, secrets, err := s.resolve(d, in)
	if err != nil {
		return err
	}
	typ, _ := lookupType(s.types, d.Type)
	sender, err := typ.New(d.Config, secrets, s.deps)
	if err != nil {
		return err
	}
	event := uuid.NewString()
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return sender.Send(ctx, Message{Version: MessageVersion, ID: event, Type: TypeTest, OccurredAt: s.now().UTC(),
		URL: s.deps.ConsoleURL, IncidentKey: "openvox-console/test/" + event})
}

func (s *Store) seal(id string, secrets Secrets) ([]byte, error) {
	if len(secrets) == 0 {
		return nil, nil
	}
	if s.sealer == nil {
		return nil, ErrSecretsKeyRequired
	}
	plaintext, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	return s.sealer.Seal(plaintext, []byte("alert-destination/"+id))
}

func (s *Store) open(id string, sealed []byte) (Secrets, error) {
	if s.sealer == nil {
		return nil, ErrSecretsKeyRequired
	}
	plaintext, err := s.sealer.Open(sealed, []byte("alert-destination/"+id))
	if err != nil {
		return nil, fmt.Errorf("the stored credentials cannot be decrypted with the configured CONSOLE_SECRETS_KEY_FILE: %w", err)
	}
	var secrets Secrets
	if err := json.Unmarshal(plaintext, &secrets); err != nil {
		return nil, errors.New("the stored credentials cannot be read")
	}
	return secrets, nil
}

func writeFailed(what string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateName
	}
	return fmt.Errorf("write %s: %w", what, err)
}

// --- rules ---

// Rule says which vulnerabilities to tell which destinations about.
type Rule struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Enabled            bool      `json:"enabled"`
	MinSeverity        string    `json:"minSeverity"`
	RequireFix         bool      `json:"requireFix"`
	NodeGroups         []int64   `json:"nodeGroups"`
	ReportSyncFailures bool      `json:"reportSyncFailures"`
	Destinations       []string  `json:"destinations"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`

	needsBaseline bool
}

// RuleInput creates or updates a rule; a nil field is left alone, or takes
// its default in a new rule.
type RuleInput struct {
	Name               *string   `json:"name"`
	Enabled            *bool     `json:"enabled"`
	MinSeverity        *string   `json:"minSeverity"`
	RequireFix         *bool     `json:"requireFix"`
	NodeGroups         *[]int64  `json:"nodeGroups"`
	ReportSyncFailures *bool     `json:"reportSyncFailures"`
	Destinations       *[]string `json:"destinations"`
}

func queryRules(ctx context.Context, q queryer, where string, args ...any) ([]Rule, error) {
	rows, err := q.Query(ctx, `SELECT r.id::text, r.name, r.enabled, r.min_severity, r.require_fix, r.node_groups, r.report_sync_failures,
		ARRAY(SELECT destination_id::text FROM alert_rule_destinations rd WHERE rd.rule_id = r.id ORDER BY 1),
		r.created_at, r.updated_at, r.needs_baseline FROM alert_rules r `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("load alert rules: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Rule, error) {
		var r Rule
		err := row.Scan(&r.ID, &r.Name, &r.Enabled, &r.MinSeverity, &r.RequireFix, &r.NodeGroups, &r.ReportSyncFailures,
			&r.Destinations, &r.CreatedAt, &r.UpdatedAt, &r.needsBaseline)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("load alert rules: %w", err)
	}
	return out, nil
}

func getRule(ctx context.Context, q queryer, id, lock string) (Rule, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Rule{}, ErrNotFound
	}
	found, err := queryRules(ctx, q, `WHERE r.id = $1 `+lock, id)
	if err != nil {
		return Rule{}, err
	}
	if len(found) == 0 {
		return Rule{}, ErrNotFound
	}
	return found[0], nil
}

// Rules lists every rule by name.
func (s *Store) Rules(ctx context.Context) ([]Rule, error) {
	return queryRules(ctx, s.pool, `ORDER BY r.name`)
}

// Rule returns one rule.
func (s *Store) Rule(ctx context.Context, id string) (Rule, error) {
	return getRule(ctx, s.pool, id, "")
}

func newRule() Rule {
	return Rule{Enabled: true, MinSeverity: "critical", RequireFix: true, NodeGroups: []int64{}, ReportSyncFailures: true, Destinations: []string{}}
}

func (in RuleInput) apply(r Rule) Rule {
	if in.Name != nil {
		r.Name = strings.TrimSpace(*in.Name)
	}
	if in.Enabled != nil {
		r.Enabled = *in.Enabled
	}
	if in.MinSeverity != nil {
		r.MinSeverity = *in.MinSeverity
	}
	if in.RequireFix != nil {
		r.RequireFix = *in.RequireFix
	}
	if in.NodeGroups != nil {
		r.NodeGroups = slices.Compact(slices.Sorted(slices.Values(*in.NodeGroups)))
	}
	if in.ReportSyncFailures != nil {
		r.ReportSyncFailures = *in.ReportSyncFailures
	}
	if in.Destinations != nil {
		r.Destinations = slices.Compact(slices.Sorted(slices.Values(*in.Destinations)))
	}
	if r.NodeGroups == nil {
		r.NodeGroups = []int64{}
	}
	return r
}

func (r Rule) criteriaProblems() map[string]string {
	problems := map[string]string{}
	if !slices.Contains(severities, r.MinSeverity) {
		problems["minSeverity"] = "must be critical, high, medium, low or unknown"
	}
	return problems
}

func (s *Store) validateRule(ctx context.Context, q queryer, r Rule) error {
	problems := r.criteriaProblems()
	if r.Name == "" {
		problems["name"] = "is required"
	}
	if len(r.Destinations) == 0 {
		problems["destinations"] = "at least one is required"
	} else {
		known := 0
		for _, id := range r.Destinations {
			if _, err := uuid.Parse(id); err != nil {
				problems["destinations"] = "one of them does not exist"
			}
		}
		if problems["destinations"] == "" {
			found, err := queryDestinations(ctx, q, `WHERE id = ANY($1::uuid[])`, r.Destinations)
			if err != nil {
				return err
			}
			if known = len(found); known != len(r.Destinations) {
				problems["destinations"] = "one of them does not exist"
			}
		}
	}
	if len(problems) > 0 {
		return &ValidationError{Fields: problems}
	}
	return nil
}

func writeRuleDestinations(ctx context.Context, tx pgx.Tx, r Rule) error {
	if _, err := tx.Exec(ctx, `DELETE FROM alert_rule_destinations WHERE rule_id = $1`, r.ID); err != nil {
		return fmt.Errorf("write alert rule: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO alert_rule_destinations (rule_id, destination_id) SELECT $1, unnest($2::uuid[])`, r.ID, r.Destinations); err != nil {
		return fmt.Errorf("write alert rule: %w", err)
	}
	return nil
}

// CreateRule validates and stores a rule. What it matches already is
// reported by the next comparison.
func (s *Store) CreateRule(ctx context.Context, in RuleInput) (Rule, error) {
	r := in.apply(newRule())
	r.ID = uuid.NewString()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.validateRule(ctx, tx, r); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO alert_rules (id, name, enabled, min_severity, require_fix, node_groups, report_sync_failures) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			r.ID, r.Name, r.Enabled, r.MinSeverity, r.RequireFix, r.NodeGroups, r.ReportSyncFailures); err != nil {
			return writeFailed("alert rule", err)
		}
		return writeRuleDestinations(ctx, tx, r)
	})
	if err != nil {
		return Rule{}, err
	}
	return s.Rule(ctx, r.ID)
}

// UpdateRule changes a rule, returning it as it was too.
func (s *Store) UpdateRule(ctx context.Context, id string, in RuleInput) (before, after Rule, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if before, err = getRule(ctx, tx, id, "FOR UPDATE"); err != nil {
			return err
		}
		r := in.apply(before)
		if err := s.validateRule(ctx, tx, r); err != nil {
			return err
		}
		// Only what makes it match differently: a finding that opened
		// since the last comparison must not vanish into a summary because
		// somebody renamed the rule.
		baseline := before.needsBaseline || !before.Enabled && r.Enabled || rank(r.MinSeverity) < rank(before.MinSeverity) ||
			before.RequireFix && !r.RequireFix || !slices.Equal(before.NodeGroups, r.NodeGroups)
		if _, err := tx.Exec(ctx,
			`UPDATE alert_rules SET name = $2, enabled = $3, min_severity = $4, require_fix = $5, node_groups = $6,
			 report_sync_failures = $7, needs_baseline = $8, updated_at = now() WHERE id = $1`,
			id, r.Name, r.Enabled, r.MinSeverity, r.RequireFix, r.NodeGroups, r.ReportSyncFailures, baseline); err != nil {
			return writeFailed("alert rule", err)
		}
		// A destination taken off the rule is told that its alerts are
		// over: it would never hear of their end.
		var removed []string
		for _, d := range before.Destinations {
			if !slices.Contains(r.Destinations, d) {
				removed = append(removed, d)
			}
		}
		if len(removed) > 0 {
			c, err := s.newChange(ctx, tx, r)
			if err != nil {
				return err
			}
			if err := c.leave(ctx, removed); err != nil {
				return err
			}
		}
		return writeRuleDestinations(ctx, tx, r)
	})
	if err != nil {
		return Rule{}, Rule{}, err
	}
	after, err = s.Rule(ctx, id)
	return before, after, err
}

// DeleteRule ends a rule's alerts and deletes it.
func (s *Store) DeleteRule(ctx context.Context, id string) (r Rule, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if r, err = getRule(ctx, tx, id, "FOR UPDATE"); err != nil {
			return err
		}
		c, err := s.newChange(ctx, tx, r)
		if err != nil {
			return err
		}
		if err := c.endAll(ctx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, id)
		return err
	})
	return r, err
}
