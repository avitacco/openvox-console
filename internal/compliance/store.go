package compliance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// KeepMonths is how long a day of history is kept.
const KeepMonths = 13

// The reporting limit's range, in hours.
const (
	MinLimitHours = 1
	MaxLimitHours = 720
)

// ErrLimit is returned for a reporting limit outside its range.
var ErrLimit = errors.New("the reporting limit must be from 1 hour to 30 days (720 hours)")

const partitionPrefix = "policy_compliance_states_"

// Store is the Postgres store.
type Store struct{ pool *pgxpool.Pool }

// NewStore builds a Store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// LimitHours is how long a node may go without a report.
func (s *Store) LimitHours(ctx context.Context) (int, error) {
	var hours int
	if err := s.pool.QueryRow(ctx, `SELECT limit_hours FROM policy_compliance_settings`).Scan(&hours); err != nil {
		return 0, fmt.Errorf("read the reporting limit: %w", err)
	}
	return hours, nil
}

// SetLimitHours stores the reporting limit.
func (s *Store) SetLimitHours(ctx context.Context, hours int) error {
	if hours < MinLimitHours || hours > MaxLimitHours {
		return ErrLimit
	}
	if _, err := s.pool.Exec(ctx, `UPDATE policy_compliance_settings SET limit_hours = $1`, hours); err != nil {
		return fmt.Errorf("store the reporting limit: %w", err)
	}
	return nil
}

// date is the UTC day t falls on.
func date(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// oldest is the first day still kept on the day today.
func oldest(today time.Time) time.Time { return date(today).AddDate(0, -KeepMonths, 0) }

// Recorded reports whether day has been recorded.
func (s *Store) Recorded(ctx context.Context, day time.Time) (bool, error) {
	var done bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM policy_compliance_days WHERE day = $1)`, date(day)).Scan(&done); err != nil {
		return false, fmt.Errorf("read recorded days: %w", err)
	}
	return done, nil
}

// Record stores every node's state for day, all or nothing. It returns
// false, storing nothing, when the day has been recorded already.
func (s *Store) Record(ctx context.Context, day time.Time, states map[string]State) (bool, error) {
	day = date(day)
	month := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	recorded := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// A second instance waits here for the first to finish, then finds
		// the day taken.
		tag, err := tx.Exec(ctx, `INSERT INTO policy_compliance_days (day) VALUES ($1) ON CONFLICT DO NOTHING`, day)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF policy_compliance_states FOR VALUES FROM ('%s') TO ('%s')`,
			pgx.Identifier{partitionPrefix + month.Format("2006_01")}.Sanitize(),
			month.Format(time.DateOnly), month.AddDate(0, 1, 0).Format(time.DateOnly))); err != nil {
			return err
		}
		rows := make([][]any, 0, len(states))
		for certname, state := range states {
			rows = append(rows, []any{day, certname, string(state)})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"policy_compliance_states"}, []string{"day", "certname", "state"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		recorded = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("record compliance for %s: %w", day.Format(time.DateOnly), err)
	}
	return recorded, nil
}

// Expire drops the months that have wholly passed out of the time kept,
// and returns how many.
func (s *Store) Expire(ctx context.Context, today time.Time) (int, error) {
	limit := oldest(today)
	dropped := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
			WHERE i.inhparent = 'policy_compliance_states'::regclass`)
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, name := range names {
			month, err := time.Parse(partitionPrefix+"2006_01", name)
			if err != nil || month.AddDate(0, 1, 0).After(limit) {
				continue
			}
			if _, err := tx.Exec(ctx, `DROP TABLE `+pgx.Identifier{name}.Sanitize()); err != nil {
				return err
			}
			dropped++
		}
		_, err = tx.Exec(ctx, `DELETE FROM policy_compliance_days WHERE day < $1`, limit)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("expire compliance history: %w", err)
	}
	return dropped, nil
}

// Day is the fleet, or part of it, on one day.
type Day struct {
	Date string `json:"date"`
	// Counts is how many nodes were in each state, or nil for a day that
	// was not recorded.
	Counts map[State]int `json:"counts"`
}

// Trend returns every day from from, or from the first recorded day if
// that is later, to today. certnames limits it to those nodes; nil is
// every node. first is the first day recorded, nil when none has been.
func (s *Store) Trend(ctx context.Context, from, today time.Time, certnames []string) (days []Day, first *time.Time, err error) {
	from, today = date(from), date(today)
	if limit := oldest(today); from.Before(limit) {
		from = limit
	}
	rows, err := s.pool.Query(ctx, `SELECT day FROM policy_compliance_days WHERE day >= $1 ORDER BY day`, oldest(today))
	if err != nil {
		return nil, nil, fmt.Errorf("read recorded days: %w", err)
	}
	recorded, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, nil, fmt.Errorf("read recorded days: %w", err)
	}
	if len(recorded) == 0 {
		return []Day{}, nil, nil
	}
	counts := make(map[string]map[State]int, len(recorded))
	for _, d := range recorded {
		c := make(map[State]int, len(States))
		for _, st := range States {
			c[st] = 0
		}
		counts[d.Format(time.DateOnly)] = c
	}

	rows, err = s.pool.Query(ctx, `SELECT day, state, count(*) FROM policy_compliance_states
		WHERE day BETWEEN $1 AND $2 AND ($3::text[] IS NULL OR certname = ANY($3)) GROUP BY day, state`, from, today, certnames)
	if err != nil {
		return nil, nil, fmt.Errorf("read compliance history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var day time.Time
		var state State
		var n int
		if err := rows.Scan(&day, &state, &n); err != nil {
			return nil, nil, fmt.Errorf("read compliance history: %w", err)
		}
		if c := counts[day.Format(time.DateOnly)]; c != nil {
			c[state] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read compliance history: %w", err)
	}

	if from.Before(recorded[0]) {
		from = recorded[0]
	}
	days = []Day{}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		days = append(days, Day{Date: key, Counts: counts[key]})
	}
	return days, &recorded[0], nil
}

// History calls each for every node recorded on every day from from,
// oldest first, without holding them all.
func (s *Store) History(ctx context.Context, from, today time.Time, certnames []string, state State, each func(day time.Time, certname string, state State) error) error {
	from = date(from)
	if limit := oldest(today); from.Before(limit) {
		from = limit
	}
	rows, err := s.pool.Query(ctx, `SELECT day, certname, state FROM policy_compliance_states
		WHERE day >= $1 AND ($2::text[] IS NULL OR certname = ANY($2)) AND ($3 = '' OR state = $3)
		ORDER BY day, certname`, from, certnames, string(state))
	if err != nil {
		return fmt.Errorf("read compliance history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var day time.Time
		var certname string
		var st State
		if err := rows.Scan(&day, &certname, &st); err != nil {
			return fmt.Errorf("read compliance history: %w", err)
		}
		if err := each(day, certname, st); err != nil {
			return err
		}
	}
	return rows.Err()
}
