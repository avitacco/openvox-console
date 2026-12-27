package alerts

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// manyAlerts is how many changes of one sort a destination is told of
	// one by one. More become one message.
	manyAlerts = 20
	// named is how many nodes, or alerts, a message names.
	named = 10
	// syncSilence is the least time without a successful sync before a
	// provider is reported.
	syncSilence = 24 * time.Hour
)

// severityRank is a severity column's rank in SQL.
func severityRank(column string) string {
	return `array_position(ARRAY['unknown', 'low', 'medium', 'high', 'critical'], ` + column + `)`
}

type alert struct {
	ID            string
	Kind          string
	Subject       string
	SubjectName   string
	State         string
	Severity      string
	FixAvailable  bool
	AffectedNodes int
	ScopeNodes    []string
	UnknownNodes  []string
	Baseline      bool
	GroupID       *string
	Told          []string
	StartedAt     time.Time

	endReason        string
	previousSeverity string
	nodes            []string
	provider         *ProviderHealth
}

// match is a vulnerability that matches a rule now.
type match struct {
	VulnID       string
	Severity     string
	FixAvailable bool
	Affected     int
	Nodes        []string // at most ten, for a message
	AllNodes     []string // only for a rule with node groups
}

// scope is the nodes a rule covers; nil is every node.
func (s *Store) scope(ctx context.Context, r Rule) ([]string, error) {
	if len(r.NodeGroups) == 0 {
		return nil, nil
	}
	every, certnames, err := s.groups(ctx, r.NodeGroups)
	if err != nil {
		return nil, fmt.Errorf("find the nodes of rule %q: %w", r.Name, err)
	}
	if every {
		return nil, nil
	}
	if certnames == nil {
		certnames = []string{}
	}
	return certnames, nil
}

const matchWhere = ` f.status = 'open' AND f.severity = ANY($1) AND (NOT $2 OR f.fix_available) AND ($3::text[] IS NULL OR f.certname = ANY($3))`

func matchArgs(r Rule, scope []string) []any {
	return []any{severities[rank(r.MinSeverity):], r.RequireFix, scope}
}

