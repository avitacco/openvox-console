package windows

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

// Horizon is how far ahead a node's state is worked out. A node with no
// opening within it is said never to open.
const Horizon = 366 * 24 * time.Hour

// Closed is a node that may not be changed, and why.
type Closed struct {
	Certname string `json:"certname"`
	// Window is the active blackout, or the maintenance window the node
	// is outside.
	Window   string `json:"window"`
	WindowID int64  `json:"windowId"`
	Blackout bool   `json:"blackout,omitempty"`
	// OpensAt is when the node next opens; nil when it does not within a
	// year.
	OpensAt *time.Time `json:"opensAt,omitempty"`
	// TimeZone is the window's, for showing OpensAt.
	TimeZone string `json:"timeZone,omitempty"`
}

func (c Closed) String() string {
	why := fmt.Sprintf("outside maintenance window %q", c.Window)
	if c.Blackout {
		why = fmt.Sprintf("in blackout %q", c.Window)
	}
	return fmt.Sprintf("%s is %s, %s", c.Certname, why, c.opens())
}

func (c Closed) opens() string {
	if c.OpensAt == nil {
		return "and does not open in the next year"
	}
	at := c.OpensAt.UTC()
	if loc, err := time.LoadLocation(c.TimeZone); err == nil {
		at = at.In(loc)
	}
	return "next open " + at.Format("2006-01-02 15:04 MST")
}

// Describe lists closed nodes for a message, the first few in full.
func Describe(closed []Closed) string {
	const shown = 5
	parts := make([]string, 0, shown+1)
	for i, c := range closed {
		if i == shown {
			parts = append(parts, fmt.Sprintf("and %d more", len(closed)-shown))
			break
		}
		parts = append(parts, c.String())
	}
	return strings.Join(parts, "; ")
}

// State is whether a node may be changed at a moment, and what comes next.
type State struct {
	Open bool `json:"open"`
	// ClosedBy says why, when it is not.
	ClosedBy *Closed `json:"closedBy,omitempty"`
	// ChangesAt is when Open next changes; nil when not within a year.
	ChangesAt *time.Time `json:"changesAt,omitempty"`
	// NeverOpens is set on a closed node with no opening within a year.
	NeverOpens bool `json:"neverOpens,omitempty"`
	// Held is whether any window applies to the node at all.
	Held bool `json:"held"`
}

// Snapshot is the windows, groups and facts at one moment, for asking
// about any number of nodes. It is not safe for concurrent use.
type Snapshot struct {
	// Now is the database's clock when the snapshot was taken.
	Now     time.Time
	windows []Window
	tree    *classifier.Tree
	facts   map[string]map[string]any

	timelines map[string]timeline
}

// NewSnapshot builds a Snapshot. facts are by certname; a node without
// any is in the groups it is pinned to.
func NewSnapshot(now time.Time, windows []Window, tree *classifier.Tree, facts map[string]map[string]any) *Snapshot {
	return &Snapshot{Now: now, windows: windows, tree: tree, facts: facts, timelines: map[string]timeline{}}
}

// rules are the windows a node is held to: every blackout, and for each
// unrelated group with maintenance windows, those windows.
type rules struct {
	blackouts   []Window
	maintenance [][]Window
}

func (r rules) none() bool { return len(r.blackouts) == 0 && len(r.maintenance) == 0 }

func (r rules) key() string {
	var b strings.Builder
	for _, w := range r.blackouts {
		fmt.Fprintf(&b, "%d,", w.ID)
	}
	for _, group := range r.maintenance {
		b.WriteByte('/')
		for _, w := range group {
			fmt.Fprintf(&b, "%d,", w.ID)
		}
	}
	return b.String()
}

func (s *Snapshot) rules(certname string, patching bool) rules {
	if len(s.windows) == 0 {
		return rules{}
	}
	var in []int64
	member := map[int64]bool{}
	for _, g := range s.tree.Matching(certname, s.facts[certname]) {
		in = append(in, g.ID)
		member[g.ID] = true
	}
	var r rules
	byGroup := map[int64][]Window{}
	for _, w := range s.windows {
		if w.Covers == CoversPatch && !patching {
			continue
		}
		applies := false
		for _, g := range w.Groups {
			if !member[g.ID] {
				continue
			}
			applies = true
			if w.Kind == KindMaintenance {
				byGroup[g.ID] = append(byGroup[g.ID], w)
			}
		}
		if applies && w.Kind == KindBlackout {
			r.blackouts = append(r.blackouts, w)
		}
	}
	for _, id := range in {
		if len(byGroup[id]) == 0 {
			continue
		}
		replaced := false
		for other := range byGroup {
			if s.tree.IsAncestor(id, other) {
				replaced = true
				break
			}
		}
		if !replaced {
			r.maintenance = append(r.maintenance, byGroup[id])
		}
	}
	return r
}

// segment is a stretch of time from From to the next segment's.
// closedBy is nil while the node is open.
type segment struct {
	from     time.Time
	closedBy *Window
}

// timeline is a node's state from its first segment's start to Horizon
// later.
type timeline []segment

// at is the index of the segment holding t.
func (tl timeline) at(t time.Time) int {
	i := sort.Search(len(tl), func(i int) bool { return tl[i].from.After(t) })
	if i == 0 {
		return 0
	}
	return i - 1
}

