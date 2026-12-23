package windows

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// Permissions.
const (
	ManagePermission   = "windows:manage"
	OverridePermission = "windows:override"
)

// ManagedGroups is the node groups the caller may attach windows to,
// with everything beneath them; fleetWide is every group.
type ManagedGroups func(r *http.Request) (ids []int64, fleetWide bool)

// Handlers serves the windows HTTP API.
type Handlers struct {
	service         *Service
	actor           func(r *http.Request) string
	scope           nodescope.Func
	managed         ManagedGroups
	recordAuditRead func(r *http.Request, event auditlog.Event)
}

// NewHandlers builds Handlers over service. Without managed no caller
// may change a window.
func NewHandlers(service *Service, actor func(r *http.Request) string, managed ManagedGroups, recordAuditRead func(r *http.Request, event auditlog.Event)) *Handlers {
	if recordAuditRead == nil {
		recordAuditRead = func(*http.Request, auditlog.Event) {}
	}
	if managed == nil {
		managed = func(*http.Request) ([]int64, bool) { return nil, false }
	}
	return &Handlers{service: service, actor: actor, scope: nodescope.Unscoped, managed: managed, recordAuditRead: recordAuditRead}
}

// SetScope limits each caller to the nodes in their node group scope.
func (h *Handlers) SetScope(scope nodescope.Func) { h.scope = scope }

// Register wires the routes onto mux. A window names node groups, not
// nodes, so reading them is not limited by node scope; what is said about
// a node is.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/windows", authorize("orchestrator:read", h.list))
	mux.HandleFunc("GET /api/v1/windows/{id}", authorize("orchestrator:read", h.get))
	mux.HandleFunc("GET /api/v1/windows/never-open", authorize("orchestrator:read", h.neverOpen))
	mux.HandleFunc("GET /api/v1/windows/nodes/{name}", authorize("orchestrator:read", h.node))
	mux.HandleFunc("POST /api/v1/windows", authorize("windows:manage", h.create))
	mux.HandleFunc("PUT /api/v1/windows/{id}", authorize("windows:manage", h.replace))
	mux.HandleFunc("DELETE /api/v1/windows/{id}", authorize("windows:manage", h.delete))
}

// forbiddenError refuses a change to groups the caller does not manage.
type forbiddenError struct{ reason string }

func (e *forbiddenError) Error() string { return e.reason }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeFailure(w http.ResponseWriter, err error) {
	var bad *InvalidError
	var forbidden *forbiddenError
	switch {
	case errors.As(err, &bad):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": bad.Reason, "field": bad.Field})
	case errors.As(err, &forbidden):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": forbidden.reason})
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": ErrNotFound.Error()})
	default:
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
	}
}

// view is a window with where it stands now.
type view struct {
	Window
	// Active is whether an occurrence is under way, and Current which.
	Active  bool  `json:"active"`
	Current *Span `json:"current,omitempty"`
	// Next is the first occurrence still to begin within a year.
	Next *Span `json:"next,omitempty"`
}

func viewOf(w Window, now time.Time) view {
	v := view{Window: w}
	for _, span := range w.Occurrences(now, now.Add(Horizon)) {
		if span.Start.After(now) {
			v.Next = &span
			break
		}
		v.Active, v.Current = true, &span
	}
	return v
}

func (h *Handlers) list(w http.ResponseWriter, r *http.Request) {
	list, now, err := h.service.store.List(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	items := make([]view, len(list))
	for i, window := range list {
		items[i] = viewOf(window, now)
	}
	h.recordAuditRead(r, auditlog.Event{Action: "window.list.viewed", ResourceType: "window"})
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid window id"})
		return 0, false
	}
	return id, true
}

func (h *Handlers) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	window, err := h.service.store.Get(r.Context(), id)
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.recordAuditRead(r, auditlog.Event{Action: "window.viewed", ResourceType: "window", ResourceID: strconv.FormatInt(id, 10)})
	writeJSON(w, http.StatusOK, viewOf(window, time.Now()))
}

// neverOpen lists the caller's nodes that no job may ever change without
// an override: ones whose groups' windows do not overlap.
func (h *Handlers) neverOpen(w http.ResponseWriter, r *http.Request) {
	scope, err := h.scope(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	snap, err := h.service.Snapshot(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": snap.NeverOpen(scope.Allows)})
}

// node says whether one node is open, for a patch run and for any other
// job.
func (h *Handlers) node(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	scope, err := h.scope(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	// The same answer whether the node exists or not.
	if !scope.Allows(name) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "node not found"})
		return
	}
	snap, err := h.service.Snapshot(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"certname": name, "jobs": snap.State(name, false, snap.Now), "patching": snap.State(name, true, snap.Now),
	})
}

