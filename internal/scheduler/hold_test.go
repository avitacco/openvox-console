package scheduler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/windows"
	"github.com/voxpupuli/enterprise-console/internal/windows/windowstest"
)

func (h *harness) patchOn(options string) Input {
	id := int64(7)
	return Input{Name: "patches", Kind: orchestrator.JobKindPatch, Options: json.RawMessage(options), Group: &id,
		StartAt: h.in(time.Hour), Repeat: &Repeat{Every: 1, Unit: UnitWeek}}
}

func TestPatchSchedule(t *testing.T) {
	h := newHarness(t)
	h.windows.At(windowstest.Before)
	h.groups[7] = []string{"psched-a"}
	sched := h.create(h.patchOn(`{"scope":"security","batchSize":2}`))
	if sched.Kind != orchestrator.JobKindPatch || !strings.Contains(string(sched.Options), `"security"`) {
		t.Fatalf("schedule = %+v", sched)
	}
	if got := h.activityContaining("schedule.created"); len(got) != 1 || !strings.Contains(got[0], "a patch run on node group 7") {
		t.Errorf("activity = %v", got)
	}
	// The group as it is when the schedule fires, with the options saved.
	h.groups[7] = []string{"psched-a", "psched-b"}
	f := lastFiring(t, h.fireAt(sched.ID, h.in(time.Hour)))
	if f.Outcome != OutcomeStarted || f.JobID == nil {
		t.Fatalf("firing = %+v", f)
	}
	job := h.job(*f.JobID)
	if job.Kind != orchestrator.JobKindPatch || job.PatchOptions.Scope != "security" || job.PatchOptions.BatchSize != 2 || len(job.Targets) != 2 || job.Schedule == nil {
		t.Errorf("job = %+v", job)
	}

	// Saved again as another kind, nothing of the patch run is left.
	in := h.runOn("web1")
	in.StartAt = h.in(48 * time.Hour)
	replaced, err := h.svc.Replace(t.Context(), sched.ID, in, h.caller())
	if err != nil || replaced.Kind != orchestrator.JobKindRun || len(replaced.Options) != 0 {
		t.Errorf("replaced = %+v, %v", replaced, err)
	}
}

func TestPatchSchedule_BadOptionsNameTheOption(t *testing.T) {
	h := newHarness(t)
	h.groups[7] = []string{"psched-a"}
	_, err := h.svc.Create(t.Context(), h.patchOn(`{"batchSize":0}`), h.caller())
	rec := httptest.NewRecorder()
	writeFailure(rec, err)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"option":"batchSize"`) || !strings.Contains(rec.Body.String(), `"field":"options"`) {
		t.Errorf("refusal = %d %s", rec.Code, rec.Body)
	}
}

func TestFiring_IntoABlackoutIsSkipped(t *testing.T) {
	h := newHarness(t)
	h.starterWindows(windowstest.New("bo-1", "bo-2"))
	h.groups[7] = []string{"bo-1", "bo-2"}
	group := h.create(h.patchOn(`{}`))
	named := h.create(h.runOn("bo-1", "free-1"))
	for name, id := range map[string]int64{"a wholly closed group": group.ID, "a named closed node": named.ID} {
		f := wantOutcome(t, h.fireAt(id, h.in(time.Hour)), OutcomeSkipped, "freeze")
		if f.JobID != nil {
			t.Errorf("%s started job %d", name, *f.JobID)
		}
	}
	if len(h.ownJobs()) != 0 {
		t.Error("a skipped firing left a job")
	}

	// One open node is enough for a group.
	h.groups[7] = []string{"bo-1", "free-2"}
	f := lastFiring(t, h.fireAt(group.ID, h.in(time.Hour+7*24*time.Hour)))
	if f.Outcome != OutcomeStarted {
		t.Fatalf("firing = %+v", f)
	}
	if job := h.job(*f.JobID); len(job.Targets) != 1 || len(job.LeftOut) != 1 {
		t.Errorf("job = %+v", job)
	}
}

func TestSaving_WarnsOfAStartThatWouldBeSkipped(t *testing.T) {
	h := newHarness(t)
	fake := windowstest.New("warn-1").At(windowstest.Before)
	h.starterWindows(fake)
	h.base, h.now = windowstest.Before, windowstest.Before

	for name, tt := range map[string]struct {
		change func(*Input)
		want   []string // nothing: no warning
	}{
		"in the blackout":              {func(*Input) {}, []string{"its next start", "2026-12-21 12:30", "freeze"}},
		"a no-op run":                  {func(in *Input) { in.Options = json.RawMessage(`{"noop":true}`) }, nil},
		"after it":                     {func(in *Input) { in.StartAt = windowstest.After }, nil},
		"another node":                 {func(in *Input) { in.Targets = []string{"free"} }, nil},
		"a later repeat, not the next": {func(in *Input) { in.StartAt, in.Repeat = h.in(10*time.Minute), &Repeat{Every: 30, Unit: UnitMinute} }, []string{"its start, 2026-12-21 12:10", "freeze"}},
	} {
		in := h.runOn("warn-1")
		tt.change(&in)
		sched := h.create(in)
		if (sched.Warning == "") != (tt.want == nil) {
			t.Errorf("%s: warning = %q", name, sched.Warning)
		}
		for _, w := range tt.want {
			if !strings.Contains(sched.Warning, w) {
				t.Errorf("%s: warning = %q, want it to mention %q", name, sched.Warning, w)
			}
		}
	}
}

// A schedule repeats every 24 hours of UTC, a window opens at a local
// time: a daily schedule inside its window in winter is outside it once
// the clocks change.
func TestSaving_WarnsOfADailyScheduleThatLeavesItsWindowWhenClocksChange(t *testing.T) {
	h := newHarness(t)
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	h.base, h.now = now, now
	h.starterWindows(nightly{now})
	in := h.runOn("night-1")
	in.StartAt, in.Repeat = now.Add(30*time.Minute), &Repeat{Every: 1, Unit: UnitDay}
	if sched := h.create(in); !strings.Contains(sched.Warning, "its start, 2027-03-29 00:30") || !strings.Contains(sched.Warning, "night") {
		t.Errorf("warning = %q; want the first start after the clocks change", sched.Warning)
	}
	in.Repeat = nil
	if sched := h.create(in); sched.Warning != "" {
		t.Errorf("once, inside the window: warning = %q", sched.Warning)
	}
}

// nightly opens every node from 01:00 to 02:00 in Berlin.
type nightly struct{ now time.Time }

func (n nightly) Snapshot(context.Context) (*windows.Snapshot, error) {
	w := windows.Window{ID: 1, Name: "night", Kind: windows.KindMaintenance, Covers: windows.CoversAll, Groups: []windows.GroupRef{{ID: 1}},
		TimeZone: "Europe/Berlin", Recurrence: windows.Weekly, Weekdays: []int{0, 1, 2, 3, 4, 5, 6}, StartTime: "01:00", DurationMinutes: 60}
	return windows.NewSnapshot(n.now, []windows.Window{w}, classifier.NewTree([]classifier.Group{{ID: 1, IsRoot: true}}), nil), nil
}
