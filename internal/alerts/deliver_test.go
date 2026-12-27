package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/leases"
)

func (f *fixture) deliveries() []DeliveryView {
	f.t.Helper()
	out, _, err := f.store.Deliveries(context.Background(), "", 0, 100)
	f.must(err)
	return out
}

func (f *fixture) failWith(err error) {
	f.rec.mu.Lock()
	defer f.rec.mu.Unlock()
	f.rec.fail = nil
	if err != nil {
		f.rec.fail = func(string, Message) error { return err }
	}
}

func TestDeliver_RetriesInOrderThenArrives(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	f.step()
	p := f.provider("osv")
	f.failWith(errors.New("down"))
	f.sync(p, both, crit("n1"))
	f.step()
	// The end is queued while the start still waits, and must not overtake
	// it even though it is due first.
	f.sync(p, both)
	f.clock = f.clock.Add(time.Second)
	f.must(f.store.Compare(context.Background()))
	f.failWith(nil)
	f.deliver()
	f.want("chat")
	// A new Store is a restarted console.
	restarted := *f.store
	f.store = &restarted
	f.clock = f.clock.Add(time.Minute)
	f.deliver()
	f.want("chat", "alert.started CVE-1 critical 1", "alert.ended CVE-1 fixed")
}

func TestDeliver_BackoffAndGivingUp(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	f.step()
	f.failWith(errors.New("down"))
	f.sync(f.provider("osv"), both, crit("n1"))
	f.step()
	start := f.clock
	var waits []time.Duration
	for {
		d := f.deliveries()[0]
		if d.Status != "pending" {
			if d.Status != "failed" || d.Error != "down" {
				t.Errorf("delivery = %+v, want it failed with the reason", d)
			}
			break
		}
		waits = append(waits, d.NextAttemptAt.Sub(f.clock))
		f.clock = d.NextAttemptAt
		f.deliver()
	}
	if waits[0] != 30*time.Second || waits[1] != time.Minute || waits[len(waits)-1] != time.Hour {
		t.Errorf("waits = %v, want them to grow from 30s to an hour", waits)
	}
	if took := f.clock.Sub(start); took < 23*time.Hour || took > 24*time.Hour {
		t.Errorf("gave up after %v, want about 24 hours", took)
	}
}

func TestDeliver_RetryAfterAndPermanent(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	f.step()
	f.failWith(&RetryAfterError{Err: errors.New("busy"), After: 10 * time.Minute})
	f.sync(f.provider("osv"), both, crit("n1"))
	f.step()
	if d := f.deliveries()[0]; d.NextAttemptAt.Sub(f.clock) != 10*time.Minute {
		t.Errorf("next attempt in %v, want what the destination asked for", d.NextAttemptAt.Sub(f.clock))
	}
	f.failWith(permanent("wrong key"))
	f.clock = f.clock.Add(10 * time.Minute)
	f.deliver()
	if d := f.deliveries()[0]; d.Status != "failed" || d.Attempts != 2 || d.Error != "wrong key" {
		t.Errorf("delivery = %+v, want it failed at once", d)
	}
	last, err := f.store.LastResults(context.Background())
	f.must(err)
	for _, d := range last {
		if d.Status != "failed" {
			t.Errorf("last result = %+v", d)
		}
	}
}

func TestDeliver_WaitingIncidentIsDropped(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	f.step()
	p := f.provider("osv")
	f.failWith(errors.New("down"))
	f.sync(p, both, crit("n1"))
	f.step()
	f.failWith(nil)
	f.sync(p, both)
	f.clock = f.clock.Add(time.Hour)
	f.step()
	f.want("chat", "alert.started CVE-1 critical 1", "alert.ended CVE-1 fixed")
	// Only the end, in case the failed attempt did arrive.
	f.want("pager", "alert.ended CVE-1 fixed")
}

func TestDeliver_DisabledDestinationIsNotTold(t *testing.T) {
	f := newFixture(t)
	chat := f.destination("chat", "chat")
	f.rule("r", RuleInput{}, chat)
	f.step()
	f.failWith(errors.New("down"))
	p := f.provider("osv")
	f.sync(p, both, crit("n1"))
	f.step()
	f.failWith(nil)
	_, _, err := f.store.UpdateDestination(context.Background(), chat, DestinationInput{Enabled: ptr(false)})
	f.must(err)
	f.sync(p, both)
	f.clock = f.clock.Add(time.Hour)
	f.step()
	f.want("chat")
	if d := f.deliveries()[0]; d.Status != "dropped" {
		t.Errorf("delivery = %+v, want it dropped", d)
	}
}

