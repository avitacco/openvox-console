# Tasks

## 1. Windows

- [x] 1.1 Migration: windows, window groups, schedule kind `patch` and its options, a job's left-out nodes and override reason; verify with an up/down migration test.
- [x] 1.2 `internal/windows` occurrences: weekly, monthly, once, zone-aware, with embedded zone data; verify with table tests over both clock changes, month ends and windows that cross midnight.
- [x] 1.3 Deciding whether a node is open, why, and its next change; verify with tests for each rule in the spec, including never open.
- [x] 1.4 Store, API and the `windows:manage` and `windows:override` permissions, with scope rules, audit and activity entries, and the refusal to delete a group in use; verify with handler tests and the node-scope sweep.

## 2. Enforcement

- [x] 2.1 Gate in `Starter` for every start method, with exemptions, left-out nodes, override and fail-closed behaviour; verify with tests per kind and one that fails for an ungated start method.
- [x] 2.2 Plans judged at their start time, in saved plans and code plans; verify with a fake clock.
- [x] 2.3 Batch runner rechecks before each batch; verify with a fake transport and clock.
- [x] 2.4 Agent request approval reports a closed window, and agent tokens cannot carry the override permission; verify with tests.

## 3. Scheduling

- [x] 3.1 Patch schedules: save, check, fire and describe; verify with scheduler tests.
- [x] 3.2 Skipped firings and the save warning; verify with tests, including a daily schedule that leaves its window when clocks change.

## 4. UI and documentation

- [x] 4.1 Windows pages, node state, job left-out list and override in the start dialogs; verify in a browser and with frontend tests.
- [x] 4.2 Patch option in the schedule form, and "Schedule" on the Patching page; verify in a browser.
- [x] 4.3 Translate new strings in every locale; verify `go run ./i18n status` is complete.
- [x] 4.4 Write `use/maintenance-windows.md` and update the guides named in the proposal and `operations.md`; verify `make marketing-build`.

## 5. Verification

- [x] 5.1 Build, vet, gofmt, the full test suite and `openspec validate add-maintenance-windows --strict` pass.
- [x] 5.2 Live on the dev stack: a refused run, an override, a scheduled patch run inside a window and one skipped in a blackout, and a run cut short at a batch boundary; record in `evidence/`.
