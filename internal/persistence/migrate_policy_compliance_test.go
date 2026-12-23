package persistence

import "testing"

func TestMigrate_PolicyCompliance_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 46)
	migrateTo(t, dsn, 47)
	execSQL(t, dsn,
		`DO $$ BEGIN IF (SELECT limit_hours FROM policy_compliance_settings) <> 24 THEN RAISE EXCEPTION 'the limit is not a day'; END IF; END $$`,
		`CREATE TABLE policy_compliance_states_2026_01 PARTITION OF policy_compliance_states FOR VALUES FROM ('2026-01-01') TO ('2026-02-01')`,
		`INSERT INTO policy_compliance_days (day) VALUES ('2026-01-31')`,
		`INSERT INTO policy_compliance_states VALUES ('2026-01-31', 'n1', 'corrected')`)
	for name, bad := range map[string]string{
		"a second settings row":       `INSERT INTO policy_compliance_settings DEFAULT VALUES`,
		"a limit under an hour":       `UPDATE policy_compliance_settings SET limit_hours = 0`,
		"a limit over 30 days":        `UPDATE policy_compliance_settings SET limit_hours = 721`,
		"an unknown state":            `INSERT INTO policy_compliance_states VALUES ('2026-01-31', 'n2', 'fine')`,
		"two states for a node a day": `INSERT INTO policy_compliance_states VALUES ('2026-01-31', 'n1', 'failed')`,
		"the same day twice":          `INSERT INTO policy_compliance_days (day) VALUES ('2026-01-31')`,
		"a month with no partition":   `INSERT INTO policy_compliance_states VALUES ('2026-02-01', 'n1', 'failed')`,
	} {
		if err := tryExecSQL(dsn, bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	migrateTo(t, dsn, 46)
	for _, table := range []string{"policy_compliance_settings", "policy_compliance_days", "policy_compliance_states", "policy_compliance_states_2026_01"} {
		if tableExists(t, dsn, table) {
			t.Errorf("down left %s behind", table)
		}
	}
	migrateTo(t, dsn, 47)
}
