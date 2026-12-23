# Tasks

## 1. States

- [x] 1.1 Confirm on the dev stack which openvoxdb fields report no-op runs, pending changes and corrective changes; record in `evidence/`.
- [x] 1.2 Node state and reason, with the reporting limit setting; verify with table tests covering each scenario.
- [x] 1.3 Figures by scope and group, unmanaged nodes and most-drifted resources; verify with handler tests and the node-scope sweep.

## 2. History and export

- [x] 2.1 Migration with monthly partitions, daily snapshot under a lease, and expiry; verify with migration tests and two concurrent instances.
- [x] 2.2 Trend API with gaps; verify with store tests.
- [x] 2.3 Streamed CSV export; verify with tests including formula cells and scope.

## 3. UI and documentation

- [x] 3.1 Compliance page with figures, trend, group filter, drift list and export; verify in a browser and with frontend tests.
- [x] 3.2 Translate new strings; verify `go run ./i18n status` is complete.
- [x] 3.3 Demo data with a plausible history; write `use/compliance.md` and update the guides named in the proposal; verify `make marketing-build`.

## 4. Verification

- [x] 4.1 Build, vet, gofmt, the full test suite and `openspec validate add-policy-compliance --strict` pass.
- [x] 4.2 Live: edit a managed file by hand on a node, run Puppet and see drift corrected; stop reporting and see not reporting; time the page and snapshot with 10,000 generated nodes; record in `evidence/`.
