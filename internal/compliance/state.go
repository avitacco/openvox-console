// Package compliance says how much of the fleet matches its Puppet code,
// from the reports nodes already send, and records it daily.
//
// "Compliant" here means only that: a node matches its code. It says
// nothing about whether the code is any good.
package compliance

import (
	"time"

	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

// State is what a node's last Puppet run says about it.
type State string

const (
	Compliant    State = "compliant"
	Corrected    State = "corrected"
	Pending      State = "pending"
	Failed       State = "failed"
	NotReporting State = "not_reporting"
)

// States is every state, best first.
var States = []State{Compliant, Corrected, Pending, Failed, NotReporting}

// Label is the state in words, for an export.
func (s State) Label() string {
	switch s {
	case Compliant:
		return "compliant"
	case Corrected:
		return "drift corrected"
	case Pending:
		return "changes pending"
	case Failed:
		return "failed"
	case NotReporting:
		return "not reporting"
	}
	return string(s)
}

// Matches reports whether a node in this state matches its code.
func (s State) Matches() bool { return s == Compliant || s == Corrected }

// ParseState reads a state's identifier.
func ParseState(raw string) (State, bool) {
	for _, s := range States {
		if string(s) == raw {
			return s, true
		}
	}
	return "", false
}

// Reason is why a node is in its state.
type Reason string

const (
	ReasonNeverReported  Reason = "never_reported"
	ReasonStale          Reason = "stale"
	ReasonFailed         Reason = "failed"
	ReasonNoopPending    Reason = "noop_pending"
	ReasonPartialPending Reason = "partial_pending"
	ReasonCorrected      Reason = "corrected"
	ReasonNoopClean      Reason = "noop_clean"
	ReasonChanged        Reason = "changed"
	// ReasonDriftUnknown: the run changed something and openvoxdb no
	// longer has what, so whether that was drift cannot be told.
	ReasonDriftUnknown Reason = "drift_unknown"
	ReasonUnchanged    Reason = "unchanged"
)

// reasonText is each reason in words, for an export.
var reasonText = map[Reason]string{
	ReasonNeverReported:  "it has never sent a report",
	ReasonStale:          "its last report is older than the limit",
	ReasonFailed:         "its last run failed",
	ReasonNoopPending:    "its last run was no-op and left changes unmade",
	ReasonPartialPending: "its last run skipped changes that are set to no-op",
	ReasonCorrected:      "its last run put back something changed outside Puppet",
	ReasonNoopClean:      "its last run was no-op and found nothing to change",
	ReasonChanged:        "its last run applied new code",
	ReasonDriftUnknown:   "its last run changed something; openvoxdb no longer has the details, so drift cannot be told",
	ReasonUnchanged:      "its last run had nothing to change",
}

// judge gives a node its state: the first that applies.
func judge(n openvoxdb.Node, corrected, hasEvents map[string]bool, limit time.Duration, now time.Time) (State, Reason) {
	is := func(b *bool) bool { return b != nil && *b }
	status := ""
	if n.LatestReportStatus != nil {
		status = *n.LatestReportStatus
	}
	noop := is(n.LatestReportNoop)
	switch {
	case n.ReportTimestamp == nil || n.LatestReportStatus == nil:
		return NotReporting, ReasonNeverReported
	case now.Sub(*n.ReportTimestamp) > limit:
		return NotReporting, ReasonStale
	case status == "failed":
		return Failed, ReasonFailed
	case noop && (n.LatestReportNoopPending == nil || *n.LatestReportNoopPending):
		// Unknown is not good: a no-op run that does not say whether it
		// left anything unmade may have.
		return Pending, ReasonNoopPending
	case is(n.LatestReportNoopPending):
		return Pending, ReasonPartialPending
	case is(n.LatestReportCorrectiveChange) || corrected[n.Certname]:
		return Corrected, ReasonCorrected
	case noop:
		return Compliant, ReasonNoopClean
	case status == "changed" && n.LatestReportCorrectiveChange == nil && !hasEvents[n.Certname]:
		return Compliant, ReasonDriftUnknown
	case status == "changed":
		return Compliant, ReasonChanged
	}
	return Compliant, ReasonUnchanged
}
