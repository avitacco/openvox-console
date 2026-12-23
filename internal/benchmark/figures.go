package benchmark

import (
	"context"
	"sort"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

// Why a node has no result, besides the agent's reasons in
// internal/orchestrator.
const (
	// ReasonNoProfile is content without the profile.
	ReasonNoProfile = "no_profile"
	// ReasonNotAsked is a node that has not said yet what it has: it has
	// not been connected since the console began to ask.
	ReasonNotAsked = "not_asked"
	// ReasonWaiting is a node that will be scanned.
	ReasonWaiting = "waiting"
	// ReasonScanning is a node being scanned.
	ReasonScanning = "scanning"
	// ReasonFailed is a node whose scan failed; Error says why.
	ReasonFailed = "failed"
)

// reasonText is each reason in a CSV file.
var reasonText = map[string]string{
	orchestrator.BenchmarkUnsupportedOS: "the operating system is not supported",
	orchestrator.BenchmarkNoScanner:     "OpenSCAP is not installed",
	orchestrator.BenchmarkNoContent:     "no benchmark content for its operating system is installed",
	orchestrator.BenchmarkOldAgent:      "the node agent is too old",
	ReasonNoProfile:                     "its benchmark content does not have the profile",
	ReasonNotAsked:                      "it has not been connected yet",
	ReasonWaiting:                       "waiting for its first scan",
	ReasonScanning:                      "being scanned",
	ReasonFailed:                        "the scan failed",
}

// NodeFigures is one node for one profile. Result is nil for a node that
// was never scanned, with Reason; a node can have both: results, and why
// there are no newer ones.
type NodeFigures struct {
	Certname string `json:"certname"`
	Profile  string `json:"profile"`
	// Assigned is whether an assignment has it scanned.
	Assigned bool    `json:"assigned"`
	Result   *Result `json:"result,omitempty"`
	// Accepted is how many of its failures an exception covers.
	Accepted int      `json:"accepted"`
	Percent  *float64 `json:"percent"`
	// PercentAccepted leaves the accepted failures out.
	PercentAccepted *float64   `json:"percentAccepted"`
	Reason          string     `json:"reason,omitempty"`
	Error           string     `json:"error,omitempty"`
	TriedAt         *time.Time `json:"triedAt,omitempty"`
	OS              string     `json:"os,omitempty"`
}

// Figures is a set of nodes for one profile.
type Figures struct {
	Nodes   int `json:"nodes"`
	Scanned int `json:"scanned"`
	Counts
	Accepted        int      `json:"accepted"`
	Percent         *float64 `json:"percent"`
	PercentAccepted *float64 `json:"percentAccepted"`
	// OldestScan is the scan longest ago that the figures include.
	OldestScan *time.Time `json:"oldestScan,omitempty"`
}

func (f *Figures) add(n NodeFigures) {
	f.Nodes++
	if n.Result == nil {
		return
	}
	f.Scanned++
	f.Counts.add(n.Result.Counts)
	f.Accepted += n.Accepted
	if f.OldestScan == nil || n.Result.ScannedAt.Before(*f.OldestScan) {
		at := n.Result.ScannedAt
		f.OldestScan = &at
	}
	f.Percent = Percent(f.Passed, f.Failed, 0)
	f.PercentAccepted = Percent(f.Passed, f.Failed, f.Accepted)
}

// accepted finds the exception that covers a node's failure.
type accepted struct {
	byRule map[string][]Exception
	groups map[int64]map[string]bool
}

// newAccepted leaves out exceptions that have ended.
func newAccepted(exceptions []Exception, members map[int64][]string, now time.Time) accepted {
	a := accepted{byRule: map[string][]Exception{}, groups: map[int64]map[string]bool{}}
	for _, e := range exceptions {
		if !now.Before(e.ExpiresAt) {
			continue
		}
		a.byRule[e.Rule] = append(a.byRule[e.Rule], e)
		if e.GroupID != 0 && a.groups[e.GroupID] == nil {
			in := make(map[string]bool, len(members[e.GroupID]))
			for _, name := range members[e.GroupID] {
				in[name] = true
			}
			a.groups[e.GroupID] = in
		}
	}
	return a
}

func (a accepted) rules() []string {
	out := make([]string, 0, len(a.byRule))
	for rule := range a.byRule {
		out = append(out, rule)
	}
	return out
}

func (a accepted) covers(e Exception, certname string) bool {
	return e.Certname == certname || e.GroupID != 0 && a.groups[e.GroupID][certname]
}

// find returns the exception that lasts longest, or nil.
func (a accepted) find(rule, certname string) *Exception {
	var best *Exception
	for i := range a.byRule[rule] {
		e := &a.byRule[rule][i]
		if a.covers(*e, certname) && (best == nil || e.ExpiresAt.After(best.ExpiresAt)) {
			best = e
		}
	}
	return best
}

// view is one profile over the nodes a reader may see.
type view struct {
	profile  string
	nodes    []NodeFigures
	accepted accepted
}

func (v view) names() []string {
	out := make([]string, len(v.nodes))
	for i, n := range v.nodes {
		out[i] = n.Certname
	}
	return out
}

func (v view) figures(keep func(NodeFigures) bool) Figures {
	var f Figures
	for _, n := range v.nodes {
		if keep == nil || keep(n) {
			f.add(n)
		}
	}
	return f
}

// snapshot is what every view of one request is made from.
type snapshot struct {
	now         time.Time
	fleet       []string // the reader's nodes, by name
	everything  bool     // the reader sees every node
	inFleet     map[string]bool
	assignments []Assignment
	exceptions  []Exception
	members     map[int64][]string
	states      map[string]NodeState
}

// snapshot reads what the views of a request share. allows is the reader's
// scope.
func (s *Service) snapshot(ctx context.Context, allows func(string) bool) (*snapshot, error) {
	nodes, err := s.nodes.Nodes(ctx)
	if err != nil {
		return nil, err
	}
	snap := &snapshot{now: s.now(), inFleet: map[string]bool{}}
	for _, n := range nodes {
		if allows(n.Certname) {
			snap.fleet = append(snap.fleet, n.Certname)
			snap.inFleet[n.Certname] = true
		}
	}
	sort.Strings(snap.fleet)
	if snap.assignments, err = s.store.Assignments(ctx); err != nil {
		return nil, err
	}
	if snap.exceptions, err = s.store.Exceptions(ctx, ""); err != nil {
		return nil, err
	}
	ids := groupIDs(snap.assignments)
	for _, e := range snap.exceptions {
		if e.GroupID != 0 {
			ids = append(ids, e.GroupID)
		}
	}
	if snap.members, err = s.members(ctx, ids); err != nil {
		return nil, err
	}
	snap.states, err = s.store.NodeStates(ctx)
	return snap, err
}

// reaches reports whether a group has a node the reader may see.
func (snap *snapshot) reaches(group int64) bool {
	for _, name := range snap.members[group] {
		if snap.inFleet[name] {
			return true
		}
	}
	return false
}

// views builds a view of each profile that is assigned to, or was scanned
// for on, a node in only - every one of the reader's nodes when nil. With
// profile only that one is built.
func (s *Service) views(ctx context.Context, snap *snapshot, profile string, only []string) (map[string]*view, error) {
	names := only
	if names == nil {
		names = snap.fleet
	}
	keep := make(map[string]bool, len(names))
	for _, n := range names {
		keep[n] = snap.inFleet[n]
	}
	type key struct{ profile, certname string }
	results, err := s.store.Results(ctx, profile, names)
	if err != nil {
		return nil, err
	}
	attempts, err := s.store.Attempts(ctx, profile, names)
	if err != nil {
		return nil, err
	}
	tried := make(map[key]Attempt, len(attempts))
	for _, a := range attempts {
		tried[key{a.Profile, a.Certname}] = a
	}
	rows := map[string]map[string]*NodeFigures{}
	row := func(profile, certname string) *NodeFigures {
		if rows[profile] == nil {
			rows[profile] = map[string]*NodeFigures{}
		}
		if rows[profile][certname] == nil {
			rows[profile][certname] = &NodeFigures{Certname: certname, Profile: profile, OS: snap.states[certname].OS}
		}
		return rows[profile][certname]
	}
	for p, nodes := range intervals(snap.assignments, snap.members) {
		if profile != "" && p != profile {
			continue
		}
		for name := range nodes {
			if keep[name] {
				row(p, name).Assigned = true
			}
		}
	}
	for i, r := range results {
		if keep[r.Certname] {
			row(r.Profile, r.Certname).Result = &results[i]
		}
	}
	// Someone asked for a scan that gave nothing: that is said too.
	for k := range tried {
		if keep[k.certname] {
			row(k.profile, k.certname)
		}
	}
	out := map[string]*view{}
	for p, nodes := range rows {
		var exceptions []Exception
		for _, e := range snap.exceptions {
			if e.Profile == p {
				exceptions = append(exceptions, e)
			}
		}
		v := &view{profile: p, accepted: newAccepted(exceptions, snap.members, snap.now)}
		failing, err := s.store.Failing(ctx, p, names, v.accepted.rules())
		if err != nil {
			return nil, err
		}
		for name, n := range nodes {
			for _, rule := range failing[name] {
				if v.accepted.find(rule, name) != nil {
					n.Accepted++
				}
			}
			if n.Result != nil {
				n.Percent = Percent(n.Result.Passed, n.Result.Failed, 0)
				n.PercentAccepted = Percent(n.Result.Passed, n.Result.Failed, n.Accepted)
			}
			attempt, wasTried := tried[key{p, name}]
			n.explain(snap.states, attempt, wasTried)
			v.nodes = append(v.nodes, *n)
		}
		sort.Slice(v.nodes, func(i, j int) bool { return v.nodes[i].Certname < v.nodes[j].Certname })
		out[p] = v
	}
	return out, nil
}

// explain sets why n has no result, or no newer one.
func (n *NodeFigures) explain(states map[string]NodeState, a Attempt, tried bool) {
	st, known := states[n.Certname]
	switch {
	case tried && a.State == "started":
		n.Reason = ReasonScanning
		return
	case known && st.Reason != "":
		n.Reason = st.Reason
	case known && !st.has(n.Profile):
		n.Reason = ReasonNoProfile
	case tried:
		n.Reason = ReasonFailed
	case n.Result != nil:
	case !known:
		n.Reason = ReasonNotAsked
	default:
		n.Reason = ReasonWaiting
	}
	if tried {
		at := a.At
		n.Error, n.TriedAt = a.Error, &at
	}
}

// carryDays is how long a node's scan counts in the trend without another
// one: a little past the longest interval.
const carryDays = 35

// TrendDay is a profile at the end of a day: each node as its last scan
// left it.
type TrendDay struct {
	Day     string   `json:"day"`
	Nodes   int      `json:"nodes"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Percent *float64 `json:"percent"`
	// Content is the content versions nodes changed to that day.
	Content []string `json:"content,omitempty"`
}

// Trend returns the days from the first with a scan, or from, to today.
func (s *Service) Trend(ctx context.Context, profile string, from time.Time, certnames []string) ([]TrendDay, error) {
	type state struct {
		scan Scan
		day  time.Time
	}
	today := date(s.now())
	from = date(from)
	days := []TrendDay{}
	last := map[string]state{}
	lapse := map[time.Time][]string{}
	var total TrendDay
	changed := map[string]bool{}
	var current time.Time // the day being added up
	begin := func(day time.Time) {
		current = day
		clear(changed)
		for _, name := range lapse[day] {
			if st, ok := last[name]; ok && !st.day.AddDate(0, 0, carryDays).After(day) {
				total.Nodes--
				total.Passed -= st.scan.Passed
				total.Failed -= st.scan.Failed
				delete(last, name)
			}
		}
		delete(lapse, day)
	}
	end := func() {
		if current.Before(from) || total.Nodes == 0 && len(days) == 0 {
			return
		}
		d := total
		d.Day = current.Format(time.DateOnly)
		d.Percent = Percent(d.Passed, d.Failed, 0)
		for v := range changed {
			d.Content = append(d.Content, v)
		}
		sort.Strings(d.Content)
		days = append(days, d)
	}
	advance := func(to time.Time) {
		if current.IsZero() {
			begin(to)
			return
		}
		for current.Before(to) {
			end()
			begin(current.AddDate(0, 0, 1))
		}
	}
	err := s.store.EachScan(ctx, profile, from.AddDate(0, 0, -carryDays), certnames, func(sc Scan) {
		day := date(sc.At)
		advance(day)
		if before, ok := last[sc.Certname]; ok {
			total.Nodes--
			total.Passed -= before.scan.Passed
			total.Failed -= before.scan.Failed
			if before.scan.Digest != sc.Digest {
				changed[sc.Version] = true
			}
		}
		total.Nodes++
		total.Passed += sc.Passed
		total.Failed += sc.Failed
		last[sc.Certname] = state{scan: sc, day: day}
		until := day.AddDate(0, 0, carryDays)
		lapse[until] = append(lapse[until], sc.Certname)
	})
	if err != nil || current.IsZero() {
		return days, err
	}
	advance(today)
	end()
	return days, nil
}
