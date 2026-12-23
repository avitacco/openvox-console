# Design

## Context

- `oscap xccdf eval` reads SCAP content on the node, needs root, takes from
  one to many minutes and writes XML results of several megabytes. It changes
  nothing unless told to remediate.
- The batch runner starts work on a node and polls it, with heartbeats and a
  silence limit. Patch runs use it for work of this length.
- The agent does one piece of work at a time.
- Node transport messages have a size limit, so raw results cannot be sent.

## Goals / Non-Goals

**Goals:** results that are honest about what was not checked; small enough to
keep for a fleet; never a change to a node.
**Non-Goals:** as listed in the proposal.

## Decisions

1. **Use what is on the node.** The agent runs the installed `oscap` with the
   data stream matching its OS from the standard content directory. The
   console sends a profile ID, never a path or arguments, and the agent
   accepts only profiles it lists itself. Alternative: shipping content with
   the console - rejected for size, licensing and staleness.

2. **Never remediate, never fetch.** The command is fixed without
   `--remediate` or `--fetch-remote-resources`; a test asserts it. It runs at
   low CPU and I/O priority with a one-hour limit.

3. **The agent reduces results**: a list of rule ID and outcome, the score,
   and the content's version and digest. Rule titles, severity and text are
   sent once per content digest and profile, in parts, when the console lacks
   them. (Per profile because the texts contain values the profile sets.)

4. **Outcomes** are kept as OpenSCAP gives them. The percentage is pass over
   pass plus fail. Error, unknown and not checked are counted beside it and
   never as passes. A node is **not scanned** when it lacks the tool, the
   content or the profile, with which one stated.

5. **Profiles are assigned by name per OS.** An assignment is a node group, a
   profile such as `cis_server_l1`, and an interval from 1 to 30 days. Profile
   names are common within an OS family but not across families, as
   `evidence/scanner.md` shows: a mixed group needs one assignment per family,
   and a node whose content lacks the profile is not scanned for it, with that
   reason. Which profiles each node has is asked once a day and kept, so that
   the form can say how many have one. Several assignments can apply to a node; each is scanned.
   Systems also share a name with different titles, so a title is given only
   when the nodes concerned agree on it, and otherwise all of them.

6. **Scans are jobs** of kind `benchmark`, 10 nodes at a time by default.
   Being read-only they are not held to maintenance windows. Automatic scans
   run under a lease in `orchestrator` and `all` modes and spread over the
   interval; a node that is busy or offline is tried on the next pass, and one
   whose scan failed after a day. A pass takes a node for one profile only. The
   job says that a node was scanned, not how it did: its readers need not hold
   `compliance:read`.

7. **Storage.** The latest outcomes per node and profile as one JSONB value,
   and a summary row per scan for the trend, kept 13 months. Older detail is
   not kept.

8. **Exceptions** name a profile's rule and a node or group, with a reason and
   an end date of at most a year. The rule still shows as failing, marked as
   excepted, and figures are shown with and without exceptions. An exception
   that has ended stops applying at once.

9. **Access.** `compliance:read` for results: knowing how a node is weak is
   more sensitive than an inventory. `compliance:manage` for assignments and
   exceptions, within node scope. Starting a scan needs `orchestrator:run`.
   All are audited.

## Risks / Trade-offs

- [Distributions differ in content; some lag or lack profiles] -> the guide
  lists what was tested and how to install the project's own content, which
  Debian and Ubuntu need, and the assignment form shows how many nodes have the
  profile.
- [A content update changes the rules, so a trend jumps] -> the version is
  kept per scan and marked on the trend.
- [Scans slow a busy node] -> low priority, and the time of the last scan is
  shown so that an operator can judge it.
- [Users read a pass as certified] -> profiles are described as aligned with a
  benchmark, on the page and in the guide.
