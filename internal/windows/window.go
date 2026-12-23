// Package windows says when the nodes of a node group may be changed
// (add-maintenance-windows): maintenance windows, outside which their
// nodes are closed, and blackouts, during which they are.
//
// The orchestrator's Starter asks it which of a job's nodes are closed
// before recording a job, so every way of starting one is held alike.
// Puppet's own periodic runs are started by the node and are not.
package windows

import (
	"fmt"
	"sort"
	"strings"
	"time"
	// Zones are looked up by name, and the console's image may carry no
	// zone files.
	_ "time/tzdata"
)

// Kinds of window, what one covers, and how one recurs.
const (
	KindMaintenance = "maintenance"
	KindBlackout    = "blackout"

	CoversAll   = "all"
	CoversPatch = "patch"

	Weekly  = "weekly"
	Monthly = "monthly"
	Once    = "once"
)

// Limits on a window.
const (
	MinDuration   = 15
	MaxDuration   = 7 * 24 * 60
	MaxNameLength = 100
	// LastWeek is Week for the last such weekday of a month.
	LastWeek = -1
)

// GroupRef names a node group a window is attached to.
type GroupRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Window is a maintenance window or a blackout.
type Window struct {
	ID     int64      `json:"id"`
	Name   string     `json:"name"`
	Kind   string     `json:"kind"`
	Covers string     `json:"covers"`
	Groups []GroupRef `json:"groups"`

	TimeZone   string `json:"timeZone"`
	Recurrence string `json:"recurrence"`
	// Weekdays are the days a weekly window starts on, or the one a
	// monthly window does; 0 is Sunday.
	Weekdays []int `json:"weekdays,omitempty"`
	// Week is which of that weekday in the month: 1 to 4, or LastWeek.
	Week int `json:"week,omitempty"`
	// Date is a one-off window's day, as 2006-01-02.
	Date string `json:"date,omitempty"`
	// StartTime is local to TimeZone, as 15:04.
	StartTime       string `json:"startTime"`
	DurationMinutes int    `json:"durationMinutes"`

	CreatedBy string    `json:"createdBy,omitempty"`
	UpdatedBy string    `json:"updatedBy,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// InvalidError is a window refused for what it says. Field is the one
// it concerns, as the API spells it.
type InvalidError struct{ Field, Reason string }

func (e *InvalidError) Error() string { return e.Reason }

func invalid(field, format string, a ...any) error {
	return &InvalidError{Field: field, Reason: fmt.Sprintf(format, a...)}
}

// normalize checks w and puts it in the form it is stored in.
func (w *Window) normalize() error {
	w.Name = strings.TrimSpace(w.Name)
	switch {
	case w.Name == "":
		return invalid("name", "a name is required")
	case len([]rune(w.Name)) > MaxNameLength:
		return invalid("name", "a name may be at most %d characters", MaxNameLength)
	}
	if w.Covers == "" {
		w.Covers = CoversAll
	}
	if w.Kind != KindMaintenance && w.Kind != KindBlackout {
		return invalid("kind", "kind must be %q or %q", KindMaintenance, KindBlackout)
	}
	if w.Covers != CoversAll && w.Covers != CoversPatch {
		return invalid("covers", "covers must be %q or %q", CoversAll, CoversPatch)
	}
	if len(w.Groups) == 0 {
		return invalid("groupIds", "choose at least one node group")
	}
	// "Local" is this server's zone, which is not the same on every
	// instance, and "" is UTC by accident.
	if _, err := time.LoadLocation(w.TimeZone); err != nil || w.TimeZone == "" || w.TimeZone == "Local" {
		return invalid("timeZone", "unknown time zone %q: use a name such as Europe/Berlin or UTC", w.TimeZone)
	}
	at, err := time.Parse("15:04", w.StartTime)
	if err != nil {
		return invalid("startTime", "the start time must be a time of day such as 02:00")
	}
	w.StartTime = at.Format("15:04")
	if w.DurationMinutes < MinDuration || w.DurationMinutes > MaxDuration {
		return invalid("durationMinutes", "a window must last between 15 minutes and 7 days")
	}

	seen := map[int]bool{}
	days := []int{}
	for _, d := range w.Weekdays {
		if d < 0 || d > 6 {
			return invalid("weekdays", "a weekday must be between 0 (Sunday) and 6 (Saturday)")
		}
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	sort.Ints(days)
	w.Weekdays = days
	switch w.Recurrence {
	case Weekly:
		if len(days) == 0 {
			return invalid("weekdays", "choose at least one day")
		}
		w.Week, w.Date = 0, ""
	case Monthly:
		if len(days) != 1 {
			return invalid("weekdays", "choose one weekday")
		}
		if w.Week != LastWeek && (w.Week < 1 || w.Week > 4) {
			return invalid("week", "choose the first to fourth, or the last (-1), such weekday of the month")
		}
		w.Date = ""
	case Once:
		if _, err := time.Parse(time.DateOnly, w.Date); err != nil {
			return invalid("date", "the date must be a day such as 2026-12-24")
		}
		w.Weekdays, w.Week = []int{}, 0
	default:
		return invalid("recurrence", "recurrence must be %q, %q or %q", Weekly, Monthly, Once)
	}
	return nil
}

func (w Window) location() *time.Location {
	loc, err := time.LoadLocation(w.TimeZone)
	if err != nil {
		return time.UTC // stored windows were checked; the zone data is embedded
	}
	return loc
}

func (w Window) startMinute() int {
	at, _ := time.Parse("15:04", w.StartTime)
	return at.Hour()*60 + at.Minute()
}

// Span is one occurrence: from Start up to, not including, End.
type Span struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Occurrences are w's occurrences that are not over at from and begin
// before to, in order.
func (w Window) Occurrences(from, to time.Time) []Span {
	loc := w.location()
	minute := w.startMinute()
	length := time.Duration(w.DurationMinutes) * time.Minute
	var spans []Span
	add := func(year int, month time.Month, day int) {
		start := localStart(year, month, day, minute, loc)
		if end := start.Add(length); end.After(from) && start.Before(to) {
			spans = append(spans, Span{Start: start, End: end})
		}
	}

	// A day early and late, so that no zone's offset hides an occurrence.
	first := from.Add(-length).In(loc).AddDate(0, 0, -1)
	last := to.In(loc).AddDate(0, 0, 1)
	switch w.Recurrence {
	case Once:
		if d, err := time.Parse(time.DateOnly, w.Date); err == nil {
			add(d.Year(), d.Month(), d.Day())
		}
	case Weekly:
		on := [7]bool{}
		for _, d := range w.Weekdays {
			on[d] = true
		}
		// Civil dates are walked in UTC, where every day has 24 hours.
		day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC)
		end := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
		for ; !day.After(end); day = day.AddDate(0, 0, 1) {
			if on[day.Weekday()] {
				add(day.Year(), day.Month(), day.Day())
			}
		}
	case Monthly:
		month := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
		for ; !month.After(time.Date(last.Year(), last.Month(), 1, 0, 0, 0, 0, time.UTC)); month = month.AddDate(0, 1, 0) {
			add(month.Year(), month.Month(), nthWeekday(month, time.Weekday(w.Weekdays[0]), w.Week))
		}
	}
	return spans
}

// nthWeekday is the day of the month of its week-th day, or its last.
func nthWeekday(month time.Time, day time.Weekday, week int) int {
	if week == LastWeek {
		last := month.AddDate(0, 1, -1)
		return last.Day() - (int(last.Weekday())-int(day)+7)%7
	}
	return 1 + (int(day)-int(month.Weekday())+7)%7 + (week-1)*7
}

// localStart is the instant a clock in loc shows minute on that day. A
// time the clocks skip becomes the first moment after the skip, and one
// they show twice is the first of the two.
func localStart(year int, month time.Month, day, minute int, loc *time.Location) time.Time {
	t := time.Date(year, month, day, 0, minute, 0, 0, loc)
	// What each clock reads, compared as if both were UTC.
	wanted := time.Date(year, month, day, 0, minute, 0, 0, time.UTC)
	_, offset := t.Zone()
	shown := t.Add(time.Duration(offset) * time.Second).UTC()
	zoneStart, zoneEnd := t.ZoneBounds()
	switch {
	case shown.After(wanted): // skipped, and t is past the skip
		return zoneStart
	case shown.Before(wanted): // skipped, and t is before it
		return zoneEnd
	}
	if !zoneStart.IsZero() {
		_, before := zoneStart.Add(-time.Second).Zone()
		if earlier := t.Add(time.Duration(offset-before) * time.Second); earlier.Before(zoneStart) {
			return earlier
		}
	}
	return t
}
