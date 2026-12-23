package compliance

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/pagination"
)

const (
	// defaultTrendDays is the trend shown when none is asked for.
	defaultTrendDays = 90
	maxTrendDays     = 400
	// maxDrift is how many resources the drift list holds, and
	// maxDriftNodes how many nodes one of them names.
	maxDrift      = 20
	maxDriftNodes = 50
)

// ErrGroupForbidden is returned by a group resolver for a caller who may
// not read node groups.
var ErrGroupForbidden = errors.New("filtering by group needs the classifier:read permission")

// ErrGroupNotFound is returned by a group resolver for a group that does
// not exist.
var ErrGroupNotFound = errors.New("no such group")

// Handlers serves the policy compliance API.
type Handlers struct {
	store  *Store
	source Source
	// unmanaged says which of certnames no node group gives any class.
	unmanaged    func(ctx context.Context, certnames []string) (map[string]bool, error)
	resolveGroup func(r *http.Request, groupID int64) ([]string, error)
	scope        nodescope.Func
	auditRead    func(r *http.Request, event auditlog.Event)
	auditWrite   func(r *http.Request, event auditlog.Event)
	now          func() time.Time
}

// Config is what Handlers needs.
type Config struct {
	Store        *Store
	Source       Source
	Unmanaged    func(ctx context.Context, certnames []string) (map[string]bool, error)
	ResolveGroup func(r *http.Request, groupID int64) ([]string, error)
	Scope        nodescope.Func
	AuditRead    func(r *http.Request, event auditlog.Event)
	AuditWrite   func(r *http.Request, event auditlog.Event)
}

// NewHandlers builds Handlers.
func NewHandlers(cfg Config) *Handlers {
	return &Handlers{store: cfg.Store, source: cfg.Source, unmanaged: cfg.Unmanaged, resolveGroup: cfg.ResolveGroup,
		scope: cfg.Scope, auditRead: cfg.AuditRead, auditWrite: cfg.AuditWrite, now: time.Now}
}

// Register wires the routes onto mux.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/compliance/policy", authorize("nodes:read", h.overview))
	mux.HandleFunc("GET /api/v1/compliance/policy/drift", authorize("nodes:read", h.drift))
	mux.HandleFunc("GET /api/v1/compliance/policy/drift/nodes", authorize("nodes:read", h.driftNodes))
	mux.HandleFunc("GET /api/v1/compliance/policy/trend", authorize("nodes:read", h.trend))
	mux.HandleFunc("GET /api/v1/compliance/policy/export/nodes", authorize("nodes:read", h.exportNodes))
	mux.HandleFunc("GET /api/v1/compliance/policy/export/history", authorize("nodes:read", h.exportHistory))
	mux.HandleFunc("GET /api/v1/compliance/policy/settings", authorize("nodes:read", h.getSettings))
	mux.HandleFunc("PUT /api/v1/compliance/policy/settings", authorize("nodes:manage", h.putSettings))
}

// filters are what the page's controls narrow by.
type filters struct {
	scope nodescope.Scope
	// state keeps one state, and unmanaged only nodes with no classes.
	state     State
	unmanaged bool
}

// read works out a request's filters: the group narrows within the
// caller's scope and never reaches outside it.
func (h *Handlers) read(w http.ResponseWriter, r *http.Request) (filters, bool) {
	var f filters
	q := r.URL.Query()
	if raw := q.Get("state"); raw != "" {
		var ok bool
		if f.state, ok = ParseState(raw); !ok {
			writeError(w, http.StatusBadRequest, fmt.Errorf("unknown state %q", raw))
			return f, false
		}
	}
	f.unmanaged = q.Get("unmanaged") == "true"
	var err error
	if f.scope, err = h.scope(r); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return f, false
	}
	raw := q.Get("group")
	if raw == "" {
		return f, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("group must be a group id"))
		return f, false
	}
	certnames, err := h.resolveGroup(r, id)
	switch {
	case errors.Is(err, ErrGroupForbidden):
		writeError(w, http.StatusForbidden, err)
		return f, false
	case errors.Is(err, ErrGroupNotFound):
		writeError(w, http.StatusNotFound, err)
		return f, false
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
		return f, false
	}
	f.scope = f.scope.Intersect(certnames)
	return f, true
}

// fleet judges the nodes in scope and says which are unmanaged.
func (h *Handlers) fleet(ctx context.Context, scope nodescope.Scope) (nodes []Node, unmanaged map[string]bool, hours int, err error) {
	if hours, err = h.store.LimitHours(ctx); err != nil {
		return nil, nil, 0, err
	}
	all, err := judgeFleet(ctx, h.source, time.Duration(hours)*time.Hour, h.now())
	if err != nil {
		return nil, nil, 0, err
	}
	nodes = make([]Node, 0, len(all))
	names := make([]string, 0, len(all))
	for _, n := range all {
		if scope.Allows(n.Certname) {
			nodes = append(nodes, n)
			names = append(names, n.Certname)
		}
	}
	if unmanaged, err = h.unmanaged(ctx, names); err != nil {
		return nil, nil, 0, err
	}
	return nodes, unmanaged, hours, nil
}

