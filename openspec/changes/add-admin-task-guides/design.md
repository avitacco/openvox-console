# Design

## Context

Guides are Markdown files under `marketing/guides/<section>/<slug>.md`,
loaded by `marketing/guides` (front matter limited to `title`, `summary`
and `order`; sections fixed in `guides.Sections`; an unknown directory is
an error) and rendered by `marketing/gen` into `guides/<slug>.html` in every
locale. That pipeline already provides what tasks need: partials, tabs,
callouts, screenshots, the settings and link checks, message extraction,
and per-passage English fallback with the "Not fully translated yet"
notice (`data-partial-notice`). See proposal.md for why tasks are needed
and specs/task-guides/spec.md for what they must do.

## Goals / Non-Goals

**Goals:**
- Tasks reuse the guide pipeline end to end; a task is a guide with more
  metadata, in a second tree, not a second documentation system.
- Group, day and cross-links are data in front matter, checked by the
  build, so the landing page, badges and reverse links are generated.

**Non-Goals:**
- Rewriting or restructuring the existing guides. They gain generated
  "Tasks that use this guide" links and nothing else.
- Translating tasks in this change beyond extraction and merge (see
  decision 6).
- Console behavior changes. A task the console cannot fully support is
  cut or reduced (spec: "Tasks are held to the guides' checks").
- Search, filtering widgets or per-reader progress tracking.

## Decisions

### 1. A second tree, `marketing/tasks/<group>/<slug>.md`, loaded by the same package

`guides.Load` becomes a loader over a root and its fixed group list, and
is called twice: once for guides with `guides.Sections`, once for tasks
with a new `guides.TaskGroups`. Parsing, partials (`_partials/` shared
from the guides tree), rendering and every check are the same code.

*Alternative:* a `tasks` section inside the guides tree. Rejected: the
guide navigation lists every guide on every guide page, and forty-odd
tasks would bury the guides; tasks also need their own groups.

*Alternative:* a separate package. Rejected: it would duplicate the
parser, the checks and the translation extraction, which is where the
site's correctness lives.

### 2. Front matter: `day`, `see` and `guides`

