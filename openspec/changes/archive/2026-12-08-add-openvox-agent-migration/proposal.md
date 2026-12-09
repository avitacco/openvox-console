# Proposal

## Why

Every Puppet Enterprise shop that moves to OpenVox has to replace
`puppet-agent` with `openvox-agent` on every node, point every node at
the new server, and install this console's `node-agent-client` - and
afterwards keep `openvox-agent` itself up to date. Today the console
helps with none of it: the install script skips any node that already
has a `puppet` binary, leaves an enrolled node's server alone, and the
console's own upgrade machinery only covers `node-agent-client`. Doing
it by hand across hundreds of nodes is the most painful part of leaving
PE; making it a watched, batched job turns it into a reason to choose
this console.

## What Changes

The work comes in two steps, matching where a node starts.

**Step 1 - nodes already connected to the console** (running
`node-agent-client`, pointed at this console's openvoxserver):

- The node agent reports which Puppet agent package the node runs
  (`puppet-agent` or `openvox-agent`), its version and its release
  collection (7 or 8), alongside its build identity.
- An administrator sets a **target openvox-agent version**: a specific
  version (e.g. `8.24.1`) or "latest in collection 8". The console shows
  how many nodes run Puppet's `puppet-agent`, how many run an
  `openvox-agent` older than the target, and how many are current.
- A new **agent upgrade run** - started like a patch run, on a list,
  query or node group - replaces `puppet-agent` with `openvox-agent`,
  or upgrades `openvox-agent`, to the target version. It runs in
  batches with a stop threshold, supports a dry run, downloads the new
  package before removing anything, keeps the node's certificates and
  configuration, and counts a node done only when it reports the target
  package and version and `puppet` still works.
- Agent upgrades are always operator-started; nothing upgrades the
  Puppet agent automatically.

**Step 2 - nodes still on PE**, reached over SSH:

- A user registers PE nodes as agentless targets (as today) and runs an
  **enroll** job on them. Over SSH, as the configured `sudo` user, the
  job runs this console's install script with a new option that points
  an already-enrolled node at this console's openvoxserver. The node's
  existing certificate stays valid because the PE CA has been copied to
  openvoxserver.
- Once the node's `node-agent-client` connects, the job marks the
  target enrolled, moves its node-group pins to the node's certname,
  and removes the agentless target. Step 1 then swaps its package.

**Install script:** gains an opt-in `switch_server` parameter that sets
the node-facing Puppet server on a node that already holds a
certificate. Without it, the script behaves exactly as today.

**Out of scope:** Windows and macOS package swaps and upgrades (Linux
apt, dnf and yum only, as for patching); creating a new CA and
re-enrolling nodes; migrating PE's own data (node groups, RBAC); SLES.

## Capabilities

### New Capabilities

- `openvox-agent-management`: knowing each node's Puppet agent package
  and version, the target version setting, fleet status against it, and
  agent upgrade runs (batches, dry run, results, audit, UI).
- `agentless-enrollment`: turning an agentless target into a node with
  an agent over SSH, and retiring the target once the node connects.

### Modified Capabilities

- `node-agent`: reports the Puppet agent package identity, and carries
  out an agent package replacement or upgrade on request.
- `agent-distribution`: the install script can point an
  already-enrolled node at this console's Puppet server when asked.

## Impact

- **Code:** `internal/nodeagent` (agent package report, new
  `puppet_agent_upgrade`/`puppet_agent_upgrade_status` requests modelled on
  `patchapply.go`), a new `internal/agentpackage` package (target
  setting, fleet assessment, run coordinator reusing the patch-run
  batching), `internal/agentless` (enroll job), `internal/agentdist`
  (install script option), frontend pages (Agent versions view, run
  dialog, enroll action on agentless targets), console locales.
- **Schema:** new tables for the target version setting, per-node agent
  package reports, agent upgrade runs and per-node results, and enroll
  results; job kinds `puppet_agent_upgrade` and `enroll`.
- **Permissions:** starting an agent upgrade run or an enroll job takes
  `nodes:manage` (it installs software), within the caller's node
  scope; setting the target version takes `nodes:manage` fleet-wide;
  enroll also needs `agentless:manage` on the target.
- **Clients:** a node whose `node-agent-client` predates this change
  reports its agent package as unknown and is refused by an upgrade run
  with "agent client too old"; the existing client auto-upgrade fixes
  that by itself.
- **Guides:** a new `marketing/guides/nodes/migrate-from-pe.md` (copy
  the PE CA to openvoxserver, register nodes, enroll, swap packages,
  verify); `marketing/guides/nodes/agent-upgrades.md` gains the
  openvox-agent half and says which upgrade is which;
  `marketing/guides/use/agentless.md` gains enrolling;
  `marketing/guides/nodes/add.md` documents `switch_server`. New task
  pages under `marketing/tasks/` for moving nodes off PE and upgrading
  the agent. Site locales for all of it.
