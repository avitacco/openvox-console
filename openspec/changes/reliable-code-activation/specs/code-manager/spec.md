# Spec Delta

## ADDED Requirements

### Requirement: A deploy reports whether its code is live
The system SHALL record for each successful deploy whether every Puppet
server it knows of was told to use the new code: live, not live, or
unknown. A deploy whose code is on disk SHALL keep the status succeeded
in every case. Deploys recorded before this, and deploys with no Puppet
server configured, SHALL be reported as unknown, never as live.

#### Scenario: Every server accepted
- **WHEN** a deploy completes and every Puppet server clears its cache
- **THEN** the deploy is reported as live

#### Scenario: A server refused
- **WHEN** a deploy completes and one Puppet server refuses
- **THEN** the deploy is reported as succeeded but not live, with that
  server and the reason

#### Scenario: Some servers could not be looked up
- **WHEN** the lookup of compile servers fails and the configured server
  accepts
- **THEN** the deploy is not reported as live, and the reason says the
  other servers are not known

#### Scenario: No Puppet server is configured
- **WHEN** a deploy completes with no Puppet server configured
- **THEN** its live state is unknown, with the setting that is missing

#### Scenario: A deploy from before this was recorded
- **WHEN** deploy history includes an older successful deploy
- **THEN** its live state is unknown

### Requirement: Code that is not live is unmistakable
The Code page SHALL show a deploy that is not live differently from one
that is, in the deploy history and on its repository, with the servers
and reasons, and SHALL NOT rely on color alone. The API SHALL report the
same, and SHALL allow deploys to be filtered by live state.

#### Scenario: Deploy history
- **WHEN** a user with `code:read` views a deploy that is not live
- **THEN** it reads "Deployed, not live" with each server that was not
  told and why

#### Scenario: Repositories
- **WHEN** a repository's latest successful deploy of an environment is
  not live
- **THEN** the repository shows it

#### Scenario: Starting a deploy that does not go live
- **WHEN** a user starts a deploy and it completes but is not live
- **THEN** the page says so at once, without the user opening the history

### Requirement: Making deployed code live can be retried
The system SHALL let a user with `code:deploy` ask the Puppet servers
again to use an environment's latest successful deploy, without fetching
or deploying code. The result SHALL replace that deploy's live state.

#### Scenario: Retrying after the server is fixed
- **WHEN** a user retries a deploy that is not live and every server now
  accepts
- **THEN** the deploy is reported as live, and nodes get its code without
  a new deploy or a restart

#### Scenario: Retrying while the cause remains
- **WHEN** a user retries and a server still refuses
- **THEN** the deploy stays not live, with the current reason

#### Scenario: A superseded deploy
- **WHEN** a retry names a deploy that is not its environment's latest
  successful one
- **THEN** the system refuses it and names the latest

#### Scenario: A deploy of the environment is running
- **WHEN** a retry is requested while that environment is being deployed
- **THEN** the system refuses it as already in progress

#### Scenario: Without permission
- **WHEN** a user with `code:read` but not `code:deploy` retries
- **THEN** the system rejects the request

#### Scenario: Retries are recorded
- **WHEN** a retry finishes, whatever its result
- **THEN** the activity and audit logs record who retried it and how it
  ended

### Requirement: Making code live announces the environment again
When a retry makes code live, the system SHALL publish the
deployment-ready event for that deploy again, so that anything read from
the server's old code is read afresh.

#### Scenario: Classes after a successful retry
- **WHEN** a retry makes live a deploy that added a class
- **THEN** the class picker offers it without waiting for its cache to
  expire
