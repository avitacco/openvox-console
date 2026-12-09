# Tasks

## 1. Agree the task list

- [x] 1.1 Review design.md decision 7 with the project owner: trim, add or re-tag tasks, confirm each `listed` entry; update the table to the agreed list and verify every row has a group, a day, and either a new page or a named existing guide
  - **2026-12-04:** list accepted as drafted (45 rows, each with a group, a day, and a new page or a named guide). Build the machinery and the Day 0 pages first, then review with the owner before writing groups 5 and 6.

## 2. Loader and front matter

- [x] 2.1 Generalise `guides.Load` to take a root and a fixed group list, and add `guides.TaskGroups` (Access, Code, Classification, Nodes, Jobs, Patching and security, Platform) with translatable titles; verify existing guide tests pass unchanged and a new test loads a tasks tree in group order
- [x] 2.2 Add `day`, `see` and `guides` front matter: `day` required (0-2) in the tasks tree and rejected in the guides tree, `see` requires an empty body and an existing guide slug, `guides` entries must exist; verify table tests for each accepted case and each rejection, with the error naming the file
- [x] 2.3 Reject a slug used in both trees and an unknown group directory under `marketing/tasks/`; verify tests for both errors name the files involved
- [x] 2.4 Share `_partials/` between both trees and verify a task including a guide partial renders it

## 3. Pages, landing page and navigation

- [x] 3.1 Render each task to `tasks/<slug>.html` from the guide template with a day badge, a group-scoped sidenav, series navigation within the group and a "Background" list from `guides`; verify with a golden-file test in `marketing/guides/testdata`
  - Tested in `marketing/gen/tasks_test.go` against the real templates (badge, group-scoped sidebar, background, series, header state) rather than a golden file in `marketing/guides/testdata`: the task body renders exactly as a guide body, which the existing goldens already pin; what is new is the page around it, which only gen assembles.
- [x] 3.2 Build `tasks/index.html`: three by-day lists followed by every group, each entry with title, summary and day badge, `see` entries linking to their guide; verify a golden-file test covers a listed and a written task and the day ordering rule
- [x] 3.3 Add "Tasks that use this guide" to guide pages from the tasks' `guides` lists; verify a test that adding a task to a fixture adds it to its guide's list
- [x] 3.4 Add Tasks to the site navigation and the guides landing page, and link each feature page's related tasks alongside its guides; verify the link check passes and every page reaches `tasks/index.html`
- [x] 3.5 Extract task messages into `site.pot` and merge into every locale without translating; report task passage coverage separately from guides in the build output; verify a locale build prints both counts and an untranslated task shows the partial notice
- [x] 3.6 Seed the tree with the `listed` tasks from decision 7 and run `make marketing-build`; verify the landing page lists them under the right groups and days and they open the existing guides

## 4. Write the Day 0 tasks

