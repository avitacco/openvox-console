# Spec Delta

## ADDED Requirements

### Requirement: The install script can switch an enrolled node's server
The system SHALL accept an opt-in `switch_server` option on the install
script route. With it, the script SHALL point a node that already holds
a certificate at the node-facing Puppet server, replacing its `server`
and removing any `server_list`, and SHALL keep the certificate. Without
it, or with no node-facing address configured, the script SHALL leave
an enrolled node's server as it is.

#### Scenario: Switching a PE node
- **WHEN** the script is fetched with `switch_server` and run on a node
  holding a certificate and pointed at a PE server
- **THEN** the node's `server` becomes the node-facing address, its
  `server_list` is removed, and its certificate is unchanged

#### Scenario: Without the option
- **WHEN** the script is fetched without `switch_server` and run on an
  enrolled node
- **THEN** the node's Puppet server configuration is unchanged

#### Scenario: No node-facing address configured
- **WHEN** the script is fetched with `switch_server` and the console
  has no node-facing Puppet server address
- **THEN** the route refuses the request, saying the address must be
  configured first
