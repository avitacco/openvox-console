package persistence

import "testing"

func TestMigrate_BenchmarkScans_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 47)
	if err := tryExecSQL(dsn, `INSERT INTO jobs (kind, status, triggered_by, started_at) VALUES ('benchmark', 'running', 'x', now())`); err == nil {
		t.Error("the benchmark kind was accepted before the migration")
	}
	migrateTo(t, dsn, 48)
	execSQL(t, dsn,
		`INSERT INTO jobs (id, kind, status, triggered_by, started_at) VALUES (900, 'benchmark', 'running', 'x', now()), (901, 'run', 'succeeded', 'x', now())`,
		`INSERT INTO job_targets (job_id, certname, status) VALUES (900, 'n1', 'running')`,
		`INSERT INTO node_groups (id, name, priority, parent_id) SELECT 900, 'bench', 900, id FROM node_groups WHERE is_root`,
		`INSERT INTO benchmark_assignments (group_id, profile, interval_days, created_by, updated_by) VALUES (900, 'p', 7, 'x', 'x')`,
		`INSERT INTO benchmark_exceptions (profile, rule, group_id, reason, expires_at, created_by) VALUES ('p', 'r', 900, 'why', now(), 'x')`,
		`INSERT INTO benchmark_exceptions (profile, rule, certname, reason, expires_at, created_by) VALUES ('p', 'r', 'n1', 'why', now(), 'x')`,
		`INSERT INTO benchmark_rule_sets (content_digest, profile) VALUES ('d', 'p')`,
		`INSERT INTO benchmark_rules (content_digest, profile, rule, title, severity) VALUES ('d', 'p', 'r', 'Rule', 'high')`)
	for name, bad := range map[string]string{
		"no interval":                  `UPDATE benchmark_assignments SET interval_days = 0`,
		"an interval over 30 days":     `UPDATE benchmark_assignments SET interval_days = 31`,
		"the same profile twice":       `INSERT INTO benchmark_assignments (group_id, profile, interval_days, created_by, updated_by) VALUES (900, 'p', 1, 'x', 'x')`,
		"an exception for both":        `UPDATE benchmark_exceptions SET certname = 'n1', group_id = 900`,
		"an exception for nothing":     `UPDATE benchmark_exceptions SET certname = NULL, group_id = NULL`,
		"an exception without reason":  `UPDATE benchmark_exceptions SET reason = ''`,
		"an exception without end":     `UPDATE benchmark_exceptions SET expires_at = NULL`,
		"an unknown severity":          `UPDATE benchmark_rules SET severity = 'dire'`,
		"rules of a content not known": `INSERT INTO benchmark_rules (content_digest, profile, rule, title, severity) VALUES ('e', 'p', 'r', 'Rule', 'high')`,
	} {
		if err := tryExecSQL(dsn, bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A deleted group takes its assignment and exceptions with it, and no
	// one else's.
	execSQL(t, dsn, `DELETE FROM node_groups WHERE id = 900`,
		`DO $$ BEGIN IF (SELECT count(*) FROM benchmark_assignments) <> 0 OR (SELECT count(*) FROM benchmark_exceptions) <> 1 THEN RAISE EXCEPTION 'the group left something, or took too much'; END IF; END $$`)

	migrateTo(t, dsn, 47)
	for _, table := range []string{"benchmark_assignments", "benchmark_nodes", "benchmark_rule_sets", "benchmark_rules", "benchmark_results", "benchmark_attempts", "benchmark_scans", "benchmark_exceptions"} {
		if tableExists(t, dsn, table) {
			t.Errorf("down left %s behind", table)
		}
	}
	execSQL(t, dsn, `DO $$ BEGIN IF (SELECT count(*) FROM jobs WHERE id IN (900, 901)) <> 1 THEN RAISE EXCEPTION 'down kept a scan or removed another job'; END IF; END $$`)
	migrateTo(t, dsn, 48)
}
