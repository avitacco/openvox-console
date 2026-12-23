# Upgrading a database with flat groups (task 4.2)

2026-12-22, on throwaway databases. A console built from the last commit
(schema 43) ran against an empty database and an openvoxdb holding 60
generated nodes of four operating system families. Sixteen groups were
created through its API: every operator, both modes, a rule on a fact no
node has, a broken regular expression, an empty fact path, an unknown
operator, no rule, pins with and without a rule, and a nested group. Each
group's definition and `GET /api/v1/groups/{id}/nodes` were recorded, the
console was replaced by the new build (migrations 44 and 45), and the same
was recorded again.

Every group's `rule`, `ruleMatch`, priority, pins and set of nodes was the
same before and after. (openvoxdb returned the nodes in another order, so
the sets were compared.) The first attempt found one difference, since
fixed: a group with an empty fact path no longer returned the flat form.

# The allowlist (task 1.4)

The same openvoxdb ran with the allowlist from `docker-compose.yml`:

| Certificate | Store facts | Query |
| --- | --- | --- |
| a node's | 403 | 403 |
| openvoxserver's | 200 | 200 |
| the console's | 200 | 200 |

The console ran against it throughout the checks above. The `.ini` form in
the packages guide was checked the same way.

# The editor (task 3.1)

In Chromium, from the keyboard: add a condition and a block, move a
condition through every position with **Move up** and **Move down** (the
focus stays on the button, and the new place is announced), remove, preview
(10 of 60 nodes), switch to JSON and back, invalid JSON, a refusal from the
server shown on the condition it is about, save, and open again with the
same rule.
