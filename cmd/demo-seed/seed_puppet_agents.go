package main

import (
	"context"
	"fmt"

	"github.com/voxpupuli/enterprise-console/internal/agentpackage"
	"github.com/voxpupuli/enterprise-console/internal/demodata"
	"github.com/voxpupuli/enterprise-console/internal/persistence"
)

// seedPuppetAgents records which Puppet agent package each demo node runs
// through agentpackage.Store.RecordReport - the call a node client's
// report goes through - and sets the target, so the Agent versions page
// has a fleet part-way through a migration to show.
func seedPuppetAgents(ctx context.Context, opts options) error {
	if opts.postgresDSN == "" {
		return fmt.Errorf("no console Postgres DSN: pass --postgres-dsn or set CONSOLE_POSTGRES_DSN (agent package reports are written through the console's own store)")
	}
	db, err := persistence.Connect(ctx, opts.postgresDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	store := agentpackage.NewStore(db.Pool)

	for _, r := range demodata.PuppetAgentReports {
		if err := store.RecordReport(ctx, agentpackage.Report{Certname: r.Certname, Package: r.Package, Version: r.Version, Collection: r.Collection}); err != nil {
			return fmt.Errorf("recording the agent package of %s: %w", r.Certname, err)
		}
	}
	if err := store.SetTarget(ctx, agentpackage.Target{Collection: demodata.PuppetAgentTarget, UpdatedBy: "o.operator"}); err != nil {
		return fmt.Errorf("setting the target version: %w", err)
	}
	fmt.Printf("    %d nodes reported, target collection %d\n", len(demodata.PuppetAgentReports), demodata.PuppetAgentTarget)
	return nil
}
