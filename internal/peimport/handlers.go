package peimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

// MaxBytes is the largest request taken: an export and the choices.
const MaxBytes = 20 << 20

type store interface {
	ListAllGroups(ctx context.Context) ([]classifier.Group, error)
	CreateGroups(ctx context.Context, groups []classifier.Group, check func(stored []classifier.Group) error) ([]classifier.Group, error)
}

type inventory interface {
	FleetFacts(ctx context.Context) ([]openvoxdb.NodeAllFacts, error)
}

// Handlers serves the import API.
type Handlers struct {
	store          store
	nodes          inventory
	check          classifier.ClassChecker
	scope          nodescope.Func
	recordActivity func(r *http.Request, action, summary string)
	recordAudit    func(r *http.Request, event auditlog.Event)
}

// NewHandlers builds Handlers. check compares classes with deployed code.
func NewHandlers(s store, nodes inventory, check classifier.ClassChecker, scope nodescope.Func, recordActivity func(r *http.Request, action, summary string), recordAudit func(r *http.Request, event auditlog.Event)) *Handlers {
	return &Handlers{store: s, nodes: nodes, check: check, scope: scope, recordActivity: recordActivity, recordAudit: recordAudit}
}

// Register wires the routes onto mux.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/v1/groups/import/pe/preview", authorize("classifier:write", h.preview))
	mux.HandleFunc("POST /api/v1/groups/import/pe", authorize("classifier:write", h.run))
}

// request is both routes' body. Digest and Confirm are for running it.
type request struct {
	Export  json.RawMessage `json:"export"`
	Choices Choices         `json:"choices"`
	// Digest is the previewed plan's.
	Digest string `json:"digest"`
	// Confirm accepts that known nodes change, when any would.
	Confirm bool `json:"confirm"`
}

// refusal is an error with the status and the reason a client can act on.
type refusal struct {
	status int
	reason string
	msg    string
}

func (r *refusal) Error() string { return r.msg }

var errChanged = &refusal{http.StatusConflict, "changed", "the console's node groups, or your choices, have changed since the preview: preview the import again"}

func (h *Handlers) plan(w http.ResponseWriter, r *http.Request) (*Plan, request, error) {
	var in request
	scope, err := h.scope(r)
	if err != nil {
		return nil, in, err
	}
	// Imported rules can reach any node, and the preview tells of all.
	if !scope.All() {
		return nil, in, &refusal{http.StatusForbidden, "scope", "importing node groups needs classifier:write for every node, not only for some node groups"}
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBytes)).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, in, &refusal{http.StatusRequestEntityTooLarge, "size", fmt.Sprintf("the file is too large: at most %d MiB can be imported", MaxBytes>>20)}
		}
		// The decoder's own words can quote what it was reading.
		return nil, in, &refusal{http.StatusBadRequest, "", "the request is not valid"}
	}
	e, err := parse(in.Export)
	if err != nil {
		return nil, in, &refusal{http.StatusBadRequest, "export", err.Error()}
	}
	existing, err := h.store.ListAllGroups(r.Context())
	if err != nil {
		return nil, in, err
	}
	plan, err := makePlan(r.Context(), e, in.Choices, existing, h.check)
	if err != nil {
		return nil, in, &refusal{http.StatusBadRequest, "choices", err.Error()}
	}
	fleet, err := h.nodes.FleetFacts(r.Context())
	if err != nil {
		return nil, in, err
	}
	plan.compare(e, existing, fleet)
	return plan, in, nil
}

func (h *Handlers) preview(w http.ResponseWriter, r *http.Request) {
	plan, _, err := h.plan(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// Imported is a created group.
type Imported struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (h *Handlers) run(w http.ResponseWriter, r *http.Request) {
	plan, in, err := h.plan(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	switch {
	case in.Digest != plan.Digest:
		err = errChanged
	case plan.blocked:
		err = &refusal{http.StatusConflict, "blocked", "some groups cannot be imported as they are: change them or leave them out"}
	case len(plan.create) == 0:
		err = &refusal{http.StatusBadRequest, "empty", "no group is selected"}
	case len(plan.Effect.Changed) > 0 && !in.Confirm:
		err = &refusal{http.StatusConflict, "unconfirmed", fmt.Sprintf("the import changes how %d known nodes are classified: confirm that first", len(plan.Effect.Changed))}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	created, err := h.store.CreateGroups(r.Context(), plan.create, func(stored []classifier.Group) error {
		if digest(stored) != plan.existing {
			return errChanged
		}
		return nil
	})
	if err != nil {
		writeError(w, err)
		return
	}
	names := make([]string, len(created))
	groups := make([]Imported, len(created))
	for i, g := range created {
		names[i], groups[i] = g.Name, Imported{g.ID, g.Name}
	}
	h.recordActivity(r, "groups.imported", fmt.Sprintf("imported %d node groups from Puppet Enterprise: %s", len(names), strings.Join(names, ", ")))
	h.recordAudit(r, auditlog.Event{Action: "groups.imported", ResourceType: "group", After: map[string]any{"count": len(names), "groups": names}})
	writeJSON(w, http.StatusCreated, map[string]any{"groups": groups})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var refused *refusal
	if !errors.As(err, &refused) {
		refused = &refusal{http.StatusBadGateway, "", err.Error()}
	}
	body := map[string]string{"error": refused.msg}
	if refused.reason != "" {
		body["reason"] = refused.reason
	}
	writeJSON(w, refused.status, body)
}
