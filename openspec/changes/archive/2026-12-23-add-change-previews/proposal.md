# Proposal

## Why

The only way to learn what a Puppet code change does to the fleet is to deploy
it and run no-op on real nodes. A reviewer needs to know beforehand which
nodes a branch changes, how, and on which it fails to compile. Puppet
Enterprise sells this as Impact Analysis.

## What Changes

- A **change preview** compiles catalogs for chosen nodes from two deployed
  environments, usually a branch and production, and shows the differences.
  Nothing is sent to any node and nothing is stored in openvoxdb.
- Results group nodes with the same differences, and list first the nodes that
  no longer compile.
- Changed contents of files served by Puppet are included.
- Previews start from the console or its API, so a pipeline can run one and
  wait for the result.
- A new permission, and one rule to add to openvoxserver's `auth.conf`.
- **Not included:** previewing unsaved node group changes; posting comments to
  a git host; starting automatically on a deploy; blocking a deploy.

## Capabilities

### New Capabilities
- `change-previews`: starting a preview, what is compared, results, secrets
  and access.

### Modified Capabilities

None.

## Impact

- New `internal/preview`; `internal/taskcatalog` (the Puppet server client)
  gains catalog and file metadata requests; `internal/rbac`.
- One migration: previews and their per-node results.
- `openvoxserver-init` script and `Dockerfile.openvoxserver`;
  `CATALOG_PREVIEW_CERTNAME` for the containers, unset by default.
- API: `/api/v1/previews`.
- Guides: new `use/change-previews.md`; updates to `install/containers.md`,
  `install/packages.md`, `use/deploy-code.md`, `use/access.md`;
  `operations.md`.
