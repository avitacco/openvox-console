package benchmark

import (
	"fmt"
	"strconv"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
)

// Service makes figures from what the store holds and records changes.
type Service struct {
	store    *Store
	nodes    NodeSource
	members  Members
	now      func() time.Time
	activity func(action, actor, summary string)
	audit    func(auditlog.Event)
}

// NewService builds a Service. activity and audit may be nil.
func NewService(store *Store, nodes NodeSource, members Members, activity func(action, actor, summary string), audit func(auditlog.Event)) *Service {
	if activity == nil {
		activity = func(string, string, string) {}
	}
	if audit == nil {
		audit = func(auditlog.Event) {}
	}
	return &Service{store: store, nodes: nodes, members: members, now: time.Now, activity: activity, audit: audit}
}

func days(n int) string {
	if n == 1 {
		return "every day"
	}
	return fmt.Sprintf("every %d days", n)
}

func (s *Service) assignmentChanged(verb, actor string, a Assignment, before, after any) {
	s.activity("benchmark.assignment."+verb, actor, fmt.Sprintf("%s the benchmark scan of group %q for %s, %s", verb, a.GroupName, a.Profile, days(a.IntervalDays)))
	s.audit(auditlog.Event{Action: "benchmark.assignment." + verb, Actor: actor, ResourceType: "benchmark_assignment",
		ResourceID: strconv.FormatInt(a.ID, 10), Before: before, After: after})
}

func (s *Service) exceptionChanged(verb, actor string, e Exception, before, after any) {
	s.activity("benchmark.exception."+verb, actor, fmt.Sprintf("%s the exception for benchmark rule %s (%s) on %s, until %s", verb, e.Rule, e.Profile, e.Covers(), e.EndDate))
	s.audit(auditlog.Event{Action: "benchmark.exception." + verb, Actor: actor, ResourceType: "benchmark_exception",
		ResourceID: strconv.FormatInt(e.ID, 10), Before: before, After: after})
}
