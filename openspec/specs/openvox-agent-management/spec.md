# openvox-agent-management Specification

## Purpose

Moves a fleet from Puppet's `puppet-agent` to `openvox-agent` and keeps
`openvox-agent` at a version an administrator chooses, through
operator-started, batched runs the console tracks node by node.

## Requirements

### Requirement: Each node's Puppet agent package is known
The system SHALL record, per node, the Puppet agent package its node
agent last reported: `puppet-agent`, `openvox-agent`, or unknown, with
its version and release collection, and when it was reported. A node
whose agent cannot report it SHALL be recorded as unknown.

#### Scenario: A PE node after enrollment
- **WHEN** a connected node running `puppet-agent` 7.34.0 reports
- **THEN** the console records `puppet-agent`, version `7.34.0`,
  collection 7

#### Scenario: An old node agent
- **WHEN** a connected node's agent predates agent package reporting
- **THEN** the node is recorded as unknown, with a reason saying its
  agent client must be upgraded first

### Requirement: An administrator sets a target version
The system SHALL let a user with fleet-wide `nodes:manage` set the
target `openvox-agent` version: either an exact version, or the latest
available in a named collection. It SHALL refuse a version that is not
of the form `MAJOR.MINOR.PATCH` and a collection other than 7 or 8,
and SHALL record each change in the audit and activity logs.

#### Scenario: Setting an exact version
- **WHEN** an administrator sets the target to `8.24.1`
- **THEN** the setting is stored, audited, and the fleet status is
  assessed against it

#### Scenario: Setting latest in a collection
- **WHEN** an administrator sets the target to the latest in collection 8
- **THEN** an upgrade run installs whatever version the node's
  `openvox8` repository offers when the node is upgraded

#### Scenario: A scoped user
- **WHEN** a user whose `nodes:manage` is limited to some node groups
  tries to change the target
- **THEN** the change is refused

### Requirement: Fleet status against the target
The system SHALL show, for the nodes in the caller's scope, how many run
`puppet-agent`, how many run an `openvox-agent` other than the target,
how many match it, and how many are unknown, and SHALL list the nodes
in each state. With a "latest in collection" target, a node SHALL match
when it runs `openvox-agent` in that collection.

#### Scenario: A mixed fleet
- **WHEN** of four nodes one runs `puppet-agent`, one `openvox-agent`
  `8.20.0`, one `openvox-agent` `8.24.1` and one is unknown, and the
  target is `8.24.1`
- **THEN** the status shows one of each, and each count opens the list
  of its nodes

### Requirement: An agent upgrade run is started on chosen nodes
The system SHALL let a user with `nodes:manage` start an agent upgrade
run on nodes chosen as for a Puppet run (a list, a query or a node
group), within that user's node scope, to the current target. It SHALL
refuse, before creating a job, a run with no target set, and a run that
includes an agentless target or a node already in another agent upgrade
or patch run, naming the nodes.

#### Scenario: Starting a run on a group
- **WHEN** a user with `nodes:manage` starts an agent upgrade run on a
  node group
- **THEN** a job is created for the group's nodes in the user's scope,
  recording the target version it was started with

#### Scenario: A node outside the caller's scope
- **WHEN** a scoped user names a node outside their scope
- **THEN** the request is refused and no job is created

#### Scenario: No target set
- **WHEN** a user starts a run before any target version is set
- **THEN** the request is refused, saying a target must be set first

### Requirement: A node already at the target is left alone
The system SHALL record a node that already runs `openvox-agent` at the
target as unchanged without sending it anything, and SHALL NOT
downgrade a node running a later `openvox-agent` than an exact target,
recording it as skipped with the reason.

#### Scenario: Already current
- **WHEN** a run includes a node already on the target version
- **THEN** the node is recorded as unchanged and nothing is installed

#### Scenario: Ahead of the target
- **WHEN** a run with target `8.20.0` includes a node on `8.24.1`
- **THEN** the node is recorded as skipped, "newer than the target"

### Requirement: Agent upgrade runs proceed in batches
The system SHALL upgrade a batch of nodes at a time, starting the next
batch only when the previous one has finished, and SHALL start no
further batch once the number of failed nodes reaches the run's stop
threshold, recording each node not yet started as not started. A
threshold of zero SHALL mean never stop.

#### Scenario: Stopping on failures
- **WHEN** a run with batch size 5 and stop threshold 2 has two failed
  nodes in its first batch
- **THEN** no further batch starts and the remaining nodes are recorded
  as not started

### Requirement: A dry run changes nothing
The system SHALL support a dry run that reports, per node, which
package would be removed and which installed, at which version, and
whether the new package can be downloaded, and that removes, installs
and restarts nothing.

#### Scenario: Dry run on a PE node
- **WHEN** a dry run includes a node running `puppet-agent` 7.34.0 with
  target `8.24.1`
- **THEN** the node's result says `puppet-agent` 7.34.0 would be
  replaced by `openvox-agent` 8.24.1, a change of collection, and
  nothing on the node changes

### Requirement: A changed collection is called out
The system SHALL mark, in the run dialog's preview and on each node's
result, a node whose upgrade would move it to a different release
collection (for example 7 to 8), and SHALL require the user to confirm
it before the run starts.

#### Scenario: Confirming a major upgrade
- **WHEN** a user starts a run where some nodes would move from
  collection 7 to 8
- **THEN** the dialog names how many and asks for confirmation before
  the job is created

### Requirement: Success is verified on the node
The system SHALL count a node as upgraded only when, after the run, the
node reports `openvox-agent` at the target version (or in the target
collection), its Puppet certificate is still present, and `puppet
--version` succeeds. Otherwise the node SHALL be failed with the reason
and the package manager's output.

#### Scenario: A successful swap
- **WHEN** a node running `puppet-agent` completes its run
- **THEN** it reports `openvox-agent` at the target, its certificate is
  unchanged, and the node is recorded as upgraded

#### Scenario: The new package cannot be downloaded
- **WHEN** a node cannot download the target package
- **THEN** the node is failed before anything is removed, and still runs
  its previous package

### Requirement: Results and audit
The system SHALL record for each node its outcome, the package and
version before and after, the package manager's exit status and output,
and the reason for any failure, and SHALL write an audit and activity
entry when a run starts, naming the actor, the target, the target
version and the options, and when it ends.

#### Scenario: Reading a finished run
- **WHEN** a user opens a finished agent upgrade run
- **THEN** each node shows its outcome, before and after package and
  version, and its output

### Requirement: Console UI for agent versions
The console SHALL show the fleet status and target version on an
**Agent versions** view of the Nodes area, SHALL let a user with
`nodes:manage` start an agent upgrade run from it with a preview of the
nodes, batch size, stop threshold and dry run options, SHALL show each
node's Puppet agent package on its node page, and SHALL be translated
in every supported language.

#### Scenario: Starting from the view
- **WHEN** a user with `nodes:manage` chooses the nodes running
  `puppet-agent` and starts a run
- **THEN** the dialog previews those nodes and the options, and on
  confirmation opens the new job
