# Tasks

## 1. Server image

- [x] 1.1 Write `openvoxserver-init/20-console-access.sh` with the rules, certificate name order and safe write of design Decision 1, and remove the two scripts it replaces from the directory and `Dockerfile.openvoxserver`; verify with unit tests over 8.x- and 9.x-shaped `auth.conf` files: added once, renamed, previews on then off, old rules replaced, second run changes nothing, unwritable file logged with exit 0 and no change
- [ ] 1.2 Run those tests where Ruby with hocon exists, inside the server image, as part of CI; verify the CI log shows them run and not skipped
- [x] 1.3 Pin the base image by tag and digest, and default the development override to the same version; verify the built image's version label matches and a second build gives the same base digest
- [x] 1.4 Pass `CONSOLE_CERTNAME` through `docker-compose.yml`, document it in `.env.example` and `install/containers.md`, and keep `CLASS_DISCOVERY_CERTNAME` working; verify `docker compose config` for neither, either and both set
- [x] 1.5 Start the built image and check by certificate: console 204, other node 403, server's own 204, classes 200, previews refused by default; verify again after a restart and a recreate, and on the 8.x upstream image with the script mounted
- [ ] 1.6 Add `.github/dependabot.yml` for the Dockerfiles; verify GitHub accepts it and lists the pinned image

## 2. Recording live state

- [x] 2.1 Add the migration for `activation` and `activation_detail`; verify it applies up and down on a database with existing deploys, which read as unknown
- [x] 2.2 Make the cache clear return a per-server result and store it with the deploy; verify tests for all accepted, one refused, one unreachable, discovery failed, and nothing configured
- [x] 2.3 Return the new fields and the filter from the API, webhook response included, with `status` unchanged; verify handler tests, including a rejected filter value

## 3. Retry

- [x] 3.1 Add `POST /api/v1/code-deploys/{id}/activate` under the environment's lease, publishing the deployed event on success; verify tests for success, still refused, superseded, deploy running, unknown id and missing permission, and that no code is fetched
- [x] 3.2 Record retries in the activity and audit logs; verify with tests for both outcomes

## 4. Checking access

- [x] 4.1 Add the background check of design Decision 5; verify tests that it uses only the reserved name, tells refused from unreachable, clears a warning after recovery, and does not delay startup when a server hangs
- [x] 4.2 Log clear warnings naming the server and the fix, and warn at startup when code deployment is configured without `CONSOLE_PUPPET_SERVER_URL`; verify the log lines in tests
- [x] 4.3 Report Puppet servers in the stack status and on the Status page; verify tests for healthy, degraded, unreachable and not configured
- [x] 4.4 Serve the last check to users with `code:read` for the Code page; verify the permission in a test

## 5. Code page

- [x] 5.1 Show live state, reasons and **Retry** in the deploy history, and add the filter; verify in a browser with each state, in light and dark, at phone width and in Arabic, and that **Retry** is absent without `code:deploy`
- [x] 5.2 Show "not live" on repositories and at once after starting a deploy; verify in a browser against a server that refuses
- [x] 5.3 Add the access banner; verify it appears with the rule removed and goes after the rule is restored and the next check runs
- [x] 5.4 Extract the new text and translate it in every console language; verify the catalogue status shows none of it missing
- [x] 5.5 Update `use/deploy-code.md` with live state, **Retry** and the banner, and refresh its screenshot; verify the site builds and the accessibility audit finds nothing new

## 6. End-to-end test

- [x] 6.1 Write `test/e2e` and its compose override for the five steps of design Decision 3; verify it passes on images built from the branch, and record how long it takes (passes; 2 min 26 s with the images built, on a development machine)
- [x] 6.2 Verify it would have caught this bug: run it with the 0.7.0 server image and record that step 2 fails (fails, and earlier than step 2: the first deploy is refused with a 403, reported as not live, and the node does not get v1)
- [ ] 6.3 Add the reusable `e2e.yml` with logs uploaded on failure, and call it from `ci.yml` for the listed paths; verify it runs on this change's pull request
- [ ] 6.4 Make both image jobs in `release.yml` need it; verify with a prerelease tag that images are published only after it passes, and by review of the job graph that a failure stops them

## 7. Package installs and operations

- [x] 7.1 Add the environment cache rule, its check and what a 403 means to `install/packages.md`; verify by following it on a package install of OpenVox Server 9 with a `console` certificate
- [x] 7.2 Describe `OPENVOXSERVER_ENVIRONMENT_TIMEOUT=0` and its cost in `install/containers.md`; verify the setting on the built image
- [x] 7.3 Correct `operations.md` on who may clear the cache in versions 8 and 9, and describe live state and the check; verify no text still says any certificate is allowed

## 8. Integration check

- [x] 8.1 Upgrade a stack from 0.7.0 with existing deploys to the new images; verify the first deploy is live, a node gets its code with no restart, and older deploys show no warning
- [x] 8.2 Run the full Go, frontend and site checks and `openspec validate reliable-code-activation --strict`; verify all pass
