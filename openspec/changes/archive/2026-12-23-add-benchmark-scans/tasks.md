# Tasks

## 1. Prove the scanner

- [x] 1.1 Run `oscap` in Rocky, Debian and Ubuntu containers with the packaged content; record the profiles present, time, result size and what is not checked; settle the supported list from it in `evidence/`.

## 2. Node agent

- [x] 2.1 List installed profiles and report what is missing; verify with fixtures per OS.
- [x] 2.2 Start and status of a scan, with fixed arguments, low priority, time limit and `interrupted` after a restart; verify with a fake runner, including that no remediation or fetch argument can appear.
- [x] 2.3 Reduce results and send rule details in parts; verify against results captured in 1.1 and the transport's message limit.

## 3. Console

- [x] 3.1 Migration and store for assignments, results, rules, summaries, exceptions and the job kind; verify with migration and store tests.
- [x] 3.2 Scan job on the batch runner; verify with a fake transport, including old agents and nodes without the tool.
- [x] 3.3 Automatic scans under a lease; verify with two instances and an offline node.
- [x] 3.4 Figures, exceptions, trend and CSV export; verify with tests, including an exception ending.
- [x] 3.5 API, permissions, scope and audit; verify with handler tests and the node-scope sweep.

## 4. UI and documentation

- [x] 4.1 Benchmarks on the Compliance page: assignments, results by group, node and rule, exceptions, and a tab on the node page; verify in a browser and with frontend tests.
- [x] 4.2 Translate new strings; verify `go run ./i18n status` is complete.
- [x] 4.3 Write `use/benchmark-scans.md`, with Puppet code that installs the scanner, and update the guides named in the proposal; verify `make marketing-build`.

## 5. Verification

- [x] 5.1 Build, vet, gofmt, the full test suite and `openspec validate add-benchmark-scans --strict` pass.
- [x] 5.2 Live: scan a real container of each supported OS, except a rule, let the exception end, and compare the figures with `oscap`'s own report; record in `evidence/`.