func matches(ctx context.Context, q queryer, r Rule, scope []string) ([]match, error) {
	all := `NULL::text[]`
	if scope != nil {
		all = `array_agg(f.certname ORDER BY f.certname)`
	}
	rows, err := q.Query(ctx,
		`SELECT f.vuln_id, (ARRAY['unknown', 'low', 'medium', 'high', 'critical'])[max(`+severityRank("f.severity")+`)],
		        bool_or(f.fix_available), count(*), (array_agg(f.certname ORDER BY f.certname))[1:10], `+all+`
		 FROM vulnerability_findings f WHERE`+matchWhere+` GROUP BY f.vuln_id ORDER BY f.vuln_id`, matchArgs(r, scope)...)
	if err != nil {
		return nil, fmt.Errorf("match vulnerabilities: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[match])
	if err != nil {
		return nil, fmt.Errorf("match vulnerabilities: %w", err)
	}
	return out, nil
}

// Preview counts the vulnerabilities a rule would match now, by severity.
type Preview struct {
	Total      int            `json:"total"`
	BySeverity map[string]int `json:"bySeverity"`
}

// Preview says what in, applied to the rule id or to a new one, matches.
func (s *Store) Preview(ctx context.Context, id string, in RuleInput) (Preview, error) {
	r := newRule()
	if id != "" {
		var err error
		if r, err = s.Rule(ctx, id); err != nil {
			return Preview{}, err
		}
	}
	r = in.apply(r)
	if problems := r.criteriaProblems(); len(problems) > 0 {
		return Preview{}, &ValidationError{Fields: problems}
	}
	return s.count(ctx, r)
}

func (s *Store) count(ctx context.Context, r Rule) (Preview, error) {
	scope, err := s.scope(ctx, r)
	if err != nil {
		return Preview{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT severity, count(*) FROM (
		   SELECT (ARRAY['unknown', 'low', 'medium', 'high', 'critical'])[max(`+severityRank("f.severity")+`)] AS severity
		   FROM vulnerability_findings f WHERE`+matchWhere+` GROUP BY f.vuln_id) v GROUP BY severity`, matchArgs(r, scope)...)
	if err != nil {
		return Preview{}, fmt.Errorf("count matching vulnerabilities: %w", err)
	}
	p := Preview{BySeverity: map[string]int{}}
	var severity string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&severity, &n}, func() error {
		p.BySeverity[severity] = n
		p.Total += n
		return nil
	}); err != nil {
		return Preview{}, fmt.Errorf("count matching vulnerabilities: %w", err)
	}
	return p, nil
}

// Compare brings every rule's alerts in line with what matches now, and
// queues what its destinations are to be told. A rule that cannot be
// compared, because its node groups cannot be read, keeps its alerts.
func (s *Store) Compare(ctx context.Context) error {
	// Taken before reading, so that whatever changes meanwhile is newer.
	var started time.Time
	if err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&started); err != nil {
		return fmt.Errorf("compare alert rules: %w", err)
	}
	rules, err := s.Rules(ctx)
	if err != nil {
		return err
	}
	var problems []error
	for _, r := range rules {
		if err := s.compareRule(ctx, r); err != nil && !errors.Is(err, ErrNotFound) {
			problems = append(problems, fmt.Errorf("rule %q: %w", r.Name, err))
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE alert_state SET compared_at = $1`, started); err != nil {
		problems = append(problems, fmt.Errorf("compare alert rules: %w", err))
	}
	return errors.Join(problems...)
}

// compareDue reports whether something changed since the last comparison,
// or enough time passed for a change nothing announces.
func (s *Store) compareDue(ctx context.Context) (bool, error) {
	var due bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM alert_rules) AND (
		c.compared_at IS NULL OR c.compared_at < now() - $1::interval
		OR EXISTS (SELECT 1 FROM alert_rules WHERE updated_at >= c.compared_at)
		OR EXISTS (SELECT 1 FROM vulnerability_providers WHERE updated_at >= c.compared_at)
		OR EXISTS (SELECT 1 FROM vulnerability_provider_status WHERE last_success_at >= c.compared_at))
		FROM alert_state c`, compareInterval).Scan(&due)
	if err != nil {
		return false, fmt.Errorf("check whether alert rules need comparing: %w", err)
	}
	return due, nil
}

func (s *Store) compareRule(ctx context.Context, seen Rule) error {
	scope, err := s.scope(ctx, seen)
	if err != nil {
		return err
	}
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		r, err := getRule(ctx, tx, seen.ID, "FOR UPDATE")
		if err != nil {
			return err
		}
		if !slices.Equal(r.NodeGroups, seen.NodeGroups) {
			return nil // edited since; updated_at makes the next comparison due
		}
		c, err := s.newChange(ctx, tx, r)
		if err != nil {
			return err
		}
		if !r.Enabled {
			return c.endAll(ctx)
		}
		if err := c.compareVulnerabilities(ctx, scope); err != nil {
			return err
		}
		if err := c.compareProviders(ctx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE alert_rules SET needs_baseline = false WHERE id = $1 AND needs_baseline`, r.ID)
		return err
	})
}

// change is one transaction's changes to one rule's alerts.
type change struct {
	*Store
	tx           pgx.Tx
	rule         Rule
	open         []*alert
	destinations map[string]Destination // enabled ones, any rule's
	consoleID    string
	at           time.Time
}

