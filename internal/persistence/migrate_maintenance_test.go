package persistence

import "testing"

func TestMigrate_MaintenanceWindows_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 43)
	patch := `INSERT INTO scheduled_jobs (name, kind, target, start_at, owner, owner_kind) VALUES ('p', 'patch', '{}', now(), 'a', 'user')`
	run := `INSERT INTO scheduled_jobs (name, kind, target, start_at, owner, owner_kind) VALUES ('r', 'run', '{}', now(), 'a', 'user')`
	if err := tryExecSQL(dsn, patch); err == nil {
		t.Fatal("a patch schedule was accepted before the migration")
	}
	migrateTo(t, dsn, 44)

	execSQL(t, dsn, patch, run,
		`INSERT INTO scheduled_job_firings (schedule_id, due_at, outcome) SELECT id, now(), 'skipped' FROM scheduled_jobs WHERE kind = 'patch'`,
		`INSERT INTO jobs (kind, status, triggered_by, started_at, left_out, override_reason) VALUES ('run', 'running', 'a', now(), '[]', 'why')`,
		`INSERT INTO node_groups (name, priority, parent_id) SELECT 'web', 5, id FROM node_groups WHERE is_root`,
		`INSERT INTO maintenance_windows (name, kind, time_zone, recurrence, weekdays, start_minute, duration_minutes, created_by, updated_by)
		 VALUES ('w', 'maintenance', 'UTC', 'weekly', '{0}', 120, 240, 'a', 'a')`,
		`INSERT INTO maintenance_window_groups SELECT w.id, g.id FROM maintenance_windows w, node_groups g WHERE g.name = 'web'`,
	)
	for name, bad := range map[string]string{
		"a group with a window was deleted": `DELETE FROM node_groups WHERE name = 'web'`,
		"a weekly window without days":      `UPDATE maintenance_windows SET weekdays = '{}'`,
		"a monthly window without a week":   `UPDATE maintenance_windows SET recurrence = 'monthly'`,
		"a five minute window":              `UPDATE maintenance_windows SET duration_minutes = 5`,
	} {
		if err := tryExecSQL(dsn, bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	// Down removes patch schedules with their firings and keeps the rest.
	migrateTo(t, dsn, 43)
	execSQL(t, dsn, `DO $$ BEGIN
	   IF (SELECT count(*) FROM scheduled_jobs) <> 1 OR (SELECT count(*) FROM scheduled_job_firings) <> 0
	      OR (SELECT count(*) FROM jobs) <> 1 THEN RAISE EXCEPTION 'down kept or lost the wrong rows'; END IF;
	 END $$`)
	if tableExists(t, dsn, "maintenance_windows") || columnExists(t, dsn, "jobs", "left_out") {
		t.Error("down left the windows behind")
	}
	migrateTo(t, dsn, 44)
}
