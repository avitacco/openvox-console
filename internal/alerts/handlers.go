package alerts

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/pagination"
)

const permission = "vulnerabilities:manage"

// Handlers serves the alert rules, destinations, alerts and deliveries.
type Handlers struct {
	store *Store
	audit func(r *http.Request, event auditlog.Event)
	scope nodescope.Func
}

// NewHandlers builds Handlers. scope says which nodes a caller may see:
// only one who may see all of them is let in, because a message can name
// any node.
func NewHandlers(store *Store, scope nodescope.Func, audit func(r *http.Request, event auditlog.Event)) *Handlers {
	return &Handlers{store: store, scope: scope, audit: audit}
}

// Register adds the routes to mux.
func (h *Handlers) Register(mux *http.ServeMux, authorize func(permission string, next http.HandlerFunc) http.HandlerFunc) {
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET /api/v1/vulnerability-alerts":                     h.listAlerts,
		"POST /api/v1/vulnerability-alerts/{id}/dismiss":       h.dismiss,
		"GET /api/v1/vulnerability-alert-deliveries":           h.listDeliveries,
		"GET /api/v1/vulnerability-alert-rules":                h.listRules,
		"POST /api/v1/vulnerability-alert-rules":               h.createRule,
		"POST /api/v1/vulnerability-alert-rules/preview":       h.preview,
		"PUT /api/v1/vulnerability-alert-rules/{id}":           h.updateRule,
		"DELETE /api/v1/vulnerability-alert-rules/{id}":        h.deleteRule,
		"GET /api/v1/vulnerability-alert-destination-types":    h.listTypes,
		"GET /api/v1/vulnerability-alert-destinations":         h.listDestinations,
		"POST /api/v1/vulnerability-alert-destinations":        h.createDestination,
		"POST /api/v1/vulnerability-alert-destinations/test":   h.test,
		"PUT /api/v1/vulnerability-alert-destinations/{id}":    h.updateDestination,
		"DELETE /api/v1/vulnerability-alert-destinations/{id}": h.deleteDestination,
	} {
		mux.HandleFunc(pattern, authorize(permission, h.fleet(handler)))
	}
}

// fleet refuses a caller whose permission is limited to node groups.
func (h *Handlers) fleet(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, err := h.scope(r)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), nil)
			return
		}
		if !scope.All() {
			writeError(w, http.StatusForbidden, "alerts can name any node, so "+permission+" must cover the whole fleet, not only some node groups", nil)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string, fields map[string]string) {
	body := map[string]any{"error": message}
	if fields != nil {
		body["fields"] = fields
	}
	writeJSON(w, status, body)
}

func writeStoreError(w http.ResponseWriter, err error) {
	var invalid *ValidationError
	var inUse *InUseError
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, "some settings are not valid", invalid.Fields)
	case errors.As(err, &inUse), errors.Is(err, ErrDuplicateName), errors.Is(err, ErrNotUnconfirmed):
		writeError(w, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrSecretsKeyRequired):
		writeError(w, http.StatusBadRequest, err.Error(), nil)
	default:
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
	}
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error(), nil)
		return false
	}
	return true
}

// --- alerts and deliveries ---

func (h *Handlers) listAlerts(w http.ResponseWriter, r *http.Request) {
	page, size := pagination.Params(r)
	items, total, err := h.store.Alerts(r.Context(), r.URL.Query().Get("state") == StateEnded, pagination.Offset(page, size), size)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pagination.New(items, page, size, total))
}

func (h *Handlers) dismiss(w http.ResponseWriter, r *http.Request) {
	a, err := h.store.Dismiss(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.dismissed", ResourceType: "vulnerabilityAlert", ResourceID: a.ID,
		After: map[string]any{"rule": a.RuleName, "subject": a.SubjectName}})
	writeJSON(w, http.StatusOK, a)
}

func (h *Handlers) listDeliveries(w http.ResponseWriter, r *http.Request) {
	page, size := pagination.Params(r)
	items, total, err := h.store.Deliveries(r.Context(), r.URL.Query().Get("destination"), pagination.Offset(page, size), size)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pagination.New(items, page, size, total))
}

// --- rules ---

type ruleJSON struct {
	Rule
	// Matching is nil when it cannot be counted, because the rule's node
	// groups cannot be read.
	Matching *Preview `json:"matching"`
}

func (h *Handlers) ruleJSON(r *http.Request, rule Rule) ruleJSON {
	out := ruleJSON{Rule: rule}
	if p, err := h.store.count(r.Context(), rule); err == nil {
		out.Matching = &p
	}
	return out
}

func (h *Handlers) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.store.Rules(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]ruleJSON, 0, len(rules))
	for _, rule := range rules {
		out = append(out, h.ruleJSON(r, rule))
	}
	writeJSON(w, http.StatusOK, out)
}

func ruleState(r Rule) map[string]any {
	return map[string]any{"name": r.Name, "enabled": r.Enabled, "minSeverity": r.MinSeverity, "requireFix": r.RequireFix,
		"nodeGroups": r.NodeGroups, "reportSyncFailures": r.ReportSyncFailures, "destinations": r.Destinations}
}

func (h *Handlers) createRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decode(w, r, &in) {
		return
	}
	rule, err := h.store.CreateRule(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.rule.created", ResourceType: "vulnerabilityAlertRule", ResourceID: rule.ID, After: ruleState(rule)})
	writeJSON(w, http.StatusCreated, h.ruleJSON(r, rule))
}

