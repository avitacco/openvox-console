---
title: Run Puppet in no-op first, then for real
summary: See exactly what a Puppet run would change on a group of nodes, check it, then apply it, instead of waiting for their next scheduled run.
day: 1
order: 1
guides: run-jobs
---

Nodes apply changes at their next scheduled run, unseen. When you have
just changed classification or code for a group of nodes, it is safer to
ask them what they would change first, read the answer, and only then
let them change it. A no-op run does the first half: each node compiles
and compares, reports every change it would make, and makes none.

## Before you start

- `orchestrator:run`, granted on a group holding the nodes.
- The nodes are connected: the **Nodes** page shows them connected.
- Their node agents are from this console version or later. An older
  agent refuses a run with options, and its line fails saying the client
  is too old. Nothing runs on it, so a no-op is never carried out for
  real.

## Run it in no-op

1. Open **Groups** and the group, and run Puppet on its matching nodes.
   For one node, use the node's page; for a hand-picked set, select them
   on the **Nodes** page.
2. In the dialog, tick **No-op**. Leave **Environment** empty, so each
   node uses the environment its groups give it.
3. Confirm. The job opens, with a line for each node.

## Read what it would change

When each node's line finishes, open **Output** under it. It lists every
resource Puppet would change and how, and says it changed nothing.

![](shot:job-result)

Look for:

- changes you did not expect, such as a service that would restart, or a
  file that would be replaced;
- nodes whose line failed: their catalog does not compile with the new
  classification or code, and a real run would fail the same way;
- nodes with nothing to change, when you expected changes. They may not
  be in the group you think.

## Run it for real

When the no-op shows only what you expect, run Puppet on the same group
again, without **No-op**. The job's lines then link to each node's
report, listing what changed.

To apply to a few nodes before the rest, run the real run on one or two
of them from their own pages first, then on the group.

## Confirm it worked

- The real run's job shows each node succeeded.
- Each node's report lists the changes the no-op predicted, and no
  others.
- A second no-op on the group shows nothing left to change.

## If it goes wrong

- **A node fails with "agent not connected".** It was not connected
  when the job started. Check its connectivity on the **Nodes** page, and
  run again when it is back.
- **A node's line says its client is too old.** Upgrade its node agent;
  see [Keep node agents current](../guides/agent-upgrades.html). A run
  with no options works on any version.
- **The real run changed something the no-op did not show.** Something
  changed between the two runs: new facts, a deploy, or another job.
  Compare the two jobs' times with **Deploy history** and the **Activity**
  page.
