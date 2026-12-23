package benchmark

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/pagination"
)

// Permissions. How a node is weak is more sensitive than what is on it, so
// reading results needs more than nodes:read.
const (
	ReadPermission = "compliance:read"
	// ManagePermission is needed to change assignments and exceptions.
	ManagePermission = "compliance:manage"
)

const (
	defaultTrendDays = 90
	maxTrendDays     = 400
)

// ErrGroupForbidden is returned by a group resolver for a caller who may
// not read node groups.
var ErrGroupForbidden = errors.New("filtering by group needs the classifier:read permission")

// ErrGroupNotFound is returned by a group resolver for a group that does
// not exist.
var ErrGroupNotFound = errors.New("no such group")

// forbiddenError refuses a change outside the caller's node groups.
type forbiddenError struct{ reason string }

func (e *forbiddenError) Error() string { return e.reason }

// HandlersConfig is what Handlers needs.
type HandlersConfig struct {
	Service *Service
	Actor   func(r *http.Request) string
	Scope   nodescope.Func
	// Managed is the node groups the caller may assign scans to and
	// accept failures for, with everything beneath them; fleetWide is
	// every group.
	Managed func(r *http.Request) (ids []int64, fleetWide bool)
	Groups  interface {
		ListAllGroups(ctx context.Context) ([]classifier.Group, error)
	}
	ResolveGroup func(r *http.Request, groupID int64) ([]string, error)
	AuditRead    func(r *http.Request, event auditlog.Event)
}

// Handlers serves the benchmark API.
type Handlers struct {
	HandlersConfig
	store *Store
}

// NewHandlers builds Handlers.
func NewHandlers(cfg HandlersConfig) *Handlers {
	return &Handlers{HandlersConfig: cfg, store: cfg.Service.store}
}

// Register wires the routes onto mux.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/compliance/benchmarks", authorize("compliance:read", h.overview))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/profiles", authorize("compliance:read", h.profiles))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/results/{profile}", authorize("compliance:read", h.profile))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/results/{profile}/rules", authorize("compliance:read", h.rules))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/results/{profile}/rules/{rule}", authorize("compliance:read", h.rule))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/results/{profile}/trend", authorize("compliance:read", h.trend))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/results/{profile}/export", authorize("compliance:read", h.export))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/nodes/{name}", authorize("compliance:read", h.node))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/nodes/{name}/{profile}", authorize("compliance:read", h.nodeRules))
	mux.HandleFunc("GET /api/v1/compliance/benchmarks/exceptions", authorize("compliance:read", h.exceptions))
	mux.HandleFunc("POST /api/v1/compliance/benchmarks/assignments", authorize("compliance:manage", h.createAssignment))
	mux.HandleFunc("PUT /api/v1/compliance/benchmarks/assignments/{id}", authorize("compliance:manage", h.updateAssignment))
	mux.HandleFunc("DELETE /api/v1/compliance/benchmarks/assignments/{id}", authorize("compliance:manage", h.deleteAssignment))
	mux.HandleFunc("POST /api/v1/compliance/benchmarks/exceptions", authorize("compliance:manage", h.createException))
	mux.HandleFunc("DELETE /api/v1/compliance/benchmarks/exceptions/{id}", authorize("compliance:manage", h.deleteException))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// outsideError refuses a node outside the caller's scope, as every other
// route does.
type outsideError struct{ certname string }

func (e *outsideError) Error() string { return "outside the caller's node groups: " + e.certname }

func writeFailure(w http.ResponseWriter, err error) {
	var outside *outsideError
	if errors.As(err, &outside) {
		nodescope.Refuse(w, []string{outside.certname})
		return
	}
	var bad *InvalidError
	var forbidden *forbiddenError
	body := map[string]any{"error": err.Error()}
	switch {
	case errors.As(err, &bad):
		body["field"] = bad.Field
		writeJSON(w, http.StatusBadRequest, body)
	case errors.As(err, &forbidden), errors.Is(err, ErrGroupForbidden):
		writeJSON(w, http.StatusForbidden, body)
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrGroupNotFound):
		writeJSON(w, http.StatusNotFound, body)
	default:
		writeJSON(w, http.StatusBadGateway, body)
	}
}

