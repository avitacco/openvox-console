# Proposal

## Why

Code deployed from the console does not reach nodes when openvoxserver
runs our 0.6.0 or 0.7.0 image. openvoxserver caches each environment
until it is told to drop it, and it answers the console's request to do
so with `403`. The deploy is still shown as succeeded, so nodes keep
getting catalogs built from the old code until someone restarts the
server.

The cause is a change we did not notice. Our image is built on
`openvoxserver:latest`, which moved from version 8 to 9. Version 8 let
any certificate clear the cache; version 9 allows only certificates with
the `pp_cli_auth` extension. Nothing in CI or the release starts that
image, so nothing failed.

## What Changes

- The openvoxserver image grants the console the access it needs,
  clearing the environment cache included, in one startup step that owns
  every console rule. It replaces the separate class discovery and
  catalog preview scripts. Operators configure and mount nothing.
- The image is built on a pinned upstream version, so a new OpenVox
  Server arrives as a change we review and test.
- A release is blocked unless the built images pass an end-to-end test:
  deploy, change the code, deploy again, and check that a node gets the
  new code without a restart.
- Each deploy records whether its code went live on every Puppet server.
  One that did not is shown as **deployed, not live**, with the server,
  the reason and a **Retry** that does not deploy again.
- The console checks at startup, and regularly after, that each Puppet
  server lets it clear the cache. It warns in its log, on the Code page
  and on the Status page when one does not, or when no Puppet server is
  configured.
- The package install guide gains the rule, which package installs need
  as well. `operations.md` stops saying any certificate is allowed.

A deploy's `status` keeps its values and meaning; the new information is
in new fields. Nothing here is breaking.

## Capabilities

### New Capabilities

- `puppet-server-access`: the access the console needs on openvoxserver,
  how the image grants it, how the console checks it, and how a release
  proves it works.

### Modified Capabilities

- `code-manager`: a deploy reports whether its code is live, activation
  can be retried, and a completed retry is announced like a deploy.
- `stack-status`: Puppet servers are reported, with whether each lets
  the console make new code live.

## Impact

- **Image**: `Dockerfile.openvoxserver`, `openvoxserver-init/`,
  `docker-compose.yml`, `docker-compose.override.yml`, `.env.example`.
- **Console**: `internal/codemanager`, `internal/taskcatalog`,
  `internal/stackstatus`, `internal/app`, one database migration.
- **API**: new fields on code deploys and `POST
  /api/v1/code-deploys/{id}/activate`.
- **UI**: `frontend/src/deploys.js`, `code-repositories.js`, `code.js`,
  the Status page, and their translations.
- **CI**: a new end-to-end workflow that `ci.yml` and `release.yml` call,
  and `.github/dependabot.yml` for the pinned image.
- **Guides**: `install/containers.md`, `install/packages.md`,
  `use/deploy-code.md`. Also `operations.md`.
- **Existing installs**: they pick up the fix by moving both image tags
  to the release. Package installs add one rule by hand.