// request is a window as it is written.
type request struct {
	Name            string  `json:"name"`
	Kind            string  `json:"kind"`
	Covers          string  `json:"covers"`
	GroupIDs        []int64 `json:"groupIds"`
	TimeZone        string  `json:"timeZone"`
	Recurrence      string  `json:"recurrence"`
	Weekdays        []int   `json:"weekdays"`
	Week            int     `json:"week"`
	Date            string  `json:"date"`
	StartTime       string  `json:"startTime"`
	DurationMinutes int     `json:"durationMinutes"`
}

// decode reads and checks a window, and refuses groups the caller does
// not manage.
func (h *Handlers) decode(r *http.Request) (Window, func(Window) error, error) {
	var in request
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return Window{}, nil, invalid("", "invalid request body: %v", err)
	}
	w := Window{Name: in.Name, Kind: in.Kind, Covers: in.Covers, TimeZone: in.TimeZone, Recurrence: in.Recurrence,
		Weekdays: in.Weekdays, Week: in.Week, Date: in.Date, StartTime: in.StartTime, DurationMinutes: in.DurationMinutes, UpdatedBy: h.actor(r)}
	for _, id := range in.GroupIDs {
		w.Groups = append(w.Groups, GroupRef{ID: id})
	}
	if err := w.normalize(); err != nil {
		return Window{}, nil, err
	}
	allow, tree, err := h.allow(r)
	if err != nil {
		return Window{}, nil, err
	}
	for i, g := range w.Groups {
		group, ok := tree.Group(g.ID)
		if !ok {
			return Window{}, nil, invalid("groupIds", "node group %d does not exist", g.ID)
		}
		w.Groups[i].Name = group.Name
	}
	return w, allow, allow(w)
}

// allow refuses a window attached to any group outside the caller's: a
// change to it would reach nodes they do not manage.
func (h *Handlers) allow(r *http.Request) (func(Window) error, *classifier.Tree, error) {
	groups, err := h.service.groups.ListAllGroups(r.Context())
	if err != nil {
		return nil, nil, err
	}
	tree := classifier.NewTree(groups)
	ids, fleetWide := h.managed(r)
	return func(w Window) error {
		if fleetWide {
			return nil
		}
		var outside []string
		for _, g := range w.Groups {
			within := false
			for _, id := range ids {
				within = within || id == g.ID || tree.IsAncestor(id, g.ID)
			}
			if !within {
				outside = append(outside, g.Name)
			}
		}
		if len(outside) > 0 {
			return &forbiddenError{reason: "your role cannot manage windows for: " + strings.Join(outside, ", ")}
		}
		return nil
	}, tree, nil
}

func (s *Service) record(verb, actor string, w Window, before, after any) {
	noun := "maintenance window"
	if w.Kind == KindBlackout {
		noun = "blackout"
	}
	names := make([]string, len(w.Groups))
	for i, g := range w.Groups {
		names[i] = g.Name
	}
	if s.activity != nil {
		s.activity("window."+verb, actor, fmt.Sprintf("%s %s %q for %s", verb, noun, w.Name, strings.Join(names, ", ")))
	}
	if s.audit != nil {
		s.audit(auditlog.Event{Action: "window." + verb, Actor: actor, ResourceType: "window", ResourceID: strconv.FormatInt(w.ID, 10), Before: before, After: after})
	}
}

func (h *Handlers) create(w http.ResponseWriter, r *http.Request) {
	window, _, err := h.decode(r)
	if err == nil {
		window, err = h.service.store.Create(r.Context(), window)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.service.record("created", h.actor(r), window, nil, window)
	writeJSON(w, http.StatusCreated, viewOf(window, time.Now()))
}

func (h *Handlers) replace(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	window, allow, err := h.decode(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	window.ID = id
	before, after, err := h.service.store.Update(r.Context(), window, allow)
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.service.record("updated", h.actor(r), after, before, after)
	writeJSON(w, http.StatusOK, viewOf(after, time.Now()))
}

func (h *Handlers) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	allow, _, err := h.allow(r)
	var window Window
	if err == nil {
		window, err = h.service.store.Delete(r.Context(), id, allow)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.service.record("deleted", h.actor(r), window, window, nil)
	w.WriteHeader(http.StatusNoContent)
}
