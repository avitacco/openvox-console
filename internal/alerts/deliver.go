package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/leases"
)

const (
	workerTick      = 5 * time.Second
	compareInterval = 5 * time.Minute
	sendTimeout     = 30 * time.Second

	firstRetry = 30 * time.Second
	maxRetry   = time.Hour
	// giveUpAfter is counted from the first attempt, not from when the
	// message was queued: a console that was down did not try.
	giveUpAfter = 24 * time.Hour

	// DeliveryRetention and AlertRetention are how long finished
	// deliveries and ended alerts are kept.
	DeliveryRetention = 30 * 24 * time.Hour
	AlertRetention    = 90 * 24 * time.Hour

	compareLease = "vulnerability-alerts"
)

// Worker emits finding events, compares rules and sends what is due. Every
// instance that syncs vulnerabilities runs one; leases let one compare at a
// time, and one send to a destination.
type Worker struct {
	store  *Store
	leases *leases.Leases
	events func(ctx context.Context) error
	logger *slog.Logger

	mu        sync.Mutex
	sending   map[string]bool
	wg        sync.WaitGroup
	lastPurge time.Time
}

// EventSource is where finding events come from - vulnerability.Engine.
type EventSource interface {
	EmitEvents(ctx context.Context, emit func(auditlog.Event)) error
}

// NewWorker builds a Worker that passes finding events to emit.
func NewWorker(store *Store, l *leases.Leases, events EventSource, emit func(auditlog.Event), logger *slog.Logger) *Worker {
	return &Worker{store: store, leases: l, logger: logger, sending: map[string]bool{},
		events: func(ctx context.Context) error { return events.EmitEvents(ctx, emit) }}
}

