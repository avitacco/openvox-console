# benchmark-scans Specification

## Purpose

Checks Linux nodes against published security benchmarks using OpenSCAP, and
reports results, trends and accepted exceptions across the fleet.

## Requirements

### Requirement: Assigning profiles
The system SHALL let a caller with `compliance:manage` assign a benchmark
profile to a node group with an interval of 1 to 30 days, and SHALL scan the
nodes in it on that interval.

#### Scenario: A weekly benchmark
- **WHEN** a profile is assigned to "Web" every 7 days
- **THEN** each connected node in it is scanned about once a week

#### Scenario: Nodes without the profile
- **WHEN** a profile is chosen that only 12 of 20 nodes have
- **THEN** the form says so before it is saved

#### Scenario: Several instances
- **WHEN** several console instances run automatic scans
- **THEN** a node is scanned once per interval for each profile

### Requirement: Scanning on request
The system SHALL let a caller with `orchestrator:run` scan nodes in their
scope for a profile, as a job showing each node's progress and result.

#### Scenario: Scanning a group now
- **WHEN** an operator scans "Web"
- **THEN** a job starts, scanning a batch of nodes at a time

#### Scenario: An old agent
- **WHEN** a node's agent does not support scanning
- **THEN** that node fails with a reason saying to upgrade it

### Requirement: A scan does not change the node
The system SHALL only evaluate. It SHALL NOT apply fixes, download content or
run a profile the node does not list as installed.

#### Scenario: A failing rule that has a fix
- **WHEN** a rule with an automatic fix fails
- **THEN** it is reported and the node is left as it was

#### Scenario: An unlisted profile
- **WHEN** a node is asked for a profile it does not list
- **THEN** it refuses, and nothing is run

### Requirement: Results are honest about gaps
The system SHALL report each rule's outcome as the scanner gives it, and
compute the percentage from passes and failures only. Rules that errored or
were not checked SHALL be counted separately. A node that could not be scanned
SHALL be shown as not scanned, with the reason.

#### Scenario: Rules not checked
- **WHEN** a scan has 90 passes, 10 failures and 15 rules not checked
- **THEN** it shows 90 percent with 15 not checked

#### Scenario: No scanner installed
- **WHEN** a node lacks OpenSCAP
- **THEN** it is shown as not scanned because OpenSCAP is not installed, and
  is not counted as passing

#### Scenario: The scan is interrupted
- **WHEN** the agent restarts during a scan
- **THEN** the scan is failed and the previous results are kept, with their
  date

### Requirement: Reading results
The system SHALL show results by profile, group, node and rule, with each
rule's severity and explanation, the content version used, and a trend kept
for 13 months, to callers with `compliance:read` and limited to their scope.

#### Scenario: Who fails a rule
- **WHEN** a reader opens a rule
- **THEN** the nodes in their scope that fail it are listed

#### Scenario: Content was updated
- **WHEN** the benchmark content changed between two scans
- **THEN** the trend marks where

#### Scenario: Without the permission
- **WHEN** a caller holding only `nodes:read` asks for results
- **THEN** the request is refused

### Requirement: Exceptions
The system SHALL let a caller with `compliance:manage` accept a failing rule
for a node or group with a reason and an end date at most a year away. The
rule SHALL still show as failing, marked as excepted, and figures SHALL be
available with and without exceptions.

#### Scenario: An accepted risk
- **WHEN** a rule is excepted for "Legacy" until March
- **THEN** its nodes show it as failing with an exception and its reason

#### Scenario: An exception ends
- **WHEN** its end date passes
- **THEN** the rule counts as an ordinary failure again

#### Scenario: No end date
- **WHEN** an exception is saved without one
- **THEN** it is refused

### Requirement: Audit and export
The system SHALL audit assignments, exceptions and requested scans with who
made them, and SHALL export results as CSV, including exceptions and the
content version, limited to the caller's scope.

#### Scenario: Evidence for an auditor
- **WHEN** a reader exports a profile's results for "Web"
- **THEN** the file has a row per node and rule with outcome, severity,
  exception, scan time and content version
