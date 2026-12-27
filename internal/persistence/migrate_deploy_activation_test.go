package persistence

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestMigrate_DeployActivationUpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	ctx := context.Background()

	migrateTo(t, dsn, 48)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `INSERT INTO deploys (ref, environment, status, started_at, triggered_by)
		VALUES ('production', 'production', 'succeeded', now(), 'someone')`); err != nil {
		t.Fatalf("insert a deploy from before the migration: %v", err)
	}

	assertUp := func(step string) {
		t.Helper()
		var deploys, unknown int
		if err := conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE activation IS NULL AND activation_detail IS NULL) FROM deploys`).
			Scan(&deploys, &unknown); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if deploys != 1 || unknown != 1 {
			t.Errorf("%s: %d deploys, %d of them unknown; want the one that existed, unknown", step, deploys, unknown)
		}
	}

	migrateTo(t, dsn, 49)
	assertUp("up")
	migrateTo(t, dsn, 48)
	if columnExists(t, dsn, "deploys", "activation") || columnExists(t, dsn, "deploys", "activation_detail") {
		t.Error("down: the columns are still there")
	}
	migrateTo(t, dsn, 49)
	assertUp("up again")
}