func (h *Handlers) viewed(r *http.Request, what, id string) {
	if h.AuditRead != nil {
		h.AuditRead(r, auditlog.Event{Action: "benchmark." + what, ResourceType: "benchmark", ResourceID: id})
	}
}

// read is the state a request sees: the caller's scope, narrowed by its
// group parameter, which never reaches outside it.
func (h *Handlers) read(r *http.Request) (*snapshot, error) {
	scope, err := h.Scope(r)
	if err != nil {
		return nil, err
	}
	if raw := r.URL.Query().Get("group"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, invalid("group", "group must be a group id")
		}
		certnames, err := h.ResolveGroup(r, id)
		if err != nil {
			return nil, err
		}
		scope = scope.Intersect(certnames)
	}
	snap, err := h.Service.snapshot(r.Context(), scope.Allows)
	if err == nil {
		snap.everything = scope.All()
	}
	return snap, err
}

// titles is what the contents of the nodes named call a profile, in order.
// Operating systems share a profile's name and not its title: what is one
// benchmark for Debian is another for Ubuntu.
func (snap *snapshot) titles(profile string, names []string) []string {
	seen := map[string]bool{}
	for _, name := range names {
		if !snap.inFleet[name] {
			continue
		}
		for _, p := range snap.states[name].Profiles {
			if p.Name == profile && p.Title != "" {
				seen[p.Title] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// titled is a profile's title when the nodes concerned agree on it, and
// every title when they do not.
type titled struct {
	Title  string   `json:"title,omitempty"`
	Titles []string `json:"titles,omitempty"`
}

func (snap *snapshot) title(profile string, names []string) titled {
	switch titles := snap.titles(profile, names); len(titles) {
	case 0:
		return titled{}
	case 1:
		return titled{Title: titles[0]}
	default:
		return titled{Titles: titles}
	}
}

type profileSummary struct {
	Profile string `json:"profile"`
	titled
	Figures
	// Reasons counts the nodes without a result by why.
	Reasons map[string]int `json:"reasons"`
}

func summarize(snap *snapshot, v *view) profileSummary {
	out := profileSummary{Profile: v.profile, titled: snap.title(v.profile, v.names()), Figures: v.figures(nil), Reasons: map[string]int{}}
	for _, n := range v.nodes {
		if n.Result == nil {
			out.Reasons[n.Reason]++
		}
	}
	return out
}

type assignmentRow struct {
	Assignment
	titled
	Figures
}

func (h *Handlers) overview(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	views, err := h.Service.views(r.Context(), snap, "", nil)
	if err != nil {
		writeFailure(w, err)
		return
	}
	items := []profileSummary{}
	for _, v := range views {
		items = append(items, summarize(snap, v))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Profile < items[j].Profile })
	assignments := []assignmentRow{}
	for _, a := range snap.assignments {
		// A group none of whose nodes the reader may see is not named to
		// them. One that has no nodes at all is only shown to someone who
		// sees every node, or who may change it.
		if !snap.reaches(a.GroupID) && !h.manages(r, a.GroupID) {
			continue
		}
		row := assignmentRow{Assignment: a, titled: snap.title(a.Profile, snap.members[a.GroupID])}
		if v := views[a.Profile]; v != nil {
			in := map[string]bool{}
			for _, name := range snap.members[a.GroupID] {
				in[name] = true
			}
			row.Figures = v.figures(func(n NodeFigures) bool { return in[n.Certname] })
		}
		assignments = append(assignments, row)
	}
	h.viewed(r, "viewed", "")
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "assignments": assignments, "nodes": len(snap.fleet)})
}

// profiles lists what the caller's nodes, or a group's, can be scanned
// for, and how many have each.
func (h *Handlers) profiles(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	type item struct {
		Name string `json:"name"`
		titled
		Nodes int `json:"nodes"`
	}
	found := map[string]*item{}
	reasons := map[string]int{}
	for _, name := range snap.fleet {
		st, known := snap.states[name]
		switch {
		case !known:
			reasons[ReasonNotAsked]++
		case st.Reason != "":
			reasons[st.Reason]++
		}
		if st.Reason != "" {
			continue
		}
		for _, p := range st.Profiles {
			if found[p.Name] == nil {
				found[p.Name] = &item{Name: p.Name}
			}
			found[p.Name].Nodes++
		}
	}
	items := make([]item, 0, len(found))
	for _, it := range found {
		it.titled = snap.title(it.Name, snap.fleet)
		items = append(items, *it)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Nodes != items[j].Nodes {
			return items[i].Nodes > items[j].Nodes
		}
		return items[i].Name < items[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]any{"nodes": len(snap.fleet), "items": items, "reasons": reasons})
}

// readProfile is read, and the view of the profile the path names.
func (h *Handlers) readProfile(w http.ResponseWriter, r *http.Request) (*snapshot, *view, bool) {
	profile := r.PathValue("profile")
	snap, err := h.read(r)
	if err != nil {
		writeFailure(w, err)
		return nil, nil, false
	}
	views, err := h.Service.views(r.Context(), snap, profile, nil)
	if err != nil {
		writeFailure(w, err)
		return nil, nil, false
	}
	if v := views[profile]; v != nil {
		return snap, v, true
	}
	if r.URL.Query().Get("group") == "" {
		writeFailure(w, fmt.Errorf("benchmark profile %w", ErrNotFound))
		return nil, nil, false
	}
	return snap, &view{profile: profile}, true // the group has no such node
}

func pageOf[T any](r *http.Request, items []T) pagination.Page[T] {
	page, size := pagination.Params(r)
	start := len(items)
	if page <= len(items)/size+1 {
		start = min(pagination.Offset(page, size), len(items))
	}
	return pagination.New(items[start:min(start+size, len(items))], page, size, len(items))
}

func (h *Handlers) profile(w http.ResponseWriter, r *http.Request) {
	show := r.URL.Query().Get("show")
	keep := map[string]func(NodeFigures) bool{
		"":            func(NodeFigures) bool { return true },
		"failing":     func(n NodeFigures) bool { return n.Result != nil && n.Result.Failed > 0 },
		"unaccepted":  func(n NodeFigures) bool { return n.Result != nil && n.Result.Failed > n.Accepted },
		"scanned":     func(n NodeFigures) bool { return n.Result != nil },
		"not_scanned": func(n NodeFigures) bool { return n.Result == nil },
	}[show]
	if keep == nil {
		writeFailure(w, invalid("show", "unknown filter %q", show))
		return
	}
	snap, v, ok := h.readProfile(w, r)
	if !ok {
		return
	}
	nodes := []NodeFigures{}
	for _, n := range v.nodes {
		if keep(n) {
			nodes = append(nodes, n)
		}
	}
	h.viewed(r, "viewed", v.profile)
	writeJSON(w, http.StatusOK, map[string]any{"summary": summarize(snap, v), "nodes": pageOf(r, nodes)})
}

// RuleRow is a rule that does not pass on every scanned node.
type RuleRow struct {
	Rule     string `json:"rule"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	// Failed is how many nodes fail it, Accepted how many of those an
	// exception covers, and Gaps how many gave no answer.
	Failed   int `json:"failed"`
	Accepted int `json:"accepted"`
	Gaps     int `json:"gaps"`
}

var severityRank = func() map[string]int {
	m := map[string]int{}
	for i, s := range Severities {
		m[s] = i
	}
	return m
}()

func (h *Handlers) rules(w http.ResponseWriter, r *http.Request) {
	_, v, ok := h.readProfile(w, r)
	if !ok {
		return
	}
	names := v.names()
	counts, err := h.store.RuleCounts(r.Context(), v.profile, names)
	if err != nil {
		writeFailure(w, err)
		return
	}
	texts, err := h.store.ProfileRules(r.Context(), v.profile)
	if err != nil {
		writeFailure(w, err)
		return
	}
	failing, err := h.store.Failing(r.Context(), v.profile, names, v.accepted.rules())
	if err != nil {
		writeFailure(w, err)
		return
	}
	acceptedOn := map[string]int{}
	for name, rules := range failing {
		for _, rule := range rules {
			if v.accepted.find(rule, name) != nil {
				acceptedOn[rule]++
			}
		}
	}
	items := make([]RuleRow, len(counts))
	for i, c := range counts {
		items[i] = RuleRow{Rule: c.Rule, Title: orID(texts[c.Rule].Title, c.Rule), Severity: severity(texts[c.Rule].Severity),
			Failed: c.Failed, Gaps: c.Gaps, Accepted: acceptedOn[c.Rule]}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case (a.Failed > 0) != (b.Failed > 0):
			return a.Failed > 0
		case a.Severity != b.Severity:
			return severityRank[a.Severity] < severityRank[b.Severity]
		case a.Failed != b.Failed:
			return a.Failed > b.Failed
		case a.Gaps != b.Gaps:
			return a.Gaps > b.Gaps
		}
		return a.Title < b.Title
	})
	h.viewed(r, "rules.viewed", v.profile)
	writeJSON(w, http.StatusOK, map[string]any{"scanned": v.figures(nil).Scanned, "items": items})
}

func orID(title, id string) string {
	if title == "" {
		return id
	}
	return title
}

// RuleNode is a node on which a rule did not pass.
type RuleNode struct {
	Certname  string     `json:"certname"`
	Outcome   string     `json:"outcome"`
	ScannedAt time.Time  `json:"scannedAt"`
	Exception *Exception `json:"exception,omitempty"`
}

func (h *Handlers) rule(w http.ResponseWriter, r *http.Request) {
	_, v, ok := h.readProfile(w, r)
	if !ok {
		return
	}
	id := r.PathValue("rule")
	names := v.names()
	outcomes, err := h.store.RuleOutcomes(r.Context(), v.profile, id, names)
	if err != nil {
		writeFailure(w, err)
		return
	}
	text, err := h.store.Rule(r.Context(), v.profile, id, names)
	if errors.Is(err, ErrNotFound) && len(outcomes) > 0 {
		text, err = orchestrator.BenchmarkRule{ID: id, Title: id, Severity: "unknown"}, nil // its texts are not known yet
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	counts := map[string]int{}
	nodes := []RuleNode{}
	for _, o := range outcomes {
		counts[o.Outcome]++
		if _, _, gaps := count(map[string]string{id: o.Outcome}); o.Outcome != "fail" && len(gaps) == 0 {
			continue
		}
		n := RuleNode{Certname: o.Certname, Outcome: o.Outcome, ScannedAt: o.ScannedAt}
		if o.Outcome == "fail" {
			n.Exception = v.accepted.find(id, o.Certname)
		}
		nodes = append(nodes, n)
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Outcome == "fail" && nodes[j].Outcome != "fail" })
	h.viewed(r, "rule.viewed", v.profile+"/"+id)
	writeJSON(w, http.StatusOK, map[string]any{"rule": text, "outcomes": counts, "nodes": pageOf(r, nodes)})
}

func (h *Handlers) trend(w http.ResponseWriter, r *http.Request) {
	span := defaultTrendDays
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxTrendDays {
			writeFailure(w, invalid("days", "days must be from 1 to %d", maxTrendDays))
			return
		}
		span = n
	}
	snap, v, ok := h.readProfile(w, r)
	if !ok {
		return
	}
	certnames := snap.fleet
	if snap.everything {
		certnames = nil // nodes since removed were part of the fleet then
	} else if certnames == nil {
		certnames = []string{}
	}
	trend, err := h.Service.Trend(r.Context(), v.profile, date(snap.now).AddDate(0, 0, 1-span), certnames)
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.viewed(r, "trend.viewed", v.profile)
	writeJSON(w, http.StatusOK, map[string]any{"today": date(snap.now).Format(time.DateOnly), "days": trend})
}

// cell makes a value safe to open in a spreadsheet, which would run one
// that begins like a formula. The leading quote makes it text.
func cell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// export writes a row for each node and rule, and one for each node that
// was not scanned.
func (h *Handlers) export(w http.ResponseWriter, r *http.Request) {
	snap, v, ok := h.readProfile(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	byName := make(map[string]NodeFigures, len(v.nodes))
	texts := map[string]map[string]orchestrator.BenchmarkRule{}
	for _, n := range v.nodes {
		byName[n.Certname] = n
		if n.Result != nil && texts[n.Result.Digest] == nil {
			rules, err := h.store.Rules(ctx, n.Result.Digest, v.profile)
			if err != nil {
				writeFailure(w, err)
				return
			}
			texts[n.Result.Digest] = rules
		}
	}
	h.viewed(r, "exported", v.profile)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="benchmark-%s-%s.csv"`, v.profile, date(snap.now).Format(time.DateOnly)))
	out := csv.NewWriter(w)
	_ = out.Write([]string{"node", "profile", "rule", "title", "severity", "outcome", "exception", "exception ends", "scanned at", "content", "content version", "note"})
	err := h.store.EachOutcomes(ctx, v.profile, v.names(), func(certname string, outcomes map[string]string) error {
		n, known := byName[certname]
		if !known || n.Result == nil {
			return nil // scanned since the figures were read
		}
		delete(byName, certname)
		rules := make([]string, 0, len(outcomes))
		for rule := range outcomes {
			rules = append(rules, rule)
		}
		sort.Strings(rules)
		for _, rule := range rules {
			text := texts[n.Result.Digest][rule]
			reason, ends := "", ""
			if outcomes[rule] == "fail" {
				if e := v.accepted.find(rule, certname); e != nil {
					reason, ends = e.Reason, e.EndDate
				}
			}
			if err := out.Write([]string{cell(certname), v.profile, cell(rule), cell(text.Title), severity(text.Severity), outcomes[rule], cell(reason), ends,
				n.Result.ScannedAt.UTC().Format(time.RFC3339), cell(n.Result.ContentFile), cell(n.Result.ContentVersion), ""}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// Rows have been sent. Breaking the connection makes the download
		// fail, where ending it would pass off part of the results as all.
		panic(http.ErrAbortHandler)
	}
	for _, n := range v.nodes {
		if _, left := byName[n.Certname]; !left {
			continue
		}
		note := reasonText[n.Reason]
		if n.Error != "" {
			note += ": " + n.Error
		}
		_ = out.Write([]string{cell(n.Certname), v.profile, "", "", "", "not scanned", "", "", "", "", "", cell(note)})
	}
	out.Flush()
}

// readNode is what the path's node is, or the same answer whether it does
// not exist or is outside the caller's scope.
func (h *Handlers) readNode(w http.ResponseWriter, r *http.Request, profile string) (*snapshot, map[string]*view, bool) {
	name := r.PathValue("name")
	snap, err := h.read(r)
	if err != nil {
		writeFailure(w, err)
		return nil, nil, false
	}
	if !snap.inFleet[name] {
		writeFailure(w, fmt.Errorf("node %w", ErrNotFound))
		return nil, nil, false
	}
	views, err := h.Service.views(r.Context(), snap, profile, []string{name})
	if err != nil {
		writeFailure(w, err)
		return nil, nil, false
	}
	return snap, views, true
}

type nodeRow struct {
	NodeFigures
	titled
}

func (h *Handlers) node(w http.ResponseWriter, r *http.Request) {
	snap, views, ok := h.readNode(w, r, "")
	if !ok {
		return
	}
	name := r.PathValue("name")
	items := []nodeRow{}
	for _, v := range views {
		for _, n := range v.nodes {
			items = append(items, nodeRow{NodeFigures: n, titled: snap.title(n.Profile, []string{name})})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Profile < items[j].Profile })
	st, known := snap.states[name]
	profiles := st.Profiles
	if profiles == nil {
		profiles = []orchestrator.BenchmarkProfile{}
	}
	body := map[string]any{"certname": name, "items": items, "os": st.OS, "reason": st.Reason, "profiles": profiles}
	if !known {
		body["reason"] = ReasonNotAsked
	} else {
		body["checkedAt"] = st.CheckedAt
	}
	h.viewed(r, "node.viewed", name)
	writeJSON(w, http.StatusOK, body)
}

// NodeRule is a rule's outcome on one node.
type NodeRule struct {
	Rule      string     `json:"rule"`
	Title     string     `json:"title"`
	Severity  string     `json:"severity"`
	Outcome   string     `json:"outcome"`
	Exception *Exception `json:"exception,omitempty"`
}

// outcomeRank lists what needs attention first.
var outcomeRank = map[string]int{"fail": 0, "error": 1, "unknown": 2, "notchecked": 3, "pass": 4, "fixed": 4, "informational": 5, "notapplicable": 6}

func (h *Handlers) nodeRules(w http.ResponseWriter, r *http.Request) {
	name, profile := r.PathValue("name"), r.PathValue("profile")
	snap, views, ok := h.readNode(w, r, profile)
	if !ok {
		return
	}
	v := views[profile]
	if v == nil || v.nodes[0].Result == nil {
		writeFailure(w, fmt.Errorf("benchmark result %w", ErrNotFound))
		return
	}
	texts, err := h.store.Rules(r.Context(), v.nodes[0].Result.Digest, profile)
	if err != nil {
		writeFailure(w, err)
		return
	}
	items := []NodeRule{}
	err = h.store.EachOutcomes(r.Context(), profile, []string{name}, func(_ string, outcomes map[string]string) error {
		for rule, outcome := range outcomes {
			item := NodeRule{Rule: rule, Title: orID(texts[rule].Title, rule), Severity: severity(texts[rule].Severity), Outcome: outcome}
			if outcome == "fail" {
				item.Exception = v.accepted.find(rule, name)
			}
			items = append(items, item)
		}
		return nil
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case outcomeRank[a.Outcome] != outcomeRank[b.Outcome]:
			return outcomeRank[a.Outcome] < outcomeRank[b.Outcome]
		case a.Severity != b.Severity:
			return severityRank[a.Severity] < severityRank[b.Severity]
		case a.Title != b.Title:
			return a.Title < b.Title
		}
		return a.Rule < b.Rule
	})
	h.viewed(r, "node.viewed", name+"/"+profile)
	writeJSON(w, http.StatusOK, map[string]any{"node": nodeRow{NodeFigures: v.nodes[0], titled: snap.title(profile, []string{name})}, "items": items})
}

func (h *Handlers) exceptions(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	profile := r.URL.Query().Get("profile")
	items := []Exception{}
	for _, e := range snap.exceptions {
		if (profile == "" || e.Profile == profile) &&
			(snap.inFleet[e.Certname] || e.GroupID != 0 && (snap.reaches(e.GroupID) || h.manages(r, e.GroupID))) {
			items = append(items, e)
		}
	}
	h.viewed(r, "exceptions.viewed", profile)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// manages reports whether the caller may change what applies to a group.
func (h *Handlers) manages(r *http.Request, group int64) bool {
	return h.allowGroup(r, group) == nil
}

// allowGroup refuses a group outside the ones the caller manages: a change
// to it would reach nodes they do not.
func (h *Handlers) allowGroup(r *http.Request, group int64) error {
	groups, err := h.Groups.ListAllGroups(r.Context())
	if err != nil {
		return err
	}
	tree := classifier.NewTree(groups)
	g, ok := tree.Group(group)
	if !ok {
		return invalid("groupId", "node group %d does not exist", group)
	}
	ids, fleetWide := h.Managed(r)
	if fleetWide {
		return nil
	}
	for _, id := range ids {
		if id == group || tree.IsAncestor(id, group) {
			return nil
		}
	}
	return &forbiddenError{reason: "your role cannot manage benchmarks for: " + g.Name}
}

func decode(w http.ResponseWriter, r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return invalid("", "invalid request body: %v", err)
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, invalid("", "invalid id")
	}
	return id, nil
}

type assignmentRequest struct {
	GroupID      int64  `json:"groupId"`
	Profile      string `json:"profile"`
	IntervalDays int    `json:"intervalDays"`
}

func (h *Handlers) readAssignment(w http.ResponseWriter, r *http.Request) (Assignment, error) {
	var in assignmentRequest
	if err := decode(w, r, &in); err != nil {
		return Assignment{}, err
	}
	a := Assignment{GroupID: in.GroupID, Profile: in.Profile, IntervalDays: in.IntervalDays, UpdatedBy: h.Actor(r)}
	if err := a.check(); err != nil {
		return a, err
	}
	return a, h.allowGroup(r, a.GroupID)
}

func (h *Handlers) createAssignment(w http.ResponseWriter, r *http.Request) {
	a, err := h.readAssignment(w, r)
	if err == nil {
		a, err = h.store.CreateAssignment(r.Context(), a)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.Service.assignmentChanged("created", h.Actor(r), a, nil, a)
	writeJSON(w, http.StatusCreated, a)
}

// existing is the assignment the path names, if the caller may change it.
func (h *Handlers) existing(r *http.Request) (Assignment, error) {
	id, err := pathID(r)
	if err != nil {
		return Assignment{}, err
	}
	a, err := h.store.Assignment(r.Context(), id)
	if err != nil {
		return a, err
	}
	return a, h.allowGroup(r, a.GroupID)
}

func (h *Handlers) updateAssignment(w http.ResponseWriter, r *http.Request) {
	before, err := h.existing(r)
	var after Assignment
	if err == nil {
		after, err = h.readAssignment(w, r)
	}
	if err == nil {
		after.ID = before.ID
		after, err = h.store.UpdateAssignment(r.Context(), after)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.Service.assignmentChanged("updated", h.Actor(r), after, before, after)
	writeJSON(w, http.StatusOK, after)
}

func (h *Handlers) deleteAssignment(w http.ResponseWriter, r *http.Request) {
	a, err := h.existing(r)
	if err == nil {
		err = h.store.DeleteAssignment(r.Context(), a.ID)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.Service.assignmentChanged("deleted", h.Actor(r), a, a, nil)
	w.WriteHeader(http.StatusNoContent)
}

type exceptionRequest struct {
	Profile  string `json:"profile"`
	Rule     string `json:"rule"`
	GroupID  int64  `json:"groupId"`
	Certname string `json:"certname"`
	Reason   string `json:"reason"`
	EndDate  string `json:"endDate"`
}

// allowException refuses an exception on a node outside the caller's
// scope, or a group they do not manage. A node they may not manage is
// refused in the same words whether it exists or not.
func (h *Handlers) allowException(r *http.Request, e Exception) error {
	if e.GroupID != 0 {
		return h.allowGroup(r, e.GroupID)
	}
	scope, err := h.Scope(r)
	if err != nil {
		return err
	}
	if !scope.Allows(e.Certname) {
		return &outsideError{certname: e.Certname}
	}
	return nil
}

func (h *Handlers) createException(w http.ResponseWriter, r *http.Request) {
	var in exceptionRequest
	err := decode(w, r, &in)
	e := Exception{Profile: in.Profile, Rule: in.Rule, GroupID: in.GroupID, Certname: strings.TrimSpace(in.Certname), Reason: in.Reason, EndDate: in.EndDate, CreatedBy: h.Actor(r)}
	if err == nil {
		err = e.check(h.Service.now())
	}
	if err == nil {
		err = h.allowException(r, e)
	}
	if err == nil {
		e, err = h.store.CreateException(r.Context(), e, h.Service.now())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.Service.exceptionChanged("created", h.Actor(r), e, nil, e)
	writeJSON(w, http.StatusCreated, e)
}

func (h *Handlers) deleteException(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	var e Exception
	if err == nil {
		e, err = h.store.Exception(r.Context(), id)
	}
	if err == nil {
		err = h.allowException(r, e)
	}
	if err == nil {
		err = h.store.DeleteException(r.Context(), e.ID)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.Service.exceptionChanged("deleted", h.Actor(r), e, e, nil)
	w.WriteHeader(http.StatusNoContent)
}
