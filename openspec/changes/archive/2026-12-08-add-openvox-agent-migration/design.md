# Design

## Context

Pieces this builds on (see proposal.md for why):

- **Install script** (`internal/agentdist/install_script.go`): adds the
  `openvox8-release` repository and installs `openvox-agent` only when
  no `puppet` binary exists; enrolls only when no certificate exists;
  installs `node-agent-client`. `node-agent-client`'s packages declare
  no dependency on any Puppet agent package, so removing `puppet-agent`
  does not remove it.
- **Client build identity and self-upgrade** (`agent-upgrade`,
  `internal/nodeagent/upgrade.go`): asked on connect, recorded per node.
- **Patch runs** (`patch-runs`, `internal/nodeagent/patchapply.go`): the
  pattern of "answer at once, then poll `*_status`", batches with a
  stop threshold, one package operation per node at a time, four-hour
  bound, results per node.
- **Agentless targets and tasks**: SSH with pinned host keys, sealed
  credentials, `sudo` run-as, bounded concurrency.
- **Certificates**: the user chose to keep the PE CA. With PE's CA
  directory copied to openvoxserver, a PE node's certificate is valid
  for both openvoxserver and the node transport (which trusts the CA
  openvoxserver uses), so nothing re-enrolls.

## Goals / Non-Goals

**Goals:**
- A node never ends up without a working Puppet agent *and* without its
  certificate because of something the console did.
- Reuse the patch-run machinery rather than build a third batch runner.

**Non-Goals:**
- Windows and macOS (MSI and pkg swaps differ; patching does not cover
  them either). The node agent reports their package as unknown.
- Automatic agent upgrades. Changing Puppet itself is always deliberate.
- Rolling a node back to `puppet-agent`. The PE repository is often
  unreachable after cutover; rollback is a manual procedure in the
  guide.
- Migrating PE data (groups, roles) or creating a new CA.

## Decisions

### 1. Package identity comes from the node agent, not facts

The client asks the package manager which package owns
`/opt/puppetlabs/bin/puppet` (`dpkg -S` / `rpm -qf`) and reports name,
version and collection (the version's major) with its build identity
and after each upgrade.

*Alternatives:* the `aio_agent_version` fact gives a version but not
the vendor, and lags until the next Puppet run; package inventory
depends on a per-node toggle. The node agent's answer is live and
exact.

### 2. One job kind, `puppet_agent_upgrade`, on the patch-run coordinator

The coordinator that batches patch runs is generalised over a small
interface (start request, status request, result decoder) and gains
`puppet_agent_upgrade` beside `patch`. A node in a patch run cannot be in an
agent upgrade run and vice versa: both are package-manager operations.
The node side adds `puppet_agent_upgrade` /
`puppet_agent_upgrade_status` actions
next to `patch_apply` / `patch_status`, sharing the busy lock.

*Alternative:* a Puppet task (e.g. the `puppet_agent` module's
`install` task). Rejected: it runs *inside* the agent it replaces,
needs the module in every environment, and cannot keep the certificate
safe if the package removal goes wrong.

### 3. Node-side sequence

1. Record the agent service's state and copy `ssldir` and
   `puppet.conf` to `/var/lib/node-agent-client/agent-upgrade/<time>/`.
2. Add the target collection's release repository (`openvoxN-release`,
   same URLs as the install script); disable the source repository of
   the current package (`puppet*-release`, or PE's `pe_repo` file) by
   renaming it with a `.disabled-by-openvox-console` suffix.
3. Download only (`apt-get install --download-only`,
   `dnf/yum install --downloadonly`) `openvox-agent[=version]`. On
   failure: restore the repository files, report failed, stop.
4. Install. `openvox-agent` declares that it replaces `puppet-agent`, so
   one install transaction swaps them; if the package manager refuses,
   remove `puppet-agent` and install `openvox-agent` in one
   transaction (`dnf swap`, or `apt-get install openvox-agent
   puppet-agent-`).
5. Restore any of the copied files that are missing or differ, restore
   the service's state, run `puppet --version`, report.

The copy is kept for seven days, then removed by the client.

### 4. Target version is one console-wide setting

Stored in a single-row table, read by the run at start and recorded on
the job, so changing the target never changes a running job. "Latest
in collection N" sends no version, so each node takes what its repo
offers; that is reported back and recorded.

### 5. Enrollment pushes the script over SSH, not `curl | sh`

The enroll job renders the same install script in process (with
`switch_server`) and streams it to `bash -s` over the SSH session, as
the target's run-as user (the script is bash, and must run as root).
Nobody downloads the script, so the host need not fetch it from the
console. It still installs `node-agent-client` from the console's
package repository, and afterwards reaches the node transport and the
Puppet server, as any node does. The certname is read first with
`puppet config print certname`, and read again after the script, which
may have installed the agent, so the job knows which node to wait for.

### 6. `switch_server` edits `puppet.conf` with Puppet's own tool

`puppet config set server <addr> --section main`, then
`puppet config delete server_list` in `main` and `agent`. A
`ca_server` pointing at PE is also deleted: with the CA copied,
openvoxserver is the CA.

### 7. Agentless targets are replaced, not linked

After enrollment the target's pins move to the certname and the target
is deleted. Keeping both would show the host twice and the agentless
spec refuses a target named like a node.

## Risks / Trade-offs

- **`openvox-agent` packaging may not declare Replaces/Obsoletes on
  every platform.** → Step 4's fallback; the first implementation task
  verifies the swap on Debian 12, Ubuntu 24.04, EL 8/9 and records the
  exact command per family.
- **Puppet 7 → 8 is a breaking upgrade for some code.** → Collection
  changes are flagged and need confirmation; the guide recommends
  swapping within collection 7 first, then upgrading 7 → 8 on a canary
  group.
- **PE's `pxp-agent` disappears with `puppet-agent`.** → Expected once
  the node is on this console; the guide's order (enroll and verify
  first, swap second) means PE orchestration is lost only after the
  console's works.
