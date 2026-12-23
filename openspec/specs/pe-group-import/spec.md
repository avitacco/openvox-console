# pe-group-import Specification

## Purpose

Brings a Puppet Enterprise installation's node groups into the console from an
exported file, showing beforehand whatever does not carry over exactly.

## Requirements

### Requirement: Previewing an import
The system SHALL accept a Puppet Enterprise node group export and return,
without changing anything, the groups it would create and a list of findings.
Each finding SHALL name the group and say whether it blocks the import.

#### Scenario: A valid export
- **WHEN** an export of 40 groups is previewed
- **THEN** the groups are shown in their hierarchy and none is created

#### Scenario: Not an export
- **WHEN** a file that is not a PE group export is previewed
- **THEN** it is refused, saying what was expected

#### Scenario: Values are not kept
- **WHEN** an export with a password in a class parameter is previewed
- **THEN** the value appears in no log, audit entry or stored record

### Requirement: Rules and pins carry over
The system SHALL convert each group's rule so that it matches the same nodes,
and SHALL turn clauses naming single nodes into pins. A rule it cannot convert
exactly SHALL block the import until the group is excluded or its rule
replaced.

#### Scenario: A nested rule with pins
- **WHEN** a group's rule is an "or" of a nested "and" and two node names
- **THEN** the group is created with the nested rule and two pins

#### Scenario: An unsupported pattern
- **WHEN** a rule uses a regular expression with a lookahead
- **THEN** the finding shows the pattern and the import is blocked until it is
  resolved

### Requirement: Contents carry over
The system SHALL import each group's classes and parameters, variables,
configuration data and position in the hierarchy, and its environment where it
differs from what the group would inherit.

#### Scenario: Configuration data
- **WHEN** a group sets configuration data for parameter `port` of class
  `nginx`
- **THEN** the created group has configuration data `nginx::port`

#### Scenario: Interpolated values
- **WHEN** a class parameter uses PE's interpolation syntax
- **THEN** a finding says the value will be sent as written

### Requirement: Differences in how conflicts are settled are reported
The system SHALL give imported groups unique priorities, with groups whose
environment overrides others ranked above the rest, and SHALL report unrelated
groups that set the same thing differently for a node both contain.

#### Scenario: Two groups disagree
- **WHEN** two unrelated groups set `ntp::servers` differently and both
  contain a known node
- **THEN** a finding names both groups, the parameter and which would win

### Requirement: Importing is all or nothing
The system SHALL create every previewed group or none. It SHALL refuse an
import when the console's groups have changed since the preview, or while a
blocking finding remains.

#### Scenario: A group is added in between
- **WHEN** another user creates a group after the preview
- **THEN** the import is refused, asking for a new preview

#### Scenario: A failure partway
- **WHEN** creating one of the groups fails
- **THEN** no group from the import exists

#### Scenario: A name in use
- **WHEN** an imported group has the name of an existing one
- **THEN** the import is blocked until it is renamed or excluded

### Requirement: Effect on existing nodes is shown
The preview SHALL list the known nodes whose classification would change, and
the import SHALL require that to be confirmed.

#### Scenario: Nodes would change
- **WHEN** imported groups would add classes to three known nodes
- **THEN** the preview names them with what changes

### Requirement: Who may import
The system SHALL allow an import only to callers holding `classifier:write`
without a node group limit, and SHALL record it in the activity and audit logs
with the number of groups and their names.

#### Scenario: A limited caller
- **WHEN** a caller limited to some node groups previews or runs an import
- **THEN** the request is refused

### Requirement: PE's own groups are left out by default
The system SHALL leave PE's infrastructure groups unselected in the preview,
saying why, and let the user include them.

#### Scenario: The default selection
- **WHEN** an export containing "PE Infrastructure" is previewed
- **THEN** that group and those beneath it are shown as not selected
