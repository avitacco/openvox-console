# Tasks

## 1. Verify the package swap by hand

- [x] 1.1 On disposable Debian 12, Ubuntu 24.04, EL8 and EL9 hosts with `puppet-agent` 7 and 8 from Puppet's repos (and one PE-installed agent), swap to `openvox-agent` per design decision 3 and record in design.md's implementation notes the exact command per family, whether one transaction suffices, and whether `ssldir` and `puppet.conf` survive; verify a `puppet agent -t` against openvoxserver succeeds afterwards on each (PE-installed agent not verified: no PE instance available; accepted 2026-12-08, see design.md)

## 2. Node agent

- [x] 2.1 Report the Puppet agent package (name, version, collection, or not packaged) with the build identity, in `internal/nodeagent`; verify with unit tests on recorded `dpkg -S` / `rpm -qf` output for both vendors and for an unpackaged `puppet`
- [x] 2.2 Add `puppet_agent_upgrade` and `puppet_agent_upgrade_status` actions sharing the patch busy lock, implementing the sequence in design decision 3 including dry run; verify with tests on a fake command runner covering a successful swap, a download failure leaving repos restored, a removed `ssldir` restored, service state kept, and a busy refusal
- [x] 2.3 Persist an in-progress upgrade's state so it is reported after a reconnect, and remove backup copies older than seven days; verify with a test that restarts the handler mid-run
- [x] 2.4 Verify the node-agent tests and `go vet ./...` pass

## 3. Console: package identity and target

- [x] 3.1 Add migrations for agent package reports and the target setting; record each node's report on connect and after upgrades; verify with store tests and a `make migrate` round trip (up and down)
- [x] 3.2 Add the target version API (read: `nodes:read`; write: fleet-wide `nodes:manage`, validated, audited) and the fleet status API scoped by node scope; verify with handler tests for each state count, a scoped writer refused, and an invalid version refused

## 4. Console: agent upgrade runs

- [x] 4.1 Generalise the patch-run coordinator over start/status/result so `puppet_agent_upgrade` runs reuse batching, stop threshold, the four-hour bound and the cross-kind busy check; verify the existing patch-run tests still pass unchanged
- [x] 4.2 Add the `puppet_agent_upgrade` job kind and start API (`nodes:manage`, node scope, no-target, agentless and busy refusals, already-current and newer-than-target handling, collection-change confirmation flag); verify with handler and coordinator tests for each refusal and outcome
- [x] 4.3 Verify success on the node per the spec (target reported, certificate present, `puppet --version`), record per-node results, and write audit and activity entries at start and end; verify with coordinator tests and an audit log test
- [x] 4.4 Add the `request_puppet_agent_upgrade` and `get_puppet_agent_versions` tools to the agent API with approvals as for other changes; verify with agentapi tests

## 5. Install script and enrollment

- [x] 5.1 Add `switch_server` to the install script route (Linux script only), refusing when no node-facing address is set; verify with install-script tests for switch, no switch, and refusal, and a shellcheck run on the rendered script
- [x] 5.2 Add the enroll job in `internal/agentless`: refusals, certname read, script streamed to `sudo sh -s`, wait up to ten minutes for the transport connection, batches and stop threshold; verify with tests against the existing SSH test server
- [x] 5.3 On enrollment, move group pins to the certname and delete the target and its own credential, with audit and activity entries; verify with store tests including a shared credential that is kept

## 6. Console UI

- [x] 6.1 Add the **Agent versions** view (status counts with node lists, target setting, start-run dialog with preview, batch size, stop threshold, dry run, collection-change confirmation) and the agent package on the node page; verify in the running console on the dev stack
- [x] 6.2 Show agent upgrade jobs on the Jobs page with per-node before/after and output; verify by opening a finished dry run on the dev stack
- [x] 6.3 Add **Enroll** to the agentless targets list with its dialog, and enroll job display; verify on the dev stack with an SSH target container
- [x] 6.4 Add every new string to `frontend/locales/console.pot` and each `.po`; verify the i18n lint test passes
- [x] 6.5 Add the new views to the screenshot list and refresh them; verify `make marketing` captures them

## 7. Guides

- [x] 7.1 Write `marketing/guides/nodes/migrate-from-pe.md`: copy the PE CA to openvoxserver and check it, register PE nodes as agentless targets, enroll a canary, verify it, swap its package within its collection, then the fleet, then 7 → 8 on a canary group; include the manual rollback; verify `make marketing-build` succeeds
- [x] 7.2 Update `marketing/guides/nodes/agent-upgrades.md` to cover openvox-agent upgrades and say how they differ from `node-agent-client` upgrades; update `marketing/guides/use/agentless.md` (enrolling) and `marketing/guides/nodes/add.md` (`switch_server`); verify links resolve in the build. (Done as a separate guide, `marketing/guides/nodes/openvox-agent.md`, with a "Not the Puppet agent" comparison section in `agent-upgrades.md`.)
- [x] 7.3 Add task pages "Move nodes off Puppet Enterprise" (Day 1) and "Upgrade the OpenVox agent" (Day 2) under `marketing/tasks/`; verify they appear on the tasks index under their days
- [x] 7.4 Update `marketing/locales/site.pot` and each `.po`; verify the site build passes

## 8. End to end

- [x] 8.1 On the dev stack with the CA in place, take a host running `puppet-agent` 7 pointed at another server, register it as an agentless target, enroll it, then swap it to `openvox-agent` 7 and upgrade it to 8 via the console; verify the certificate fingerprint never changes, a Puppet run succeeds after each step, and the jobs show the expected results

## Workflow follow-up

- Archive once reviewed, creating `openvox-agent-management` and `agentless-enrollment` and syncing `node-agent` and `agent-distribution`.