func (s *Store) newChange(ctx context.Context, tx pgx.Tx, r Rule) (*change, error) {
	c := &change{Store: s, tx: tx, rule: r, at: s.now().UTC(), destinations: map[string]Destination{}}
	if err := tx.QueryRow(ctx, `SELECT console_id::text FROM alert_state`).Scan(&c.consoleID); err != nil {
		return nil, fmt.Errorf("load alert state: %w", err)
	}
	dests, err := queryDestinations(ctx, tx, `WHERE enabled`)
	if err != nil {
		return nil, err
	}
	for _, d := range dests {
		c.destinations[d.ID] = d
	}
	rows, err := tx.Query(ctx, `SELECT id::text, kind, subject, subject_name, state, severity, fix_available, affected_nodes, scope_nodes,
		unknown_nodes, baseline, group_id::text, told::text[], started_at FROM alerts WHERE rule_id = $1 AND state <> 'ended' ORDER BY subject`, r.ID)
	if err != nil {
		return nil, fmt.Errorf("load alerts: %w", err)
	}
	c.open, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (*alert, error) {
		a := &alert{}
		err := row.Scan(&a.ID, &a.Kind, &a.Subject, &a.SubjectName, &a.State, &a.Severity, &a.FixAvailable, &a.AffectedNodes, &a.ScopeNodes,
			&a.UnknownNodes, &a.Baseline, &a.GroupID, &a.Told, &a.StartedAt)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("load alerts: %w", err)
	}
	return c, nil
}