// next is when the node is next open (or closed), looking from segment i.
func (tl timeline) next(i int, open bool) *time.Time {
	for ; i < len(tl); i++ {
		if (tl[i].closedBy == nil) == open {
			at := tl[i].from
			return &at
		}
	}
	return nil
}

// timeline works out when the nodes held to r are open, from from on.
func (s *Snapshot) timeline(r rules, from time.Time) timeline {
	key := from.Format(time.RFC3339Nano) + "|" + r.key()
	if tl, ok := s.timelines[key]; ok {
		return tl
	}
	to := from.Add(Horizon)
	spans := map[int64][]Span{}
	points := []time.Time{from}
	collect := func(w Window) {
		if _, ok := spans[w.ID]; ok {
			return
		}
		spans[w.ID] = w.Occurrences(from, to)
		for _, span := range spans[w.ID] {
			points = append(points, span.Start, span.End)
		}
	}
	for _, w := range r.blackouts {
		collect(w)
	}
	for _, group := range r.maintenance {
		for _, w := range group {
			collect(w)
		}
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Before(points[j]) })

	// Points are visited in order, so spans that are over are dropped
	// from the front. All of a window's spans last equally long, so they
	// end in the order they start.
	active := func(w Window, t time.Time) bool {
		left := spans[w.ID]
		for len(left) > 0 && !left[0].End.After(t) {
			left = left[1:]
		}
		spans[w.ID] = left
		return len(left) > 0 && !left[0].Start.After(t)
	}
	var tl timeline
	for _, t := range points {
		if t.Before(from) || !t.Before(to) {
			continue
		}
		by := r.closedBy(t, active)
		if n := len(tl); n > 0 {
			last := tl[n-1]
			if (last.closedBy == nil) == (by == nil) && (by == nil || by.ID == last.closedBy.ID) {
				continue
			}
		}
		tl = append(tl, segment{from: t, closedBy: by})
	}
	s.timelines[key] = tl
	return tl
}

func (r rules) closedBy(t time.Time, active func(Window, time.Time) bool) *Window {
	for i, w := range r.blackouts {
		if active(w, t) {
			return &r.blackouts[i]
		}
	}
	for _, group := range r.maintenance {
		open := false
		for _, w := range group {
			open = active(w, t) || open
		}
		if !open {
			return &group[0]
		}
	}
	return nil
}

func closedNode(certname string, by *Window, opens *time.Time) *Closed {
	return &Closed{Certname: certname, Window: by.Name, WindowID: by.ID, Blackout: by.Kind == KindBlackout, OpensAt: opens, TimeZone: by.TimeZone}
}

// State is certname's state at a moment, for a patch run or for any
// other job.
func (s *Snapshot) State(certname string, patching bool, at time.Time) State {
	r := s.rules(certname, patching)
	if r.none() {
		return State{Open: true}
	}
	tl := s.timeline(r, at)
	i := tl.at(at)
	by := tl[i].closedBy
	state := State{Open: by == nil, Held: true, ChangesAt: tl.next(i, by != nil)}
	if by != nil {
		state.ClosedBy = closedNode(certname, by, state.ChangesAt)
		state.NeverOpens = state.ChangesAt == nil
	}
	return state
}

// Closed is those of certnames that are closed at a moment, in the
// order given.
func (s *Snapshot) Closed(certnames []string, patching bool, at time.Time) []Closed {
	var closed []Closed
	for _, c := range certnames {
		if state := s.State(c, patching, at); !state.Open {
			closed = append(closed, *state.ClosedBy)
		}
	}
	return closed
}

// Skipped is a start of a schedule that would not happen.
type Skipped struct {
	At     time.Time
	Closed Closed
}

// FirstSkipped is the first of starts at which a job on certnames would
// not start: at which any of them is closed when they were named, or
// all of them when a query or group matched them. starts are in order,
// and those beyond Horizon are not looked at. It is nil when all would.
func (s *Snapshot) FirstSkipped(certnames []string, named, patching bool, starts func(yield func(time.Time) bool)) *Skipped {
	if len(certnames) == 0 || len(s.windows) == 0 {
		return nil
	}
	// Nodes held to the same windows are closed at the same times.
	type held struct {
		certname string
		tl       timeline
	}
	var kinds []held
	seen := map[string]bool{}
	for _, c := range certnames {
		r := s.rules(c, patching)
		if r.none() {
			if !named {
				return nil // one node is always open
			}
			continue
		}
		if key := r.key(); !seen[key] {
			seen[key] = true
			kinds = append(kinds, held{c, s.timeline(r, s.Now)})
		}
	}
	if len(kinds) == 0 {
		return nil
	}
	var found *Skipped
	starts(func(at time.Time) bool {
		if at.After(s.Now.Add(Horizon)) {
			return false
		}
		var first *Closed
		open := 0
		for _, k := range kinds {
			i := k.tl.at(at)
			if by := k.tl[i].closedBy; by == nil {
				open++
			} else if first == nil {
				first = closedNode(k.certname, by, k.tl.next(i, true))
			}
		}
		if first != nil && (named || open == 0) {
			found = &Skipped{At: at, Closed: *first}
			return false
		}
		return true
	})
	return found
}