func (f filters) keeps(n Node, unmanaged map[string]bool) bool {
	return (f.state == "" || n.State == f.state) && (!f.unmanaged || unmanaged[n.Certname])
}

// NodeRow is one node in the list.
type NodeRow struct {
	Node
	Unmanaged bool `json:"unmanaged"`
}

// Overview is the page's figures and one page of its nodes. The figures
// cover the caller's scope and the chosen group; the state filter narrows
// only the list.
type Overview struct {
	AsOf         time.Time     `json:"asOf"`
	LimitHours   int           `json:"limitHours"`
	Total        int           `json:"total"`
	Matching     int           `json:"matching"`
	Counts       map[State]int `json:"counts"`
	Unmanaged    int           `json:"unmanaged"`
	DriftUnknown int           `json:"driftUnknown"`

	Nodes pagination.Page[NodeRow] `json:"nodes"`
}

func (h *Handlers) overview(w http.ResponseWriter, r *http.Request) {
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	asOf := h.now()
	nodes, unmanaged, hours, err := h.fleet(r.Context(), f.scope)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	out := Overview{AsOf: asOf.UTC(), LimitHours: hours, Total: len(nodes), Counts: map[State]int{}}
	for _, s := range States {
		out.Counts[s] = 0
	}
	kept := []NodeRow{}
	for _, n := range nodes {
		out.Counts[n.State]++
		if n.State.Matches() {
			out.Matching++
		}
		if n.Reason == ReasonDriftUnknown {
			out.DriftUnknown++
		}
		if unmanaged[n.Certname] {
			out.Unmanaged++
		}
		if f.keeps(n, unmanaged) {
			kept = append(kept, NodeRow{Node: n, Unmanaged: unmanaged[n.Certname]})
		}
	}
	page, size := pagination.Params(r)
	start := len(kept)
	if page <= len(kept)/size+1 {
		start = min(pagination.Offset(page, size), len(kept))
	}
	out.Nodes = pagination.New(kept[start:min(start+size, len(kept))], page, size, len(kept))
	h.auditRead(r, auditlog.Event{Action: "compliance.viewed", ResourceType: "compliance"})
	writeJSON(w, out)
}

// DriftedResource is a resource corrected in the drift window.
type DriftedResource struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	// Nodes is how many nodes it was corrected on, and Times how often in
	// all.
	Nodes int       `json:"nodes"`
	Times int       `json:"times"`
	Last  time.Time `json:"last"`
}

func (h *Handlers) drift(w http.ResponseWriter, r *http.Request) {
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	since := h.now().Add(-DriftWindow)
	corrections, err := h.source.Corrections(r.Context(), since)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	type key struct{ kind, title string }
	byResource := map[key]*DriftedResource{}
	for _, c := range corrections {
		if !f.scope.Allows(c.Certname) {
			continue
		}
		k := key{c.ResourceType, c.ResourceTitle}
		d := byResource[k]
		if d == nil {
			d = &DriftedResource{Type: c.ResourceType, Title: c.ResourceTitle}
			byResource[k] = d
		}
		d.Nodes++
		d.Times += c.Count
		if c.Last.After(d.Last) {
			d.Last = c.Last
		}
	}
	items := make([]DriftedResource, 0, len(byResource))
	for _, d := range byResource {
		items = append(items, *d)
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.Nodes != b.Nodes:
			return a.Nodes > b.Nodes
		case a.Times != b.Times:
			return a.Times > b.Times
		case a.Type != b.Type:
			return a.Type < b.Type
		}
		return a.Title < b.Title
	})
	total := len(items)
	h.auditRead(r, auditlog.Event{Action: "compliance.drift.viewed", ResourceType: "compliance"})
	writeJSON(w, map[string]any{"since": since.UTC(), "total": total, "items": items[:min(total, maxDrift)]})
}

// DriftedNode is a node a resource was corrected on, with the last report
// that did it.
type DriftedNode struct {
	Certname string    `json:"certname"`
	Report   string    `json:"report"`
	Last     time.Time `json:"last"`
	Times    int       `json:"times"`
}

func (h *Handlers) driftNodes(w http.ResponseWriter, r *http.Request) {
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	kind, title := r.URL.Query().Get("type"), r.URL.Query().Get("title")
	if kind == "" || title == "" {
		writeError(w, http.StatusBadRequest, errors.New("type and title are required"))
		return
	}
	since := h.now().Add(-DriftWindow)
	corrections, err := h.source.Corrections(r.Context(), since)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	items := []DriftedNode{}
	for _, c := range corrections {
		if c.ResourceType == kind && c.ResourceTitle == title && f.scope.Allows(c.Certname) {
			items = append(items, DriftedNode{Certname: c.Certname, Last: c.Last, Times: c.Count})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].Last.Equal(items[j].Last) {
			return items[i].Last.After(items[j].Last)
		}
		return items[i].Certname < items[j].Certname
	})
	total := len(items)
	items = items[:min(total, maxDriftNodes)]
	names := make([]string, len(items))
	for i, n := range items {
		names[i] = n.Certname
	}
	reports, err := h.source.CorrectionReports(r.Context(), kind, title, since, names)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	latest := map[string]openvoxdb.CorrectionReport{}
	for _, rep := range reports {
		if l, ok := latest[rep.Certname]; !ok || rep.At.After(l.At) {
			latest[rep.Certname] = rep
		}
	}
	for i := range items {
		items[i].Report = latest[items[i].Certname].Report
	}
	h.auditRead(r, auditlog.Event{Action: "compliance.drift.viewed", ResourceType: "compliance", ResourceID: kind + "[" + title + "]"})
	writeJSON(w, map[string]any{"total": total, "items": items})
}