- [ ] 4.1 Write the Day 0 tasks (Access, Code, Classification, Platform) following the page structure in the spec, with `guides` set; verify `make marketing-build` passes and each task's steps were carried out on the dev stack, dropping or reducing any the console cannot do and noting it here
  - **2026-12-04, written:** `set-up-roles`, `sign-in-with-sso`, `connect-control-repo`, `deploy-on-push`, `lay-out-node-group-tree`, `check-new-installation`, `back-up-the-console`. `make marketing-build` passes (links, anchors, settings).
  - **Checked against the code** for every claim: role/permission defaults, OIDC defaults and failure modes, deploy write paths, webhook responses and secret selection, class-list reasons, System page states.
  - **Run on the dev stack (read-only):** health, openvoxserver/openvoxdb status, enc-bridge, the port 8142 check (`curl telnet://`, replacing `nc`, which is often absent), `pg_dump`/`pg_restore --list` and `compose cp` of the CA, the backup `tar` exclude.
  - **Walked on a throwaway container stack** (see the guide review log in `marketing/README.md`, "Day 0 tasks"): roles and people, retiring the bootstrap admin, the node group tree, connecting a repository and deploying (over `file://`), signed webhook deliveries, the installation check and the backup. Fixed from it: unique group priorities in `lay-out-node-group-tree` and the classify guide.
  - **2026-12-05, owner's decisions:**
    - g10k: not pinned. `connect-control-repo` documents the workaround (delete the `forge` line, or use `forge.baseUrl`). An upstream patch accepting r10k's `forge` declaration again was prepared for the owner to submit to voxpupuli/g10k; remove the workaround once a fixed g10k reaches the image.
    - Single sign-on ships unwalked for now. This task stays open until it is walked against a real identity provider.
    - Untranslated guide passages (the cache-flush note and the sentences changed while writing these tasks) are left for the next translation batch.
    - The container install guide and `docker-compose.yml` now say images come only from releases, that image tags have no `v`, and that both `CONSOLE_IMAGE_TAG` and `OPENVOXSERVER_IMAGE_TAG` must be set.
  - **Corrected while checking:** deleting a user is not guarded against removing the last `rbac:admin` (only user-group changes are); OIDC misconfiguration disables SSO rather than stopping the console.
  - **Console bugs found and, at the owner's direction, fixed** (outside this change's scope, so not tracked as tasks here):
    - A webhook deploy ran on the request's context and was killed when the git host stopped waiting (GitHub: 10 s). It now runs detached: answered with its outcome within 5 s, otherwise `202` while it carries on (30 min limit). `internal/codemanager/webhook_detach_test.go`.
    - Deleting a user or role, unticking a role, or taking `rbac:admin` out of a role could remove the last administrator; only user-group changes were guarded. All now go through the same check and answer `409` with `reason: last-admin`. The rbac test helper keeps a standing admin so tests can clean up on a fresh database.
    - Pages updated to match: `deploy-on-push` (no caution; `202` documented), `set-up-roles`; guides `access` and `deploy-code`.
- [x] 4.2 Walk "Check a new installation end to end" and "Back up the console" on a fresh container install; fix divergences and record the walk-through in the guide review log in `marketing/README.md`

## 5. Write the Day 1 tasks

- [ ] 5.1 Write the Day 1 Access, Code and Classification tasks; verify the build passes and each was carried out on the dev stack
- [ ] 5.2 Write the Day 1 Nodes, Jobs and Patching and security tasks; verify the build passes and each was carried out on the dev stack with a real enrolled node
- [ ] 5.3 Declare and capture the screenshots the Day 1 tasks need, reusing existing shots where they show the same state; verify `make marketing-screenshots` captures them in every locale and theme

## 6. Write the Day 2 tasks

- [ ] 6.1 Write the Day 2 Access and Code tasks, including the failed-deploy and stale-code troubleshooting tasks with the real error and activity texts; verify the build passes and each failure was reproduced on the dev stack
- [ ] 6.2 Write the Day 2 Classification, Nodes and Jobs tasks; verify the build passes and each was carried out on the dev stack
- [ ] 6.3 Write the Day 2 Patching and security and Platform tasks; walk "Upgrade the console" and "Restore the console from backup" on a container install and record them in the guide review log; verify the build passes
- [ ] 6.4 Declare and capture the screenshots the Day 2 tasks need; verify capture in every locale and theme

## 7. Integration checks

- [ ] 7.1 Run `make test`, `make marketing` and `make marketing-a11y`; verify all pass with no new accepted exceptions
- [ ] 7.2 Look at the Tasks landing page and three task pages in English, one right-to-left and one CJK locale, both themes, desktop and phone width; record the review in `marketing/README.md`
- [ ] 7.3 Verify `openspec validate add-admin-task-guides --strict` passes

## Workflow follow-up

- Translate the task pages into every locale as a separate change once the wording has settled, then remove the separate coverage line if it is no longer useful.
- Archive this change after `add-site-guides` is archived, so `site-guides` exists as a main spec first.
