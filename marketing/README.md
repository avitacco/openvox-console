# Marketing site

The public site describing what OpenVox Console does, built from the
console's own screenshots.

**It is built here and committed, not built in CI.** `make marketing`
regenerates `docs/`, you look at the result, and you push it. GitHub
Pages serves `docs/` straight from the branch, so what is published is
something a person has actually seen - not whatever a workflow made of
the last commit.

Nothing here is part of the console binary. The site is a sibling of
`frontend/`, not part of it, and neither this directory nor
`cmd/demo-seed` appears in any shipped artifact - there is a test that
asserts exactly that (`internal/demodata`'s `TestDemoDataIsNotShipped`).

## Layout

```
marketing/              the source
  build.sh              builds the site into ../docs
  gen/                  renders templates/ into HTML (build-time only)
  templates/            layout.html.tmpl, guide.html.tmpl + pages/*.tmpl
  guides/               the step-by-step guides, as Markdown (see "Guides")
  src/                  site.css, theme.js
  shots/                the screenshot manifest - what gets captured
  capture/              drives a headless browser to take the screenshots
  screenshots.sh        the full refresh: demo console, seed, capture

docs/                   the built site, committed, served by Pages
  index.html            generated - do not edit
  features/*.html       generated - do not edit
  guides/*.html         generated from marketing/guides - do not edit
  site.css, theme.js    copied from marketing/src
  vendor/               copied from the frontend's voxblocks
  assets/screenshots/   the PNGs - content, not build output
```

`docs/assets/screenshots` is the one thing under `docs/` that the build
does not generate. Capture writes the images straight there rather than
into `marketing/` to be copied at build time, so they are committed once
instead of twice - 2MB either way, but only one copy churning per
refresh. `build.sh` removes only what it generates, so a rebuild never
takes the screenshots with it.

## Building

```sh
make marketing          # everything: screenshots, then docs/
make marketing-serve    # look at it: http://localhost:8777/
git add docs && git commit && git push
```

`make marketing` is the whole refresh in one command
(`marketing/refresh.sh`). It starts whatever the screenshots need that is
not already running, captures every screenshot in every locale, rebuilds
`docs/`, and then puts everything back the way it found it - whether the
run succeeded or failed:

- containers it started are stopped and removed; services that were
  already running stay running, back on their normal configuration;
- what the run created is removed: the demo fleet in openvoxdb, the demo
  console's database and its deploy directory (`KEEP_DEMO=1` keeps them
  for a look);
- named volumes are **never** removed - they hold the development CA
  that `certs/` and `.env` were issued from.

It needs Docker running, and the development setup from the repository
README (`.env` and `certs/`). The one-time fixtures below are made
automatically the first time. A full run takes several minutes, most of
it the browser passes.

When you only changed text or a guide, rebuild from the committed
screenshots instead - seconds, and no containers:

```sh
make marketing-build
```

`voxblocks` comes from `frontend/node_modules`, not a second
`package.json`. The site advertises the console, so the two must render
with the same component versions; taking both from one lockfile makes
that structural rather than something to remember.

The build **fails** if a screenshot a page references is missing, or if a
page asks for a name the manifest does not declare. A forgotten capture
stops the build instead of publishing a broken image.

## Refreshing the screenshots

`make marketing` does this as part of every run. The steps it takes are
also targets of their own, for working on capture itself:

```sh
make screenshots-up         # openvoxdb retention off, headless browser up
make marketing-screenshots  # demo console + seed + capture
make screenshots-down       # back to normal
```

### Why it runs its own console

Screenshots must come from a console holding nothing but the demo fleet.
A development console accumulates job rows, deploys and user accounts
from test runs and daily work, and those outrank demo data in every
"newest first" list - a capture against one publishes somebody's leftover
test fixtures. `screenshots.sh` therefore creates its own database,
starts a console against it on its own port, seeds that, captures, and
stops it. Your own console is never touched and need not be running.

### Why openvoxdb's retention has to be turned off

The demo fleet is dated to a fixed instant in the past
(`internal/demodata.Instant`), so that "4 minutes ago" stays "4 minutes
ago" however long after seeding the capture runs. With
openvoxdb's stock 14d/7d retention, data that old is born expired - its
resource events are discarded at ingest (so report pages screenshot
empty) and the fleet is deactivated on the next GC pass (so it vanishes
from the console entirely). `docker-compose.screenshots.yml` sets those
TTLs aside for the duration of a capture.

