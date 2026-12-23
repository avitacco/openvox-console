# Design

## Context

- `orchestrator.Starter` checks and starts every operator job: HTTP handlers,
  the scheduler, approved agent requests and code plan steps. The one start
  outside it is the first run of a newly connected node (`internal/app`).
- A named node list is refused whole if any node is out of scope; a query or
  group target is narrowed instead.
- The batch runner (`batchrun.go`) starts patch and Puppet agent upgrade
  batches one at a time, so it has a natural point to look at the clock.
- The scheduler repeats on fixed UTC intervals and uses the database clock.

## Goals / Non-Goals

**Goals:** one gate no start path can miss; correct across clock changes; an
explanation for every refusal.

**Non-Goals:** as listed in the proposal.

## Decisions

1. **One gate in `Starter`**, after targets resolve and before a job is
   recorded. A test enumerates the start methods so that a new one without the
   gate fails. Alternative: checking in each handler - rejected, the scheduler
   and agent requests would need their own copies.

2. **Which windows apply to a node.** Membership comes from
   `classifier.Tree`, as it does for access scope.
   - Blackouts accumulate: any one that is active closes the node.
   - Maintenance windows: a group's own replace those of its ancestors, so
     "Databases: Sunday only" beneath "All Nodes: every night" means Sunday.
     Between unrelated groups the node must be open in **each**.
   - No maintenance window anywhere means open.
   Alternative: the union of all windows - rejected, adding a node to a group
   could silently loosen a stricter rule. The cost is that two unrelated
   groups can leave a node never open; the UI warns about such nodes.

3. **Recurrence** is weekly (days), monthly (nth or last weekday) or one-off,
   with a local start time, a duration from 15 minutes to 7 days, and an IANA
   zone. Occurrences are computed in that zone, so 02:00 stays 02:00 across a
   clock change; a start that does not exist moves to the first valid moment.
   The binary embeds `time/tzdata`, since the image may have no zone files.
   Alternative: cron or iCal strings - rejected, they are hard to read back.

4. **What is held.** Puppet runs, tasks, plans, patch runs and Puppet agent
   upgrades, unless a window is limited to patching. Exempt: no-op runs, dry
   runs, a plan whose every step is a no-op run, scans, enrolment, and a new
   node's first run. A task is always held: the console cannot tell a
   read-only one. Agentless targets are held through their pins.

5. **Closed nodes.** Named nodes: the whole request is refused, naming each
   node, the window, and its next opening. Query or group: the job starts on
   the open nodes and records the ones left out; if none is open it is
   refused. This follows how scope already treats the two.

6. **Plans are judged once, at the plan's start time.** Later steps, including
   code plan steps whose targets are not known until then, are evaluated as of
   that moment. Stopping a plan halfway because a window closed could leave a
   service drained and not restored. Patch runs differ: each batch is
   independent, so the batch runner rechecks before every batch and records
   closed nodes as not started.

7. **Override.** `overrideReason` on a start, requiring `windows:override` for
   every closed node, evaluated with the usual node scope. The reason is kept
   on the job and in the audit entry, and covers the whole job including later
   batches. Schedules cannot store one. Agent tokens cannot carry the
   permission, and approving a request does not override: approval already
   re-checks the start, so a closed window refuses it there.

8. **Managing windows** needs `windows:manage`. A caller limited to some node
   groups can only attach windows to groups within them, and cannot change a
   window that is also attached elsewhere. Reading needs `orchestrator:read`.
   A group with a window attached cannot be deleted, as with roles.

9. **Fail closed.** If windows cannot be evaluated (openvoxdb is down, so
   group membership is unknown), a held job is refused, saying so. When no
   windows exist the gate returns before reading facts, so consoles that do
   not use the feature gain no new dependency.

10. **Scheduled patch runs** add kind `patch` to schedules, storing the patch
    options and going through `CheckPatch`/`StartPatch`. Saving any schedule
    whose next start is in a closed window succeeds with a warning.

## Risks / Trade-offs

- [Daily schedules drift an hour against zone-aware windows when clocks
  change] -> the save warning looks at the next year's starts, and the guide
  explains it. Zone-aware schedules are a separate change.
- [Operators assume windows stop Puppet's periodic runs] -> stated on the
  windows page and at the top of the guide.
- [Evaluating a large fleet on each start] -> only the job's targets are
  evaluated, with one tree build.

## Migration Plan

Additive migration; down removes patch schedules before restoring the kind
constraint. New permissions are not added to existing roles, as documented.

## Open Questions

None that block the work.
