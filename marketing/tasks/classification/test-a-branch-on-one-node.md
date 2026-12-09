---
title: Test a branch on one node
summary: Let one node run code from a feature branch, even though its node groups give it production, then put it back.
day: 1
order: 5
guides: classify, run-jobs, deploy-code
---

Once a node's groups set an environment, openvoxserver uses that one and
ignores the environment the node asks for. To try a branch on a real
node, put the node in a group that hands the choice back to the agent,
run it against the branch, and take it out again when you are done.

## Before you start

- `classifier:write`, and `orchestrator:run` to run Puppet from the
  console.
- The branch is deployed as an environment: it is listed on the **Code**
  page. See [Deploy code](../guides/deploy-code.html).
- The node's certname. On the node, `puppet config print certname`
  prints it.

## Create the group, once

1. Open **Groups** and create a group directly under **All Nodes**,
   named for what it is for, such as **Branch testing**.
2. Set its **Environment** to **Chosen by the agent**.
3. Give it no classes and no match rule. Save.

The group sits directly under **All Nodes** so that a node pinned to it is
always in it. Nodes stay in all their other groups and keep their
classes; only the environment changes.

> [!WARNING]
> Anyone with root on a node in this group can run any deployed
> environment on it. Keep it to the nodes you are testing on now.

## Pin the node and run the branch

1. Open the group, add the node's certname to **Pinned node certnames
   (JSON array)**, and save.
2. Run Puppet on the node against the branch, either way:
   - from the console: open the node, run Puppet, and set
     **Environment** to the branch's name, ticking **No-op** first if you
     want to see what it would change;
   - on the node: `puppet agent -t --environment=my_branch`.

A group below the one you pinned to, or an unrelated group with a higher
priority, that sets an environment still wins. If the node keeps running
`production`, see [If it goes wrong](#if-it-goes-wrong).

## Confirm it worked

- On the node, the run's first lines say
  `Using environment 'my_branch'`.
- From the console, the job's line for the node is not marked
  **Ran in production, not my_branch**.

## Put the node back

1. Remove the certname from the group's pins and save.
2. Run Puppet on the node once more without an environment. It runs in
   the environment its groups give it again.

If the node's `puppet.conf` names an environment, the node uses it while
it is in the group, even without `--environment`. Leave `puppet.conf`
alone and choose the environment per run instead.

## If it goes wrong

- **The node still runs `production`.** Another group the node is in
  sets an environment and wins: a group below **Branch testing**, or one
  with a higher priority. Open the node's groups and check which ones
  set an environment.
- **The run fails: environment not found.** The branch is not deployed.
  Check the **Code** page and deploy it.
- **The node is not in the group.** The pinned certname must match
  exactly, with the same case and no trailing dot.
