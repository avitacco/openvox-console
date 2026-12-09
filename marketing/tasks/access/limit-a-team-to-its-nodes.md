---
title: Give a team access limited to its node groups
summary: Let a team see and act on its own servers and nothing else, through a node group, a role granted on it, and a user group holding that role.
day: 1
order: 3
guides: access, classify
---

A role's permissions apply to node groups. Granted on **All Nodes**, as
every new role is, it covers the whole fleet. Granted on one team's
group, it covers that team's servers, everywhere node data appears: the
node list, each node's facts and reports, jobs, packages and
vulnerabilities. This task sets that up for one team, so that when people
join or leave the team, you change one group.

## Before you start

- `rbac:admin` to create roles and user groups, and `classifier:write`
  to create the node group.
- The team's people have accounts, or sign in through your identity
  provider. See [Set up roles for your teams](set-up-roles.html).
- You know which servers are the team's, and a fact that tells them apart,
  such as a domain, a hostname pattern or a custom fact.

## Make a node group holding exactly the team's servers

1. Open **Groups** and create a group, such as **Web team**, with parent
   **All Nodes** and a priority no other group has.
2. Give it a rule matching the team's servers, such as fact
   `networking.domain`, operator `=`, value `web.example.com`.
3. Add no classes: this group exists to draw a boundary, not to
   configure anything. Save.
4. Check the node count on the **Groups** page is the number of servers
   you expect.

Classes for those servers can still come from any other group. A node can
be in several groups at once.

## Create the team's role

1. Open **Admin**, then **Roles**, and create a role, such as **Web team
   operator**, with the permissions the team needs: for example
   `nodes:read`, `classifier:read`, `orchestrator:read` and
   `orchestrator:run`.
2. In the role's **Node groups** column, choose **Change**, clear **All
   Nodes**, tick **Web team**, and choose **Save node groups**.

![](shot:role-editor)

To also limit which tasks the team may run, list them under **Tasks it
may run**, one pattern per line, such as `service` and `package::*`.

## Give the role to the team

1. Open **Admin**, then **User groups**, and create a group named after
   the team.
2. Under **Members**, choose **Change** and tick the team's people.
3. In the **Roles** column, tick **Web team operator**.

People whose roles come from your identity provider get the role there
instead: map the team's provider group to the role in
`CONSOLE_OIDC_ROLE_MAPPING`.

## Confirm it worked

Sign in as one of the team, or wait up to 15 minutes for their next
session refresh:

- The **Nodes** page says which groups they are seeing, and lists only
  the team's servers.
- Starting a Puppet run on a node outside the group is refused, naming
  the node.
- A server whose facts change so it no longer matches the rule
  disappears from their view within a minute.

## If it goes wrong

- **The team sees nothing.** The group matches no node, or the role is
  still granted on a group they have no nodes in. Check the group's node
  count, and the role's **Node groups** column.
- **The team still sees everything.** **All Nodes** is still ticked for
  the role, or the person holds another role granted on **All Nodes**,
  directly or through another user group. A person's access is all their
  roles combined.
- **A new server is missing until it has run Puppet.** A node that has
  never reported has no facts, so no rule can match it. Pin it to the
  group by name; see
  [Add one node to a group by name](pin-a-node.html).
