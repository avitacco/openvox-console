# Evidence

Everything here ran on throwaway containers with their own CA, openvoxdb
and databases. The development stack was not touched.

## 1.1 The approach

One node, two environments, through `POST /puppet/v4/catalog`:

| Question | Result |
| --- | --- |
| Does the requested environment win over classification? | Yes with `prefer_requested_environment`. Without it, the classifier's `production` was compiled |
| Do node group classes still apply? | Yes |
| Are trusted facts honoured? | Yes (certname, authenticated, extension `pp_role`), but only from the request's `trusted_facts`. Sent among the facts alone, `$trusted` is undefined |
| Does openvoxdb stay the same? | Yes: catalogs, factsets, nodes and reports identical before and after. A control with persistence on was noticed |
| An environment that is not there | 500, "Could not find a directory environment named" |
| Another certificate | 403 |
| File contents | `file_metadata` gives a sha256 per environment, 404 when missing, and only a `ctime` for a directory |
| Secrets | arrive in the clear, marked by `sensitive_parameters` or `__ptype: Sensitive`; the console has to hide them |

`internal/preview/testdata/cat-*.json` are two of these answers.

## 1.2 The rule

- `openvoxserver-init/catalog_previews_script_test.go` passes on the host
  and inside the real server image, where the part that edits `auth.conf`
  can run.
- An image built from `Dockerfile.openvoxserver`, container created without
  `CATALOG_PREVIEW_CERTNAME`: no rule in `auth.conf`, and the console says
  previews are not allowed and shows the rule. Recreated with it set to
  `console`: the rule is there and previews run.

## 5.2 A branch, live

48 nodes, 400 `file` resources each. `feature_x` changes `/etc/app.conf`
and a service, changes the contents of a served file and no manifest for it,
changes two secrets, and includes a class that does not exist for `db01`.
`legacy01` compiles in neither environment.

| Result | Nodes |
| --- | --- |
| Broken by the change | 1, `db01.test`, with the server's message |
| Changed | 41, as one group: `File[/etc/app.conf]` (`port=80` to `port=8080`), `File[/etc/motd]` (contents), `Service[web]` (running to stopped), `Class[Web]` `pw` and `User[app]` `password` (differ, not shown) |
| Failing in both | 1, `legacy01.test` |
| Unchanged | 5, which do not have the class |

- `Notify[random]`, which prints a new UUID in every compile, was found and
  left out. `/etc/tree`, a recursive directory, was listed as not compared.
- openvoxdb unchanged: 1 catalog, 48 factsets, 48 nodes and 1 report with the
  same hashes before and after.
- Neither secret is in a dump of the console's database or in its log.
- Two environments with the same code: 3 of 3 nodes unchanged.
- A second preview started meanwhile was `queued` until the first ended.
- Sample: 4 nodes of 48, one for each set of node groups.
- Cancelled after six seconds: 13 results kept, 35 nodes pending, and the
  same three seconds later.
- The guide's pipeline script, with a service token holding `code:preview`
  and `nodes:read`: exit 1 for `feature_x`, 0 for the same code, 22 for an
  environment that is not deployed.

The first run also had a node whose stored trusted facts had no certname. It
failed in both environments on the server. The console now sends a minimal
set for such a node, and it was compared in the later runs.

### Load

The same preview on a server with four JRuby instances (the stock maximum)
and 12 CPUs, warmed up, with one other client compiling a catalog again and
again:

| Compiles at once | Preview took | Server CPU | Other compile, median | Worst |
| --- | --- | --- | --- | --- |
| none | - | - | 0.52 s | 0.61 s |
| 2 | 36.5 s | 133 s | 0.81 s | 1.22 s |
| 4 | 32.1 s | 182 s | 1.21 s | 2.10 s |

One run each, so the figures are rough. The run at four came last, on the
warmest server, which favours it. Four was the planned default; it is now two.

## 4.1 In a browser

Start form, progress, result, list and the "not allowed" state were checked
in Chromium in English and German, and the list and result in Arabic
(right to left). Fixed on the way: a user name and a date that ran into each
other in Arabic, and a heading translated as a verb.
