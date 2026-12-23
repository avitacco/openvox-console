# policy-compliance Specification

## Purpose

Reports how much of the fleet matches its Puppet code, what drifted, and how
that changes over time, from the reports nodes already send.

## Requirements

### Requirement: Every node has one state
The system SHALL give each node the first of these that applies: not
reporting, failed, changes pending, drift corrected, compliant. A node SHALL
be not reporting when it has no report newer than a set limit, 24 hours unless
changed.

#### Scenario: Unchanged
- **WHEN** a node's last run an hour ago changed nothing
- **THEN** it is compliant

#### Scenario: New code was applied
- **WHEN** the last run applied an intended change and corrected nothing
- **THEN** the node is compliant

#### Scenario: Drift
- **WHEN** the last run put back a file edited by hand
- **THEN** the node is drift corrected

#### Scenario: A stale failure
- **WHEN** a node's last run failed three days ago
- **THEN** it is not reporting

#### Scenario: A no-op run with changes
- **WHEN** the last run was no-op and would have changed two resources
- **THEN** the node is changes pending

### Requirement: Compliance figures
The system SHALL show the number of nodes in each state and the percentage
that match their code, for the fleet or one node group, counting only nodes in
the caller's scope. Compliant and drift corrected nodes match. Nodes that no
group gives any class SHALL be flagged as unmanaged.

#### Scenario: Figures add up
- **WHEN** a caller opens the page
- **THEN** the states sum to the number of nodes they can see

#### Scenario: A limited caller
- **WHEN** a caller limited to "Web" opens the page
- **THEN** every figure covers only nodes in "Web"

#### Scenario: openvoxdb is unavailable
- **WHEN** openvoxdb cannot be read
- **THEN** the page says so and shows no figures

### Requirement: What drifted
The system SHALL list the resources most often corrected in the past seven
days, with the number of nodes and links to their reports.

#### Scenario: One file on many nodes
- **WHEN** the same file was corrected on 30 nodes this week
- **THEN** it is listed once with 30 nodes

### Requirement: Daily history
The system SHALL record each node's state once a day, keep it for 13 months,
and show the trend for the fleet or a node group. A day not recorded SHALL
appear as a gap.

#### Scenario: Several instances
- **WHEN** three console instances run at the time of the snapshot
- **THEN** one state is recorded per node for that day

#### Scenario: The console was down for a day
- **WHEN** no instance ran on a day
- **THEN** the trend shows a gap for it

#### Scenario: Newly installed
- **WHEN** the feature was installed today
- **THEN** the page says that history starts today

### Requirement: Export
The system SHALL export the current node states and the history as CSV, limited
to the caller's scope and with the page's filters applied.

#### Scenario: Exporting a group
- **WHEN** a caller exports with "Web" selected
- **THEN** the file holds one row per node in "Web" with its state, last
  report time and reason

#### Scenario: A value that looks like a formula
- **WHEN** a cell would begin with an equals sign
- **THEN** it is written so that a spreadsheet shows it as text
