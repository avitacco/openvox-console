# Spec Delta

## ADDED Requirements

### Requirement: Scheduled patch runs
The system SHALL let a patch run be scheduled with the same options as one
started by hand, checked when saved and again when it fires.

#### Scenario: A weekly security patch run
- **WHEN** an operator schedules a security-only patch run on "Web" every week
- **THEN** each firing starts a patch run with those options on the nodes then
  in the group

#### Scenario: Invalid patch options
- **WHEN** a patch schedule is saved with a batch size of 0
- **THEN** it is refused, naming the batch size

### Requirement: A firing into a closed window is skipped
The system SHALL record a firing whose nodes are all closed, or that names a
closed node, as skipped with the window as the reason. Saving a schedule whose
coming starts fall in a closed window SHALL succeed with a warning.

#### Scenario: Due during a blackout
- **WHEN** a schedule on a group comes due while every node in it is in a
  blackout
- **THEN** no job starts and the firing is recorded as skipped, naming the
  blackout

#### Scenario: Saving a schedule that will be skipped
- **WHEN** a schedule is saved whose next start is outside its nodes' window
- **THEN** it is saved, and the response warns that it would be skipped

## MODIFIED Requirements

### Requirement: Saving a job to start later
The system SHALL let a caller with `orchestrator:run` save a schedule: a
name, an action (a Puppet run with its run options, a task with its
environment, parameters and timeout, a plan as a name and its list of
steps, or a patch run with its patch options), a target (a list of nodes, a query, or a node group), and when
to start. The caller SHALL become the schedule's owner.

#### Scenario: Scheduling a no-op run on a group
- **WHEN** an operator saves a schedule for a no-op run on the group
  "Web Servers" starting at 02:00 tomorrow
- **THEN** the schedule is stored with that operator as its owner, and
  its next start is 02:00 tomorrow

#### Scenario: Scheduling a task on a query
- **WHEN** an operator saves a schedule for the task `service` with its
  parameters, targeting a query
- **THEN** the schedule is stored with the task, the parameters and the
  query

#### Scenario: A caller without the run permission
- **WHEN** a caller holding `orchestrator:read` only tries to save a
  schedule
- **THEN** the request is rejected

#### Scenario: A plan
- **WHEN** an operator saves a schedule whose action is a plan of two
  steps
- **THEN** the schedule is stored with the plan's name and both steps,
  and when it comes due it starts a plan job with those steps

