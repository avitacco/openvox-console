package windows

import (
	"context"
	"fmt"
	"sort"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

// GroupLister reads every node group. *classifier.Store is one.
type GroupLister interface {
	ListAllGroups(ctx context.Context) ([]classifier.Group, error)
}

// FleetFacts reads every node's facts, by certname, in one query.
type FleetFacts func(ctx context.Context) (map[string]map[string]any, error)

// Service answers which nodes are closed, and keeps the windows.
type Service struct {
	store  *Store
	groups GroupLister
	facts  FleetFacts

	activity func(action, actor, summary string)
	audit    func(auditlog.Event)
}

// NewService builds a Service.
func NewService(store *Store, groups GroupLister, facts FleetFacts) *Service {
	return &Service{store: store, groups: groups, facts: facts}
}

// SetRecorders records changes to windows in the activity and audit logs.
func (s *Service) SetRecorders(activity func(action, actor, summary string), audit func(auditlog.Event)) {
	s.activity, s.audit = activity, audit
}

// Snapshot reads what is needed to say which nodes are closed. With no
// windows it asks neither the classifier nor openvoxdb, so a console
// that does not use windows never waits for them. An error means nothing
// can be said, and callers must not take a node to be open.
func (s *Service) Snapshot(ctx context.Context) (*Snapshot, error) {
	list, now, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return NewSnapshot(now, nil, nil, nil), nil
	}
	groups, err := s.groups.ListAllGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("read node groups: %w", err)
	}
	facts, err := s.facts(ctx)
	if err != nil {
		return nil, fmt.Errorf("read facts: %w", err)
	}
	return NewSnapshot(now, list, classifier.NewTree(groups), facts), nil
}

// NeverOpen is every node known to openvoxdb, or pinned to a group,
// that does not open within a year: for a patch run when it is closed
// only to those.
func (s *Snapshot) NeverOpen(allows func(certname string) bool) []Closed {
	if len(s.windows) == 0 {
		return []Closed{}
	}
	names := map[string]bool{}
	for c := range s.facts {
		names[c] = true
	}
	for _, c := range s.tree.Pinned() {
		names[c] = true
	}
	sorted := make([]string, 0, len(names))
	for c := range names {
		if allows(c) {
			sorted = append(sorted, c)
		}
	}
	sort.Strings(sorted)
	never := []Closed{}
	for _, c := range sorted {
		for _, patching := range []bool{false, true} {
			if state := s.State(c, patching, s.Now); state.NeverOpens {
				never = append(never, *state.ClosedBy)
				break
			}
		}
	}
	return never
}
