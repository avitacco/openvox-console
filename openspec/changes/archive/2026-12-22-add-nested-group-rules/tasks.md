# Tasks

## 1. Matching

- [x] 1.1 On the dev stack, confirm what openvoxdb holds for `trusted`, and whether a node's own fact of that name can replace it; record in `evidence/` and settle design decision 5.
- [x] 1.2 Rule tree type, validation, evaluation and list paths; verify with table tests and the generated flat-against-tree comparison.
- [x] 1.3 Migration converting stored rules, and a down migration that refuses nested ones; verify with migration tests.

- [x] 1.4 Restrict openvoxdb to openvoxserver's and the console's certificates in the compose files, and add the step to the install guides; verify on a throwaway openvoxdb that a node certificate is refused and the other two are not.

## 2. API and dependants

- [x] 2.1 `ruleTree` in reads and writes, flat compatibility and the 409; verify with handler tests.
- [x] 2.2 Rule warnings, node counts, matching preview and the OpenAPI description understand trees; verify with their existing suites plus nested cases, and node-scope tests using a nested rule.

## 3. UI and documentation

- [x] 3.1 Nested rule editor with JSON view, keyboard use and match preview; verify in a browser and with frontend tests.
- [x] 3.2 Translate new strings; verify `go run ./i18n status` is complete.
- [x] 3.3 Update `use/classify.md`, with the stop-all-instances upgrade note in `operations.md`; verify `make marketing-build`.

## 4. Verification

- [x] 4.1 Build, vet, gofmt, the full test suite and `openspec validate add-nested-group-rules --strict` pass.
- [x] 4.2 Live: upgrade a database with flat groups and compare every group's nodes before and after; record in `evidence/`.
