package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/voxpupuli/enterprise-console/internal/demodata"
	"github.com/voxpupuli/enterprise-console/internal/persistence"
)

// seedAlerts adds an alert rule, its destinations and the alerts it has
// raised, as rows.
//
// It does not go through the alert store on purpose: that would queue
// messages, and the console would try to send them. Here every
// vulnerability the rule matches already has its alert, so the console
// finds nothing new to say. The destinations are made up, too, and have no
// credentials.
func seedAlerts(ctx context.Context, opts options) error {
	db, err := persistence.Connect(ctx, opts.postgresDSN)
	if err != nil {
		return err
	}
	defer db.Close()

	var raised int64
	err = pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
		// The rule goes first: a destination in use cannot be deleted.
		if _, err := tx.Exec(ctx, `DELETE FROM alerts WHERE rule_name = $1`, demodata.AlertRuleName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM alert_rules WHERE name = $1`, demodata.AlertRuleName); err != nil {
			return err
		}
		var rule string
		if err := tx.QueryRow(ctx, `
			INSERT INTO alert_rules (id, name, min_severity, require_fix, report_sync_failures, needs_baseline, created_at)
			VALUES (gen_random_uuid(), $1, 'high', true, false, false, $2) RETURNING id::text`,
			demodata.AlertRuleName, demodata.Instant).Scan(&rule); err != nil {
			return err
		}
		for _, d := range demodata.AlertDestinations {
			if _, err := tx.Exec(ctx, `DELETE FROM alert_destinations WHERE name = $1`, d.Name); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				WITH d AS (INSERT INTO alert_destinations (id, type, name, config, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4) RETURNING id)
				INSERT INTO alert_rule_destinations (rule_id, destination_id) SELECT $5::uuid, id FROM d`,
				d.Type, d.Name, d.Config, demodata.Instant, rule); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO alerts (id, rule_id, rule_name, kind, subject, subject_name, state, severity, fix_available, affected_nodes, told, started_at)
			SELECT gen_random_uuid(), $1::uuid, $2, 'vulnerability', vuln_id, vuln_id, 'active',
			       CASE WHEN bool_or(severity = 'critical') THEN 'critical' ELSE 'high' END, true, count(*),
			       (SELECT array_agg(destination_id) FROM alert_rule_destinations WHERE rule_id = $1::uuid), $3
			FROM vulnerability_findings
			WHERE status = 'open' AND fix_available AND severity IN ('critical', 'high')
			GROUP BY vuln_id`, rule, demodata.AlertRuleName, demodata.Instant)
		raised = tag.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("writing demo alerts: %w", err)
	}
	fmt.Printf("    %d alerts from one rule\n", raised)
	return nil
}
