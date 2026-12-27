# Design

## Context

See proposal.md for the motivation. What was measured while diagnosing it
constrains the design:

| Fact | How it is known |
| --- | --- |
| On image 0.7.0 a `console` certificate gets `403` on `DELETE /puppet-admin-api/v1/environment-cache`; the server's own gets `204` | Run against the image |
| With a rule for `console` at `sort-order` 400, `console` gets `204`, another node's certificate still `403`, the server's own still `204`, before and after a restart | Run against the image |
| One accepted clear makes new manifests, functions, templates and Hiera data used, after a symlink swap like a deploy's | Run against 0.6.0 |
| Without it, manifests and Ruby functions stay old while templates and Hiera data are new, so nodes get a **mix** of versions | Same run |
| Clearing an environment that does not exist returns `204` | Run against 0.7.0 |
| `openvoxserver:latest` on the development machine is still 8.16.0, whose rule allows everyone | Image labels; why development never showed this |

Upstream's entrypoint adds its own permissive rule only when `auth.conf`
does not already mention the admin API, which in version 9 it does.

Today `flushEnvironmentCache` logs and records an activity entry per
failed server, and returns nothing, so the deploy cannot know.

## Goals / Non-Goals

**Goals:**
- The next upstream change of this kind fails a build, not a deployment.
- A deploy never claims more than is known.

**Non-Goals:**
- Changing `environment_timeout`. `unlimited` stays the default; `0`
  remains an operator's choice (see Decision 7).
- Retrying automatically. A server that was down loads the new code when
  it starts, and a refusal does not fix itself.
- Pinning openvoxdb. It also defaults to `latest` and carries the same
  kind of risk, but changing what existing installs run on their next
  pull deserves its own change.

## Decisions

### 1. One script owns every console rule

`openvoxserver-init/20-console-access.sh` replaces
`20-allow-class-discovery.sh` and `40-allow-catalog-previews.sh`. It holds
the wanted rules as a list, drops every rule whose name starts with
`openvox console `, adds the wanted ones, and writes only if the result
differs, through a temporary file and a rename.

| Rule | Allows | `sort-order` |
| --- | --- | --- |
| environment cache | console, plus `pp_cli_auth` certificates | 400 |
| class discovery | console | 500 |
| catalog previews, only when turned on | the named certificate | 400 |

The first matching rule decides, so the cache rule must come before the
stock one (500) and repeat what that one allows, or the server's own
certificate would lose access.

The name comes from a new `CONSOLE_CERTNAME`, then
`CLASS_DISCOVERY_CERTNAME`, then `console`. It logs and exits 0 on
failure: losing deploy activation is better than losing every node's
catalog, and Decision 5 reports it.

*Alternatives:*
- *Ship a complete `auth.conf`.* No editing at start, but it would hide
  upstream's own rule changes, security fixes included.
- *Give the console certificate `pp_cli_auth`.* It works with no rule, but
  that extension also grants full CA administration.
- *Use the CA client certificate for the clear.* Same objection, and it
  makes an optional credential required.

### 2. Pin by tag and digest

`FROM ghcr.io/openvoxproject/openvoxserver:9.3.0-3@sha256:…`, or the
newest 9.x build when this is implemented. The tag is for people; the
digest is what cannot move. The development override defaults to the same
version so development and production agree. Dependabot proposes updates,
and the end-to-end test decides whether they are safe.

*Alternative:* pin the major version only. Shorter, but a build could
still change under a release.

### 3. An end-to-end test on the real images

A Go test in `test/e2e`, behind a build tag, runs the production
`docker-compose.yml` with a small override: images built from the commit,
a git repository served on the compose network, and an OpenVox agent. It
issues the console's certificate with the install guide's own command.

1. Deploy v1, run the agent, see v1.
2. Push and deploy v2, run the agent, see v2 from a manifest **and** a
   Ruby function. Templates and Hiera data update without a clear, so a
   test using those would pass with the bug present.
3. Assert the server container's start time has not changed.
4. Remove the console's rule, reload, deploy v3: the deploy is not live
   and the agent still gets v2. This proves the test can fail.
5. Restore the rule, retry through the API, see v3.

A reusable `e2e.yml` builds for amd64 and runs it. `ci.yml` calls it for
changes to the image, compose files, `internal/codemanager`,
`internal/taskcatalog` or the test; `release.yml` always calls it, and
both image jobs `need` it, because those jobs push as they build.

*Alternative:* test only the authorization rule with curl. Faster, but it
would not notice a clear that is accepted and has no effect.

### 4. Live state is separate from status

New columns on `deploys`: `activation` (`live`, `not_live`, or null for
unknown) and `activation_detail` (JSON: per server, the name, result and
reason, plus lookup failure or missing configuration). Existing rows stay
null.

`flushEnvironmentCache` returns this result. `live` requires that server
discovery succeeded and every server accepted. The API adds `activation`
and `activationDetail`, and an `activation` filter.

*Alternative:* a fourth status, `deployed_not_live`. API clients and git
host webhooks that look for `succeeded` would read it as a failed deploy,
and the last-successful-deploy query would skip code that is on disk.

### 5. Retry and check share the deploy's path

`POST /api/v1/code-deploys/{id}/activate` takes the environment's deploy
lease, confirms the deploy is the latest success, runs the same clear, and
stores the result. On success it publishes the existing deployed event.

The check sends the same clear for a reserved environment name,
`openvox_console_access_check`, to the same servers. It tests the real
rule with the real credential and drops nothing. Reading `auth.conf` or
using another endpoint would test something else. It runs in the
background on instances that carry the code manager, at startup, hourly
and after a failed deploy or a retry. Results are per instance in memory;
the Status page and Code page read them.

### 6. What people see

- Deploy history: **Deployed, not live** as a warning badge, the reason
  under it, and **Retry** on the environment's latest deploy.
- Repositories: the same badge on the affected environment.
- Code page: one banner per cause, linking to the guide.
- Unknown shows as **Deployed**, with a note only when no server is
  configured, so old history does not fill with warnings.

### 7. Keep the cache

Setting `OPENVOXSERVER_ENVIRONMENT_TIMEOUT=0` avoids the whole problem,
and was tested to work on 0.7.0. It makes the server load the environment
for every catalog. The guide offers it as a workaround, not the default.

## Risks / Trade-offs

- [The test adds time to every release] → Images are built once per
  architecture with the shared cache, and pull requests run it only when
  relevant files change. Its real duration is recorded in the tasks.
- [The test is flaky and blocks releases] → It waits on health checks and
  results, never fixed delays, and uploads container logs on failure.
- [A pin leaves a security fix unapplied] → Dependabot raises it; the test
  makes merging it low-risk.
- [Upstream renames or moves the endpoint] → The check and test both fail
  visibly.
- [A clear returns `204` on a future version without clearing] → Only the
  end-to-end test can catch this; that is why it checks the catalog.
- [A compile server that has compiled nothing for seven days is not told]
  → Unchanged, documented behavior.
- [The checks add entries to openvoxserver's access log] → One per server
  per hour, with a name that explains itself.

## Migration Plan

1. The migration only adds nullable columns, so an older console still
   runs against the new database.
2. Container installs set both image tags to the release and recreate.
   The step removes rules left by the old scripts; they share the prefix.
3. An install that mounted its own copy of a rule script should remove the
   mount. If it does not, the rule has the same prefix, so a script
   running later adds a duplicate that does no harm.
4. Package installs add the rule from the guide. Until they do, the
   console says so.
5. Rolling back means the previous tags; the new columns are ignored.
