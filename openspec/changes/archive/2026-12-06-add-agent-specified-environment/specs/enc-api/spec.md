# Spec Delta

## ADDED Requirements

### Requirement: No environment for an agent-specified node
The system SHALL omit `environment` from the ENC endpoint's response,
and the bridge SHALL omit it from its YAML document, for a node whose
classification resolves its environment from `agent-specified`, so that
openvox-server uses the environment the agent requested. The value
`agent-specified` SHALL never be sent to openvox-server.

#### Scenario: The ENC response for an agent-specified node
- **WHEN** a client requests classification for a node whose winning
  environment is `agent-specified`
- **THEN** the response has the node's classes and parameters and no
  `environment` key

#### Scenario: A node runs the environment it asks for
- **WHEN** All Nodes sets `production`, a node is pinned to a group set
  to `agent-specified`, and the node runs
  `puppet agent -t --environment=feature_x`
- **THEN** openvox-server compiles the node's catalog from `feature_x`
  and the run's report records `feature_x`

#### Scenario: A console run's environment is honoured
- **WHEN** a console Puppet run asks a node in such a group for the
  environment `feature_x`
- **THEN** the node runs in `feature_x` and the job does not mark it as
  having run in a different environment from the one requested