Running plain `make up` afterwards restores them, and openvoxdb will
garbage-collect the demo fleet on its own schedule. Reseeding is part of
the refresh command, so this is not something to remember.

### One-time setup

`make marketing` makes the first two itself when they are missing:

- `make g10k-install` - the Code page needs real deploys to show.
- `make code-sources-fixture` - creates the two control repositories the
  seed deploys from.
- Settings → Pages → Source → "Deploy from a branch", branch `main`,
  folder `/docs`. Once, on the repository. Nothing publishes until that
  is set.

### What capture pins, and what it does not

Capture controls the things that belong to screenshotting rather than to
the product:

- the browser is a pinned container image, not whatever Chrome is
  installed locally;
- the page's clock is frozen to the demo instant, so relative and
  absolute times render the same words every run;
- animations, transitions and the caret are disabled before capture;
- capture waits on a content selector and on `document.fonts.ready`,
  never on a timer;
- the viewport is fixed per shot;
- every id, hash and timestamp the seed writes is derived, never random;
- every demo console instance runs under a made-up hostname (`console-1`,
  `worker-1`, ...) in a UTS namespace of its own, so the fleet status
  screenshot never shows the name of the machine that ran the capture.
  This needs unprivileged user namespaces; without them the run stops
  rather than publish the real hostname (`ALLOW_REAL_HOSTNAME=1`
  overrides that).

Images are **not** expected to be byte-identical between runs. Measured
across two full refreshes, 14 of 20 were; the other six move because the
activity log stamps its entries from the real clock, and because a couple
of list queries impose no total order, so tied rows can come back in a
different order. Both are real product behavior, and bending the console
to suit its own marketing photographs would be the wrong trade. Expect a
refresh to produce a small diff even when nothing has changed.

### Adding a screenshot

1. Add a `Shot` to `shots/shots.go`: its name, path, a ready selector,
   and a `MustContain` string **only the demo fleet produces**. A generic
   word like "unchanged" is also produced by leftover test data, so the
   check would pass on a contaminated console.
2. Reference it from a page template with `{{screenshot "name"}}`.
3. Run the refresh.

### Images are bounded

Each PNG must stay under `shots.MaxBytes` (1.5 MB) and capture fails on
one that does not. They are committed and replaced on every refresh, so
an oversized image grows the repository's history permanently.

## Translations

The site is published in English plus the locales listed in
`siteLocales` (marketing/gen/main.go) and `LOCALES` (build.sh). English
is the site root; each other locale is a directory under it
(`docs/de/index.html`). Assets - CSS, scripts, screenshots - stay at the
root and are shared, so a locale costs its pages and its captures and
nothing else.

The list leads with the world's most spoken languages - English,
Mandarin, Hindi, Spanish, French - which is the coverage this site is
meant to have. German, Japanese and Arabic follow them: they were
translated first, and between them they are what proves the pipeline
handles left-to-right, CJK and right-to-left.

Still fewer than the console's fifteen, and worth keeping in mind before
extending it: the console's strings are labels, these are argument, and
a machine-translated argument reads worse than an untranslated one.
Every locale here wants review by somebody who reads it.

### How a visitor reaches their language

Every locale is a real URL, and the switcher in the header is a
`vox-dropdown` whose entries are ordinary links - so a locale can still
be linked, bookmarked and crawled, and with JavaScript off the element
never upgrades and its children render as the plain row of links they
are in the markup. The footer lists them too.

On top of that, a small script in the `<head>` (layout.html.tmpl, beside
the theme script and pre-paint for the same reason) picks a language
automatically:

- It runs on **the English pages only**. A `/de/` URL is somebody's
  deliberate destination - a shared link, a search result - so it is
  never re-routed. That is also what makes a redirect loop impossible:
  the target of a redirect never redirects.
- It matches `navigator.languages` against the published locales on the
  **primary subtag**, so `de-AT` and `zh-Hans-CN` match, and `pt-BR`
  matches nothing and correctly stays English.
- It redirects to the same page in that locale, not to its front page,
  keeping the query and fragment.
- A **click on any switcher link is stored** (`vox-lang` in
  localStorage) and outranks the browser. Without that, choosing English
  from a translated page would be undone on the next visit. A stored
  locale the site no longer publishes is ignored rather than followed
  into a 404.