func (c *change) ofKind(kind string) []*alert {
	var out []*alert
	for _, a := range c.open {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

func (c *change) compareVulnerabilities(ctx context.Context, scope []string) error {
	found, err := matches(ctx, c.tx, c.rule, scope)
	if err != nil {
		return err
	}
	open := map[string]*alert{}
	for _, a := range c.ofKind(KindVulnerability) {
		open[a.Subject] = a
	}
	if err := c.updateUnknown(ctx, open); err != nil {
		return err
	}

	var started, rose, unconfirmed, gone, ended []*alert
	matched := map[string]bool{}
	for _, m := range found {
		matched[m.VulnID] = true
		a := open[m.VulnID]
		if a == nil {
			started = append(started, &alert{ID: uuid.NewString(), Kind: KindVulnerability, Subject: m.VulnID, SubjectName: m.VulnID,
				State: StateActive, Severity: m.Severity, FixAvailable: m.FixAvailable, AffectedNodes: m.Affected, ScopeNodes: m.AllNodes,
				UnknownNodes: []string{}, StartedAt: c.at, nodes: m.Nodes})
			continue
		}
		before := *a
		a.State, a.Severity, a.FixAvailable, a.AffectedNodes, a.ScopeNodes, a.nodes = StateActive, m.Severity, m.FixAvailable, m.Affected, m.AllNodes, m.Nodes
		if rank(m.Severity) > rank(before.Severity) {
			a.previousSeverity = before.Severity
			rose = append(rose, a)
		}
		if before.State != a.State || before.Severity != a.Severity || before.FixAvailable != a.FixAvailable ||
			before.AffectedNodes != a.AffectedNodes || !slices.Equal(before.ScopeNodes, a.ScopeNodes) {
			if err := c.save(ctx, a); err != nil {
				return err
			}
		}
	}
	for _, a := range c.ofKind(KindVulnerability) {
		switch {
		case matched[a.Subject]:
		case len(a.UnknownNodes) == 0:
			gone = append(gone, a)
		case a.State == StateActive:
			a.State, a.AffectedNodes = StateUnconfirmed, 0
			a.nodes = a.UnknownNodes[:min(named, len(a.UnknownNodes))]
			unconfirmed = append(unconfirmed, a)
			if err := c.save(ctx, a); err != nil {
				return err
			}
		}
	}
	if err := c.explain(ctx, gone); err != nil {
		return err
	}
	for _, a := range gone {
		if err := c.end(ctx, a, a.endReason); err != nil {
			return err
		}
		ended = append(ended, a)
	}
	if err := c.start(ctx, started); err != nil {
		return err
	}
	if err := c.tell(ctx, TypeChanged, TypeManyChanged, rose); err != nil {
		return err
	}
	if err := c.tell(ctx, TypeUnconfirmed, TypeManyUnconfirmed, unconfirmed); err != nil {
		return err
	}
	return c.tell(ctx, TypeEnded, TypeManyEnded, ended)
}

// updateUnknown brings each alert's unknown nodes up to date. A node joins
// them when its finding closes unexplained, and leaves them once it has
// the vulnerability again, is known to be fixed, or is gone. They are kept
// on the alert because closed findings are deleted after 90 days.
func (c *change) updateUnknown(ctx context.Context, open map[string]*alert) error {
	if len(open) == 0 {
		return nil
	}
	rows, err := c.tx.Query(ctx,
		`WITH a AS (SELECT id, subject, started_at, scope_nodes, unknown_nodes FROM alerts
		            WHERE rule_id = $1 AND kind = 'vulnerability' AND state <> 'ended'),
		 joined AS (
		   SELECT a.id, f.certname FROM a JOIN vulnerability_findings f ON f.vuln_id = a.subject
		   WHERE f.status = 'closed' AND f.close_reason IN ('not_assessed', 'provider_disabled') AND f.closed_at >= a.started_at
		     AND (a.scope_nodes IS NULL OR f.certname = ANY(a.scope_nodes))
		   UNION
		   SELECT a.id, u.certname FROM a CROSS JOIN LATERAL unnest(a.unknown_nodes) u(certname)
		   LEFT JOIN vulnerability_findings f ON f.vuln_id = a.subject AND f.certname = u.certname
		   WHERE f.certname IS NULL OR f.close_reason IN ('not_assessed', 'provider_disabled')),
		 now_unknown AS (SELECT id, array_agg(certname ORDER BY certname) AS nodes FROM joined GROUP BY id)
		 UPDATE alerts SET unknown_nodes = COALESCE(n.nodes, '{}')
		 FROM a LEFT JOIN now_unknown n ON n.id = a.id
		 WHERE alerts.id = a.id AND a.unknown_nodes IS DISTINCT FROM COALESCE(n.nodes, '{}')
		 RETURNING alerts.subject, alerts.unknown_nodes`, c.rule.ID)
	if err != nil {
		return fmt.Errorf("find nodes no longer assessed: %w", err)
	}
	var subject string
	var nodes []string
	if _, err := pgx.ForEachRow(rows, []any{&subject, &nodes}, func() error {
		open[subject].UnknownNodes = slices.Clone(nodes)
		return nil
	}); err != nil {
		return fmt.Errorf("find nodes no longer assessed: %w", err)
	}
	return nil
}

// explain sets why each alert's vulnerability no longer matches. Whichever
// answer is least reassuring wins: a node that still has it, then one that
// is gone, then fixed.
func (c *change) explain(ctx context.Context, gone []*alert) error {
	if len(gone) == 0 {
		return nil
	}
	ids := make([]string, 0, len(gone))
	byID := map[string]*alert{}
	for _, a := range gone {
		a.endReason = EndNoMatch
		ids = append(ids, a.ID)
		byID[a.ID] = a
	}
	rows, err := c.tx.Query(ctx,
		`SELECT a.id::text, bool_or(f.status = 'open'), bool_or(f.close_reason = 'node_removed')
		 FROM alerts a JOIN vulnerability_findings f ON f.vuln_id = a.subject
		 WHERE a.id = ANY($1::uuid[]) AND (f.status = 'open' OR f.closed_at >= a.started_at)
		   AND (a.scope_nodes IS NULL OR f.certname = ANY(a.scope_nodes))
		 GROUP BY a.id`, ids)
	if err != nil {
		return fmt.Errorf("find why alerts ended: %w", err)
	}
	var id string
	var stillOpen bool
	var removed *bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &stillOpen, &removed}, func() error {
		switch {
		case stillOpen:
		case removed != nil && *removed:
			byID[id].endReason = EndNodeRemoved
		default:
			byID[id].endReason = EndFixed
		}
		return nil
	}); err != nil {
		return fmt.Errorf("find why alerts ended: %w", err)
	}
	return nil
}

