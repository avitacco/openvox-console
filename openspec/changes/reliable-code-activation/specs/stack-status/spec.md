# Spec Delta

## ADDED Requirements

### Requirement: Puppet servers are reported as dependencies
The stack status SHALL report each Puppet server the console tells about
deploys, with its address and whether it is reachable. A reachable server
that does not let the console clear its environment cache SHALL be
reported as degraded, not healthy, with what is missing.

#### Scenario: A server that allows the console
- **WHEN** the status is requested and a server passed its last check
- **THEN** it is reported as healthy

#### Scenario: A server that refuses the console
- **WHEN** the status is requested and a server refused its last check
- **THEN** it is reported as degraded, saying that deployed code will not
  go live on it

#### Scenario: A server that cannot be reached
- **WHEN** the status is requested and a server did not answer its last
  check
- **THEN** it is reported as unreachable

#### Scenario: No Puppet server is configured
- **WHEN** no Puppet server is configured
- **THEN** it is reported as not configured, not as unhealthy
