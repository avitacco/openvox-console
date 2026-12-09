---
title: Run a task across a group
summary: Run a Puppet task, such as restarting a service, on every node a group matches, and read each node's result.
day: 1
order: 2
guides: run-jobs, deploy-code
---

A Puppet task is a script shipped in a module, with metadata describing
its parameters. The console runs the tasks in your deployed code on any
connected node, so a one-off action, such as restarting a service on
every web server, is a few clicks rather than a loop over SSH.

## Before you start

- `orchestrator:run`, granted on a group holding the nodes, and a role
  that allows this task if your roles are limited to some tasks.
- The module containing the task is in the deployed code, for the
  environment you will take it from. For example, to restart services,
  add `puppetlabs/service` to the Puppetfile and deploy. See
  [Add or upgrade a module](add-or-upgrade-a-module.html).
- The nodes are connected.

## Start the task

1. Open **Groups** and the group, and choose **Run task** on its matching
   nodes.
2. Pick the **Environment** to take the task from, usually `production`.
3. Pick the **Task**, such as `service`. Its description and a field for
   each parameter appear. A field marked `*` is required.
4. Fill in the parameters, such as **action** `restart` and **name**
   `nginx`.
5. Optionally, set a **Timeout**. It is 30 minutes unless you say
   otherwise, and at most 55.
6. Choose **Run task**. The console checks the parameters against the
   task's metadata first, and marks any field it refuses, with why. No
   job starts until they are right.

The job opens, with a line for each node.

## Read the results

Each node's line opens to show what the task returned: its JSON, or its
text under `_output`. A line fails when the task exits with anything but
0, or reports an `_error`, whose message the line shows.

## Confirm it worked

- The job's status is succeeded, and each line shows the result you
  expect, such as the service's new status.
- Check one node directly, such as `systemctl status nginx` on it.
- **Activity** records the job's start and outcome, with who ran it.

## If it goes wrong

- **The task is not in the list.** It is not in the code deployed to that
  environment, or your role does not allow it. Check the Puppetfile and
  the deploy history, then the role's **Tasks it may run**.
- **A node fails with `Error: Unknown subcommand 'task'`.** Its agent is
  too old to run tasks. Run the node's install script again to upgrade
  it.
- **A node fails downloading the task's files.** The node fetches them
  from its own Puppet server with its own certificate. A node that finds
  its server through DNS SRV records needs
  `NODE_AGENT_PUPPET_SERVER=puppet.example.com:8140` in its agent's
  environment.
- **Some nodes time out.** The task outlasted its timeout and was
  stopped, with anything it started. Raise the timeout, up to 55 minutes,
  or run it on fewer nodes at once.
