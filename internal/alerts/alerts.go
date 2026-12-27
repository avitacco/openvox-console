// Package alerts tells people, and the tools they already use, about
// vulnerabilities that match a rule. It decides what is worth saying and
// delivers it; who is on call, and for how long, is left to those tools.
//
// Alerts are found by comparing what matches each rule now with the alerts
// it already has (compare.go), not by following events: node groups change
// without any, and a missed run then corrects itself. What has to be said
// is written to a table in the same transaction and sent from there
// (deliver.go). See design.md in the vulnerability-alerts change.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

// Message types, as a webhook receiver sees them.
const (
	TypeStarted         = "alert.started"
	TypeChanged         = "alert.changed"
	TypeUnconfirmed     = "alert.unconfirmed"
	TypeEnded           = "alert.ended"
	TypeManyStarted     = "alerts.started"
	TypeManyChanged     = "alerts.changed"
	TypeManyUnconfirmed = "alerts.unconfirmed"
	TypeManyEnded       = "alerts.ended"
	TypeSummary         = "rule.summary"
	TypeTest            = "test"
)

// Alert kinds.
const (
	KindVulnerability = "vulnerability"
	KindProvider      = "provider"
)

// Alert states.
const (
	StateActive      = "active"
	StateUnconfirmed = "unconfirmed"
	StateEnded       = "ended"
)

// Why an alert ended.
const (
	EndFixed       = "fixed"
	EndNodeRemoved = "node_removed"
	EndNoMatch     = "no_longer_matches"
	EndRecovered   = "recovered"
	EndDismissed   = "dismissed"
)

// MessageVersion is the version of the JSON a webhook receives. Adding a
// field does not change it; changing or removing one does.
const MessageVersion = 1

// Message is what a destination is told. Its JSON is the documented format
// of the webhook destination.
type Message struct {
	Version    int       `json:"version"`
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurredAt"`
	// URL leads to what the message is about in the console. Empty when
	// the console does not know its own address.
	URL  string   `json:"url,omitempty"`
	Rule *RuleRef `json:"rule,omitempty"`
	// Alert is set for the alert.* types.
	Alert *AlertInfo `json:"alert,omitempty"`
	// Summary is set for the types about several alerts.
	Summary *Summary `json:"summary,omitempty"`

	// IncidentKey is not part of the format: see alert_deliveries.
	IncidentKey string `json:"-"`
}

// RuleRef names the rule a message comes from.
type RuleRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AlertInfo describes one alert.
type AlertInfo struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Vulnerability string `json:"vulnerability,omitempty"`
	Severity      string `json:"severity"`
	// PreviousSeverity is set for alert.changed.
	PreviousSeverity string `json:"previousSeverity,omitempty"`
	FixAvailable     bool   `json:"fixAvailable"`
	AffectedNodes    int    `json:"affectedNodes"`
	// Nodes names at most ten of them.
	Nodes     []string        `json:"nodes,omitempty"`
	Packages  []PackageInfo   `json:"packages,omitempty"`
	StartedAt time.Time       `json:"startedAt"`
	EndReason string          `json:"endReason,omitempty"`
	Provider  *ProviderHealth `json:"provider,omitempty"`
	URL       string          `json:"url,omitempty"`
}

// PackageInfo is a vulnerable package and where it is fixed.
type PackageInfo struct {
	Name         string `json:"name"`
	FixedVersion string `json:"fixedVersion,omitempty"`
}

// ProviderHealth is a vulnerability provider that stopped working.
type ProviderHealth struct {
	Name        string     `json:"name"`
	LastSuccess *time.Time `json:"lastSuccess"`
	LastError   string     `json:"lastError,omitempty"`
}

// Summary describes several alerts at once.
type Summary struct {
	Total         int            `json:"total"`
	BySeverity    map[string]int `json:"bySeverity"`
	WithFix       int            `json:"withFix"`
	ByEndReason   map[string]int `json:"byEndReason,omitempty"`
	MostSevere    []AlertInfo    `json:"mostSevere"`
	AffectedNodes int            `json:"-"`
}

// severities in ascending order: a severity's index is its rank.
var severities = []string{"unknown", "low", "medium", "high", "critical"}

