# Spec Delta

## ADDED Requirements

### Requirement: A group can leave the environment to the agent
The system SHALL accept `agent-specified` as a group's environment,
meaning that the nodes it applies to run in whichever environment the
agent asks for. It SHALL take part in the classification merge exactly
as a named environment does, and SHALL be shown on the group page as a
choice distinct from leaving the environment unset.

#### Scenario: Setting a group to agent-specified
- **WHEN** a user with `classifier:write` saves a group with the
  environment `agent-specified`
- **THEN** the group is stored with that environment and the groups
  list and API show `agent-specified`

#### Scenario: Offered on the group page
- **WHEN** a user opens the environment choice on the group page
- **THEN** it offers "Chosen by the agent" alongside "Not set", the
  server's environments and "Other...", and says that a node in the
  group runs whatever environment the node itself asks for

### Requirement: An agent-specified environment resolves to none
When the environment that wins a node's classification merge is
`agent-specified`, the system SHALL give that node's merged
classification no environment, and SHALL treat the node as having no
assigned environment wherever assigned environments are shown or
counted.

#### Scenario: A child hands the choice back to the agent
- **WHEN** All Nodes sets `production`, a child group set to
  `agent-specified` matches a node, and no other matching group sets an
  environment
- **THEN** the node's classification has no environment

#### Scenario: A descendant overrides agent-specified
- **WHEN** a group set to `agent-specified` has a matching child that
  sets `staging`
- **THEN** the node's classification environment is `staging`

#### Scenario: Priority decides between unrelated groups
- **WHEN** two matching groups that are not ancestor and descendant set
  `agent-specified` and `production`, and the `production` group ranks
  higher
- **THEN** the node's classification environment is `production`

#### Scenario: Counted as unassigned
- **WHEN** the code repository overview counts nodes by assigned
  environment and a node's environment resolves from `agent-specified`
- **THEN** the node is not counted against any environment, and no
  environment named `agent-specified` appears

#### Scenario: Other classification is unaffected
- **WHEN** a node's environment resolves from `agent-specified`
- **THEN** its classes, top-scope parameters and configuration data are
  merged exactly as they would be otherwise

## MODIFIED Requirements

### Requirement: Classes are chosen from the group's environment
The system SHALL let a user edit a group's classes by choosing classes
and their declared parameters from the code of the group's environment,
with value inputs suited to each parameter's type, while keeping the
underlying JSON viewable and editable. The environment used SHALL be
the group's own named environment, else its nearest ancestor's named
environment, else `production`; `agent-specified` SHALL count as not
naming one.

#### Scenario: Adding a class from the picker
- **WHEN** a user adds a class by choosing it from the list for the
  group's environment and saves
- **THEN** the group's classes include that class, exactly as if it had
  been entered as JSON

#### Scenario: Adding a declared parameter
- **WHEN** a user adds a parameter the class declares and enters a value
- **THEN** saving stores that parameter and value on the class, with a
  Boolean, Integer or Float parameter stored as that JSON type rather
  than as text

#### Scenario: A parameter left unset
- **WHEN** a user adds a class and sets none of its parameters
- **THEN** the class is saved with no parameters, so the code's own
  defaults and Hiera apply

#### Scenario: A group that inherits its environment
- **WHEN** a group sets no environment and its parent sets `staging`
- **THEN** the picker offers the classes of `staging`

#### Scenario: An agent-specified group under a named environment
- **WHEN** a group is set to `agent-specified` and its parent sets
  `staging`
- **THEN** the picker offers the classes of `staging`, and the group's
  classes are checked against `staging`

#### Scenario: Switching to the JSON view
- **WHEN** a user switches the classes editor to its JSON view
- **THEN** the current classes are shown as JSON, and an edit made there
  is reflected in the structured editor when switched back

#### Scenario: A class or parameter not in the list
- **WHEN** a user enters a class name or parameter name the environment
  does not define
- **THEN** the editor accepts it and flags it, rather than refusing it

#### Scenario: Discovery is unavailable
- **WHEN** the group page is opened while class discovery is unavailable
- **THEN** classes and parameters are entered by name, the page says
  that the list of classes is unavailable and why, and saving works

#### Scenario: Choosing the group's environment
- **WHEN** a user edits the group's environment field
- **THEN** the server's environments are offered, and a name not among
  them is still accepted

#### Scenario: Refreshing the list
- **WHEN** a user with `classifier:write` asks the editor to refresh
  classes
- **THEN** the list is read again from the server and the page shows
  when it was read