// TrendResponse is the history as daily counts.
type TrendResponse struct {
	// Since is the first day recorded, or empty when none has been.
	Since string `json:"since,omitempty"`
	Today string `json:"today"`
	Days  []Day  `json:"days"`
}

// from is the first day a request asks for.
func (h *Handlers) from(w http.ResponseWriter, r *http.Request, fallback int) (time.Time, bool) {
	days := fallback
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxTrendDays {
			writeError(w, http.StatusBadRequest, fmt.Errorf("days must be from 1 to %d", maxTrendDays))
			return time.Time{}, false
		}
		days = n
	}
	return date(h.now()).AddDate(0, 0, 1-days), true
}

func (h *Handlers) trend(w http.ResponseWriter, r *http.Request) {
	from, ok := h.from(w, r, defaultTrendDays)
	if !ok {
		return
	}
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	days, first, err := h.store.Trend(r.Context(), from, h.now(), f.scope.Certnames())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := TrendResponse{Today: date(h.now()).Format(time.DateOnly), Days: days}
	if first != nil {
		out.Since = first.Format(time.DateOnly)
	}
	h.auditRead(r, auditlog.Event{Action: "compliance.trend.viewed", ResourceType: "compliance"})
	writeJSON(w, out)
}

// cell makes a value safe to open in a spreadsheet, which would run one
// that begins like a formula. The leading quote makes it text.
func cell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// startCSV begins a download named after today.
func (h *Handlers) startCSV(w http.ResponseWriter, name string, header ...string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.csv"`, name, date(h.now()).Format(time.DateOnly)))
	out := csv.NewWriter(w)
	_ = out.Write(header)
	return out
}

func (h *Handlers) exportNodes(w http.ResponseWriter, r *http.Request) {
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	nodes, unmanaged, _, err := h.fleet(r.Context(), f.scope)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	h.auditRead(r, auditlog.Event{Action: "compliance.exported", ResourceType: "compliance", ResourceID: "nodes"})
	out := h.startCSV(w, "compliance-nodes", "node", "state", "last report", "reason", "managed")
	for _, n := range nodes {
		if !f.keeps(n, unmanaged) {
			continue
		}
		reported, managed := "", "yes"
		if n.ReportedAt != nil {
			reported = n.ReportedAt.UTC().Format(time.RFC3339)
		}
		if unmanaged[n.Certname] {
			managed = "no"
		}
		if out.Write([]string{cell(n.Certname), n.State.Label(), reported, reasonText[n.Reason], managed}) != nil {
			return // the reader has gone
		}
	}
	out.Flush()
}

func (h *Handlers) exportHistory(w http.ResponseWriter, r *http.Request) {
	from, ok := h.from(w, r, maxTrendDays)
	if !ok {
		return
	}
	f, ok := h.read(w, r)
	if !ok {
		return
	}
	if f.unmanaged {
		writeError(w, http.StatusBadRequest, errors.New("which nodes were unmanaged is not recorded in the history"))
		return
	}
	var out *csv.Writer
	start := func() {
		h.auditRead(r, auditlog.Event{Action: "compliance.exported", ResourceType: "compliance", ResourceID: "history"})
		out = h.startCSV(w, "compliance-history", "date", "node", "state")
	}
	err := h.store.History(r.Context(), from, h.now(), f.scope.Certnames(), f.state, func(day time.Time, certname string, state State) error {
		if out == nil {
			start()
		}
		return out.Write([]string{day.Format(time.DateOnly), cell(certname), state.Label()})
	})
	if err != nil {
		if out == nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		// Rows have been sent. Breaking the connection makes the download
		// fail, where ending it would pass off part of a history as all.
		panic(http.ErrAbortHandler)
	}
	if out == nil {
		start()
	}
	out.Flush()
}

func (h *Handlers) getSettings(w http.ResponseWriter, r *http.Request) {
	hours, err := h.store.LimitHours(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]int{"limitHours": hours})
}

func (h *Handlers) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LimitHours int `json:"limitHours"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body: "+err.Error()))
		return
	}
	before, err := h.store.LimitHours(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := h.store.SetLimitHours(r.Context(), body.LimitHours); errors.Is(err, ErrLimit) {
		writeError(w, http.StatusBadRequest, err)
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if before != body.LimitHours {
		h.auditWrite(r, auditlog.Event{Action: "compliance.settings.updated", ResourceType: "compliance",
			Before: map[string]int{"limitHours": before}, After: map[string]int{"limitHours": body.LimitHours}})
	}
	writeJSON(w, map[string]int{"limitHours": body.LimitHours})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
