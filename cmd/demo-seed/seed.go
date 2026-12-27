package main

import (
	"context"
	"fmt"
)

// stage is one step of the seed. Stages run in order; each is expected to
// converge rather than accumulate when run a second time (see the
// repeatability requirement in specs/demo-data-seeding).
type stage struct {
	name string
	run  func(context.Context, options) error
}

// seed runs every stage in order, reporting progress as it goes. A stage
// that fails stops the run: a half-seeded console produces screenshots
// that are wrong in ways nobody notices, which is worse than no
// screenshots at all.
func seed(ctx context.Context, opts options) error {
	stages := []stage{}
	if opts.reset {
		stages = append(stages, stage{name: "reset (remove previously seeded nodes)", run: resetFleet})
	}
	stages = append(stages,
		// Before the fleet: its reports name a server that does not exist
		// as the one that compiled them. A deploy also tells every server
		// found that way, so after the fleet none would go live.
		stage{name: "code deploys (real g10k runs against the fixture repos)", run: seedDeploys},
		stage{name: "fleet (facts, catalogs and reports into openvoxdb)", run: seedFleet},
		stage{name: "console records (groups, roles, users, service tokens)", run: seedConsole},
		stage{name: "job history (fabricated, via the orchestrator's own store)", run: seedJobs},
		stage{name: "vulnerability findings (via the engine's own apply path)", run: seedVulnerabilities},
		stage{name: "vulnerability alerts (written directly, so that nothing is sent)", run: seedAlerts},
		stage{name: "pending updates (via the patch inventory's own store)", run: seedPatches},
		stage{name: "compliance history (via the compliance store)", run: seedCompliance},
		stage{name: "Puppet agent packages (via the agent package store)", run: seedPuppetAgents},
		stage{name: "AI agent tokens and requests", run: seedAgentAccess},
	)

	for i, s := range stages {
		fmt.Printf("[%d/%d] %s\n", i+1, len(stages), s.name)
		if err := s.run(ctx, opts); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}

	fmt.Printf("Seeded %s\n", opts.consoleURL)
	return nil
}
