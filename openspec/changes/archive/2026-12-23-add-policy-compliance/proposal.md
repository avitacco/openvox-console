# Proposal

## Why

The console shows each node's last run, but cannot answer the questions an
auditor or manager asks: how much of the fleet matches its Puppet code, which
nodes keep drifting, and whether that is better than last month.

## What Changes

- A **Compliance** page places every node in one state: compliant, drift
  corrected, changes pending, failed or not reporting.
- Figures by node group, with the resources that drifted most often.
- A **daily history**, kept for 13 months, from the day this is installed.
- CSV export of nodes and history.
- **Not included:** security benchmarks (see `add-benchmark-scans`); rebuilding
  history from old reports; emailed reports; judging a node by anything other
  than its Puppet runs.

## Capabilities

### New Capabilities
- `policy-compliance`: node states, figures, drift detail, history and export.

### Modified Capabilities

None.

## Impact

- New `internal/compliance`; `internal/openvoxdb` queries for no-op and
  corrective-change data; a daily task in `worker` and `all` modes.
- One migration: daily node states and one setting.
- API: `/api/v1/compliance/policy`.
- Guides: new `use/compliance.md`; `scale/run-modes.md`; `operations.md`.
- No new permission, and no change to the node agent.
