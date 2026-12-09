# agentless-enrollment Specification

## Purpose

Turns hosts the console reaches only over SSH - typically nodes still
managed by Puppet Enterprise - into nodes with this console's agent,
pointed at its Puppet server, without anyone logging in to each host.

## Requirements

### Requirement: An enroll job is started on agentless targets
The system SHALL let a user holding both `nodes:manage` and
`agentless:manage`, for targets in their scope, start an enroll job on
one or more agentless targets. It SHALL refuse a target whose host key
is not trusted and a target already in another enroll job, naming them,
before creating the job.

#### Scenario: Enrolling three targets
- **WHEN** a permitted user starts an enroll job on three targets with
  trusted host keys
- **THEN** a job is created with one entry per target

#### Scenario: A target with no trusted host key
- **WHEN** one of the chosen targets has a host key only proposed
- **THEN** the request is refused, naming the target

### Requirement: Enrolling runs the install script over SSH
For each target the system SHALL connect over SSH as the target's
configured login, become its run-as user, and run this console's
install script for the host's platform with the option to point an
already-enrolled node at this console's node-facing Puppet server,
recording the script's output and exit status. Credentials SHALL be
handled as for agentless tasks and SHALL NOT appear in the job.

#### Scenario: A PE node with a certificate from the copied CA
- **WHEN** a target is a PE node whose certificate was issued by the CA
  now used by openvoxserver
- **THEN** the script keeps the certificate, points the node at the
  console's Puppet server, and installs `node-agent-client`

#### Scenario: The script fails
- **WHEN** the install script exits non-zero
- **THEN** the target is failed with the script's output, and the
  target is kept unchanged

#### Scenario: An unsupported platform
- **WHEN** the target is not a Linux host the install script supports
- **THEN** the target is failed, saying its platform is not supported
  for enrolling, before the script is run

### Requirement: Enrollment completes when the node connects
The system SHALL read the node's certname over SSH before running the
script, and SHALL count a target enrolled only when a node with that
certname connects to the node transport within ten minutes of the
script finishing. A target whose node does not connect in time SHALL be
failed with that reason.

#### Scenario: The node connects
- **WHEN** the script succeeds and the node connects within ten minutes
- **THEN** the target is recorded as enrolled

#### Scenario: The node never connects
- **WHEN** the script succeeds but the node does not connect in time
- **THEN** the target is failed, saying the node did not connect, and
  the target is kept

### Requirement: An enrolled target is replaced by its node
When a target is enrolled, the system SHALL pin the node's certname in
every node group that pinned the target, and SHALL then remove the
agentless target and its own credential, keeping any shared credential.
It SHALL record both in the audit and activity logs.

#### Scenario: Pins carry over
- **WHEN** a target pinned in "Web Servers" is enrolled as
  `web01.example.com`
- **THEN** "Web Servers" pins `web01.example.com`, no longer pins the
  target, and the target no longer exists

### Requirement: Enroll jobs proceed in batches
The system SHALL enroll a batch of targets at a time with a stop
threshold, as agent upgrade runs do, and SHALL write an audit and
activity entry when a job starts and ends.

#### Scenario: Stopping on failures
- **WHEN** an enroll job with stop threshold 1 has a failed target in
  its first batch
- **THEN** no further batch starts and the rest are recorded as not
  started

### Requirement: Console UI for enrolling
The console SHALL offer **Enroll** on the agentless targets list for
chosen targets to a user with both permissions, SHALL show each
target's progress and output on the job, and SHALL be translated in
every supported language.

#### Scenario: Enrolling from the list
- **WHEN** a permitted user selects targets and chooses **Enroll**
- **THEN** a dialog shows the targets, the Puppet server they will be
  pointed at, and the batch options, and on confirmation opens the job
