package openvoxdb

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// corrected selects the events that put back something changed outside
// Puppet.
//
// openvoxdb has a corrective_change column, but the open source build
// discards the value the agent sends, so it is null whatever happened.
// The agent also ends the event's message with " (corrective)", which is
// kept, and which it never translates. A no-op run's message says it too,
// having corrected nothing, hence the status. See
// openspec/changes/*add-policy-compliance/evidence/openvoxdb-fields.md.
const corrected = `status = "success" and (corrective_change = true or message ~ " \\(corrective\\)$")`

// CorrectedNodes returns the nodes whose latest report corrected drift.
func (c *Client) CorrectedNodes(ctx context.Context) (map[string]bool, error) {
	return c.certnames(ctx, `events[certname] { latest_report? = true and `+corrected+` group by certname }`)
}

// NodesWithEvents returns the nodes for whose latest report openvoxdb
// holds a successful change. A node that changed something and is not
// among them has had its events dropped, which openvoxdb can do before it
// drops the report.
func (c *Client) NodesWithEvents(ctx context.Context) (map[string]bool, error) {
	return c.certnames(ctx, `events[certname] { latest_report? = true and status = "success" group by certname }`)
}

func (c *Client) certnames(ctx context.Context, pql string) (map[string]bool, error) {
	var rows []struct {
		Certname string `json:"certname"`
	}
	if err := c.query(ctx, pql, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.Certname] = true
	}
	return out, nil
}

// Correction is one resource put back on one node, however often.
type Correction struct {
	ResourceType  string    `json:"resource_type"`
	ResourceTitle string    `json:"resource_title"`
	Certname      string    `json:"certname"`
	Count         int       `json:"count"`
	Last          time.Time `json:"max"`
}

// Corrections returns every resource corrected on each node since since.
func (c *Client) Corrections(ctx context.Context, since time.Time) ([]Correction, error) {
	var rows []Correction
	pql := fmt.Sprintf(`events[resource_type, resource_title, certname, count(), max(timestamp)] { timestamp > %s and %s group by resource_type, resource_title, certname }`,
		pqlString(since.UTC().Format(time.RFC3339)), corrected)
	if err := c.query(ctx, pql, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// CorrectionReport is a report in which a resource was corrected.
type CorrectionReport struct {
	Certname string    `json:"certname"`
	Report   string    `json:"report"`
	At       time.Time `json:"max"`
}

// CorrectionReports returns the reports since since in which the resource
// was corrected on any of certnames.
func (c *Client) CorrectionReports(ctx context.Context, resourceType, resourceTitle string, since time.Time, certnames []string) ([]CorrectionReport, error) {
	if len(certnames) == 0 {
		return nil, nil
	}
	quoted := make([]string, len(certnames))
	for i, n := range certnames {
		quoted[i] = pqlString(n)
	}
	var rows []CorrectionReport
	pql := fmt.Sprintf(`events[certname, report, max(timestamp)] { resource_type = %s and resource_title = %s and timestamp > %s and certname in [%s] and %s group by certname, report }`,
		pqlString(resourceType), pqlString(resourceTitle), pqlString(since.UTC().Format(time.RFC3339)), strings.Join(quoted, ", "), corrected)
	if err := c.query(ctx, pql, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}
