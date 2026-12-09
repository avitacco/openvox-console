# Tasks

## 1. Classifier

- [x] 1.1 Add the `AgentSpecified = "agent-specified"` constant in `internal/classifier` and resolve it to a nil environment at the end of `Tree.Classify`; verify with tree tests for a child handing the choice back under a `production` root, a descendant overriding it with `staging`, and a higher-ranked unrelated `production` group winning
- [x] 1.2 Make `EffectiveEnvironment` treat `agent-specified` as unset; verify with a `classwarnings_test.go` case where an agent-specified group under a `staging` parent reports `classEnvironment` `staging`
- [x] 1.3 Confirm the store and handlers save and return `agent-specified` unchanged, and that override warnings still report it against a higher-priority ancestor; verify with store and warnings tests
- [x] 1.4 Verify `internal/groupnodes.AssignedEnvironments` reports nil for an agent-specified node, and that the code repository overview tally does not count it, with a groupnodes/codemanager test

## 2. ENC

- [x] 2.1 Add an `internal/encapi` test that a node resolving from `agent-specified` gets a response with no `environment` key, and a `cmd/enc-bridge` test that the YAML then has no `environment` line

## 3. Console UI

- [x] 3.1 Add **Chosen by the agent** to the group page's environment dropdown, with its note, mapping to `agent-specified`; a saved or typed `agent-specified` selects it; class lookup falls back to the inherited environment; verify with a `frontend/src` test of `getEnvironment`/`setEnvironment` round-tripping the value
- [x] 3.2 Show agent-specified groups in the groups list in words ("Chosen by the agent"), and update the run dialog's environment note in `run-puppet.js` to mention it; verify in the running console (`make` dev stack) on the Groups page and the Run Puppet dialog
- [x] 3.3 Add the new and changed strings to `frontend/locales/console.pot` and every `frontend/locales/*.po`; verify the i18n lint test passes
- [x] 3.4 Update the agent API's `list_groups` description in `internal/agentapi/tools.go` to mention `agent-specified`; verify the agentapi tests pass

## 4. Guides

- [x] 4.1 In `marketing/guides/use/classify.md`, add a section "Let a node choose its environment" (what the option does, the security note, the class-lookup rule) and update the environment dropdown step; verify `make marketing-build` succeeds
- [x] 4.2 In `marketing/guides/use/run-jobs.md`, point the "request, not an override" warning at the new section; verify the link resolves in the build
- [x] 4.3 Add a task page under `marketing/tasks/classification/` for testing a branch on one node (pin it into an agent-specified group, run with `--environment` or the console's Environment option, check the report's environment, unpin); verify it appears on the tasks index under Day 1
- [x] 4.4 Update `marketing/locales/site.pot` and each `marketing/locales/*.po` for the new and changed guide text; verify the site build reports no untranslated-key errors

## 5. End to end

- [x] 5.1 On the dev stack with All Nodes set to `production`, pin a node into an agent-specified group, run `puppet agent -t --environment=<a deployed branch>` on it and a console run with that Environment option; verify both reports record the branch and the job marks no environment mismatch; then unpin and verify a run returns to `production`

## Workflow follow-up

- Archive the change once reviewed, and sync the `classifier` and `enc-api` specs.