- **A node loses connection during the swap.** → The client keeps the
  run's state on disk and reports it on reconnect, as patch runs do; the
  four-hour bound fails a node that never comes back.
- **Copying the PE CA is a manual, sensitive step.** → The guide covers
  it with checks (`puppetserver ca list --all` on openvoxserver shows
  PE-signed certs) before any node is enrolled.

## Migration Plan

- Deploy: schema migrations add the new tables; no existing data
  changes. Clients pick up the new actions through their normal
  automatic upgrade; until then their nodes read as unknown.
- Rollback: the previous console ignores the new tables; any job in
  progress is lost, nodes finish their current operation and keep its
  result. Nodes already swapped stay on `openvox-agent`.

## Open Questions

- Whether to also offer the swap through the install script for nodes
  set up by hand (one flag, `replace_puppet_agent`). Small, but not
  needed for either step; can follow.

## Implementation Notes

### Package swap, verified by hand (task 1.1)

Disposable systemd hosts on the dev network, each enrolled against
openvoxserver with `puppet-agent` from Puppet's public repositories,
then swapped per decision 3 (release package for the target collection
added, the source `*-release` repository file renamed with
`.disabled-by-openvox-console`, download only, install):

| Host | From | To | One transaction | Service after |
|---|---|---|---|---|
| Debian 12 | puppet-agent 7.34.0 | openvox-agent 7.37.2 | yes | enabled, inactive (was enabled, inactive) |
| Debian 12 | puppet-agent 8.10.0 | openvox-agent 8.34.0 | yes | enabled, inactive |
| Debian 12 | puppet-agent 7.34.0 | openvox-agent 8.34.0 | yes | enabled, inactive |
| Debian 12 | puppet-agent 8.10.0, running | openvox-agent 8.34.0 | yes | enabled, **stopped** |
| Ubuntu 24.04 | puppet-agent 7.34.0 | openvox-agent 7.37.2 | yes | enabled, inactive |
| Ubuntu 24.04 | puppet-agent 8.10.0 | openvox-agent 8.34.0 | yes | enabled, inactive |
| AlmaLinux 8 | puppet-agent 7.34.0 | openvox-agent 7.37.2 | yes | **disabled**, inactive |
| AlmaLinux 8 | puppet-agent 8.10.0 | openvox-agent 8.34.0 | yes | **disabled**, inactive |
| Rocky 9 | puppet-agent 7.34.0 | openvox-agent 7.37.2 | yes | **disabled**, inactive |
| Rocky 9 | puppet-agent 8.10.0, running | openvox-agent 8.34.0 | yes | **disabled, stopped** |
| Rocky 9 | openvox-agent 7.37.2, running | openvox-agent 8.34.0 | yes (upgrade) | enabled, active |

