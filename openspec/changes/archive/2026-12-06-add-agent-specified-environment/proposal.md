# Proposal

## Why

Once any group a node matches sets an environment - and All Nodes setting
`production` is the usual first step - openvoxserver forces that
environment on the node, so `puppet agent -t --environment=my_branch`
and the console's own **Run Puppet → Environment** option are silently
overridden. Testing a feature branch on a real node, the daily workflow
of anyone deploying branches through Code Manager, is therefore
impossible for classified nodes. Puppet Enterprise solves this with an
"agent-specified" environment group (its default "Development one-time
run exception"), and PE users migrating expect it. The run-options
change left exactly this as an open question
(`archive/2026-11-14-add-class-discovery-and-run-options/design.md`).

## What Changes

- A node group's environment can be set to the special value
  `agent-specified` (PE's own spelling), alongside "Not set", a named
  environment, or "Other...". It cannot clash with a real environment:
  Puppet environment names may not contain a hyphen.
- `agent-specified` takes part in the existing merge exactly like a
  named environment: a descendant wins over its ancestors, priority
  decides otherwise. When it wins, the node's classification carries
  **no** environment, so openvoxserver uses whatever the agent asked
  for (its `puppet.conf`, `--environment`, or a console run option).
- The ENC endpoint and bridge leave `environment` out for such a node,
  exactly as they already do for a node no group gives an environment.
- A group set to `agent-specified` looks its classes up in its nearest
  ancestor's named environment, else `production`, as an unset group
  does.
- Every place that shows or counts a node's *assigned* environment
  treats an agent-specified node as having none assigned (the code
  repository overview's "assigned" tally, for instance), rather than
  counting an environment called `agent-specified`.
- The group page's environment dropdown offers **Chosen by the agent**;
  the groups list and the API show `agent-specified`.
- Guides: **Classify nodes** gains a section on letting a node choose
  its environment; **Run jobs**' warning that the environment option is
  only a request points at it. A new task page walks through testing a
  branch on one node.

No breaking change: no stored group has this value today, and nothing
about an existing group's classification changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `classifier`: a group's environment may be `agent-specified`; how
  that value merges and what it resolves to; which environment such a
  group's classes are checked against.
- `enc-api`: the endpoint and bridge omit `environment` when a node's
  winning environment is `agent-specified`.

## Impact

- **Code:** `internal/classifier` (merge result, effective class
  environment, value validation), `internal/encapi` (response),
  `internal/groupnodes` (assigned environments for code usage),
  `frontend/src/group.js` and `groups.js` (dropdown option, list
  display), console locales (`frontend/locales/*.po`) for the new
  strings. `cmd/enc-bridge` needs no change: it already omits a nil
  environment.
- **API:** `environment` on a group accepts `"agent-specified"`. The
  agent API's `list_groups` description mentions it.
- **No schema change:** the value is stored in the existing
  `node_groups.environment` column.
- **Guides:** `marketing/guides/use/classify.md`,
  `marketing/guides/use/run-jobs.md`, a new task under
  `marketing/tasks/classification/`, and the site locales
  (`marketing/locales/*.po`) for the new and changed text.
- **Security:** a node in such a group runs whatever environment root
  on that node asks for. That is already true of a node no group gives
  an environment; the group page says so when the option is chosen.
