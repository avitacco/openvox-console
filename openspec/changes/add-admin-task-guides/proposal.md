# Proposal

## Why

The site's guides explain the console feature by feature. A guide such as
"Classify nodes" or "Users, roles and tokens" covers everything about one
area, so an administrator who has one job to do - onboard a team, roll back
a deploy, respond to a CVE, upgrade the console - has to assemble the steps
from several guides, and learns the hard parts (which image tag to pull,
what to do when a deploy fails, how to tell nodes picked up new code) by
running into them. Administrators need pages written the way they work:
one job per page, start to finish, findable by what they are trying to do
and by where they are in the deployment's life.

## What Changes

- A new **Tasks** area on the site, beside the existing guides: one page
  per administrator task, each a complete, ordered procedure for that one
  job, ending in a check that it worked.
- Tasks are **grouped by task type** - Access, Code, Classification,
  Nodes, Jobs, Patching and security, Platform - and each carries a
  **Day 0, Day 1 or Day 2** tag:
  - **Day 0**: setting the console up after installation, before nodes or
    people depend on it.
  - **Day 1**: bringing nodes, code and teams on board.
  - **Day 2**: running it: routine change, troubleshooting, recovery and
    upgrades.
- The Tasks landing page lists tasks by group, and also by day, and each
  task page shows its day.
- The existing guides stay as the reference. A task links to the guide
  that explains the feature rather than repeating the explanation, and a
  guide lists the tasks that use it. Where an existing guide already is a
  single-task procedure (for example "Fail over to a standby database"),
  the Tasks area lists it under its group and day instead of a second copy
  being written.
- Guide front matter gains the keys tasks need: the day, an optional
  pointer to an existing guide for listed-only tasks, and the guides a
  task relies on. The build rejects a task with a missing or unknown day.
- Task pages ship in English first. Other locales show them with the
  site's existing English fallback and "not yet translated" notice, and
  the batch is translated once the wording settles.
- The initial task list (to be reviewed and trimmed before writing starts)
  is in design.md, decision 7.

## Capabilities

### New Capabilities

- `task-guides`: the site's administrator task pages - one task per page,
  grouped by task type, tagged by deployment day, linked to and from the
  reference guides, and held to the same accuracy checks as the guides.

### Modified Capabilities

None. The guides themselves are specified by `site-guides`, which is still
being added by the open `add-site-guides` change and is not yet a main
spec; this change adds requirements of its own instead of a delta to it.
`marketing-site` is unchanged: the site gains a section, not a new kind of
navigation.

## Impact

- `marketing/guides/`: front matter parsing gains `day`, `see` and
  `guides`; loading is generalised so a second tree (tasks) with its own
  fixed groups uses the same parser, partials, renderer and checks.
- `marketing/tasks/<group>/<slug>.md`: the task sources (new).
- `marketing/gen/` and `marketing/templates/`: task pages, the Tasks
  landing page (by group and by day), the day badge, the site navigation
  entry, and "Tasks that use this guide" on guide pages.
- `marketing/locales/`: new messages extracted into `site.pot`; locale
  files merged, translated later as one batch.
- `docs/`: rebuilt site.
- Guides updated: every guide that a task relies on gains the reverse
  links (generated, not hand-written). No guide's procedure changes.
- No console code, API or configuration changes. Where writing a task
  finds that the console cannot do something the task needs, the task is
  dropped or reduced, not written as though it works.
- Depends on `add-site-guides` for the guide machinery it reuses; it can
  proceed while that change's remaining review tasks are open.