// compareProviders alerts on enabled providers that have not synced.
func (c *change) compareProviders(ctx context.Context) error {
	failing := map[string]*alert{}
	if c.rule.ReportSyncFailures {
		// Counted from when it was last changed at the earliest: a provider
		// just turned on again has not failed.
		rows, err := c.tx.Query(ctx,
			`SELECT p.id::text, p.name, s.last_success_at, COALESCE(s.last_error, '')
			 FROM vulnerability_providers p LEFT JOIN vulnerability_provider_status s ON s.provider_id = p.id
			 WHERE p.enabled AND GREATEST(s.last_success_at, p.created_at, p.updated_at)
			       < $1::timestamptz - GREATEST($2::interval, p.sync_interval_seconds * interval '3 seconds')`, c.at, syncSilence)
		if err != nil {
			return fmt.Errorf("find failing providers: %w", err)
		}
		var id string
		var h ProviderHealth
		if _, err := pgx.ForEachRow(rows, []any{&id, &h.Name, &h.LastSuccess, &h.LastError}, func() error {
			health := h
			failing[id] = &alert{ID: uuid.NewString(), Kind: KindProvider, Subject: id, SubjectName: h.Name, State: StateActive,
				Severity: "high", UnknownNodes: []string{}, StartedAt: c.at, provider: &health}
			return nil
		}); err != nil {
			return fmt.Errorf("find failing providers: %w", err)
		}
	}
	var ended []*alert
	for _, a := range c.ofKind(KindProvider) {
		if failing[a.Subject] != nil {
			delete(failing, a.Subject)
			continue
		}
		reason := EndNoMatch
		var h ProviderHealth
		err := c.tx.QueryRow(ctx, `SELECT p.name, s.last_success_at FROM vulnerability_providers p JOIN vulnerability_provider_status s ON s.provider_id = p.id
			WHERE p.id::text = $1 AND p.enabled AND s.last_success_at >= $2`, a.Subject, a.StartedAt).Scan(&h.Name, &h.LastSuccess)
		if err == nil {
			reason, a.provider = EndRecovered, &h
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check provider: %w", err)
		}
		if err := c.end(ctx, a, reason); err != nil {
			return err
		}
		ended = append(ended, a)
	}
	started := make([]*alert, 0, len(failing))
	for _, a := range failing {
		started = append(started, a)
	}
	sort.Slice(started, func(i, j int) bool { return started[i].SubjectName < started[j].SubjectName })
	for _, a := range started {
		a.Told = c.audience(true)
		if err := c.insert(ctx, a); err != nil {
			return err
		}
	}
	if err := c.tell(ctx, TypeStarted, TypeManyStarted, started); err != nil {
		return err
	}
	return c.tell(ctx, TypeEnded, TypeManyEnded, ended)
}

// audience is the rule's enabled destinations, with or without those that
// open incidents.
func (c *change) audience(incidents bool) []string {
	out := []string{}
	for _, id := range c.rule.Destinations {
		if d, ok := c.destinations[id]; ok && (incidents || !c.incidents(d)) {
			out = append(out, id)
		}
	}
	return out
}

func (c *change) incidents(d Destination) bool {
	t, _ := lookupType(c.types, d.Type)
	return t.Incidents
}

// start stores new alerts and announces them: in one summary when the rule
// is new to them, in one message when there are many, else one by one.
func (c *change) start(ctx context.Context, started []*alert) error {
	if len(started) == 0 {
		return nil
	}
	audience := c.audience(!c.rule.needsBaseline)
	var group *string
	if !c.rule.needsBaseline && len(started) > manyAlerts {
		id := uuid.NewString()
		group = &id
	}
	for _, a := range started {
		a.Baseline, a.GroupID, a.Told = c.rule.needsBaseline, group, audience
		if err := c.insert(ctx, a); err != nil {
			return err
		}
	}
	switch {
	case c.rule.needsBaseline:
		return c.sendMany(ctx, TypeSummary, started, audience, "")
	case group != nil:
		return c.sendMany(ctx, TypeManyStarted, started, audience, c.key("group", *group))
	default:
		return c.tell(ctx, TypeStarted, TypeManyStarted, started)
	}
}

