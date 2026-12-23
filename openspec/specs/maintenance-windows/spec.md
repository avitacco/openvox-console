# maintenance-windows Specification

## Purpose

Lets operators say when the nodes of a node group may and may not be changed,
and holds every job that could change them to it.

## Requirements

### Requirement: Defining windows
The system SHALL let a caller with `windows:manage` create, change and delete
maintenance windows and blackouts. Each has a name, one or more node groups, a
time zone, a recurrence (weekly on chosen days, monthly on the nth or last
weekday, or once), a start time and a duration, and covers either every kind
of job or patch runs only.

#### Scenario: A weekly window
- **WHEN** a maintenance window is saved for "Databases", Sundays at 02:00
  for four hours in Europe/Berlin
- **THEN** it is listed with its next opening shown in that zone

#### Scenario: Patch Tuesday
- **WHEN** a window is saved for the second Tuesday of each month at 22:00
- **THEN** its next openings are the second Tuesdays of the coming months

#### Scenario: An unknown time zone
- **WHEN** a window is saved with a zone that does not exist
- **THEN** it is refused, naming the time zone field

#### Scenario: A manager limited to some node groups
- **WHEN** a caller limited to "Web" attaches a window to "Databases"
- **THEN** the request is refused

#### Scenario: Deleting a group that has a window
- **WHEN** a node group with a window attached is deleted
- **THEN** the request is refused, naming the window

### Requirement: Windows keep local time
The system SHALL compute each occurrence in the window's own time zone, so its
local start time does not move when clocks change.

#### Scenario: Clocks change
- **WHEN** a weekly 02:00 window in Europe/Berlin passes from winter to
  summer time
- **THEN** it still opens at 02:00 local time

#### Scenario: A start that does not exist
- **WHEN** an occurrence would start at a local time the clock change skips
- **THEN** it starts at the first valid moment after it

### Requirement: Whether a node is open
The system SHALL treat a node as closed while any blackout of a group it
belongs to is active. Otherwise it SHALL be open when no maintenance window
applies to it, or when it is inside one for every unrelated group that has
them. A group's own maintenance windows SHALL replace those of its ancestors.

#### Scenario: No windows
- **WHEN** a node belongs to no group with a window
- **THEN** it is open

#### Scenario: A blackout during a maintenance window
- **WHEN** a node is inside its maintenance window and a blackout is active
- **THEN** it is closed

#### Scenario: A child group is stricter
- **WHEN** All Nodes opens every night, its child "Databases" opens on
  Sundays only, and it is Monday night
- **THEN** a database node is closed

#### Scenario: Two unrelated groups
- **WHEN** a node is in "Web" and "Payments", both have maintenance windows,
  and only the one for "Web" is open
- **THEN** the node is closed

### Requirement: Jobs are held to windows
The system SHALL NOT start a Puppet run, task, plan, patch run or Puppet agent
upgrade on a closed node, whoever or whatever starts it, unless the window is
overridden. No-op runs, dry runs, scans, agentless enrolment and a new node's
first run SHALL NOT be held.

#### Scenario: A named node is closed
- **WHEN** a run names three nodes and one is closed
- **THEN** nothing starts, and the refusal names the node, the window and when
  it next opens

#### Scenario: A group target is partly closed
- **WHEN** a run targets a group in which 4 of 20 nodes are closed
- **THEN** it starts on 16 nodes and the job lists the 4 left out and why

#### Scenario: Every node of a group target is closed
- **WHEN** a run targets a group whose nodes are all closed
- **THEN** nothing starts and the refusal says so

#### Scenario: A no-op run in a blackout
- **WHEN** a no-op run is started during a blackout
- **THEN** it starts

#### Scenario: An approved agent request
- **WHEN** a person approves an agent's request while its node is closed
- **THEN** no job starts and the approval reports the closed window

#### Scenario: Windows cannot be evaluated
- **WHEN** windows exist and group membership cannot be read
- **THEN** the job is refused, saying windows could not be checked

### Requirement: A plan is judged when it starts
The system SHALL judge every step of a plan by the windows as they stood when
the plan started, so that a window closing does not stop a plan partway.

#### Scenario: The window closes during a plan
- **WHEN** a plan starts inside a window that closes before its third step
- **THEN** the third step still runs

#### Scenario: A later step reaches a node that was closed
- **WHEN** a code plan's second step resolves to a node that was closed when
  the plan started
- **THEN** the step is refused and the plan fails there, naming the node

### Requirement: Overriding a window
The system SHALL start a held job on closed nodes when the caller gives a
reason and holds `windows:override` for each of them. It SHALL record the
reason with the job and in the audit log. Schedules and agent tokens SHALL NOT
be able to override.

#### Scenario: An emergency fix
- **WHEN** a caller with the permission starts a patch run in a blackout,
  giving a reason
- **THEN** it starts, and the job and the audit entry show the reason

#### Scenario: No reason
- **WHEN** the same caller gives a blank reason
- **THEN** the request is refused

#### Scenario: No permission
- **WHEN** a caller without the permission gives a reason
- **THEN** the request is refused as forbidden

### Requirement: Console UI for windows
The console UI SHALL list windows and blackouts with their groups, state and
next occurrence, offer managers a form to change them, and show on a node's
page whether it is open, why, and when that next changes. It SHALL state that
Puppet's own periodic runs are not held.

#### Scenario: A node that never opens
- **WHEN** a node's groups have windows that do not overlap in the next year
- **THEN** its page and the windows list warn that it never opens

#### Scenario: Starting a job on a closed node
- **WHEN** a user who may override opens a run dialog for a closed node
- **THEN** the dialog shows the window and asks for a reason
