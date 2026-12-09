# Design

## Context

A group's environment is a nullable `node_groups.environment` string.
`classifier.Tree.Classify` walks matching groups in merge order and
lets the last one that sets an environment win; the result's
`Environment` is a `*string`. Three things read it:

- `internal/encapi` returns it to the bridge, which omits a nil
  environment from its YAML (`omitempty`), so openvoxserver falls back
  to the agent's requested environment.
- `internal/groupnodes.AssignedEnvironments` feeds the code repository
  overview's "assigned" tally.
- Nothing else; the agent API reads groups, not merged results.

`EffectiveEnvironment` (own, else nearest ancestor's, else `production`)
chooses which environment a group's classes are listed and checked
against. Ancestor-override warnings (`warnings.go`) compare a group's
environment string with each ancestor's.

So "the agent chooses" already exists as the nil case. What is missing
is a way for a group to *produce* nil after an ancestor has set a value.

## Goals / Non-Goals

**Goals:**
- One stored value that wins or loses the merge like any environment
  and resolves to "no environment" in the merged result.
- No path by which `agent-specified` reaches openvoxserver.

**Non-Goals:**
- PE-style environment groups (a flag restricting which groups may set
  an environment). The child-wins tree already gives PE's layout.
- Exposing on the node page *why* a node has no environment.
- Restricting which environments an agent may request.

## Decisions

### 1. A reserved string, not a new column

Store `agent-specified` in the existing `environment` column.

- Puppet environment names match `^[A-Za-z0-9_]+$`
  (`orchestrator.environmentName`), so a hyphenated value can never be
  a real environment.
- It is PE's own spelling in its classifier API, so anyone scripting
  against groups, or importing PE groups later, uses the same value.
- No migration, and the merge code that already handles "a group sets
  an environment" needs no new branch for precedence.

*Alternative:* a boolean `agent_specified` column. Rejected: it creates
an invalid combination (flag set *and* a named environment), needs a
migration, and the merge would have to treat two fields as one value.

The value is a named constant in `internal/classifier`
(`AgentSpecified`), mirrored once in the frontend.

### 2. Translate at the end of `Tree.Classify`

After the merge, if `result.Environment` is `agent-specified`, set it to
nil. Every consumer of a merged classification (ENC, assigned
environments, anything added later) then gets the right answer without
knowing the value exists.

*Alternative:* translate in `encapi` only. Rejected: the assigned-tally
would then count a fake environment, and each future consumer would
need to remember.

### 3. Class lookup treats it as unset

`EffectiveEnvironment` skips `agent-specified` the same way it skips
`""`, so the group's classes are listed and checked against the nearest
ancestor's named environment, else `production`. The frontend's
`refreshClassEnvironment` does the same. A node in such a group may run
any environment, so no single one is right; the inherited one is the
best guess and matches what the node gets when the agent asks for
nothing different.

### 4. Override warnings unchanged

A child set to `agent-specified` under a higher-priority ancestor that
sets `production` differs from it, so it warns as any differing
environment does. That is accurate: the child is overriding its
ancestor. Under All Nodes (which ranks below everything) there is no
warning, which covers the common layout.

### 5. Group page wording

The dropdown option reads **Chosen by the agent**; choosing it shows a
note: "A node in this group runs whatever environment it asks for - its
`puppet.conf`, `--environment`, or a console run's Environment option."
Typing `agent-specified` under **Other...** is accepted and means the
same thing; the page then shows the dropdown option selected.

## Risks / Trade-offs

- **Anyone with root on such a node can run any deployed branch.** →
  Same as a node no group gives an environment today, and as PE. The
  note on the group page says so; the task page recommends pinning
  single nodes into such a group, not rules.
- **Rolling back to a console without this change** would send
  `agent-specified` to openvoxserver, which fails those nodes' runs
  (no such environment). → Migration plan: clear the value from groups
  before rolling back. A one-line SQL query is given in the plan below.
- **A group's class warnings may not match what a node actually runs.**
  → Already true of any group (another group can set a different
  environment); the guide says so.

## Migration Plan

- Deploy: no schema change; nothing changes until a user chooses the
  value.
- Rollback: first find affected groups with
  `SELECT name FROM node_groups WHERE environment = 'agent-specified';`
  and set them back to a named environment or "Not set".

## Implementation Notes

- **The dropdown mapping is its own module** (`frontend/src/environment-choice.js`),
  so it could be unit-tested; it renders nothing and is exempt from the
  i18n lint's "imports t/tn" rule like the other pure helpers.
- **Two pre-existing display bugs fixed on the way.** `.native-field`'s
  `display: flex` beat the `hidden` attribute, so the typed environment
  name field was always visible; `shell.css` now hides
  `.native-field[hidden]`. `vox-alert` ignores `hidden` too, so the
  agent-specified note is wrapped in a plain `div` that is hidden instead.
- **The job page's note** ("The environment is a request...") was updated
  alongside the run dialog's, so neither contradicts the new option.
- **End-to-end (task 5.1)**, on the dev stack with All Nodes set to
  `production` and a disposable node running `node-agent-client`: pinned
  into an agent-specified group, `puppet agent -t --environment=feature_x`
  and a console run with Environment `feature_x` both ran in `feature_x`,
  and openvoxdb recorded both reports there, with no mismatch on the job.
  Unpinned, a plain run returned to `production`, and a console run asking
  for `feature_x` ran in `production` and was marked as a mismatch. The
  demo data's rule-matched groups (priority 10-90, all `production`)
  outranked a priority-0 test group, as the precedence rules say; the
  test group needed a higher priority, which the guide and task page
  already warn about.