- It uses `location.replace()`, so an English page the visitor never saw
  does not sit in their history as a back-button trap.

Search engines are unaffected: the redirect is client-side and every
locale remains a static page at its own URL.

### How a string becomes translatable

The same three markings the console uses, so there is one convention to
learn and one extractor to run:

```html
<h2 data-i18n>What it does</h2>
<vox-cta-band heading="Run it yourself" data-i18n-attr="heading">
<p data-i18n-html>Run <code>docker compose up</code> first.</p>
```

Page titles and meta descriptions are a Go table rather than markup, so
they are marked with `N_("...")` in gen/main.go and extracted from the
Go source. Without the marker they stay English on every translated
page, which is the one failure this convention exists to prevent.

Unlike the console, substitution happens at **build time**: gen renders
the page, then rewrites the marked nodes (translate.go) and writes
static HTML. A visitor downloads no catalogue and runs no translation
code.

### Workflow

```sh
# after editing any marked text
cd frontend && go run ./i18n \
  -source ../marketing/templates,../marketing/gen,../marketing/shots,../marketing/guides,../marketing/tasks \
  -locales ../marketing/locales -pot site.pot extract

# fold the new strings into every .po, keeping existing translations
... merge          # same flags
... status         # what is still untranslated
... add <code>     # start a new locale (see frontend/i18n/languages.go)
```

`marketing/build.sh` compiles the catalogues itself, so a normal
`make marketing` needs none of the above.

### Screenshots are per locale

`make marketing-screenshots` captures every shot in every locale in
`CAPTURE_LOCALES` against one seeded console - the language is a browser
preference, so nothing about the data changes between passes. English
keeps its unsuffixed filenames (`nodes-light.png`); the rest are
suffixed (`nodes-light-de.png`).

gen refuses to build a locale whose captures are missing, for the same
reason it refuses an undeclared shot: a broken image should fail the
build, not the published page.

## Guides

The site's step-by-step guides are the project's user documentation -
installing, adding nodes, scaling, day-to-day use and operating. They are
written in Markdown under `marketing/guides/` and rendered into the same
layout as every other page. There is no other copy: `SETUP.md` and the
user-facing parts of `operations.md` point here.

### Where a guide lives

```
marketing/guides/
  <section>/<slug>.md   one guide; published at guides/<slug>.html
  _partials/<name>.md   shared passages, included into several guides
```

Sections are fixed, in this order: `install`, `nodes`, `scale`, `use`,
`operate` (`Sections` in `marketing/guides/guides.go`). A directory that
is not one of them fails the build rather than becoming a section nobody
listed. Guides are published flat, so a slug must be unique across all
sections.

### Front matter

Every guide starts with exactly this, and nothing else is accepted:

```
---
title: Install with containers
summary: One sentence - shown under the title, on the index, and as the page description.
order: 2
---
```

`order` sorts guides within their section. The guide's own title is the
page's only `h1`, so the body starts its sections at `##`.

### What you can write

CommonMark, GFM tables, and four conventions. Anything else - raw HTML, an
`h1`, an image that is not a declared screenshot - fails the build with
the file and line.

| Write | You get |
| --- | --- |
| a fenced code block with a language (`sh`, `yaml`, `ini`, `powershell`...) | a `vox-code-block` with a copy button. Languages the component has no grammar for are shown as plain text; one it cannot take at all is an error |
| `> [!NOTE]`, `[!TIP]`, `[!WARNING]`, `[!CAUTION]` | a `vox-callout` (info, tip, warning, danger). GitHub renders the same syntax, so the file still reads well there |
| consecutive fenced blocks each with `tab="Linux"` (etc.) after the language | one `vox-tabs` per group. Tabs with the same label switch together across the page, and the reader's choice is remembered |
| `![](shot:nodes-list)`, on a line of its own | the declared screenshot, theme-aware, with its caption as alt text |

Headings get anchors from their **English** text (`## Start the CA` is
`#start-the-ca`), so a link to a section works in every locale. Link to
another guide by its page name, relative to the guide: `[Add nodes](add.html)`
or `[the CA step](containers.html#start-the-ca)`.

### Sharing passages

A passage both install guides need is written once in `_partials/` and
included where it goes:

```
<!-- include: rbac-key.md -->
```

The comment is invisible on GitHub. A partial's text is one message for
translators, however many guides include it.

