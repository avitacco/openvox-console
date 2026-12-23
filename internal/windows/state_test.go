package windows

import (
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

const (
	gAll = iota + 1
	gDatabases
	gWeb
	gPayments
)

func fleet() *classifier.Tree {
	root := int64(gAll)
	group := func(id int64, name string, pins ...string) classifier.Group {
		return classifier.Group{ID: id, Name: name, ParentID: &root, Priority: int(id), Pins: pins}
	}
	return classifier.NewTree([]classifier.Group{
		{ID: gAll, Name: "All Nodes", IsRoot: true},
		group(gDatabases, "Databases", "db1"),
		group(gWeb, "Web", "web1", "shop1"),
		group(gPayments, "Payments", "shop1"),
	})
}

func weekly(id int64, name, kind string, start string, minutes int, group int64, days ...int) Window {
	return Window{ID: id, Name: name, Kind: kind, Covers: CoversAll, Groups: []GroupRef{{ID: group}}, TimeZone: "UTC",
		Recurrence: Weekly, Weekdays: days, StartTime: start, DurationMinutes: minutes}
}

var everyDay = []int{0, 1, 2, 3, 4, 5, 6}

func snapshot(now string, ws ...Window) *Snapshot {
	return NewSnapshot(utc(now), ws, fleet(), nil)
}

func TestState(t *testing.T) {
	nightly := weekly(1, "nightly", KindMaintenance, "00:00", 360, gAll, everyDay...)
	sundays := weekly(2, "sundays", KindMaintenance, "00:00", 360, gDatabases, 0)
	webWindow := weekly(3, "web", KindMaintenance, "00:00", 360, gWeb, everyDay...)
	payments := weekly(4, "payments", KindMaintenance, "04:00", 360, gPayments, everyDay...)
	freeze := Window{ID: 5, Name: "freeze", Kind: KindBlackout, Covers: CoversAll, Groups: []GroupRef{{ID: gAll}}, TimeZone: "UTC",
		Recurrence: Once, Date: "2026-12-21", StartTime: "00:00", DurationMinutes: 48 * 60}
	past := freeze
	past.Kind, past.Name, past.Date = KindMaintenance, "past", "2026-01-01"
	webNoon := weekly(6, "web noon", KindMaintenance, "12:00", 60, gWeb, everyDay...)
	patchOnly := sundays
	patchOnly.Covers = CoversPatch

	// 2026-12-21 is a Monday.
	const monday = "2026-12-21 01:00"
	for name, tt := range map[string]struct {
		node     string
		at       string
		patching bool
		windows  []Window
		open     bool
		by       string
		changes  string // "" for never
	}{
		"no windows":                        {"web1", monday, false, nil, true, "", ""},
		"windows on another group":          {"web1", monday, false, []Window{sundays}, true, "", ""},
		"inside":                            {"web1", monday, false, []Window{nightly}, true, "", "2026-12-21 06:00"},
		"the moment it ends":                {"web1", "2026-12-21 06:00", false, []Window{nightly}, false, "nightly", "2026-12-22 00:00"},
		"the moment it starts":              {"web1", "2026-12-22 00:00", false, []Window{nightly}, true, "", "2026-12-22 06:00"},
		"a child replaces its parent":       {"db1", monday, false, []Window{nightly, sundays}, false, "sundays", "2026-12-27 00:00"},
		"the parent's others are unchanged": {"web1", monday, false, []Window{nightly, sundays}, true, "", "2026-12-21 06:00"},
		"a blackout inside a window":        {"web1", monday, false, []Window{nightly, freeze}, false, "freeze", "2026-12-23 00:00"},
		"a parent's blackout is not replaced": {"db1", monday, false, []Window{freeze,
			weekly(7, "always", KindMaintenance, "00:00", 1440, gDatabases, everyDay...)}, false, "freeze", "2026-12-23 00:00"},
		"unrelated groups, one open":            {"shop1", monday, false, []Window{webWindow, payments}, false, "payments", "2026-12-21 04:00"},
		"unrelated groups, both open":           {"shop1", "2026-12-21 05:00", false, []Window{webWindow, payments}, true, "", "2026-12-21 06:00"},
		"any window of one group is enough":     {"web1", "2026-12-21 12:30", false, []Window{webWindow, webNoon}, true, "", "2026-12-21 13:00"},
		"unrelated groups that never overlap":   {"shop1", monday, false, []Window{webNoon, payments}, false, "web noon", ""},
		"a one-off window that is over":         {"web1", monday, false, []Window{past}, false, "past", ""},
		"patching only, a patch run":            {"db1", monday, true, []Window{patchOnly}, false, "sundays", "2026-12-27 00:00"},
		"patching only, any other job":          {"db1", monday, false, []Window{patchOnly}, true, "", ""},
		"patching only leaves the parent's be":  {"db1", "2026-12-21 07:00", false, []Window{nightly, patchOnly}, false, "nightly", "2026-12-22 00:00"},
		"windows that touch are one opening":    {"db1", monday, false, []Window{weekly(8, "all day", KindMaintenance, "00:00", 1440, gDatabases, 1, 2)}, true, "", "2026-12-23 00:00"},
		"a node nothing is known of is in root": {"ghost", "2026-12-21 07:00", false, []Window{nightly, sundays}, false, "nightly", "2026-12-22 00:00"},
	} {
		t.Run(name, func(t *testing.T) {
			got := snapshot(tt.at, tt.windows...).State(tt.node, tt.patching, utc(tt.at))
			if got.Open != tt.open {
				t.Fatalf("open = %v, want %v (%+v)", got.Open, tt.open, got.ClosedBy)
			}
			changes := ""
			if got.ChangesAt != nil {
				changes = got.ChangesAt.UTC().Format("2006-01-02 15:04")
			}
			if changes != tt.changes {
				t.Errorf("changes at %q, want %q", changes, tt.changes)
			}
			if !tt.open && (got.ClosedBy.Window != tt.by || got.NeverOpens != (tt.changes == "")) {
				t.Errorf("closed by %+v (never opens: %v), want %q", got.ClosedBy, got.NeverOpens, tt.by)
			}
		})
	}
}

func TestClosed_SaysWhyAndWhen(t *testing.T) {
	freeze := Window{ID: 5, Name: "freeze", Kind: KindBlackout, Covers: CoversAll, Groups: []GroupRef{{ID: gWeb}}, TimeZone: "Europe/Berlin",
		Recurrence: Once, Date: "2026-12-21", StartTime: "00:00", DurationMinutes: 48 * 60}
	s := snapshot("2026-12-21 12:00", freeze)
	closed := s.Closed([]string{"db1", "web1"}, false, s.Now)
	if len(closed) != 1 {
		t.Fatalf("closed = %+v, want web1 only", closed)
	}
	if got, want := Describe(closed), `web1 is in blackout "freeze", next open 2026-12-23 00:00 CET`; got != want {
		t.Errorf("Describe = %q, want %q", got, want)
	}
	if got := Describe(make([]Closed, 7)); !strings.HasSuffix(got, "and 2 more") {
		t.Errorf("Describe(7) = %q", got)
	}
}

func TestFirstSkipped(t *testing.T) {
	// 01:30 in Berlin all year is 00:30 UTC in winter and 23:30 in summer.
	berlin := weekly(1, "night", KindMaintenance, "01:00", 60, gWeb, everyDay...)
	berlin.TimeZone = "Europe/Berlin"
	s := snapshot("2026-12-21 00:00", berlin)
	daily := func(first string) func(func(time.Time) bool) {
		return func(yield func(time.Time) bool) {
			for at := utc(first); yield(at); at = at.Add(24 * time.Hour) {
			}
		}
	}
	got := s.FirstSkipped([]string{"web1"}, false, false, daily("2026-12-21 00:30"))
	if got == nil || !got.At.Equal(utc("2027-03-29 00:30")) || got.Closed.Window != "night" {
		t.Fatalf("a daily schedule leaving its window when clocks change = %+v, want 2027-03-29", got)
	}
	if got := s.FirstSkipped([]string{"web1", "db1"}, true, false, daily("2026-12-21 12:00")); got == nil || got.Closed.Certname != "web1" {
		t.Errorf("one named node closed = %+v, want skipped", got)
	}
	if got := s.FirstSkipped([]string{"web1", "db1"}, false, false, daily("2026-12-21 12:00")); got != nil {
		t.Errorf("a group with an open node = %+v, want none skipped", got)
	}
}
