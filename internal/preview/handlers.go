package preview

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

// Permission starts, reads and cancels previews.
const Permission = "code:preview"

// maxRequest bounds a request body: a list of nodes at the longest.
const maxRequest = 4 << 20

// Handlers serves the previews HTTP API.
type Handlers struct {
	service *Service
	actor   func(r *http.Request) string
	scope   nodescope.Func
	// readScope is the nodes whose data the caller may read; ok is false
	// for a caller who may read none.
	readScope       func(r *http.Request) (scope nodescope.Scope, ok bool, err error)
	recordAuditRead func(r *http.Request, event auditlog.Event)
}

// NewHandlers builds Handlers over service. Until SetScope is called no
// result is shown to anyone.
func NewHandlers(service *Service, actor func(r *http.Request) string, recordAuditRead func(r *http.Request, event auditlog.Event)) *Handlers {
	if recordAuditRead == nil {
		recordAuditRead = func(*http.Request, auditlog.Event) {}
	}
	return &Handlers{service: service, actor: actor, recordAuditRead: recordAuditRead,
		scope:     func(*http.Request) (nodescope.Scope, error) { return nodescope.Scope{}, nil },
		readScope: func(*http.Request) (nodescope.Scope, bool, error) { return nodescope.Scope{}, false, nil }}
}

// SetScope limits each caller to the nodes they may preview, and to
// results of the nodes whose data they may also read.
func (h *Handlers) SetScope(scope nodescope.Func, readScope func(r *http.Request) (nodescope.Scope, bool, error)) {
	h.scope, h.readScope = scope, readScope
}

// Register wires the routes onto mux.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/previews", authorize("code:preview", h.list))
	mux.HandleFunc("GET /api/v1/previews/availability", authorize("code:preview", h.availability))
	mux.HandleFunc("GET /api/v1/previews/{id}", authorize("code:preview", h.get))
	mux.HandleFunc("GET /api/v1/previews/{id}/differences/{digest}", authorize("code:preview", h.difference))
	mux.HandleFunc("POST /api/v1/previews", authorize("code:preview", h.start))
	mux.HandleFunc("POST /api/v1/previews/targets", authorize("code:preview", h.targets))
	mux.HandleFunc("POST /api/v1/previews/{id}/cancel", authorize("code:preview", h.cancel))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeFailure(w http.ResponseWriter, err error) {
	var no *RefusedError
	var target *orchestrator.InvalidTargetError
	var outside *orchestrator.OutOfScopeError
	switch {
	case errors.As(err, &no):
		status := http.StatusBadRequest
		if no.Reason == ReasonUnavailable || no.Reason == ReasonForbidden {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]any{"error": no.Message, "reason": no.Reason})
	case errors.As(err, &target):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": target.Reason, "reason": ReasonTarget})
	case errors.As(err, &outside):
		nodescope.Refuse(w, outside.Outside)
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case errors.Is(err, ErrNotYours), errors.Is(err, errCannotRead):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
	}
}

var errCannotRead = errors.New("reading a preview's results needs the nodes:read permission as well")

// readable is the nodes the caller may see results of: those they may
// preview and also read.
func (h *Handlers) readable(r *http.Request) (nodescope.Scope, error) {
	scope, err := h.scope(r)
	if err != nil {
		return nodescope.Scope{}, err
	}
	read, ok, err := h.readScope(r)
	if err != nil {
		return nodescope.Scope{}, err
	}
	if !ok {
		return nodescope.Scope{}, errCannotRead
	}
	return scope.Within(read), nil
}

func (h *Handlers) availability(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.Availability(r.Context()))
}

const (
	defaultPage = 25
	maxPage     = 100
)

func (h *Handlers) list(w http.ResponseWriter, r *http.Request) {
	scope, err := h.readable(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	limit, before := defaultPage, int64(0)
	if v := r.URL.Query().Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxPage {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "limit must be between 1 and " + strconv.Itoa(maxPage)})
			return
		}
	}
	if v := r.URL.Query().Get("before"); v != "" {
		if before, err = strconv.ParseInt(v, 10, 64); err != nil || before < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "before must be a preview's id"})
			return
		}
	}
	items, err := h.service.cfg.Store.List(r.Context(), scope, before, limit+1)
	if err != nil {
		writeFailure(w, err)
		return
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	if items == nil {
		items = []Preview{}
	}
	h.recordAuditRead(r, auditlog.Event{Action: "preview.list.viewed", ResourceType: "preview"})
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "more": more})
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid preview id"})
		return 0, false
	}
	return id, true
}

func (h *Handlers) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	scope, err := h.readable(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	d, err := h.service.cfg.Store.Get(r.Context(), id, scope)
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.recordAuditRead(r, auditlog.Event{Action: "preview.viewed", ResourceType: "preview", ResourceID: strconv.FormatInt(id, 10)})
	writeJSON(w, http.StatusOK, d)
}

func (h *Handlers) difference(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	scope, err := h.readable(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	raw, err := h.service.cfg.Store.Diff(r.Context(), id, r.PathValue("digest"), scope)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, raw)
}

// targetFields say which nodes, as a job's do.
type targetFields struct {
	Targets []string `json:"targets"`
	Query   string   `json:"query"`
	Group   *int64   `json:"group"`
}

func (t targetFields) target() orchestrator.Target {
	return orchestrator.Target{Nodes: t.Targets, Query: t.Query, Group: t.Group}
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body: " + err.Error()})
		return false
	}
	return true
}

func (h *Handlers) start(w http.ResponseWriter, r *http.Request) {
	var in struct {
		targetFields
		Base      string `json:"base"`
		Candidate string `json:"candidate"`
		Sample    bool   `json:"sample"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Base == "" || in.Candidate == "" {
		writeFailure(w, refused(ReasonEnvironment, "base and candidate name the two environments to compare"))
		return
	}
	scope, err := h.scope(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	p, err := h.service.Start(r.Context(), Request{Base: in.Base, Candidate: in.Candidate, Target: in.target(), Sample: in.Sample, Actor: h.actor(r), Scope: scope})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, p)
}

// targets answers which nodes a preview started now would cover, and how
// many a sample of them would.
func (h *Handlers) targets(w http.ResponseWriter, r *http.Request) {
	var in targetFields
	if !decode(w, r, &in) {
		return
	}
	scope, err := h.scope(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	sel, err := h.service.Select(r.Context(), in.target(), scope)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": sel.Nodes, "count": len(sel.Nodes), "sampleCount": len(sel.Sample), "maxNodes": MaxNodes})
}

func (h *Handlers) cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	scope, err := h.scope(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if err := h.service.Cancel(r.Context(), id, h.actor(r), scope); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