func TestPurge(t *testing.T) {
	f, p, _ := started(t)
	f.sync(p, both)
	f.step()
	f.clock = f.clock.Add(DeliveryRetention - time.Hour)
	f.must(f.store.purge(context.Background()))
	if n := len(f.deliveries()); n != 4 {
		t.Errorf("%d deliveries before 30 days, want 4", n)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	f.must(f.store.purge(context.Background()))
	if n := len(f.deliveries()); n != 0 {
		t.Errorf("%d deliveries after 30 days, want none", n)
	}
	if n := len(f.alerts(true)); n != 1 {
		t.Errorf("%d past alerts after 30 days, want 1", n)
	}
	f.clock = f.clock.Add(AlertRetention)
	f.must(f.store.purge(context.Background()))
	if n := len(f.alerts(true)); n != 0 {
		t.Errorf("%d past alerts after 90 more days, want none", n)
	}
}

type noEvents struct{}

func (noEvents) EmitEvents(context.Context, func(auditlog.Event)) error { return nil }

func (f *fixture) worker() *Worker {
	return NewWorker(f.store, leases.New(f.pool, time.Minute), noEvents{}, func(auditlog.Event) {}, slog.New(slog.DiscardHandler))
}

func TestWorker_SlowDestinationHoldsUpNoOther(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "slow"), f.destination("chat", "fast"))
	f.step()
	release := make(chan struct{})
	fast := make(chan struct{})
	f.rec.fail = func(name string, m Message) error {
		if name == "slow" {
			<-release
		} else {
			close(fast)
		}
		return nil
	}
	f.sync(f.provider("osv"), both, crit("n1"))
	f.must(f.store.Compare(context.Background()))
	w := f.worker()
	w.RunOnce(context.Background())
	select {
	case <-fast:
	case <-time.After(20 * time.Second):
		t.Error("the fast destination waited for the slow one")
	}
	close(release)
	w.wg.Wait()
	f.want("slow", "alert.started CVE-1 critical 1")
}

func TestWorker_TwoInstancesSendOnceInOrder(t *testing.T) {
	f := newFixture(t)
	f.rule("r", RuleInput{}, f.destination("chat", "chat"), f.destination("pager", "pager"))
	f.step()
	f.sync(f.provider("osv"), both, many(20, "critical")...)
	f.must(f.store.Compare(context.Background()))
	var wg sync.WaitGroup
	for range 2 {
		w := f.worker()
		wg.Go(func() {
			for range 5 {
				w.RunOnce(context.Background())
				w.wg.Wait()
			}
		})
	}
	wg.Wait()
	for _, name := range []string{"chat", "pager"} {
		got := f.rec.take(name)
		if len(got) != 20 {
			t.Errorf("%s was sent %d messages, want 20", name, len(got))
		}
		for i, m := range got {
			if want := fmt.Sprintf("CVE-critical-%03d", i); m.Alert.Vulnerability != want {
				t.Errorf("%s message %d is about %s, want %s", name, i, m.Alert.Vulnerability, want)
			}
		}
	}
}

func TestCompareDue(t *testing.T) {
	f := newFixture(t)
	f.store.now = time.Now
	ctx := context.Background()
	due := func(when string, want bool) {
		t.Helper()
		got, err := f.store.compareDue(ctx)
		f.must(err)
		if got != want {
			t.Errorf("%s: due = %v, want %v", when, got, want)
		}
	}
	due("without rules", false)
	r := f.rule("r", RuleInput{}, f.destination("chat", "chat"))
	due("a new rule", true)
	f.must(f.store.Compare(ctx))
	due("just compared", false)
	_, _, err := f.store.UpdateRule(ctx, r.ID, RuleInput{Enabled: ptr(false)})
	f.must(err)
	due("a changed rule", true)
	f.must(f.store.Compare(ctx))
	f.clock = time.Now()
	f.sync(f.provider("osv"), both)
	due("a sync", true)
	f.must(f.store.Compare(ctx))
	due("compared again", false)
	_, err = f.pool.Exec(ctx, `UPDATE alert_state SET compared_at = now() - interval '6 minutes'`)
	f.must(err)
	due("after five minutes", true)
}
