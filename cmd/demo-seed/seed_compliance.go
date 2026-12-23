package main

import (
	"context"
	"fmt"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/compliance"
	"github.com/voxpupuli/enterprise-console/internal/demodata"
	"github.com/voxpupuli/enterprise-console/internal/persistence"
)

// seedCompliance gives the demo nodes a compliance history. It is dated
// from now, like the patch scans, because the console draws it up to today
// and drops what is over 13 months old.
//
// The page's figures for this moment come from openvoxdb, where the demo
// fleet's reports are dated to the demo instant: once that is more than the
// reporting limit ago, every demo node counts as not reporting, and so do
// the days the demo console records itself from then on.
func seedCompliance(ctx context.Context, opts options) error {
	if opts.postgresDSN == "" {
		return fmt.Errorf("no console Postgres DSN: pass --postgres-dsn or set CONSOLE_POSTGRES_DSN (the history is written through the console's own store)")
	}
	db, err := persistence.Connect(ctx, opts.postgresDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	store := compliance.NewStore(db.Pool)

	now := time.Now()
	days := 0
	for ago := demodata.ComplianceDays - 1; ago >= 0; ago-- {
		if ago == demodata.ComplianceGap {
			continue
		}
		states := make(map[string]compliance.State, len(demodata.Fleet))
		for _, n := range demodata.Fleet {
			states[n.Certname] = compliance.State(demodata.ComplianceState(n, ago))
		}
		day := now.AddDate(0, 0, -ago)
		recorded, err := store.Record(ctx, day, states)
		if err != nil {
			return err
		}
		if !recorded {
			// The console recorded the day itself, or an earlier seed did.
			// Set the demo nodes, and leave any other node alone.
			for certname, state := range states {
				if _, err := db.Pool.Exec(ctx, `INSERT INTO policy_compliance_states (day, certname, state) VALUES (($1::timestamptz AT TIME ZONE 'UTC')::date, $2, $3)
					ON CONFLICT (day, certname) DO UPDATE SET state = EXCLUDED.state`, day, certname, string(state)); err != nil {
					return fmt.Errorf("setting %s on %s: %w", certname, day.Format(time.DateOnly), err)
				}
			}
		}
		days++
	}
	fmt.Printf("    %d days of compliance history\n", days)
	return nil
}