func rank(severity string) int { return max(slices.Index(severities, severity), 0) }

// Sender delivers messages to one destination.
type Sender interface {
	// Send delivers m. It is tried again later unless the error is a
	// PermanentError.
	Send(ctx context.Context, m Message) error
}

// DigestSender is a Sender that can deliver several messages as one.
type DigestSender interface {
	Sender
	SendDigest(ctx context.Context, messages []Message, active int) error
}

// PermanentError is a failure that trying again would not change.
type PermanentError struct{ Err error }

func (e *PermanentError) Error() string { return e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

func permanent(format string, args ...any) error {
	return &PermanentError{Err: fmt.Errorf(format, args...)}
}

// RetryAfterError is a passing failure whose destination said when to come
// back.
type RetryAfterError struct {
	Err   error
	After time.Duration
}

func (e *RetryAfterError) Error() string { return e.Err.Error() }
func (e *RetryAfterError) Unwrap() error { return e.Err }

// Config holds a destination's settings, Secrets its credentials.
type (
	Config  map[string]string
	Secrets map[string]string
)

// Option is one choice of a Field that offers a fixed set.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one setting of a destination type.
type Field struct {
	Name     string
	Label    string
	Help     string
	Required bool
	// Secret fields are stored sealed and never returned.
	Secret  bool
	Default string
	Options []Option
	// Validate checks a supplied, non-empty value; nil accepts any.
	Validate func(value string) error
}

// Deps is what a destination type may use.
type Deps struct {
	HTTPClient *http.Client
	// ConsoleURL is the console's own address, or empty.
	ConsoleURL string
}

// Type is a kind of destination. Adding one is a new file and an entry in
// Types.
type Type struct {
	ID          string
	DisplayName string
	Fields      []Field
	// Incidents is for a destination that opens something and closes it
	// again. It is told of every end separately, is never sent a summary
	// (nothing would close it), and never hears of an alert that ended
	// before it was sent.
	Incidents bool
	// CredentialsFor names the setting that says which server gets the
	// credentials; changing it requires entering them again.
	CredentialsFor string
	// Check validates settings that depend on each other; may be nil.
	Check func(c Config, hasSecret func(string) bool) map[string]string
	// HoldUntil says when a message queued now may be sent; nil is at
	// once.
	HoldUntil func(c Config, now time.Time) time.Time
	New       func(c Config, s Secrets, d Deps) (Sender, error)
}

func (t Type) field(name string) (Field, bool) {
	i := slices.IndexFunc(t.Fields, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return t.Fields[i], true
}

func (t Type) holdUntil(c Config, now time.Time) time.Time {
	if t.HoldUntil == nil {
		return now
	}
	return t.HoldUntil(c, now)
}

// Types lists the destination types this console supports.
func Types() []Type { return []Type{PagerDuty, Email, Webhook} }

func lookupType(types []Type, id string) (Type, bool) {
	i := slices.IndexFunc(types, func(t Type) bool { return t.ID == id })
	if i < 0 {
		return Type{}, false
	}
	return types[i], true
}

// withDefaults fills c's unset fields.
func (t Type) withDefaults(c Config) Config {
	out := Config{}
	for _, f := range t.Fields {
		if v := c[f.Name]; v != "" {
			out[f.Name] = v
		} else if f.Default != "" && !f.Secret {
			out[f.Name] = f.Default
		}
	}
	return out
}

// Errors the API answers with something other than a 500.
var (
	ErrNotFound           = errors.New("not found")
	ErrDuplicateName      = errors.New("that name is already used")
	ErrSecretsKeyRequired = errors.New("credentials cannot be stored: CONSOLE_SECRETS_KEY_FILE is not configured")
	ErrNotUnconfirmed     = errors.New("only an alert that cannot be confirmed can be dismissed")
)

// InUseError is returned for deleting a destination that rules use.
type InUseError struct{ Rules []string }

func (e *InUseError) Error() string {
	return "used by " + strings.Join(e.Rules, ", ")
}

// ValidationError reports each invalid field by name.
type ValidationError struct{ Fields map[string]string }

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for name, problem := range e.Fields {
		parts = append(parts, name+": "+problem)
	}
	sort.Strings(parts)
	return "invalid: " + strings.Join(parts, "; ")
}