### What the build checks

A guide that has drifted from the console fails the build (`make marketing` or `make marketing-build`), naming
the guide and the problem:

- every `CONSOLE_*` name it mentions is read by the console
  (`internal/runtime/config.go`) or interpolated by `docker-compose.yml`;
  `NAME_FILE` is accepted for any known `NAME`, and a name ending in `_`
  (as in "the `CONSOLE_CLUSTER_*` settings") matches as a prefix;
- every internal link resolves to a page that exists, and every
  `#fragment` to an anchor on it - on every page of the site, not only
  guides, and in every locale;
- every screenshot is declared and captured;
- no translation changes code: the contents of each `<code>` and each
  link target in a translated passage must match the English exactly
  (reordering is fine).

### Translation

Guides go through the same workflow as everything else (see
"Translations"): `extract` finds their prose through the same renderer
that builds the page, so a guide passage's message ID is exactly what the
page looks up. Code blocks are never offered for translation.

A passage with no translation shows in English, and a translated guide
with any such passage shows a "not fully translated yet" notice at its
top. Each locale's build prints its guide coverage:

```
Generated 26 pages into ../docs/de (de) - guides 412/430 passages translated
```

### Guide review log

A guide is walked on a fresh machine, start to finish, by somebody
following it literally, before it is called done. Each walk is
recorded here, with what it found.

**Install with containers** - 2026-11-25. Fresh Debian 12 (bookworm)
cloud image under KVM, 4 vCPU / 6 GB, Docker Engine 29.10.1 and Compose
v5.8.0 from Docker's apt repository, Caddy 2.6.2 from Debian. Images
`ghcr.io/avitacco/openvox-console:main` and `-server:main` (revision
3e44295), openvoxdb `26.04`, openvoxserver 9.2.0, Postgres 18-alpine.
Walked to enc-bridge returning `{}` and then a pinned group's classes;
every service healthy. Found and fixed:

- `mkdir` under `/opt` fails as a normal user; the guide now creates the
  directory with `sudo` and hands it to the user, and says the user must
  be able to run `docker`.
- `.env` never set `CONSOLE_BOOTSTRAP_ADMIN_USERNAME`, so no admin was
  created and nobody could log in. Now set.
- Nothing provided the `https://` base URL: the console serves plain
  HTTP and no guide put TLS in front of it, so the health check failed.
  New shared step `_partials/tls-proxy.md` (Caddy example, node transport
  kept off the proxy); the console's port is published on loopback only
  (`CONSOLE_HTTP_PORT=127.0.0.1:8080`); the health check now tries the
  console directly, then through the proxy.
- `puppetserver ca generate` prints `Error: Signed certificate ... could
  not be found` before succeeding; a note now says that is expected.
- The checklist's openvoxdb check cannot reach an unpublished port; the
  guide now gives the in-container form.

The corrected guide was then walked again on a second fresh VM, scripted
from its commands, and reached the same result with no divergence.

**Install from packages and binaries** - 2026-11-25, every part on one
host, under KVM, 4 vCPU / 6 GB. Console built from `main` at 0926e81 with
Go 1.27.4 from go.dev; Caddy as the TLS proxy with its own local CA.

- *Debian 12 (bookworm)*: openvox-server 8.18.0, openvoxdb 8.18.1,
  openvox-agent 8.34.0, PostgreSQL 15.20, Caddy 2.6.2.
- *Rocky Linux 9.9*, SELinux enforcing: the same OpenVox versions,
  PostgreSQL 13.23, Caddy 2.6.4 from EPEL.

Both walked to enc-bridge returning `{}` and then a pinned group's
classes, and further: a Puppet run on the server itself through
openvoxserver failing `Could not find class ntp` (classification is
live), then succeeding with a value read from the group's configuration
data. Found and fixed:

- The package does not create the CA; its first start does.
- The CA refuses to sign a request with alternative names until
  `allow-subject-alt-names` is set, leaving the node transport
  certificate unsigned. New step before any certificate is issued.
- openvoxdb's HTTPS port requires a client certificate; the status check
  now passes the host's own. Its "read-database user is not configured
  properly" log error is explained as harmless.
- `/etc/openvox-console` was created after the step that copies
  certificates into it; it is now created first.
- `sudo chown ... /etc/openvox-console/*` cannot work, because the
  reader's own shell expands the glob in a directory it cannot read; now
  `sudo sh -c '...'`.