func (h *Handlers) updateRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decode(w, r, &in) {
		return
	}
	before, after, err := h.store.UpdateRule(r.Context(), r.PathValue("id"), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.rule.updated", ResourceType: "vulnerabilityAlertRule", ResourceID: after.ID,
		Before: ruleState(before), After: ruleState(after)})
	writeJSON(w, http.StatusOK, h.ruleJSON(r, after))
}

func (h *Handlers) deleteRule(w http.ResponseWriter, r *http.Request) {
	rule, err := h.store.DeleteRule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.rule.deleted", ResourceType: "vulnerabilityAlertRule", ResourceID: rule.ID, Before: ruleState(rule)})
	w.WriteHeader(http.StatusNoContent)
}

// preview counts what a rule being edited would match.
func (h *Handlers) preview(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decode(w, r, &in) {
		return
	}
	p, err := h.store.Preview(r.Context(), "", in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// --- destinations ---

type fieldJSON struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Help     string   `json:"help,omitempty"`
	Required bool     `json:"required"`
	Secret   bool     `json:"secret"`
	Default  string   `json:"default,omitempty"`
	Options  []Option `json:"options,omitempty"`
}

type typeJSON struct {
	ID          string      `json:"id"`
	DisplayName string      `json:"displayName"`
	Fields      []fieldJSON `json:"fields"`
}

func (h *Handlers) listTypes(w http.ResponseWriter, _ *http.Request) {
	out := make([]typeJSON, 0, len(h.store.types))
	for _, t := range h.store.types {
		tj := typeJSON{ID: t.ID, DisplayName: t.DisplayName, Fields: []fieldJSON{}}
		for _, f := range t.Fields {
			tj.Fields = append(tj.Fields, fieldJSON{f.Name, f.Label, f.Help, f.Required, f.Secret, f.Default, f.Options})
		}
		out = append(out, tj)
	}
	writeJSON(w, http.StatusOK, out)
}

type destinationJSON struct {
	Destination
	LastDelivery *DeliveryView `json:"lastDelivery"`
}

func (h *Handlers) listDestinations(w http.ResponseWriter, r *http.Request) {
	dests, err := h.store.Destinations(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	last, err := h.store.LastResults(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	out := make([]destinationJSON, 0, len(dests))
	for _, d := range dests {
		dj := destinationJSON{Destination: d}
		if l, ok := last[d.ID]; ok {
			dj.LastDelivery = &l
		}
		out = append(out, dj)
	}
	writeJSON(w, http.StatusOK, out)
}

// destinationState is a destination as the audit log may show it. Of an
// address only the server is recorded: some carry a token.
func destinationState(d Destination) map[string]any {
	config := map[string]string{}
	for name, value := range d.Config {
		if u, err := url.Parse(value); name == "url" && err == nil {
			value = u.Scheme + "://" + u.Host
		}
		config[name] = value
	}
	return map[string]any{"type": d.Type, "name": d.Name, "enabled": d.Enabled, "config": config, "credentialsSet": d.SecretFields}
}

func (h *Handlers) createDestination(w http.ResponseWriter, r *http.Request) {
	var in DestinationInput
	if !decode(w, r, &in) {
		return
	}
	d, err := h.store.CreateDestination(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.destination.created", ResourceType: "vulnerabilityAlertDestination", ResourceID: d.ID, After: destinationState(d)})
	writeJSON(w, http.StatusCreated, d)
}

func (h *Handlers) updateDestination(w http.ResponseWriter, r *http.Request) {
	var in DestinationInput
	if !decode(w, r, &in) {
		return
	}
	before, after, err := h.store.UpdateDestination(r.Context(), r.PathValue("id"), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	state := destinationState(after)
	if len(in.Secrets) > 0 {
		var names []string
		for name := range in.Secrets {
			names = append(names, name)
		}
		slices.Sort(names)
		state["credentialsChanged"] = names
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.destination.updated", ResourceType: "vulnerabilityAlertDestination", ResourceID: after.ID,
		Before: destinationState(before), After: state})
	writeJSON(w, http.StatusOK, after)
}

func (h *Handlers) deleteDestination(w http.ResponseWriter, r *http.Request) {
	d, err := h.store.DeleteDestination(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.destination.deleted", ResourceType: "vulnerabilityAlertDestination", ResourceID: d.ID, Before: destinationState(d)})
	w.WriteHeader(http.StatusNoContent)
}

// test sends a test message to a destination as the form has it: a saved
// one, with the changes made to it, when id is given.
func (h *Handlers) test(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
		DestinationInput
	}
	if !decode(w, r, &in) {
		return
	}
	err := h.store.Test(r.Context(), in.ID, in.DestinationInput)
	var invalid *ValidationError
	if errors.As(err, &invalid) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrSecretsKeyRequired) {
		writeStoreError(w, err)
		return
	}
	out := map[string]any{"sent": err == nil}
	if err != nil {
		out["error"] = err.Error()
	}
	after := map[string]any{"sent": err == nil}
	if in.Name != nil {
		after["name"] = *in.Name
	}
	h.audit(r, auditlog.Event{Action: "vulnerability.alert.destination.tested", ResourceType: "vulnerabilityAlertDestination", ResourceID: in.ID, After: after})
	writeJSON(w, http.StatusOK, out)
}
