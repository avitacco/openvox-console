package agentpackage

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
)

// Handlers serves the target version and the fleet status.
type Handlers struct {
	store Store
	// knownNodes lists every active node, so a node that has never
	// reported a package is counted as unknown rather than left out.
	knownNodes func(ctx context.Context) ([]string, error)
	audit      func(r *http.Request, event auditlog.Event)
	activity   func(r *http.Request, action, summary string)
	actor      func(r *http.Request) string
	scope      nodescope.Func
	logger     *slog.Logger
}

// Config is what Handlers need. KnownNodes may be nil, when only nodes
// that have reported are listed; Activity may be nil.
type Config struct {
	Store      Store
	KnownNodes func(ctx context.Context) ([]string, error)
	Audit      func(r *http.Request, event auditlog.Event)
	Activity   func(r *http.Request, action, summary string)
	Actor      func(r *http.Request) string
	Logger     *slog.Logger
}

// NewHandlers builds Handlers.
func NewHandlers(cfg Config) *Handlers {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Handlers{store: cfg.Store, knownNodes: cfg.KnownNodes, audit: cfg.Audit, activity: cfg.Activity,
		actor: cfg.Actor, scope: nodescope.Unscoped, logger: logger}
}

// SetScope limits the fleet status to the caller's nodes:read scope and
// the target to fleet-wide nodes:manage callers.
func (h *Handlers) SetScope(scope nodescope.Func) { h.scope = scope }

// Register wires the routes. Reading takes nodes:read; changing the
// target takes nodes:manage over the whole fleet, since it decides what
// every node is upgraded to.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/puppet-agents", authorize("nodes:read", h.fleet))
	mux.HandleFunc("GET /api/v1/puppet-agents/target", authorize("nodes:read", h.getTarget))
	mux.HandleFunc("PUT /api/v1/puppet-agents/target", authorize("nodes:manage", h.setTarget))
	mux.HandleFunc("GET /api/v1/nodes/{name}/puppet-agent", authorize("nodes:read", h.node))
}

type targetResponse struct {
	Target *Target `json:"target"`
}

func (h *Handlers) getTarget(w http.ResponseWriter, r *http.Request) {
	t, err := h.store.Target(r.Context())
	if err != nil {
		h.fail(w, "could not read the target version", err)
		return
	}
	writeJSON(w, http.StatusOK, targetResponse{Target: t})
}

type setTargetRequest struct {
	Collection int    `json:"collection"`
	Version    string `json:"version"`
}

func (h *Handlers) setTarget(w http.ResponseWriter, r *http.Request) {
	scope, err := h.scope(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not determine which nodes you may act on: "+err.Error())
		return
	}
	if !scope.All() {
		writeError(w, http.StatusForbidden, "setting the target version needs nodes:manage for every node, not only some node groups")
		return
	}
	var req setTargetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	next := Target{Collection: req.Collection, Version: req.Version, UpdatedBy: h.actorOf(r)}
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	before, err := h.store.Target(r.Context())
	if err != nil {
		h.fail(w, "could not read the target version", err)
		return
	}
	if err := h.store.SetTarget(r.Context(), next); err != nil {
		h.fail(w, "could not save the target version", err)
		return
	}
	saved, err := h.store.Target(r.Context())
	if err != nil || saved == nil {
		h.fail(w, "could not read the target version back", err)
		return
	}
	var beforeValue any
	if before != nil {
		beforeValue = map[string]any{"collection": before.Collection, "version": before.Version}
	}
	h.audit(r, auditlog.Event{Action: "puppet_agent.target.set", ResourceType: "puppetAgentTarget", ResourceID: "openvox-agent",
		Before: beforeValue, After: map[string]any{"collection": saved.Collection, "version": saved.Version}})
	if h.activity != nil {
		h.activity(r, "puppet_agent.target.set", "Set the target openvox-agent version to "+saved.Label())
	}
	writeJSON(w, http.StatusOK, targetResponse{Target: saved})
}

func (h *Handlers) fleet(w http.ResponseWriter, r *http.Request) {
	scope, err := h.scope(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not determine which nodes you may see: "+err.Error())
		return
	}
	status, err := h.FleetStatus(r.Context(), scope)
	if err != nil {
		h.fail(w, "could not assess the fleet", err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// FleetStatus assesses the nodes in scope against the target. Shared
// with the run dialog's preview and the agent API.
func (h *Handlers) FleetStatus(ctx context.Context, scope nodescope.Scope) (FleetStatus, error) {
	target, err := h.store.Target(ctx)
	if err != nil {
		return FleetStatus{}, err
	}
	reports, err := h.store.Reports(ctx)
	if err != nil {
		return FleetStatus{}, err
	}
	byName := make(map[string]*Report, len(reports))
	names := map[string]bool{}
	for i := range reports {
		byName[reports[i].Certname] = &reports[i]
		names[reports[i].Certname] = true
	}
	if h.knownNodes != nil {
		known, err := h.knownNodes(ctx)
		if err != nil {
			return FleetStatus{}, err
		}
		for _, c := range known {
			names[c] = true
		}
	}
	var inScope []string
	for c := range names {
		if scope.Allows(c) {
			inScope = append(inScope, c)
		}
	}
	return AssessFleet(inScope, byName, target), nil
}

func (h *Handlers) node(w http.ResponseWriter, r *http.Request) {
	certname := r.PathValue("name")
	scope, err := h.scope(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not determine which nodes you may see: "+err.Error())
		return
	}
	// Outside the caller's scope reads as a node that does not exist.
	if !scope.Allows(certname) {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}
	report, err := h.store.Report(r.Context(), certname)
	if err != nil {
		h.fail(w, "could not read the node's Puppet agent package", err)
		return
	}
	target, err := h.store.Target(r.Context())
	if err != nil {
		h.fail(w, "could not read the target version", err)
		return
	}
	writeJSON(w, http.StatusOK, Assess(certname, report, target))
}

func (h *Handlers) fail(w http.ResponseWriter, message string, err error) {
	if err == nil {
		err = errors.New("no answer")
	}
	h.logger.Error(message, "error", err)
	writeError(w, http.StatusInternalServerError, message+": "+err.Error())
}

func (h *Handlers) actorOf(r *http.Request) string {
	if h.actor != nil {
		if actor := h.actor(r); actor != "" {
			return actor
		}
	}
	return "unknown"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
