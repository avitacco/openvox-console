package persistence

import "testing"

func TestMigrate_PuppetAgents_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 41)
	migrateTo(t, dsn, 42)

	execSQL(t, dsn,
		`INSERT INTO node_puppet_agents (certname, package, version, collection) VALUES ('web01', 'puppet-agent', '7.34.0', 7)`,
		`INSERT INTO node_puppet_agents (certname, reason) VALUES ('web02', 'agent client too old')`,
		`INSERT INTO puppet_agent_target (collection, version, updated_by) VALUES (8, '8.24.1', 'admin')`,
	)
	for _, bad := range []string{
		`INSERT INTO node_puppet_agents (certname, package) VALUES ('web03', 'pe-agent')`,
		`INSERT INTO puppet_agent_target (collection, updated_by) VALUES (8, 'admin')`, // a second row
		`UPDATE puppet_agent_target SET collection = 9`,
		`UPDATE puppet_agent_target SET version = '8.x'`,
		`UPDATE puppet_agent_target SET version = '7.37.2'`, // not in collection 8
	} {
		if err := tryExecSQL(dsn, bad); err == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
	execSQL(t, dsn, `UPDATE puppet_agent_target SET version = '', collection = 7`)

	migrateTo(t, dsn, 41)
	if err := tryExecSQL(dsn, `SELECT 1 FROM node_puppet_agents`); err == nil {
		t.Fatal("down kept node_puppet_agents")
	}
	migrateTo(t, dsn, 42)
}

func TestMigrate_PuppetAgentUpgradeJobs_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 42)
	if err := tryExecSQL(dsn, `INSERT INTO jobs (kind, status, triggered_by, started_at) VALUES ('puppet_agent_upgrade', 'running', 'a', now())`); err == nil {
		t.Fatal("a Puppet agent upgrade job was accepted before the migration")
	}
	migrateTo(t, dsn, 43)
	execSQL(t, dsn,
		`INSERT INTO jobs (kind, status, triggered_by, started_at, heartbeat_at) VALUES ('puppet_agent_upgrade', 'running', 'a', now(), now())`,
		`INSERT INTO jobs (kind, status, triggered_by, started_at, heartbeat_at) VALUES ('enroll', 'running', 'a', now(), now())`,
		`INSERT INTO job_targets (job_id, certname, status, batch) SELECT id, 'web01', 'pending', 1 FROM jobs WHERE kind = 'puppet_agent_upgrade'`,
		`INSERT INTO jobs (kind, status, triggered_by, started_at) VALUES ('patch', 'running', 'a', now())`,
		`INSERT INTO agent_requests (token_name, kind, summary, body, expires_at) VALUES ('bot', 'puppet_agent_upgrade', 's', '{}', now() + interval '1 hour')`,
		`INSERT INTO agent_requests (token_name, kind, summary, body, expires_at) VALUES ('bot', 'patch', 's', '{}', now() + interval '1 hour')`,
	)
	migrateTo(t, dsn, 42)
	execSQL(t, dsn, `DO $$ BEGIN
	   IF (SELECT count(*) FROM jobs) <> 1 OR (SELECT count(*) FROM job_targets) <> 0 OR (SELECT count(*) FROM agent_requests) <> 1 THEN RAISE EXCEPTION 'down kept or lost the wrong rows'; END IF;
	 END $$`)
	migrateTo(t, dsn, 43)
}
