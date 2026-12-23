package persistence

import "testing"

func TestMigrate_ChangePreviews_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 45)
	migrateTo(t, dsn, 46)
	preview := func(status string) string {
		return `INSERT INTO change_previews (base, candidate, node_count, status, created_by) VALUES ('production', 'b', 1, '` + status + `', 'a')`
	}
	execSQL(t, dsn, preview("running"), preview("queued"), preview("queued"),
		`INSERT INTO change_preview_diffs (preview_id, digest, diff, resources) SELECT id, 'd', '{}', 1 FROM change_previews WHERE status = 'running'`,
		`INSERT INTO change_preview_nodes (preview_id, certname, outcome, digest) SELECT id, 'n1', 'changed', 'd' FROM change_previews WHERE status = 'running'`)
	for name, bad := range map[string]string{
		"a second running preview":           preview("running"),
		"an unknown status":                  preview("paused"),
		"an unknown outcome":                 `UPDATE change_preview_nodes SET outcome = 'fine'`,
		"a difference that is not there":     `UPDATE change_preview_nodes SET digest = 'other'`,
		"the same node twice in one preview": `INSERT INTO change_preview_nodes (preview_id, certname) SELECT preview_id, certname FROM change_preview_nodes`,
	} {
		if err := tryExecSQL(dsn, bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execSQL(t, dsn, `DELETE FROM change_previews`, `DO $$ BEGIN
		IF (SELECT count(*) FROM change_preview_nodes) + (SELECT count(*) FROM change_preview_diffs) <> 0
		THEN RAISE EXCEPTION 'results outlived their preview'; END IF; END $$`)

	migrateTo(t, dsn, 45)
	for _, table := range []string{"change_previews", "change_preview_diffs", "change_preview_nodes"} {
		if tableExists(t, dsn, table) {
			t.Errorf("down left %s behind", table)
		}
	}
	migrateTo(t, dsn, 46)
}
