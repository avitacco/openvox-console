# Tasks

## 1. Reading and converting

- [x] 1.1 Fixtures from the documented format, and a real export with values scrubbed if one can be obtained; note in `evidence/` which were used.
- [x] 1.2 Parse exports, tolerating unknown fields; verify with fixtures and a fuzz test.
- [x] 1.3 Convert rules and pins; verify with table tests that evaluate the original and the converted rule against the same facts.
- [x] 1.4 Convert classes, variables, configuration data and environments, and assign priorities; verify with tests per design decision.

## 2. Preview and import

- [x] 2.1 Findings, exclusions, renames, replacement rules and the digest; verify with tests for each finding.
- [x] 2.2 Classification comparison for known nodes; verify with a test where one node changes and one does not.
- [x] 2.3 Bulk create in one transaction, with audit and activity entries; verify with a store test that fails partway and leaves nothing.
- [x] 2.4 Handlers, size limit, permission and fleet-wide check; verify with handler tests, including that values reach no log.

## 3. UI and documentation

- [x] 3.1 Import page: upload, tree with findings, rename and exclude, confirm; verify in a browser and with frontend tests.
- [x] 3.2 Translate new strings; verify `go run ./i18n status` is complete.
- [x] 3.3 Update `nodes/migrate-from-pe.md` with the export command and the import, and the matching task guide; verify `make marketing-build`.

## 4. Verification

- [x] 4.1 Build, vet, gofmt, the full test suite and `openspec validate add-pe-group-import --strict` pass.
- [x] 4.2 Live: import a fixture on the dev stack and compare a node's catalog classes with the expected PE result; record in `evidence/`.
