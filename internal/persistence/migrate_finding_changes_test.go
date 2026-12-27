package persistence

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestMigrate_FindingChangesUpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	ctx := context.Background()

	migrateTo(t, dsn, 49)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO vulnerability_providers (id, type, name, enabled, sync_interval_seconds) VALUES
		('00000000-0000-0000-0000-000000000001', 'osv', 'on', true, 3600),
		('00000000-0000-0000-0000-000000000002', 'osv', 'also on', true, 3600),
		('00000000-0000-0000-0000-000000000003', 'osv', 'off', false, 3600)`)
	exec(`INSERT INTO vulnerability_observations (provider_id, certname, vuln_id, record_id, fix_available, severity, observed_at) VALUES
		('00000000-0000-0000-0000-000000000001', 'n1', 'CVE-1', 'r', true, 'medium', now()),
		('00000000-0000-0000-0000-000000000002', 'n1', 'CVE-1', 'r', false, 'high', now()),
		('00000000-0000-0000-0000-000000000003', 'n1', 'CVE-1', 'r', false, 'critical', now())`)
	exec(`INSERT INTO vulnerability_findings (certname, vuln_id, status, close_reason, first_seen_at, last_seen_at, closed_at) VALUES
		('n1', 'CVE-1', 'open', NULL, now(), now(), NULL),
		('n1', 'CVE-2', 'closed', 'fixed', now(), now(), now())`)

	assertUp := func(step string) {
		t.Helper()
		var severity string
		var fix bool
		var events int
		if err := conn.QueryRow(ctx, `SELECT severity, fix_available, (SELECT count(*) FROM vulnerability_events)
			FROM vulnerability_findings WHERE vuln_id = 'CVE-1'`).Scan(&severity, &fix, &events); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if severity != "high" || !fix || events != 0 {
			t.Errorf("%s: open finding is %s, fix %v, %d events; want the highest of the enabled providers, a fix, and no events", step, severity, fix, events)
		}
	}

	migrateTo(t, dsn, 50)
	assertUp("up")
	exec(`UPDATE vulnerability_findings SET close_reason = 'not_assessed' WHERE vuln_id = 'CVE-2'`)
	migrateTo(t, dsn, 49)
	var reason string
	if err := conn.QueryRow(ctx, `SELECT close_reason FROM vulnerability_findings WHERE vuln_id = 'CVE-2'`).Scan(&reason); err != nil || reason != "fixed" {
		t.Errorf("down: close reason = %q, %v; want what the older version knows", reason, err)
	}
	if columnExists(t, dsn, "vulnerability_findings", "severity") {
		t.Error("down: the severity column is still there")
	}
	migrateTo(t, dsn, 50)
	assertUp("up again")
}
