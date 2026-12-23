// Package benchmark keeps what nodes' benchmark scans found: which node
// groups are scanned for which profile and how often, each node's latest
// outcomes, the failures that are accepted, and the trend. The scans
// themselves are jobs of internal/orchestrator.
package benchmark

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

const (
	// MinIntervalDays and MaxIntervalDays bound how often an assignment
	// scans.
	MinIntervalDays = 1
	MaxIntervalDays = 30
	// KeepMonths is how long the trend goes back.
	KeepMonths = 13
	maxReason  = 1000
)

// InvalidError refuses a change for what was asked. Field names the form
// field, when one is to blame.
type InvalidError struct{ Field, Reason string }

func (e *InvalidError) Error() string { return e.Reason }

func invalid(field, format string, args ...any) error {
	return &InvalidError{Field: field, Reason: fmt.Sprintf(format, args...)}
}

// ErrNotFound is returned for an assignment, exception or result that does
// not exist.
var ErrNotFound = errors.New("not found")

// Assignment has the nodes of a group scanned for a profile.
type Assignment struct {
	ID           int64     `json:"id"`
	GroupID      int64     `json:"groupId"`
	GroupName    string    `json:"groupName"`
	Profile      string    `json:"profile"`
	IntervalDays int       `json:"intervalDays"`
	CreatedBy    string    `json:"createdBy"`
	UpdatedBy    string    `json:"updatedBy"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (a Assignment) check() error {
	switch {
	case a.GroupID <= 0:
		return invalid("groupId", "choose a node group")
	case !orchestrator.ValidBenchmarkProfile(a.Profile):
		return invalid("profile", "choose a benchmark profile")
	case a.IntervalDays < MinIntervalDays || a.IntervalDays > MaxIntervalDays:
		return invalid("intervalDays", "the interval must be from %d to %d days", MinIntervalDays, MaxIntervalDays)
	}
	return nil
}

// Exception accepts a failing rule of a profile for one node, or for the
// nodes of a group, until ExpiresAt.
type Exception struct {
	ID        int64  `json:"id"`
	Profile   string `json:"profile"`
	Rule      string `json:"rule"`
	RuleTitle string `json:"ruleTitle,omitempty"`
	GroupID   int64  `json:"groupId,omitempty"`
	GroupName string `json:"groupName,omitempty"`
	Certname  string `json:"certname,omitempty"`
	Reason    string `json:"reason"`
	// EndDate is the last day it applies, in UTC, and ExpiresAt the end
	// of that day.
	EndDate   string    `json:"endDate"`
	ExpiresAt time.Time `json:"expiresAt"`
	Ended     bool      `json:"ended"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// Covers names what e is for.
func (e Exception) Covers() string {
	if e.Certname != "" {
		return e.Certname
	}
	return "group " + e.GroupName
}

// check validates e and sets ExpiresAt from EndDate.
func (e *Exception) check(now time.Time) error {
	e.Reason = strings.TrimSpace(e.Reason)
	switch {
	case !orchestrator.ValidBenchmarkProfile(e.Profile):
		return invalid("profile", "choose a benchmark profile")
	case e.Rule == "":
		return invalid("rule", "choose a rule")
	case (e.GroupID == 0) == (e.Certname == ""):
		return invalid("groupId", "choose either a node or a node group")
	case e.Reason == "":
		return invalid("reason", "say why the failure is accepted")
	case utf8.RuneCountInString(e.Reason) > maxReason:
		return invalid("reason", "the reason can have at most %d characters", maxReason)
	}
	return e.setEnd(now)
}

func (e *Exception) setEnd(now time.Time) error {
	if e.EndDate == "" {
		return invalid("endDate", "give the last day the exception applies")
	}
	last, err := time.Parse(time.DateOnly, e.EndDate)
	if err != nil {
		return invalid("endDate", "the end date must be a date such as 2027-03-31")
	}
	today := date(now)
	if last.Before(today) {
		return invalid("endDate", "the end date has passed")
	}
	if last.After(today.AddDate(1, 0, 0)) {
		return invalid("endDate", "an exception can last at most a year")
	}
	e.ExpiresAt = last.AddDate(0, 0, 1)
	return nil
}

// date is the UTC day t is on.
func date(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Severities are a rule's severities, worst first.
var Severities = []string{"high", "medium", "low", "info", "unknown"}

func severity(s string) string {
	for _, known := range Severities {
		if s == known {
			return s
		}
	}
	return "unknown"
}

// Counts is how many rules had each outcome.
type Counts struct {
	Passed        int `json:"passed"`
	Failed        int `json:"failed"`
	Errors        int `json:"errors"`
	Unknown       int `json:"unknown"`
	NotChecked    int `json:"notChecked"`
	NotApplicable int `json:"notApplicable"`
	// Other is what neither passes nor fails by design: informational
	// rules.
	Other int `json:"other"`
}

func (c *Counts) add(o Counts) {
	c.Passed += o.Passed
	c.Failed += o.Failed
	c.Errors += o.Errors
	c.Unknown += o.Unknown
	c.NotChecked += o.NotChecked
	c.NotApplicable += o.NotApplicable
	c.Other += o.Other
}

// count sorts a scan's outcomes. A gap is a rule that should have given an
// answer and did not; it is never a pass.
func count(outcomes map[string]string) (c Counts, failed []string, gaps map[string]string) {
	failed, gaps = []string{}, map[string]string{}
	for rule, outcome := range outcomes {
		switch outcome {
		case "pass", "fixed":
			c.Passed++
		case "fail":
			c.Failed++
			failed = append(failed, rule)
		case "notapplicable":
			c.NotApplicable++
		case "informational":
			c.Other++
		case "error":
			c.Errors++
			gaps[rule] = outcome
		case "notchecked":
			c.NotChecked++
			gaps[rule] = outcome
		default:
			c.Unknown++
			gaps[rule] = "unknown"
		}
	}
	return c, failed, gaps
}

// Percent is passes over passes and failures, leaving accepted failures
// out. It is nil when nothing passed or failed: that is not 0 percent, and
// not 100.
func Percent(passed, failed, accepted int) *float64 {
	total := passed + failed - accepted
	if total <= 0 {
		return nil
	}
	p := 100 * float64(passed) / float64(total)
	return &p
}
