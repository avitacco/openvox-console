# Proposal

## Why

Nothing in the console stops a job from changing a production node at noon.
Patch runs shipped without windows or schedules, so an operator has to be
present to patch at night. Puppet Enterprise customers expect both.

## What Changes

- **Windows** attached to node groups: a *maintenance window* says when nodes
  may be changed, a *blackout* says when they may not. Weekly, monthly
  ("second Tuesday") or one-off, in a named time zone.
- Every job that can change a node is held to them, whether started by hand,
  by a schedule or by an approved agent request. No-op runs and dry runs are
  always allowed.
- A new permission lets a person **override** a closed window with a reason,
  which is audited. Schedules and AI agents cannot override.
- A patch run stops starting batches when the window closes.
- **Patch runs can be scheduled**, like runs, tasks and plans.
- Pages to manage windows, and a node's next opening on its page.
- **Not included:** stopping work already running on a node; Puppet's own
  periodic runs, which the node starts itself; the console's node agent
  upgrades; starting a skipped schedule when the window next opens.

## Capabilities

### New Capabilities
- `maintenance-windows`: defining windows and blackouts, deciding whether a
  node is open, enforcement, override and audit.

### Modified Capabilities
- `scheduled-jobs`: a patch run can be scheduled; a firing into a closed
  window is skipped.
- `patch-runs`: a run stops starting batches when nodes' windows close.

## Impact

- New `internal/windows`; `internal/orchestrator` (`Starter`, patch
  coordinator, plan starts), `internal/codeplans`, `internal/scheduler`,
  `internal/agentrequests`, `internal/rbac` (two permissions).
- One migration: windows, their groups, the schedule kind, and what a job
  left out or overrode.
- API: `/api/v1/windows`; `overrideReason` on job starts.
- Guides: new `use/maintenance-windows.md`; updates to `use/patching.md`,
  `use/schedule-jobs.md`, `use/run-jobs.md`, `use/access.md`; `operations.md`.
- With no windows defined, nothing behaves differently.
