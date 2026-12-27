package demodata

// AlertRuleName is the demo rule for vulnerability alerts.
const AlertRuleName = "High, fix available"

// AlertDestination is somewhere the demo rule sends its messages.
type AlertDestination struct {
	Type   string
	Name   string
	Config map[string]string
}

// AlertDestinations are who the demo rule tells. None has a credential.
var AlertDestinations = []AlertDestination{
	{Type: "pagerduty", Name: "Platform on call", Config: map[string]string{"region": "us"}},
	{Type: "email", Name: "Security mailbox", Config: map[string]string{
		"host": "mail." + Domain, "port": "587", "security": "starttls",
		"from": "console@" + Domain, "to": "security@" + Domain,
		"schedule": "digest", "digestTime": "08:00", "timeZone": "UTC",
	}},
	{Type: "webhook", Name: "Ticket system", Config: map[string]string{"url": "https://tickets." + Domain + "/hooks/openvox"}},
}
