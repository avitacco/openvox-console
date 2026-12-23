# change-previews Specification

## Purpose

Shows what a change to Puppet code would do to nodes before it reaches them,
by compiling and comparing their catalogs from two environments.

## Requirements

### Requirement: Starting a preview
The system SHALL let a caller with `code:preview` compare a candidate
environment with a base environment for nodes chosen as a list, a query or a
node group, limited to the caller's node scope. It SHALL offer a sample of one
node per distinct set of matching node groups.

#### Scenario: A branch against production
- **WHEN** a caller previews `feature_x` against `production` for "Web"
- **THEN** a preview starts covering the nodes in that group they may see

#### Scenario: An environment that is not deployed
- **WHEN** the candidate environment does not exist on the Puppet server
- **THEN** the request is refused, naming it

#### Scenario: Too many nodes
- **WHEN** a preview would cover more than 2,000 nodes and no sample is asked
  for
- **THEN** it is refused, suggesting the sample

### Requirement: A preview changes nothing
The system SHALL NOT contact any node for a preview, and SHALL NOT cause the
compiled catalogs or facts to be stored in openvoxdb.

#### Scenario: openvoxdb is unchanged
- **WHEN** a preview of a node completes
- **THEN** openvoxdb holds the same catalog and facts for it as before

### Requirement: Differences come from the code
The system SHALL compile both environments for each node with the same facts
and report resources added, removed and changed, with changed parameters, and
files served by Puppet whose contents differ. It SHALL mark parameters that
differ between two compiles of the same code as unstable.

#### Scenario: A changed parameter
- **WHEN** the candidate changes a service from running to stopped
- **THEN** the node shows that resource with the old and new value

#### Scenario: Only a file's contents changed
- **WHEN** the candidate changes a file in a module and no manifest
- **THEN** nodes managing that file from the module are shown as changed

#### Scenario: Identical code
- **WHEN** both environments hold the same code
- **THEN** every node that compiles is shown as unchanged

### Requirement: Compile failures are results
The system SHALL report a node that fails to compile in the candidate only,
separately from one that also fails in the base, with the server's message.

#### Scenario: The change breaks a node
- **WHEN** a node compiles in the base and not in the candidate
- **THEN** it is listed first, as broken by the change, with the error

#### Scenario: Already broken
- **WHEN** a node compiles in neither
- **THEN** it is listed as failing in both and not counted as broken by the
  change

### Requirement: Secrets are not shown
The system SHALL show only that a value changed, never the value, for
parameters marked sensitive or named like a secret, and SHALL NOT store or log
whole catalogs.

#### Scenario: A sensitive parameter
- **WHEN** a sensitive parameter differs
- **THEN** the result says it changed and holds neither value

### Requirement: Reading results
The system SHALL group nodes with identical differences, show progress while a
preview runs, limit what a reader sees to nodes in their scope, and keep
results for 30 days.

#### Scenario: Many nodes, one change
- **WHEN** 200 nodes have the same difference
- **THEN** it is shown once with the 200 nodes

#### Scenario: A pipeline waits for a result
- **WHEN** a service token with the permissions reads a finished preview
- **THEN** it gets the counts of broken, changed and unchanged nodes

#### Scenario: A limited reader
- **WHEN** a reader limited to "Web" opens a preview that covered the fleet
- **THEN** counts and differences cover only nodes in "Web"

### Requirement: Load on the Puppet server is bounded
The system SHALL limit how many catalogs it compiles at once, run one preview
at a time, and let a preview be cancelled.

#### Scenario: A second preview
- **WHEN** a preview is started while another is running
- **THEN** it waits, and says so

#### Scenario: Cancelling
- **WHEN** a running preview is cancelled
- **THEN** no further catalog is compiled and results so far are kept

### Requirement: Access to compile catalogs is opt-in
The system SHALL work without permission to compile catalogs on the Puppet
server, reporting previews as unavailable and what must be configured.

#### Scenario: The rule is missing
- **WHEN** the Puppet server refuses the console's request to compile
- **THEN** no preview starts and the page shows the rule to add
