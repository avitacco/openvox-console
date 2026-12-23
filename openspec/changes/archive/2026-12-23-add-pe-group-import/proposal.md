# Proposal

## Why

The guide for moving off Puppet Enterprise brings nodes across with their
certificates, then tells the operator to recreate every node group by hand.
For an estate with hundreds of groups that is the longest and most
error-prone step of the move.

## What Changes

- An import page takes the JSON that PE's classifier API returns for its
  groups. The console never connects to PE or holds its credentials.
- A **preview** shows the groups to be created and everything that does not
  carry over exactly, before anything is written.
- The import creates the groups, with their hierarchy, rules, pins, classes,
  parameters, variables, configuration data and environments, all or none.
- PE's own infrastructure groups are left out unless chosen.
- **Not included:** roles, users and tokens; connecting to PE; keeping the two
  in step; updating groups from a second import.

## Capabilities

### New Capabilities
- `pe-group-import`: reading a PE group export, the preview and its findings,
  and creating the groups.

### Modified Capabilities

None. Relies on nested rules from `add-nested-group-rules`.

## Impact

- New `internal/peimport`; a bulk create in `internal/classifier`.
- API: `POST /api/v1/groups/import/pe/preview` and `POST /api/v1/groups/import/pe`.
- Guide `nodes/migrate-from-pe.md`, whose "Not covered" section changes, and
  the `move-off-puppet-enterprise` task guide.
- `add-nested-group-rules` must be implemented first.
