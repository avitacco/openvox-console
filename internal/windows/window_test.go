package windows

import (
	"errors"
	"testing"
	"time"
)

func utc(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func starts(w Window, from, to string) []string {
	var out []string
	for _, s := range w.Occurrences(utc(from), utc(to)) {
		out = append(out, s.Start.UTC().Format("2006-01-02 15:04"))
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOccurrences(t *testing.T) {
	const berlin = "Europe/Berlin"
	for name, tt := range map[string]struct {
		w        Window
		from, to string
		want     []string
	}{
		"weekly keeps local time into summer": {
			Window{Recurrence: Weekly, Weekdays: []int{6}, StartTime: "02:00", DurationMinutes: 60, TimeZone: berlin},
			"2026-03-20 00:00", "2026-04-05 00:00", []string{"2026-03-21 01:00", "2026-03-28 01:00", "2026-04-04 00:00"}},
		"weekly keeps local time into winter": {
			Window{Recurrence: Weekly, Weekdays: []int{6}, StartTime: "02:00", DurationMinutes: 60, TimeZone: berlin},
			"2026-10-23 00:00", "2026-11-01 00:00", []string{"2026-10-24 00:00", "2026-10-31 01:00"}},
		"a start the clocks skip moves to after the skip": {
			Window{Recurrence: Once, Date: "2026-03-29", StartTime: "02:30", DurationMinutes: 60, TimeZone: berlin},
			"2026-03-28 00:00", "2026-03-31 00:00", []string{"2026-03-29 01:00"}},
		"a skipped start west of Greenwich": {
			Window{Recurrence: Once, Date: "2026-03-08", StartTime: "02:30", DurationMinutes: 60, TimeZone: "America/New_York"},
			"2026-03-07 00:00", "2026-03-10 00:00", []string{"2026-03-08 07:00"}},
		"a start the clocks show twice is the first": {
			Window{Recurrence: Once, Date: "2026-10-25", StartTime: "02:30", DurationMinutes: 60, TimeZone: berlin},
			"2026-10-24 00:00", "2026-10-27 00:00", []string{"2026-10-25 00:30"}},
		"a repeated start west of Greenwich": {
			Window{Recurrence: Once, Date: "2026-11-01", StartTime: "01:30", DurationMinutes: 60, TimeZone: "America/New_York"},
			"2026-10-31 00:00", "2026-11-03 00:00", []string{"2026-11-01 05:30"}},
		"second Tuesday": {
			Window{Recurrence: Monthly, Weekdays: []int{2}, Week: 2, StartTime: "22:00", DurationMinutes: 60, TimeZone: "UTC"},
			"2026-08-01 00:00", "2026-11-30 00:00", []string{"2026-08-11 22:00", "2026-09-08 22:00", "2026-10-13 22:00", "2026-11-10 22:00"}},
		"first weekday on the 1st": {
			Window{Recurrence: Monthly, Weekdays: []int{4}, Week: 1, StartTime: "00:00", DurationMinutes: 60, TimeZone: "UTC"},
			"2026-09-30 00:00", "2026-10-20 00:00", []string{"2026-10-01 00:00"}},
		"last Friday, in February and across the year": {
			Window{Recurrence: Monthly, Weekdays: []int{5}, Week: LastWeek, StartTime: "20:00", DurationMinutes: 60, TimeZone: "UTC"},
			"2026-12-01 00:00", "2027-03-01 00:00", []string{"2026-12-25 20:00", "2027-01-29 20:00", "2027-02-26 20:00"}},
		"last day of the month is that weekday": {
			Window{Recurrence: Monthly, Weekdays: []int{0}, Week: LastWeek, StartTime: "23:00", DurationMinutes: 180, TimeZone: "UTC"},
			"2027-02-01 03:00", "2027-03-01 00:00", []string{"2027-02-28 23:00"}},
		"one under way at from is included, one just over is not": {
			Window{Recurrence: Weekly, Weekdays: []int{0, 1}, StartTime: "23:00", DurationMinutes: 120, TimeZone: "UTC"},
			"2026-12-21 01:00", "2026-12-22 00:30", []string{"2026-12-21 23:00"}},
		"crossing midnight": {
			Window{Recurrence: Weekly, Weekdays: []int{1}, StartTime: "23:00", DurationMinutes: 120, TimeZone: "UTC"},
			"2026-12-22 00:30", "2026-12-22 00:45", []string{"2026-12-21 23:00"}},
		"a week long, begun a week ago in a far zone": {
			Window{Recurrence: Once, Date: "2026-12-16", StartTime: "00:00", DurationMinutes: MaxDuration, TimeZone: "Pacific/Kiritimati"},
			"2026-12-22 09:59", "2026-12-23 00:00", []string{"2026-12-15 10:00"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := starts(tt.w, tt.from, tt.to); !equal(got, tt.want) {
				t.Errorf("starts = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	ok := func() Window {
		return Window{Name: " Sunday ", Kind: KindMaintenance, Groups: []GroupRef{{ID: 1}}, TimeZone: "Europe/Berlin",
			Recurrence: Weekly, Weekdays: []int{6, 0, 6}, StartTime: "02:00", DurationMinutes: 240, Week: 3, Date: "x"}
	}
	w := ok()
	if err := w.normalize(); err != nil {
		t.Fatal(err)
	}
	if w.Name != "Sunday" || w.Covers != CoversAll || len(w.Weekdays) != 2 || w.Week != 0 || w.Date != "" {
		t.Errorf("normalized = %+v", w)
	}
	for field, change := range map[string]func(*Window){
		"name":            func(w *Window) { w.Name = " " },
		"kind":            func(w *Window) { w.Kind = "x" },
		"covers":          func(w *Window) { w.Covers = "x" },
		"groupIds":        func(w *Window) { w.Groups = nil },
		"timeZone":        func(w *Window) { w.TimeZone = "Mars/Olympus" },
		"startTime":       func(w *Window) { w.StartTime = "25:00" },
		"durationMinutes": func(w *Window) { w.DurationMinutes = 14 },
		"weekdays":        func(w *Window) { w.Weekdays = nil },
		"week":            func(w *Window) { w.Recurrence, w.Weekdays, w.Week = Monthly, []int{2}, 5 },
		"date":            func(w *Window) { w.Recurrence, w.Date = Once, "2026-02-30" },
		"recurrence":      func(w *Window) { w.Recurrence = "daily" },
	} {
		w := ok()
		change(&w)
		var bad *InvalidError
		if err := w.normalize(); !errors.As(err, &bad) || bad.Field != field {
			t.Errorf("changing %s: error = %v, want one on that field", field, err)
		}
	}
	for _, zone := range []string{"", "Local"} {
		w := ok()
		w.TimeZone = zone
		if err := w.normalize(); err == nil {
			t.Errorf("time zone %q was accepted", zone)
		}
	}
}