func (c *change) key(what, id string) string {
	return "openvox-console/" + c.consoleID + "/" + what + "/" + id
}

func (c *change) incidentKey(a *alert) string {
	if a.GroupID != nil {
		return c.key("group", *a.GroupID)
	}
	return c.key("alert", a.ID)
}

// tell sends each destination what happened to the alerts it was told of.
func (c *change) tell(ctx context.Context, one, many string, alerts []*alert) error {
	heard := map[string][]*alert{}
	var order []string
	for _, a := range alerts {
		for _, d := range a.Told {
			if _, ok := c.destinations[d]; !ok {
				continue
			}
			if heard[d] == nil {
				order = append(order, d)
			}
			heard[d] = append(heard[d], a)
		}
	}
	for _, id := range order {
		about := heard[id]
		if !c.incidents(c.destinations[id]) {
			if len(about) > manyAlerts {
				if err := c.sendMany(ctx, many, about, []string{id}, ""); err != nil {
					return err
				}
				continue
			}
			for _, a := range about {
				if err := c.sendOne(ctx, one, a, id); err != nil {
					return err
				}
			}
			continue
		}
		// One incident can stand for several alerts.
		byKey := map[string][]*alert{}
		var keys []string
		for _, a := range about {
			key := c.incidentKey(a)
			if byKey[key] == nil {
				keys = append(keys, key)
			}
			byKey[key] = append(byKey[key], a)
		}
		for _, key := range keys {
			about := byKey[key]
			if one == TypeEnded {
				if err := c.closeIncident(ctx, id, key, about); err != nil {
					return err
				}
				continue
			}
			if len(about) > 1 {
				if err := c.sendMany(ctx, many, about, []string{id}, key); err != nil {
					return err
				}
				continue
			}
			if err := c.sendOne(ctx, one, about[0], id); err != nil {
				return err
			}
		}
	}
	return nil
}

// closeIncident tells destination that ended are over, once nothing else
// keeps their incident open. What still waits to open or change it is
// dropped: that would only wake somebody for nothing. The end is sent
// regardless, because an attempt may have arrived without us knowing.
func (c *change) closeIncident(ctx context.Context, destination, key string, ended []*alert) error {
	if g := ended[0].GroupID; g != nil {
		var open bool
		if err := c.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM alerts WHERE group_id = $1 AND state <> 'ended' AND $2::uuid = ANY(told))`, *g, destination).Scan(&open); err != nil {
			return fmt.Errorf("check alert group: %w", err)
		}
		if open {
			return nil
		}
	}
	if _, err := c.tx.Exec(ctx, `UPDATE alert_deliveries SET status = 'dropped', finished_at = $3, last_error = 'the alert ended before this was sent'
		WHERE destination_id = $1 AND incident_key = $2 AND status = 'pending'`, destination, key, c.at); err != nil {
		return fmt.Errorf("drop outdated deliveries: %w", err)
	}
	if ended[0].GroupID != nil {
		return c.sendMany(ctx, TypeManyEnded, ended, []string{destination}, key)
	}
	return c.sendOne(ctx, TypeEnded, ended[0], destination)
}

// leave ends the rule's alerts at destinations that are no longer its.
func (c *change) leave(ctx context.Context, removed []string) error {
	for _, d := range removed {
		var about []*alert
		for _, a := range c.open {
			if slices.Contains(a.Told, d) {
				copied := *a
				copied.endReason, copied.Told = EndNoMatch, []string{d}
				about = append(about, &copied)
			}
		}
		if _, err := c.tx.Exec(ctx, `UPDATE alerts SET told = array_remove(told, $2::uuid) WHERE rule_id = $1 AND state <> 'ended'`, c.rule.ID, d); err != nil {
			return fmt.Errorf("update alerts: %w", err)
		}
		if err := c.tell(ctx, TypeEnded, TypeManyEnded, about); err != nil {
			return err
		}
	}
	return nil
}

// endAll ends every alert of a rule that is turned off or deleted.
func (c *change) endAll(ctx context.Context) error {
	for _, a := range c.open {
		if err := c.end(ctx, a, EndNoMatch); err != nil {
			return err
		}
	}
	return c.tell(ctx, TypeEnded, TypeManyEnded, c.open)
}

func (c *change) insert(ctx context.Context, a *alert) error {
	if _, err := c.tx.Exec(ctx,
		`INSERT INTO alerts (id, rule_id, rule_name, kind, subject, subject_name, state, severity, fix_available, affected_nodes, scope_nodes, baseline, group_id, told, started_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		a.ID, c.rule.ID, c.rule.Name, a.Kind, a.Subject, a.SubjectName, a.State, a.Severity, a.FixAvailable, a.AffectedNodes, a.ScopeNodes,
		a.Baseline, a.GroupID, a.Told, a.StartedAt); err != nil {
		return fmt.Errorf("store alert: %w", err)
	}
	return nil
}

