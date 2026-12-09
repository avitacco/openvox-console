# Spec Delta

## ADDED Requirements

### Requirement: Reports its Puppet agent package
The node agent SHALL report, with its build identity and again after
each agent upgrade, which package provides the node's Puppet agent
(`puppet-agent` or `openvox-agent`), its version, and its release
collection, read from the node's package manager. When no package
provides it, it SHALL report the agent as not installed by a package.

#### Scenario: A node running openvox-agent
- **WHEN** the console asks a node running `openvox-agent` 8.24.1 for
  its identity
- **THEN** the answer includes `openvox-agent`, `8.24.1`, collection 8

### Requirement: Replaces or upgrades the Puppet agent on request
The node agent SHALL, on a Linux node using apt, dnf or yum, replace
`puppet-agent` with `openvox-agent` or upgrade `openvox-agent` to the
requested version or collection. It SHALL answer at once and report
progress when asked, as for a patch run, and SHALL refuse the request
while it is carrying out another.

#### Scenario: Replacing puppet-agent
- **WHEN** a node running `puppet-agent` is asked for `openvox-agent`
  8.24.1
- **THEN** it installs the `openvox8` release repository, disables the
  repository `puppet-agent` came from, installs `openvox-agent` 8.24.1
  in place of `puppet-agent`, and reports the result

#### Scenario: Another request in progress
- **WHEN** the node is running a task and receives an agent upgrade
  request
- **THEN** it refuses the request as busy

### Requirement: Nothing is removed before the new package is in hand
The node agent SHALL download the requested package and its
dependencies before removing or replacing anything, and SHALL fail the
request without changing the node when the download fails.

#### Scenario: Repository unreachable
- **WHEN** the `openvox8` repository cannot be reached
- **THEN** the request fails with the package manager's output and the
  node still runs its previous agent package

### Requirement: Certificates and configuration survive the upgrade
The node agent SHALL copy the Puppet SSL directory and `puppet.conf`
aside before changing packages, SHALL restore any that are missing or
changed afterwards, and SHALL leave the Puppet agent service in the
state (running or stopped, enabled or disabled) it was in before.

#### Scenario: A package removal deletes the SSL directory
- **WHEN** removing `puppet-agent` deletes the node's certificate
- **THEN** the node agent restores it from its copy and the request
  reports that it did

#### Scenario: Service state is kept
- **WHEN** the Puppet agent service was stopped and disabled before
  the upgrade
- **THEN** it is stopped and disabled afterwards

### Requirement: A dry run of an agent upgrade changes nothing
The node agent SHALL, for a dry run, report which package would be
removed and installed and whether the new one can be downloaded, and
SHALL change nothing on the node.

#### Scenario: Dry run
- **WHEN** the node is asked for a dry-run agent upgrade
- **THEN** it reports the planned change and the download check, and
  no package, repository or service changes
