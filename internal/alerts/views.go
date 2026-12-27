package alerts

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// AlertView is an alert as the API shows it.
type AlertView struct {
	ID            string     `json:"id"`
	RuleID        *string    `json:"ruleId"`
	RuleName      string     `json:"ruleName"`
	Kind          string     `json:"kind"`
	Subject       string     `json:"subject"`
	SubjectName   string     `json:"subjectName"`
	State         string     `json:"state"`
	EndReason     *string    `json:"endReason"`
	Severity      string     `json:"severity"`
	FixAvailable  bool       `json:"fixAvailable"`
	AffectedNodes int        `json:"affectedNodes"`
	UnknownNodes  int        `json:"unknownNodes"`
	Baseline      bool       `json:"baseline"`
	StartedAt     time.Time  `json:"startedAt"`
	EndedAt       *time.Time `json:"endedAt"`
}

const alertColumns = `id::text, rule_id::text, rule_name, kind, subject, subject_name, state, end_reason, severity, fix_available,
	affected_nodes, cardinality(unknown_nodes), baseline, started_at, ended_at`

// Alert returns one alert.
func (s *Store) Alert(ctx context.Context, id string) (AlertView, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+alertColumns+` FROM alerts WHERE id = $1`, id)
	if err != nil {
		return AlertView{}, fmt.Errorf("load alert: %w", err)
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[AlertView])
}

// Alerts lists alerts, open or ended, a page at a time: unconfirmed ones
// first, then the most severe, then the newest.
func (s *Store) Alerts(ctx context.Context, ended bool, offset, limit int) ([]AlertView, int, error) {
	where, order := `state <> 'ended'`, `state DESC, `+severityRank("severity")+` DESC, started_at DESC, subject`
	if ended {
		where, order = `state = 'ended'`, `ended_at DESC, subject`
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE `+where).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count alerts: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT `+alertColumns+` FROM alerts WHERE `+where+` ORDER BY `+order+` LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list alerts: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AlertView])
	if err != nil {
		return nil, 0, fmt.Errorf("list alerts: %w", err)
	}
	return out, total, nil
}

// DeliveryView is a delivery as the API shows it.
type DeliveryView struct {
	ID              int64      `json:"id"`
	DestinationID   string     `json:"destinationId"`
	DestinationName string     `json:"destinationName"`
	Type            string     `json:"type"`
	RuleName        string     `json:"ruleName"`
	About           string     `json:"about"`
	Count           int        `json:"count"`
	Status          string     `json:"status"`
	Attempts        int        `json:"attempts"`
	NextAttemptAt   time.Time  `json:"nextAttemptAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	FinishedAt      *time.Time `json:"finishedAt"`
	Error           string     `json:"error,omitempty"`
}

const deliveryColumns = `q.id, q.destination_id::text, d.name, q.message->>'type', COALESCE(q.message->'rule'->>'name', ''),
	COALESCE(q.message->'alert'->>'vulnerability', q.message->'alert'->'provider'->>'name', ''),
	COALESCE((q.message->'summary'->>'total')::int, 1), q.status, q.attempts, q.next_attempt_at, q.created_at, q.finished_at, q.last_error`

// Deliveries lists deliveries, newest first, a page at a time.
func (s *Store) Deliveries(ctx context.Context, destination string, offset, limit int) ([]DeliveryView, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM alert_deliveries WHERE $1 = '' OR destination_id::text = $1`, destination).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count deliveries: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT `+deliveryColumns+` FROM alert_deliveries q JOIN alert_destinations d ON d.id = q.destination_id
		WHERE $1 = '' OR q.destination_id::text = $1 ORDER BY q.id DESC LIMIT $2 OFFSET $3`, destination, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list deliveries: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[DeliveryView])
	if err != nil {
		return nil, 0, fmt.Errorf("list deliveries: %w", err)
	}
	return out, total, nil
}

// LastResults returns each destination's most recently attempted delivery.
func (s *Store) LastResults(ctx context.Context) (map[string]DeliveryView, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (q.destination_id) `+deliveryColumns+` FROM alert_deliveries q
		JOIN alert_destinations d ON d.id = q.destination_id WHERE q.attempts > 0 AND q.status <> 'dropped'
		ORDER BY q.destination_id, COALESCE(q.finished_at, q.next_attempt_at) DESC, q.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("load delivery results: %w", err)
	}
	last, err := pgx.CollectRows(rows, pgx.RowToStructByPos[DeliveryView])
	if err != nil {
		return nil, fmt.Errorf("load delivery results: %w", err)
	}
	out := map[string]DeliveryView{}
	for _, d := range last {
		out[d.DestinationID] = d
	}
	return out, nil
}
