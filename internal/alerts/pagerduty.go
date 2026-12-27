package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"time"
)

// PagerDuty sends to a service's Events API v2 integration:
// https://docs.pagerduty.com/developer/send-alert-event
var PagerDuty = Type{
	ID:          "pagerduty",
	DisplayName: "PagerDuty",
	Incidents:   true,
	Fields: []Field{
		{Name: "routingKey", Label: "Integration key", Required: true, Secret: true,
			Help: "From an Events API v2 integration on the PagerDuty service.",
			Validate: func(v string) error {
				if !regexp.MustCompile(`^[A-Za-z0-9]{32}$`).MatchString(v) {
					return errors.New("must be 32 letters and digits")
				}
				return nil
			}},
		{Name: "region", Label: "Service region", Default: "us", Help: "EU accounts have eu in their PagerDuty address.",
			Options: []Option{{"us", "US"}, {"eu", "EU"}}},
	},
	New: func(c Config, s Secrets, d Deps) (Sender, error) {
		return &pagerDuty{address: pagerDutyAddress[c["region"]], key: s["routingKey"], deps: d}, nil
	},
}

// https://docs.pagerduty.com/get-started/service-regions
var pagerDutyAddress = map[string]string{
	"us": "https://events.pagerduty.com/v2/enqueue",
	"eu": "https://events.eu.pagerduty.com/v2/enqueue",
}

var pagerDutySeverity = map[string]string{"critical": "critical", "high": "error", "medium": "warning", "low": "info", "unknown": "info"}

// pagerDutySummary is the longest summary PagerDuty accepts.
const pagerDutySummary = 1024

type pagerDuty struct {
	address string
	key     string
	deps    Deps
}

type pagerDutyEvent struct {
	RoutingKey string            `json:"routing_key"`
	Action     string            `json:"event_action"`
	DedupKey   string            `json:"dedup_key"`
	Payload    *pagerDutyPayload `json:"payload,omitempty"`
	Links      []pagerDutyLink   `json:"links,omitempty"`
}

type pagerDutyPayload struct {
	Summary       string            `json:"summary"`
	Source        string            `json:"source"`
	Severity      string            `json:"severity"`
	Timestamp     string            `json:"timestamp"`
	CustomDetails map[string]string `json:"custom_details,omitempty"`
}

type pagerDutyLink struct {
	Href string `json:"href"`
	Text string `json:"text"`
}

func (p *pagerDuty) Send(ctx context.Context, m Message) error {
	event := pagerDutyEvent{RoutingKey: p.key, Action: "resolve", DedupKey: m.IncidentKey}
	if m.Type == TypeEnded || m.Type == TypeManyEnded {
		return p.post(ctx, event)
	}
	event.Action = "trigger"
	source := "openvox-console"
	if u, err := url.Parse(p.deps.ConsoleURL); err == nil && u.Hostname() != "" {
		source = u.Hostname()
	}
	event.Payload = &pagerDutyPayload{Summary: shorten(title(m), pagerDutySummary), Source: source, Severity: pagerDutySeverity[highest(m)],
		Timestamp: m.OccurredAt.UTC().Format(time.RFC3339), CustomDetails: map[string]string{}}
	for _, f := range facts(m) {
		event.Payload.CustomDetails[f.Label] = f.Value
	}
	if m.URL != "" {
		event.Links = []pagerDutyLink{{Href: m.URL, Text: "Open in OpenVox Console"}}
	}
	if err := p.post(ctx, event); err != nil {
		return err
	}
	if m.Type != TypeTest {
		return nil
	}
	return p.post(ctx, pagerDutyEvent{RoutingKey: p.key, Action: "resolve", DedupKey: m.IncidentKey})
}

func (p *pagerDuty) post(ctx context.Context, event pagerDutyEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return permanent("encode event: %w", err)
	}
	return post(ctx, p.deps.HTTPClient, p.address, nil, body)
}

// highest is the highest severity m is about.
func highest(m Message) string {
	if m.Alert != nil {
		return severities[rank(m.Alert.Severity)]
	}
	top := "unknown"
	if m.Summary != nil {
		for severity := range m.Summary.BySeverity {
			if rank(severity) > rank(top) {
				top = severity
			}
		}
	}
	return top
}
