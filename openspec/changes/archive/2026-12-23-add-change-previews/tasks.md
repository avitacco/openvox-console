# Tasks

## 1. Prove the approach

- [x] 1.1 On the dev stack with a temporary rule: compile one node in two environments through the v4 endpoint, confirming that the requested environment wins over classification, openvoxdb is unchanged, and trusted facts are honoured; record in `evidence/`. Stop and revisit the design if any fails.
- [x] 1.2 `auth.conf` script, off by default and safe to repeat; verify with a script test and on a recreated container.

## 2. Comparing

- [x] 2.1 Client requests for catalogs and file metadata, with size and time limits; verify with a fake server.
- [x] 2.2 Catalog comparison, unstable parameters and file contents; verify with catalogs captured in 1.1 and hand-made cases.
- [x] 2.3 Redaction; verify with tests asserting that no secret reaches a stored row, response or log.

## 3. Running

- [x] 3.1 Migration and store, with 30-day cleanup; verify with migration and store tests.
- [x] 3.2 Runner: concurrency, queue, sample, heartbeat, reaping and cancel; verify with a fake compiler.
- [x] 3.3 API, `code:preview`, scope, audit and activity entries; verify with handler tests and the node-scope sweep.

## 4. UI and documentation

- [x] 4.1 Preview list, start form and result page, and an entry point on the Code page; verify in a browser and with frontend tests.
- [x] 4.2 Translate new strings; verify `go run ./i18n status` is complete.
- [x] 4.3 Write `use/change-previews.md` with a pipeline example, and update the guides named in the proposal; verify `make marketing-build`.

## 5. Verification

- [x] 5.1 Build, vet, gofmt, the full test suite and `openspec validate add-change-previews --strict` pass.
- [x] 5.2 Live: a branch that changes a parameter, a file's contents, and breaks one node; measure compile load at the default concurrency; record in `evidence/`.
