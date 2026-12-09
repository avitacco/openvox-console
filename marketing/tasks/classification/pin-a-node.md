---
title: Add one node to a group by name
summary: Put a node into a group whatever its facts say, by pinning its certname, for a one-off server or a node that has not reported yet.
day: 1
order: 3
guides: classify, certificates
---

A group's rule picks nodes by their facts. Sometimes one node should be
in a group although its facts do not match: a one-off server, or a node
that has not run Puppet yet and so has no facts. Pinning a node's name
to the group puts it there regardless of the rule.

## Before you start

- `classifier:write`.
- The node's certname, exactly as it enrolls. It is usually the node's
  fully qualified name; on the node, `puppet config print certname`
  prints it.
- The group the node should join.

> [!NOTE]
> A pin overrides the group's rule, not its parent. A node pinned to a
> group is only in it if it is also in the group's parent. To pin into a
> group deeper in the tree, pin the node to each group above it as well,
> or pin it to a group directly under **All Nodes**.

## Pin the node

1. Open **Groups** and the group.
2. Open **Pinned node certnames (JSON array)**, under the match rule.
3. Add the certname to the list, in double quotes, separated from any
   others by a comma:

```json
["web-01.example.com", "build-07.example.com"]
```

4. Save.

## Confirm it worked

- The group's page lists the node among those it matches. If the node is
  pinned but not in the group's parent, the page lists the pin as having
  no effect.
- Ask enc-bridge for the node, on the openvoxserver host: the answer
  includes the group's classes. See
  [Classify a new kind of server](classify-a-new-kind-of-server.html)
  for the command.

## Let a team sign its own new node

A node waiting for its certificate has never run Puppet, so it has no
facts and matches no rule. A team whose role is limited to its own node
groups therefore cannot see the request, and cannot sign it. Pinning the
new node's certname to the team's group, which must sit directly under
**All Nodes**, makes the request visible to the team's
`nodes:certs:manage` holders. See
[Manage node certificates](../guides/certificates.html#letting-a-team-sign-its-own-nodes).

Once the node has run Puppet and its facts match the team's rule, you
can remove the pin.

## If it goes wrong

- **The pinned node is not in the group.** Check the certname is exact,
  with no trailing dot or different case, and that the node is in the
  group's parent.
- **The node is in the group, but has extra classes.** A pin adds a node
  to one group. The node is still in every other group whose rule it
  matches, and gets their classes too.