func (c *change) save(ctx context.Context, a *alert) error {
	if _, err := c.tx.Exec(ctx,
		`UPDATE alerts SET state = $2, severity = $3, fix_available = $4, affected_nodes = $5, scope_nodes = $6 WHERE id = $1`,
		a.ID, a.State, a.Severity, a.FixAvailable, a.AffectedNodes, a.ScopeNodes); err != nil {
		return fmt.Errorf("update alert: %w", err)
	}
	return nil
}

func (c *change) end(ctx context.Context, a *alert, reason string) error {
	a.State, a.endReason = StateEnded, reason
	if _, err := c.tx.Exec(ctx, `UPDATE alerts SET state = 'ended', end_reason = $2, ended_at = $3 WHERE id = $1`, a.ID, reason, c.at); err != nil {
		return fmt.Errorf("end alert: %w", err)
	}
	return nil
}

// Dismiss ends an alert the console cannot confirm, because a person says
// so.
func (s *Store) Dismiss(ctx context.Context, id string) (AlertView, error) {
	if _, err := uuid.Parse(id); err != nil {
		return AlertView{}, ErrNotFound
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var ruleID *string
		var state string
		err := tx.QueryRow(ctx, `SELECT rule_id::text, state FROM alerts WHERE id = $1`, id).Scan(&ruleID, &state)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load alert: %w", err)
		}
		if state != StateUnconfirmed || ruleID == nil {
			return ErrNotUnconfirmed
		}
		r, err := getRule(ctx, tx, *ruleID, "FOR UPDATE")
		if err != nil {
			return err
		}
		c, err := s.newChange(ctx, tx, r)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(c.open, func(a *alert) bool { return a.ID == id && a.State == StateUnconfirmed })
		if i < 0 {
			return ErrNotUnconfirmed
		}
		if err := c.end(ctx, c.open[i], EndDismissed); err != nil {
			return err
		}
		return c.tell(ctx, TypeEnded, TypeManyEnded, c.open[i:i+1])
	})
	if err != nil {
		return AlertView{}, err
	}
	return s.Alert(ctx, id)
}

// --- messages ---