- `CONSOLE_HTTP_ADDR=:8080` collided with openvoxdb on a shared host and
  bypassed the proxy; now loopback, with 8088 named for a shared host.
- The same missing TLS step as the containers guide, plus: enc-bridge
  checks the proxy's certificate against the system store, so a private
  CA must be added there (both distributions' commands given).
- The configuration-data function's directory does not exist on a
  packaged server; it goes in Puppet's `vendor_ruby` functions directory,
  and the package ships a placeholder global `hiera.yaml`.
- RHEL: `pg_trgm` needs `postgresql-contrib`; the default `ident` rules
  refuse openvoxdb's and the console's password logins (openvoxdb
  retried forever, never becoming active), so the guide switches them to
  `scram-sha-256` before the users are created; Caddy comes from EPEL; the
  remote-listen step had only Debian paths.
- `psql` for the connection check needs `postgresql-client` on a separate
  console host.

The Rocky walk was run, scripted, on a fresh VM after the Debian fixes
were in the guide; the RHEL-only fixes were found there and the walk
repeated on a fresh VM to the end.

**Run more instances** - 2026-11-25, on the Rocky Linux 9.9 host left
by the packages walk (versions above), all instances on that one host,
told apart by port, each a systemd unit with its own environment file.
Walked from one `all` instance to two clustered `all` instances (both
logged `cluster joined`; Fleet Status listed 2 of 2), then to `web`,
`orchestrator` and `worker` instances plus an `enc` instance attached as
a leaf, with the node transport moved to `orchestrator`. The host itself
was enrolled as a node with the install script first. Confirmed: a
Puppet run started through `web` succeeded on the node connected to
`orchestrator`; a service token revoked through `web` was refused by the
`enc` leaf within a second (200 before, 401 after); classification
answered through both `web` and `enc`; every instance's `/health` named
its mode. The second and third core instances had certificates of their
own, so `CONSOLE_CLUSTER_ADVERTISE` was set on each, as the guide says.
Found and fixed: an instance with its own certificate cannot read the
class list (`HTTP 403`) unless openvoxserver's rule names it; the guide
now says so.

**Day 0 tasks** - 2026-12-04. Not a fresh VM: a throwaway Compose project
(`taskwalk`, its own volumes and ports) on the development workstation,
torn down afterwards. Images built from the working tree, so they carried
that day's console fixes; g10k built from upstream `b8309f4`. Followed
**Install with containers** from an empty directory, then each Day 0
task's container steps, through the API calls the pages' buttons make.
Not walked: the package tabs, the TLS proxy, single sign-on (needs an
identity provider), an SSH deploy key and `known_hosts` (the repository
was mounted and fetched over `file://`), node matching (no nodes). The
install guide's `sudo chgrp 0` on the enc-bridge token could not be run
without a password; the token was made world-readable instead, on a stack
that was deleted. Found:

- **Lay out your node group tree:** a second group with the default
  priority is refused (`a group with this priority already exists`). The
  task now sets spaced priorities and lists the error; **Classify nodes**
  now says a priority must be unused.
- **Connect your control repository:** current upstream g10k rejects any
  `forge` line in a Puppetfile (`Trailing comma or invalid setting for
  module`); its rewritten parser only knows `forge.baseUrl`. The console
  image builds g10k from upstream's head, so every image since early
  November has it. Open: see the change's tasks.
- **Set up roles:** deleting the bootstrap admin while it was the only
  administrator is now refused (`409 last-admin`), the console fix made
  that day; after a second admin existed it succeeded. A Viewer read
  groups and was refused creating one (`403`); an Engineer's change was
  attributed to them on the Activity page.
- **Check a new installation:** every check passed as written. `nc` is not
  installed on many hosts; the port check uses `curl telnet://` instead,
  and the node transport's `INFO` greeting proves the console answers.
- **Deploy automatically when you push:** with deliveries signed as
  GitHub signs them, a ping was answered `400 unsupported ref`, a wrong
  secret `401`, and a push `200`, recorded as triggered by `webhook` with
  the pushed commit, as the task's table says.
- **Back up the console:** every container command ran as written; the
  dump listed with `pg_restore --list`, the CA copy held `ca_crt.pem`
  and `ca_key.pem`, and the files archive excluded `backup/`.
- After a second deploy adding a class, openvoxserver listed it at once,
  without a restart: the post-deploy cache flush works on a fresh stack.

## Accessibility

The target is **WCAG 2.2 level AA**.

```sh
make screenshots-up    # the audit needs the headless browser
make marketing-a11y
```

Or without the capture stack, against a Chromium installed locally:

```sh
chromium --headless=new --remote-debugging-port=9222 --user-data-dir="$(mktemp -d)" &
(cd docs && python3 -m http.server 8778) &
go run ./marketing/a11y --base http://localhost:8778 --best-practice
```

`marketing/a11y` loads every page - guides included, read from
`marketing/guides` so a new guide is audited without being listed - in a
real browser and runs axe-core
over it in **both themes at both a desktop and a phone viewport** - 28
renders. Contrast depends on the theme and reflow depends on the width,
so a single pass would miss half of what there is to find. It also makes
three checks axe cannot: reflow at 320px (SC 1.4.10), survival of the
WCAG text-spacing overrides (SC 1.4.12), and that the skip link exists,
points at something real, and appears when focused (SC 2.4.1).

**It asserts that the rules it cares about actually ran.** `target-size`
(SC 2.5.8) ships *disabled* in axe-core, so selecting the `wcag22aa` tag
is not enough to run it - and a rule that does not run reports no
violations, which is indistinguishable from passing. The audit fails if
`target-size` or `color-contrast` is missing from the results.

### Accepted exceptions

One, recorded in `accepted` in `marketing/a11y/main.go` with its reason:
axe's best-practice `region` rule flags the skip link for sitting outside
every landmark, which is exactly where a skip link has to be. It is
suppressed for that element only; any other `region` finding still fails.

### What was found and fixed

- **Header GitHub link at 1.97:1.** A plain `<a>` slotted into
  `vox-header` gets the browser's default `#0000ee`, because the header's
  shadow styles do not reach it. Now styled from `site.css`, which can,
  because slotted elements live in the light DOM.
- **Footer bottom row at 4.37:1.** `vox-footer` styles it with
  `--vox-color-text-3` at 13px, which in the light theme is just under
  the 4.5:1 minimum. Overridden to `--vox-color-text-2` (5.48:1).
  **This is a voxblocks issue, not ours** - the console's own footer has
  it too, and it is worth reporting upstream rather than every site
  patching around it.
- **The call-to-action band sat outside every landmark**, so anyone
  navigating by landmark skipped the page's primary actions. `<main>` now
  wraps it.
- **No skip link.** A keyboard user tabbed through the header and six
  subnav links before reaching content, on every page. Added.
- **No reduced-motion handling.** Added, covering the voxblocks
  components' transitions as well as our own.

### Reviewed by hand, because no tool can check it

- **Alt text says what the console is showing**, not which page it is:
  "Node groups listed with their environment, priority and the number of
  nodes each rule currently matches", not "Groups page". The text lives
  in the shot's `Caption` in `marketing/shots`.
- **Heading structure.** One `h1` per page (rendered by `vox-hero` into
  its shadow DOM), `h2` for each section, no levels skipped.
- **Link text makes sense out of context** - "Setup guide", "Source on
  GitHub", "Container images" - since a screen reader can list links
  with no surrounding prose.
- **Focus order follows the visual order**, and the phone layout's one
  unfocusable link is the header's GitHub link, which `vox-header`
  collapses into its menu at that width. A link that is not rendered
  should not be focusable, and the same destination stays reachable from
  the footer and the closing call to action.

## An honest note about the demo data

The fleet, its facts and its reports are fabricated but internally
consistent: they are written through openvoxdb's real command API, and
every view computes over them exactly as it would over a real fleet.

**Orchestration job history and vulnerability findings are invented.**
No task was dispatched and no node ran anything; the jobs are written
directly through the orchestrator's own store because there is no way to
record a job that already happened, and the demo fleet has no live nodes
to run one. The same goes for findings: real CVE identifiers, matched
against packages the demo fleet genuinely reports, but the pairing is
made up.

That is fine for a screenshot of the Jobs page. It is not evidence of
anything, and it must never be presented as a benchmark, a security
assessment, or a record of work performed.

Everything the seed creates is recognisably fictional - hostnames under
`example.com` (reserved by RFC 2606), addresses in RFC 1918 space, people
named after the role they play. There are tests asserting that, because a
one-off review does not survive somebody adding a node next year.
