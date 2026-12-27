# Spec Delta

## Purpose

Defines the access the console needs on openvoxserver to make deployed
code live and read what it defines, how that access is granted and kept
narrow, and how a missing grant is found before it causes stale code.

## ADDED Requirements

### Requirement: The server image grants the console its access
The published openvoxserver image SHALL, on every start, let the
console's certificate clear the environment cache and read each
environment's classes. It SHALL need no configuration when that
certificate has the name the install guide gives it, and SHALL accept
another name as a setting.

#### Scenario: A stack installed by the guide
- **WHEN** the published images start with the default settings
- **THEN** the console's certificate can clear the environment cache and
  read classes, with no file added or mounted by the operator

#### Scenario: The certificate has another name
- **WHEN** the operator names a different console certificate
- **THEN** that certificate has the access and the default name does not

#### Scenario: An existing class discovery setting
- **WHEN** an install already names its certificate with
  `CLASS_DISCOVERY_CERTNAME` and nothing else
- **THEN** that certificate gets the same access

#### Scenario: A container is restarted or recreated
- **WHEN** the container starts again, with its old configuration or a
  new one
- **THEN** each console rule is present exactly once

### Requirement: Granted access is no wider than needed
The image SHALL grant this access to the console's certificate alone,
and SHALL NOT remove access the server's own rules give. Compiling
catalogs for previews SHALL stay off unless the operator turns it on.

#### Scenario: Another node's certificate
- **WHEN** a managed node's certificate asks to clear the environment
  cache
- **THEN** the server refuses it

#### Scenario: The server's own certificate
- **WHEN** a certificate the stock rules allow to clear the cache does so
- **THEN** it still succeeds

#### Scenario: Previews not turned on
- **WHEN** the image starts without the preview setting
- **THEN** the console's certificate cannot compile another node's
  catalog

#### Scenario: Previews turned off again
- **WHEN** the preview setting is removed and the container restarts
- **THEN** the rule it added is gone

### Requirement: Failing to grant access does not stop the server
If the image cannot apply the console's rules, it SHALL say so in its log
and SHALL still start, leaving the server's configuration as it was.

#### Scenario: The rules cannot be applied
- **WHEN** the authorization file cannot be read or written at start
- **THEN** the log names the file and the problem, the file is unchanged,
  and the server starts and serves nodes

### Requirement: The upstream server version is fixed per release
A published openvoxserver image SHALL be built on one named upstream
version recorded in the repository, so that building the same release
twice gives the same server version.

#### Scenario: Upstream publishes a new version
- **WHEN** upstream publishes a new version and the image is built again
  from the same commit
- **THEN** the image has the same server version as before

### Requirement: Access is checked before it is needed
The console SHALL check at startup, and at least hourly after, that each
Puppet server it would tell about a deploy lets it clear the environment
cache. The check SHALL NOT drop any environment's cached code and SHALL
NOT delay or prevent startup.

#### Scenario: A server refuses the console
- **WHEN** a Puppet server refuses the check
- **THEN** the console logs a warning naming the server and what to
  configure, before any deploy is run

#### Scenario: No Puppet server is configured
- **WHEN** code deployment is configured but no Puppet server is
- **THEN** the console logs that deployed code will not go live until the
  servers restart, naming the setting

#### Scenario: Access is restored
- **WHEN** the rule is added and the next check succeeds
- **THEN** the warning is no longer shown

#### Scenario: A server is down when the console starts
- **WHEN** a Puppet server cannot be reached
- **THEN** the console starts normally and reports it as unreachable, not
  as refusing access

### Requirement: Missing access is shown where code is deployed
The Code page SHALL warn users with `code:read` when the last check found
a Puppet server that would not make new code live, naming the server and
the fix.

#### Scenario: Opening the Code page with access missing
- **WHEN** a user with `code:read` opens the Code page and a server
  refused the last check
- **THEN** a warning names the server and links to the guide's fix

#### Scenario: Every server allows it
- **WHEN** every server passed the last check
- **THEN** no warning is shown

### Requirement: A release proves new code reaches a node
Images SHALL be published only after the images built from that commit
have deployed code, deployed a change to it, and had a node receive the
change with no restart, using a certificate issued as the install guide
issues it.

#### Scenario: Changed code reaches the node
- **WHEN** a second version is deployed to a server that has already
  compiled the first
- **THEN** the node's next catalog has the second version

#### Scenario: The server stops allowing the console
- **WHEN** a server version or image change makes the server refuse the
  console
- **THEN** the test fails and no image or release is published

#### Scenario: The test can detect stale code
- **WHEN** the test takes the console's access away and deploys again
- **THEN** it sees the node keep the old code and the deploy reported as
  not live