func (c *change) info(a *alert) AlertInfo {
	i := AlertInfo{ID: a.ID, Kind: a.Kind, Severity: a.Severity, PreviousSeverity: a.previousSeverity, FixAvailable: a.FixAvailable,
		AffectedNodes: a.AffectedNodes, Nodes: a.nodes, StartedAt: a.StartedAt.UTC(), EndReason: a.endReason, Provider: a.provider}
	if a.State == StateEnded || a.endReason != "" {
		i.AffectedNodes, i.Nodes = 0, nil
	}
	if a.Kind == KindVulnerability {
		i.Vulnerability = a.Subject
		i.URL = c.link("/vulnerability.html?id=" + url.QueryEscape(a.Subject))
	} else {
		if i.Provider == nil {
			i.Provider = &ProviderHealth{Name: a.SubjectName}
		}
		i.URL = c.link("/vulnerability-providers.html")
	}
	return i
}

func (c *change) link(path string) string {
	if c.deps.ConsoleURL == "" {
		return ""
	}
	return c.deps.ConsoleURL + path
}

func (c *change) message(kind string) Message {
	return Message{Version: MessageVersion, ID: uuid.NewString(), Type: kind, OccurredAt: c.at, Rule: &RuleRef{ID: c.rule.ID, Name: c.rule.Name}}
}

func (c *change) sendOne(ctx context.Context, kind string, a *alert, destination string) error {
	info := c.info(a)
	if a.Kind == KindVulnerability && kind != TypeEnded {
		packages, err := c.packages(ctx, a.Subject)
		if err != nil {
			return err
		}
		info.Packages = packages
	}
	m := c.message(kind)
	m.Alert, m.URL = &info, info.URL
	return c.enqueue(ctx, m, []string{destination}, c.incidentKey(a))
}

func (c *change) sendMany(ctx context.Context, kind string, about []*alert, destinations []string, key string) error {
	sum := &Summary{Total: len(about), BySeverity: map[string]int{}, MostSevere: []AlertInfo{}}
	sorted := slices.Clone(about)
	sort.SliceStable(sorted, func(i, j int) bool {
		if a, b := rank(sorted[i].Severity), rank(sorted[j].Severity); a != b {
			return a > b
		}
		if sorted[i].AffectedNodes != sorted[j].AffectedNodes {
			return sorted[i].AffectedNodes > sorted[j].AffectedNodes
		}
		return sorted[i].Subject < sorted[j].Subject
	})
	for i, a := range sorted {
		sum.BySeverity[a.Severity]++
		if a.FixAvailable {
			sum.WithFix++
		}
		if a.endReason != "" {
			if sum.ByEndReason == nil {
				sum.ByEndReason = map[string]int{}
			}
			sum.ByEndReason[a.endReason]++
		}
		if i < named {
			sum.MostSevere = append(sum.MostSevere, c.info(a))
		}
	}
	m := c.message(kind)
	m.Summary, m.URL = sum, c.link("/vulnerability-alerts.html")
	return c.enqueue(ctx, m, destinations, key)
}

func (c *change) packages(ctx context.Context, vulnID string) ([]PackageInfo, error) {
	rows, err := c.tx.Query(ctx,
		`SELECT DISTINCT o.package, o.fixed_version FROM vulnerability_observations o
		 JOIN vulnerability_providers p ON p.id = o.provider_id AND p.enabled
		 WHERE o.vuln_id = $1 AND o.package <> '' ORDER BY 1, 2 LIMIT $2`, vulnID, named)
	if err != nil {
		return nil, fmt.Errorf("load affected packages: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PackageInfo])
}

func (c *change) enqueue(ctx context.Context, m Message, destinations []string, key string) error {
	for _, id := range destinations {
		d := c.destinations[id]
		typ, _ := lookupType(c.types, d.Type)
		// The whole rule in order, not only the alert: a message about
		// several can overlap with one about any of them.
		if _, err := c.tx.Exec(ctx,
			`INSERT INTO alert_deliveries (event_id, destination_id, order_key, incident_key, message, next_attempt_at, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			m.ID, id, c.rule.ID, key, m, typ.holdUntil(d.Config, c.at), c.at); err != nil {
			return fmt.Errorf("queue message: %w", err)
		}
	}
	return nil
}
