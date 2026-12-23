# Design

## Context

- openvoxserver's `POST /puppet/v4/catalog` compiles for a given certname,
  environment and facts, and with both `persistence` flags off stores neither
  facts nor catalog. Its stock `auth.conf` denies it to everyone (checked on
  the dev stack); `/puppet/v3/file_metadata` is open to any certificate.
- The console already calls openvoxserver with its own certificate
  (`internal/taskcatalog`) and already adds one `auth.conf` rule by script.
- Branches are deployed as environments, so the code to compare is on the
  server already.
- Compiling is the server's most expensive work and competes with real runs.

## Goals / Non-Goals

**Goals:** differences caused by the code and nothing else; no effect on
nodes; bounded load on the server; no secrets shown.
**Non-Goals:** as listed in the proposal.

## Decisions

1. **Compile both sides now.** Each node is compiled in the base and the
   candidate environment, back to back, with the same facts from openvoxdb.
   Alternative: comparing with the last stored catalog - rejected, it differs
   by facts, time and classification too, and stored catalogs may be missing.

2. **Force the environment** with the request's
   `prefer_requested_environment` option, since classification would otherwise
   choose it. Classes still come from the console's node groups. Task 1.1
   proves this on OpenVox 8 before anything is built on it. Trusted facts go
   in the request's own `trusted_facts` field: the server ignores any among
   the facts, and `$trusted` is otherwise undefined.

3. **Access is opt-in.** The rule lets the console's certificate, and no
   other, compile any node's catalog, which includes that node's secrets. The
   container script adds it only when `CATALOG_PREVIEW_CERTNAME` is set.
   Without it the page explains what to add.

4. **What is compared.** Resources by type and title; parameters; containment
   and relationship edges only when their resources are otherwise unchanged.
   Tags, file and line are ignored. For `File` resources with a `puppet:///`
   source, checksums are compared through file metadata for each environment,
   cached per path. Recursive directories are marked as not compared.
   Parameters that differ only in the environment's own name are not changes,
   since they vanish on merging; their number is shown.

5. **Secrets.** Parameters marked sensitive show only that they changed. So do
   parameters whose names match a fixed list (`password`, `secret`, `token`,
   `private_key` and similar), because older modules do not mark them. A
   value found to be secret is also hidden wherever else it appears, error
   messages included. File
   `content` is shown as a text diff to callers with `nodes:read`, up to
   64 KiB, changed lines only: the lines around them can be particular to one
   node, and would keep nodes with the same change apart. Full catalogs are held in memory only and never stored or logged.

6. **Load.** Two compiles at once by default, set by
   `CONSOLE_PREVIEW_CONCURRENCY`; one preview runs at a time and others wait.
   The plan was four. A stock server runs at most four, so four left nothing
   for agents: other compiles took 2.3 times as long, against 1.5 at two, and
   the preview was only 12% faster (see `evidence/`).
   Each compile has a 5-minute limit. A preview covers up to 2,000 nodes, or a
   sample: one node per distinct set of matching groups.

7. **Following.** The instance that takes the request runs it, with a
   heartbeat and the same ten-minute reaping rule as patch runs. A preview is
   not a job: it has no targets acted on, so it has its own table and page.

8. **Results** are stored per node as an outcome and the digest of a
   difference, which is stored once per preview; equal digests are one group on
   the page. Besides broken, changed and unchanged, a node can be repaired
   (compiles only with the change), failing in both, or not compared, with the
   reason. Kept 30 days.

9. **Access.** `code:preview` starts one, over the caller's node scope;
   reading a result also needs `nodes:read`, and shows only nodes in scope.
   Service tokens may hold it, which is how a pipeline uses it. The API
   returns a count for each outcome for a pipeline to judge.

## Risks / Trade-offs

- [Functions that act during compilation, such as `generate`, run] -> stated
  in the guide; this is true of any compile.
- [Code that is not deterministic shows false differences] -> a base-to-base
  check on the first five nodes, a sample of the groups first, marks such
  parameters as unstable. Up to 50 more nodes are checked the same way when
  one shows a difference not seen before.
- [Exported resource collectors depend on openvoxdb's present state] -> both
  sides read the same state, so differences still come from code.
- [An agent-specified environment or a compile-time function calling the
  console] -> unaffected: both sides classify alike.