- `day: 0|1|2` - required in the tasks tree, rejected in the guides tree.
- `see: <guide slug>` - marks a listed-only task (spec: "Existing
  single-task guides are listed, not copied"). Its body must be empty;
  the landing page links straight to the guide and no task page is
  generated for it.
- `guides: <slug>, <slug>` - the guides the task relies on, each checked
  to exist. The source of the reverse links on guide pages.

The parser stays strict: an unknown key, a `day` outside 0-2, a `see`
with a body, or an unknown guide slug fails the build naming the file.

*Alternative:* derive reverse links by scanning task bodies for links to
guides. Rejected: a passing mention would make a guide claim a task uses
it; an explicit list says so deliberately.

### 3. Pages and URLs

Tasks render to `tasks/<slug>.html`, the landing page to
`tasks/index.html`. Slugs are unique across both trees, so a link never
has to say which tree it means, and the existing link check covers
tasks unchanged.

### 4. Landing page: by group, with a by-day view

The landing page lists each group in order, each task with title,
summary and a day badge. Above the groups, three anchored lists (Day 0,
Day 1, Day 2) repeat the tasks across groups. Static HTML, no script, so
it works without JavaScript and passes the existing a11y audit. Within a
day, tasks keep their group order, then `order`.

*Alternative:* a client-side day filter. Rejected: more surface for a11y
and RTL review for what three static lists already give.

### 5. Task page template

`guide.html.tmpl` is reused with: a day badge (`vox-badge`) next to the
title; a sidenav listing the task's group (not every task); series
navigation within the group; and a "Background" block listing its
`guides`. Guide pages gain "Tasks that use this guide" when any task
lists them. The required page structure (achieves / before you start /
steps / confirm / if it goes wrong) is a writing convention enforced at
review, not parsed: headings vary in wording by task, and translations
would make a heading check fragile.

### 6. English first, using the existing fallback

Task messages are extracted into `site.pot` and merged into each locale
so translators see them, but left untranslated. Untranslated passages
already fall back to English with the partial notice. The build's
coverage line gains a separate tasks count, so guide coverage keeps
reading 100% and task coverage is visible. Translation is a later batch,
tracked as its own change once the wording has settled.

### 7. Initial task list (for review: trim before writing starts)

`listed` = shown in the Tasks area, linking to the existing guide named.
Everything else is a new page. A task whose writing shows the console
cannot do it is dropped and noted in tasks.md.

**Access**

| Day | Task | Notes |
|---|---|---|
| 0 | Set up roles for your teams | |
| 0 | Sign in with your identity provider and map its groups to roles | |
| 1 | Give a team access limited to its node groups | |
| 1 | Issue a service token for automation | |
| 2 | Offboard a person | disable account, revoke their tokens |
| 2 | Find who changed something | audit log |
| 2 | Rotate the token signing key | listed: `rotate-signing-key` |

**Code**

| Day | Task | Notes |
|---|---|---|
| 0 | Connect your control repository and deploy production | |
| 0 | Deploy automatically when you push | webhook |
| 1 | Add a second control repository | |
| 1 | Add or upgrade a module | Puppetfile change through to nodes |
| 2 | Roll back a bad deploy | |
| 2 | Fix a failed deploy | g10k errors, including bad Forge tarballs |
| 2 | Nodes are not getting new code | cache flush, `deploy.cache_flush_failed` |

**Classification**

| Day | Task | Notes |
|---|---|---|
| 0 | Lay out your node group tree | |
| 1 | Classify a new kind of server | group, rule, classes, parameters |
| 1 | Add one node to a group by name | pin |
| 2 | Try a change on a few nodes first | test environment group |
| 2 | Work out why a node has a class | |

**Nodes**

| Day | Task | Notes |
|---|---|---|
| 1 | Enroll a node | listed: `add` |
| 1 | Approve a waiting node | sign its certificate |
| 1 | Run tasks on a host without an agent | listed: `agentless` |
| 2 | Rebuild a node under the same name | clean, re-enroll |
| 2 | Revoke a compromised node | |
| 2 | Find and fix nodes that stopped reporting | |
| 2 | Bring node agents up to date | listed: `agent-upgrades` |
| 2 | Decommission a node | listed: `remove` |

**Jobs**

| Day | Task | Notes |
|---|---|---|
| 1 | Run Puppet in no-op first, then for real | |
| 1 | Run a task across a group | |
| 2 | Schedule a recurring maintenance run | |
| 2 | Find out why a run failed | job result to report |
| 2 | Let an AI agent request changes for approval | |

**Patching and security**

| Day | Task | Notes |
|---|---|---|
| 1 | Connect a vulnerability provider | |
| 2 | Patch a group in batches with reboots | |
| 2 | Respond to a new CVE | find affected nodes, patch, confirm |

**Platform**

| Day | Task | Notes |
|---|---|---|
| 0 | Check a new installation end to end | health, ENC, openvoxdb, CA |
| 0 | Back up the console | database, certificates, keys, secrets |
| 2 | Upgrade the console | image tag (no `v` prefix) or binary |
| 2 | Restore the console from backup | |
| 2 | Add a compile server | `CONSOLE_PUPPET_SERVER_ADDRESSES` |
| 2 | Add another console instance | listed: `cluster` |
| 2 | Renew the console's certificates | |
| 2 | Check the health of every instance | stack status |
| 2 | Fail over to a standby database | listed: `postgres-failover` |
| 2 | Upgrade Postgres | listed: `upgrade-postgres` |

45 tasks: 37 new pages, 8 listed.

## Risks / Trade-offs

- [A task drifts from the console as the console changes] → the same
  setting and link checks as guides; each task ends in a checkable
  outcome, so a walk-through shows drift; Day 0 and upgrade tasks are
  walked on a real stack before they are checked off.
- [Tasks repeat guide content and the two diverge] → tasks link to
  guides for explanation; shared procedure fragments go in
  `_partials/` and are included by both.
- [37 pages is a lot to keep true] → the list is trimmed before writing;
  tasks are written group by group, each group a reviewable unit.
- [English-only pages in other locales look unfinished] → the existing
  notice says so plainly; coverage is reported per locale until the
  translation batch lands.
- [A listed task points at a guide that covers more than the task] →
  only guides that already are one procedure are listed; the list above
  marks them explicitly.

## Migration Plan

Additive: new pages and links only. Rollback is removing the tasks tree
and the navigation entry; no existing URL changes.
