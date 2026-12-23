# Proposal

## Why

Matching its Puppet code does not show that a node is hardened. Regulated
users have to show results against a published benchmark, and today run a
separate tool for it. Puppet Enterprise sells this as an add-on.

## What Changes

- The node agent can run **OpenSCAP** on a Linux node against a profile from
  the SCAP content installed there, such as the CIS- and STIG-aligned profiles
  of the SCAP Security Guide.
- Profiles are **assigned to node groups** and scanned on an interval or on
  request.
- Results by rule, node and group, with severity, explanation and trend.
- **Exceptions**: accept a failing rule for a node or group, with a reason and
  an end date.
- Two new permissions; CSV export.
- **Not included:** fixing findings; installing OpenSCAP or its content (the
  guide shows how with Puppet); Windows and macOS; tailoring files; CIS's own
  CIS-CAT content; scans of agentless targets. Results are not a
  certification.

## Capabilities

### New Capabilities
- `benchmark-scans`: assignments, scanning, results, exceptions and access.

### Modified Capabilities

None.

## Impact

- `internal/nodeagent`: `benchmark_scan`, `benchmark_status` and
  `benchmark_profiles`. Agents must be upgraded to scan.
- New `internal/benchmark`; a job kind on the existing batch runner;
  `internal/rbac`.
- One migration: assignments, results, rules, exceptions, the job kind.
- API: `/api/v1/compliance/benchmarks`.
- Guides: new `use/benchmark-scans.md`; `use/compliance.md`,
  `use/access.md`, `nodes/agent-upgrades.md`, `scale/run-modes.md`;
  `operations.md`.
- Shares the Compliance page with `add-policy-compliance`, which comes first.