// Run works until ctx is cancelled, and then waits for what is being sent.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(workerTick)
	defer ticker.Stop()
	for {
		w.RunOnce(ctx)
		select {
		case <-ctx.Done():
			w.wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

// RunOnce does what is due. It starts sending without waiting for it.
func (w *Worker) RunOnce(ctx context.Context) {
	if _, err := w.leases.Hold(ctx, compareLease, w.compare); err != nil && ctx.Err() == nil {
		w.logger.Warn("vulnerability alerts", "error", err)
	}
	due, err := w.store.dueDestinations(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Warn("vulnerability alerts: find due messages", "error", err)
		}
		return
	}
	// Each on its own, so that a slow destination holds up no other.
	for _, id := range due {
		w.mu.Lock()
		busy := w.sending[id]
		w.sending[id] = true
		w.mu.Unlock()
		if busy {
			continue
		}
		w.wg.Go(func() {
			defer func() {
				w.mu.Lock()
				delete(w.sending, id)
				w.mu.Unlock()
			}()
			if _, err := w.leases.Hold(ctx, compareLease+"/deliver/"+id, func(ctx context.Context) error {
				return w.store.deliver(ctx, id, w.logger)
			}); err != nil && ctx.Err() == nil {
				w.logger.Warn("vulnerability alerts: send messages", "destination", id, "error", err)
			}
		})
	}
}

func (w *Worker) compare(ctx context.Context) error {
	eventsErr := w.events(ctx)
	due, err := w.store.compareDue(ctx)
	if err == nil && due {
		err = w.store.Compare(ctx)
	}
	if now := w.store.now(); now.Sub(w.lastPurge) >= time.Hour {
		w.lastPurge = now
		err = errors.Join(err, w.store.purge(ctx))
	}
	return errors.Join(eventsErr, err)
}

func (s *Store) purge(ctx context.Context) error {
	now := s.now()
	if _, err := s.pool.Exec(ctx, `DELETE FROM alert_deliveries WHERE status <> 'pending' AND created_at < $1`, now.Add(-DeliveryRetention)); err != nil {
		return fmt.Errorf("delete old deliveries: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM alerts WHERE state = 'ended' AND ended_at < $1`, now.Add(-AlertRetention)); err != nil {
		return fmt.Errorf("delete old alerts: %w", err)
	}
	return nil
}

func (s *Store) dueDestinations(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT d.id::text FROM alert_deliveries q JOIN alert_destinations d ON d.id = q.destination_id AND d.enabled
		WHERE q.status = 'pending' AND q.next_attempt_at <= $1`, s.now())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

type delivery struct {
	ID          int64
	IncidentKey string
	Message     Message
	Attempts    int
	FirstTry    *time.Time
}

// deliver sends destination id what is due, oldest first, until nothing is
// left or something fails.
func (s *Store) deliver(ctx context.Context, id string, logger *slog.Logger) error {
	for ctx.Err() == nil {
		// Read each time: it can be edited or turned off in between.
		d, err := s.Destination(ctx, id)
		if err != nil || !d.Enabled {
			return err
		}
		typ, _ := lookupType(s.types, d.Type)
		// A message waits for every earlier one with its order key, also
		// one that is itself waiting to be tried again.
		limit := 1
		digest := typ.HoldUntil != nil && typ.HoldUntil(d.Config, s.now()).After(s.now())
		if digest {
			limit = 10000
		}
		rows, err := s.pool.Query(ctx,
			`SELECT q.id, q.incident_key, q.message, q.attempts, q.first_attempt_at FROM alert_deliveries q
			 WHERE q.destination_id = $1 AND q.status = 'pending' AND q.next_attempt_at <= $2
			   AND NOT EXISTS (SELECT 1 FROM alert_deliveries e WHERE e.destination_id = q.destination_id AND e.order_key = q.order_key
			                   AND e.status = 'pending' AND e.id < q.id AND e.next_attempt_at > $2)
			 ORDER BY q.id LIMIT $3`, id, s.now(), limit)
		if err != nil {
			return fmt.Errorf("load messages: %w", err)
		}
		due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[delivery])
		if err != nil {
			return fmt.Errorf("load messages: %w", err)
		}
		if len(due) == 0 {
			return nil
		}
		sender, err := s.sender(d)
		if err == nil {
			err = s.attempt(ctx, sender, d, due, digest)
		} else {
			err = &PermanentError{Err: err}
		}
		if ctx.Err() != nil && err != nil {
			return ctx.Err() // stopping: not the destination's fault
		}
		again, recErr := s.record(context.WithoutCancel(ctx), due, err)
		if recErr != nil {
			return recErr
		}
		if err != nil {
			logger.Warn("an alert message could not be delivered", "destination", d.Name, "messages", len(due), "willRetry", again, "error", err)
			if again {
				return nil
			}
		}
	}
	return ctx.Err()
}

func (s *Store) attempt(ctx context.Context, sender Sender, d Destination, due []delivery, digest bool) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	messages := make([]Message, 0, len(due))
	for _, q := range due {
		q.Message.IncidentKey = q.IncidentKey
		messages = append(messages, q.Message)
	}
	if ds, ok := sender.(DigestSender); ok && digest {
		var active int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE state <> 'ended' AND $1::uuid = ANY(told)`, d.ID).Scan(&active); err != nil {
			return fmt.Errorf("count active alerts: %w", err)
		}
		return ds.SendDigest(ctx, messages, active)
	}
	return sender.Send(ctx, messages[0])
}

// record notes the outcome of one attempt, reporting whether it will be
// tried again. The status check leaves alone what was dropped meanwhile.
func (s *Store) record(ctx context.Context, due []delivery, sendErr error) (again bool, err error) {
	now := s.now()
	for _, q := range due {
		status, next, reason := "sent", now, ""
		if sendErr != nil {
			reason = sendErr.Error()
			first := now
			if q.FirstTry != nil {
				first = *q.FirstTry
			}
			wait := min(firstRetry<<min(q.Attempts, 10), maxRetry)
			var after *RetryAfterError
			if errors.As(sendErr, &after) {
				wait = min(max(wait, after.After), maxRetry)
			}
			next = now.Add(wait)
			var perm *PermanentError
			status = "pending"
			if errors.As(sendErr, &perm) || next.Sub(first) > giveUpAfter {
				status = "failed"
			} else {
				again = true
			}
		}
		if _, err := s.pool.Exec(ctx,
			`UPDATE alert_deliveries SET status = $2, attempts = attempts + 1, first_attempt_at = COALESCE(first_attempt_at, $3),
			 next_attempt_at = $4, finished_at = CASE WHEN $2 <> 'pending' THEN $3::timestamptz END, last_error = $5
			 WHERE id = $1 AND status = 'pending'`, q.ID, status, now, next, reason); err != nil {
			return again, fmt.Errorf("record delivery: %w", err)
		}
	}
	return again, nil
}
