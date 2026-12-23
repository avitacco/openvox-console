package windows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned for a window that does not exist.
var ErrNotFound = errors.New("window not found")

// Store keeps windows in Postgres.
type Store struct{ pool *pgxpool.Pool }

// NewStore builds a Store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const selectWindows = `
	SELECT w.id, w.name, w.kind, w.covers, w.time_zone, w.recurrence, w.weekdays, COALESCE(w.month_week, 0),
	       COALESCE(to_char(w.once_date, 'YYYY-MM-DD'), ''), w.start_minute, w.duration_minutes,
	       w.created_by, w.updated_by, w.created_at, w.updated_at,
	       COALESCE((SELECT json_agg(json_build_object('id', g.id, 'name', g.name) ORDER BY g.name)
	                   FROM maintenance_window_groups m JOIN node_groups g ON g.id = m.group_id
	                  WHERE m.window_id = w.id), '[]')
	  FROM maintenance_windows w`

func scan(row pgx.Row) (Window, error) {
	var w Window
	var minute int
	var groups []byte
	if err := row.Scan(&w.ID, &w.Name, &w.Kind, &w.Covers, &w.TimeZone, &w.Recurrence, &w.Weekdays, &w.Week,
		&w.Date, &minute, &w.DurationMinutes, &w.CreatedBy, &w.UpdatedBy, &w.CreatedAt, &w.UpdatedAt, &groups); err != nil {
		return Window{}, err
	}
	w.StartTime = fmt.Sprintf("%02d:%02d", minute/60, minute%60)
	return w, json.Unmarshal(groups, &w.Groups)
}

// List returns every window by name, and the database's clock: the one
// every instance judges windows by.
func (s *Store) List(ctx context.Context) ([]Window, time.Time, error) {
	var now time.Time
	if err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
		return nil, now, fmt.Errorf("read clock: %w", err)
	}
	rows, err := s.pool.Query(ctx, selectWindows+` ORDER BY lower(w.name), w.id`)
	if err != nil {
		return nil, now, fmt.Errorf("list windows: %w", err)
	}
	defer rows.Close()
	list := []Window{}
	for rows.Next() {
		w, err := scan(rows)
		if err != nil {
			return nil, now, fmt.Errorf("list windows: %w", err)
		}
		list = append(list, w)
	}
	if err := rows.Err(); err != nil {
		return nil, now, fmt.Errorf("list windows: %w", err)
	}
	return list, now, nil
}

// Get returns one window, or ErrNotFound.
func (s *Store) Get(ctx context.Context, id int64) (Window, error) { return get(ctx, s.pool, id, "") }

func get(ctx context.Context, q queryer, id int64, lock string) (Window, error) {
	w, err := scan(q.QueryRow(ctx, selectWindows+` WHERE w.id = $1`+lock, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Window{}, ErrNotFound
	}
	if err != nil {
		return Window{}, fmt.Errorf("get window: %w", err)
	}
	return w, nil
}

// columns are w's own columns, in the order create and update use.
func (w Window) columns() []any {
	var week *int
	if w.Recurrence == Monthly {
		week = &w.Week
	}
	var date *string
	if w.Recurrence == Once {
		date = &w.Date
	}
	return []any{w.Name, w.Kind, w.Covers, w.TimeZone, w.Recurrence, w.Weekdays, week, date, w.startMinute(), w.DurationMinutes, w.UpdatedBy}
}

// writeFailed turns a constraint's refusal into one about the field.
func writeFailed(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.TableName == "maintenance_windows":
			return invalid("name", "another window already has this name")
		case pgErr.Code == "23503":
			return invalid("groupIds", "a chosen node group no longer exists")
		}
	}
	return fmt.Errorf("save window: %w", err)
}

func setGroups(ctx context.Context, q queryer, id int64, groups []GroupRef) error {
	if _, err := q.Exec(ctx, `DELETE FROM maintenance_window_groups WHERE window_id = $1`, id); err != nil {
		return writeFailed(err)
	}
	ids := make([]int64, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
	}
	if _, err := q.Exec(ctx, `INSERT INTO maintenance_window_groups (window_id, group_id) SELECT DISTINCT $1::bigint, unnest($2::bigint[])`, id, ids); err != nil {
		return writeFailed(err)
	}
	return nil
}

// Create stores w, recording UpdatedBy as its creator too.
func (s *Store) Create(ctx context.Context, w Window) (Window, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO maintenance_windows (name, kind, covers, time_zone, recurrence, weekdays, month_week, once_date, start_minute, duration_minutes, updated_by, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::text::date, $9, $10, $11, $11) RETURNING id`, w.columns()...).Scan(&w.ID); err != nil {
			return writeFailed(err)
		}
		if err := setGroups(ctx, tx, w.ID, w.Groups); err != nil {
			return err
		}
		var err error
		w, err = get(ctx, tx, w.ID, "")
		return err
	})
	return w, err
}

// Update replaces the window with w's id. allow is shown the window as
// it is, locked, and may refuse the change. It returns both.
func (s *Store) Update(ctx context.Context, w Window, allow func(Window) error) (before, after Window, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if before, err = get(ctx, tx, w.ID, ` FOR UPDATE OF w`); err != nil {
			return err
		}
		if err := allow(before); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE maintenance_windows SET name = $1, kind = $2, covers = $3, time_zone = $4, recurrence = $5, weekdays = $6,
			       month_week = $7, once_date = $8::text::date, start_minute = $9, duration_minutes = $10, updated_by = $11, updated_at = now()
			 WHERE id = $12`, append(w.columns(), w.ID)...); err != nil {
			return writeFailed(err)
		}
		if err := setGroups(ctx, tx, w.ID, w.Groups); err != nil {
			return err
		}
		after, err = get(ctx, tx, w.ID, "")
		return err
	})
	return before, after, err
}

// Delete removes a window, if allow permits, and returns it.
func (s *Store) Delete(ctx context.Context, id int64, allow func(Window) error) (Window, error) {
	var w Window
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if w, err = get(ctx, tx, id, ` FOR UPDATE OF w`); err != nil {
			return err
		}
		if err := allow(w); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM maintenance_windows WHERE id = $1`, id); err != nil {
			return fmt.Errorf("delete window: %w", err)
		}
		return nil
	})
	return w, err
}
