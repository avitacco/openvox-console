---
title: Upgrade the OpenVox agent
summary: See which Puppet agent package each node runs, set the version the fleet should run, and upgrade nodes to it in batches, replacing Puppet's puppet-agent with openvox-agent where needed.
order: 5
---

Every node runs a Puppet agent package: Puppet's own `puppet-agent`, as
Puppet Enterprise and Puppet's open source repositories install it, or
`openvox-agent`. The console shows which one each node runs, against a
version you choose for the whole fleet, and upgrades nodes to it in
batches, the way a patch run patches them.

An upgrade keeps everything that makes the node what it is: its
certificate and private key, `puppet.conf`, and whether the Puppet agent
service was running. Replacing `puppet-agent` with `openvox-agent` is an
upgrade like any other.

This is not the [node agent](agent-upgrades.html), the console's own
service on each node, which keeps itself current without you. Changing
Puppet itself is always something you start.

> [!NOTE]
> This covers Linux nodes that use `apt`, `dnf` or `yum`. A Windows or
> macOS node shows as **Unknown**. Leave it out of a run: it would fail
> there, saying why.

## See where the fleet stands

Open **Agent versions**. It needs `nodes:read`, and shows the nodes your
roles' node groups include.

- **Target version** is the `openvox-agent` the fleet should run: the
  newest in a release collection (7 or 8), or an exact version such as
  `8.24.1`.
- Each node is counted and listed in one of four states:
  - **Runs puppet-agent**: Puppet's package, which an upgrade replaces.
  - **Other openvox-agent**: `openvox-agent`, but not the target.
  - **At the target**: nothing to do.
  - **Unknown**: the node agent has not reported a package yet, or the
    node is not Linux.
- **Changes collection** marks a node an upgrade would move from
  collection 7 to 8. **Newer than the target** marks one already past an
  exact target, which an upgrade leaves alone: it never downgrades.

A node's own page shows the same line under its name, with **Upgrade
agent…** when you may upgrade it.

The node agent reports the package when it connects and after every
upgrade. A node whose node agent is older than this feature shows as
**Unknown** until its node agent has [upgraded itself](agent-upgrades.html).

## Set the target

With `nodes:manage`, choose the collection, and either leave the version
empty for the newest in it or enter one, then choose **Save**. The
target is one setting for the whole console. A run records the target it
started with, so changing it later does not change a run in progress.

Prefer an exact version once you have tested one: "newest" means
whatever the repository offers on the day each node upgrades.

## Upgrade nodes

1. On **Agent versions**, select the nodes, or filter the list to
   **Runs puppet-agent** and select all shown, then choose
   **Upgrade selected…**. For one node, choose **Upgrade agent…** on its
   page.
2. The dialog previews what the run will do: how many nodes will be
   upgraded, how many are already at the target or newer and left alone,
   how many have not reported a package (they are asked anyway, and fail
   if they cannot upgrade), and any node already busy in another patch or upgrade run, which
   stops the run from starting.
3. If any node would move to another collection, the dialog says so and
   asks you to confirm it. Puppet 8 is a major release: code written for
   Puppet 7 can need changes, so try it on a few nodes first.
4. Choose how many nodes to upgrade at a time and after how many failed
   nodes to stop, then **Upgrade**.

Starting a run needs `nodes:manage` on every node in it. The job page
follows it batch by batch.

### Try it first with a dry run

Tick **Dry run** to have each node download the new package and report
what it would remove and install, without changing anything: no
package, repository or service. The job shows the result per node as
**Would upgrade**, with the version it would install and whether the
download worked.

## What happens on a node

1. The node copies its Puppet SSL directory and `puppet.conf` to
   `/var/lib/node-agent-client/agent-upgrade/<time>/`, and notes whether
   the Puppet service was enabled and running.
2. It adds the target collection's `openvoxN-release` repository and
   disables the one the old package came from, by renaming its file with
   the suffix `.disabled-by-openvox-console`.
3. It downloads the package first. If that fails, it puts the
   repositories back and stops, with nothing else changed.
4. It installs `openvox-agent`, which replaces `puppet-agent` in the same
   package transaction.
5. It puts back any copied file that is missing or differs, restores the
   service's state, and checks that `puppet --version` runs and the
   certificate is still there.

The copy is kept for seven days, then removed.

## Read the results

The job page lists every node with its batch, the package it ran before
and runs after, and an outcome:

| Outcome | Meaning |
| --- | --- |
| **Upgraded** | The node runs the target, with its certificate in place. |
| **Would upgrade** | A dry run: what an upgrade would install. |
| **Unchanged** | Already at the target. Nothing was sent. |
| **Skipped** | Newer than an exact target: never downgraded. |
| **Failed** | See the error and **Details**, which hold the package manager's own output. |

**Details** also says whether the service was running before and after,
the version `puppet --version` reports, and any file put back from the
copy.

A node that fails keeps working on what it had whenever the failure came
before the install. A failure after it, such as a certificate missing
afterwards, is put right from the copy where it can be, and the job says
which files were restored.

## Ask for an upgrade from an AI agent

An [AI agent](agents.html) with `orchestrator:run` can ask for an upgrade
run with `request_puppet_agent_upgrade`. Like every agent request, it
waits on **Approvals**, and only someone with `nodes:manage` on every
node in it can approve it. `get_puppet_agent_versions` reads the same
view as the page.

## Not covered

Windows and macOS nodes, rolling a node back to `puppet-agent` (see
[Move nodes off Puppet Enterprise](migrate-from-pe.html) for the manual
steps), and upgrading Puppet on a schedule: changing Puppet is always
something somebody starts.