On every host the certificate and `puppet.conf` were byte-identical
afterwards (a non-default `runinterval` survived), and `puppet agent -t`
against openvoxserver applied a catalog.

Not verified: an agent installed by Puppet Enterprise itself, since no PE
instance was available. PE's agent is the same `puppet-agent` package from
PE's own repository, so the swap is expected to behave as above, and the
migration guide tells operators to try a canary first. Accepted as a known
gap on 2026-12-08.

- **Commands.** apt: `apt-get install -y --download-only openvox-agent`,
  then `apt-get install -y openvox-agent` (apt removes `puppet-agent`
  itself; `openvox-agent` conflicts with and replaces it). dnf/yum:
  `dnf install -y --downloadonly openvox-agent`, then
  `dnf install -y openvox-agent`, which reports "replacing puppet-agent"
  and obsoletes it. Neither family needed the fallback in step 4; it
  stays as a guard.
- **Service state must be restored.** Removing `puppet-agent` stops a
  running agent service on both families, and on EL its removal
  scriptlet also disables it. Step 5's restore is required, not a
  precaution. An `openvox-agent` to `openvox-agent` upgrade keeps it.
- **Package identity after a swap.** On Debian, `puppet-agent` stays in
  dpkg's database in state `rc` (config files kept), so "is
  `puppet-agent` installed" must not be read from `dpkg-query -W`. The
  owner of `/opt/puppetlabs/bin/puppet` (`dpkg -S`, `rpm -qf`) is
  always the live package, as decision 1 says.
- **Not verified: a PE-installed agent.** No PE installation is
  available here. PE's agent is the same `puppet-agent` package from a
  `pe_repo` repository file, so the same commands apply once that file
  is disabled, but that is unconfirmed.

### Names

`agent_upgrade` is already the wire action for `node-agent-client`'s
own upgrade (`internal/nodeagent/upgrade.go`, `internal/agentupgrade`,
`POST /api/v1/nodes/{name}/agent-upgrade`). Every identifier for this
change therefore says `puppet_agent`: the wire actions
`puppet_agent_upgrade` / `puppet_agent_upgrade_status`, the job kind
`puppet_agent_upgrade`, and the agent API tools
`request_puppet_agent_upgrade` / `get_puppet_agent_versions`. The
request tool is named like the agent API's other change tools
(`request_patch_run`, `request_task`): it asks, and a person approves. The console
UI already calls `node-agent-client` "the client", so the user-facing
names in the specs ("agent upgrade run", **Agent versions**) stay.

### Agent API approvals

Agent tokens may carry only reading permissions and `orchestrator:run`
(`rbac.AgentPermissions`); `nodes:manage` stays a person's. So an agent
asks for an upgrade run with `orchestrator:run`, within that token's
node scope, and the person approving it must hold `nodes:manage` on
every node in the request, on top of the `orchestrator:run` every
approval already needs. The run starts with the token's scope, as every
approved request does.

### Busy check and job kinds

The cross-kind busy check names both kinds of run: a node in a patch run
is refused as "already being patched by another run", and a node in an
upgrade run as "already having the Puppet agent upgraded by another
run". Migration 43 adds `puppet_agent_upgrade` and `enroll` to the job
kinds, and `puppet_agent_upgrade` to the agent request kinds.

### Enroll jobs

- **Route and permissions.** `POST /api/v1/agentless/enrollments` is
  authorized with `nodes:manage`, which gives the request its node
  scope. The caller's `agentless:manage` scope is worked out from the
  same token, and a target outside either is refused.
- **Platform first.** Before anything runs as root, the job checks
  `uname -s` is Linux and that `apt-get`, `dnf` or `yum` is present.
- **No node-facing address.** Without one the job cannot render the
  `switch_server` script, so each target fails with the route's own
  refusal and is kept.
- **Waiting for the node.** The batch runner heartbeats a target while
  the script runs and while the job waits up to ten minutes for the
  certname to connect, so the reaper never mistakes a long install for
  a lost job.
- **Busy check.** An enroll job refuses targets already in a running
  enroll job. Patch and upgrade runs have a busy check of their own.
- **Replacement.** In one transaction the pins move to the certname, a
  pin already present is kept once, and the target row is deleted. The
  target's own login lives on that row and goes with it; a shared
  credential is a separate row and stays. The agentless name cache is
  dropped, and the change is audited (`agentless.target.enrolled`) and
  recorded as activity.
