# Design

## Context

- openvoxdb's node record carries the latest report's status and time, whether
  the run was no-op and whether changes were pending. Its corrective-change
  flag is always null: open source openvoxdb discards the value. The text the
  agent puts at the end of a corrected event's message, "(corrective)", is
  kept and is not translated (see `evidence/openvoxdb-fields.md`).
- openvoxdb drops reports after its own retention, 14 days by default, so a
  trend needs its own store.
- Scoped readers must only see figures for nodes in their groups.

## Goals / Non-Goals

**Goals:** one unambiguous state per node; figures that add up; a trend.
**Non-Goals:** as listed in the proposal.

## Decisions

1. **States**, the first that applies:

   | State | When |
   | --- | --- |
   | not reporting | no report, or the last is older than the limit |
   | failed | the last run failed |
   | changes pending | the last run, or part of it, was no-op and left changes unmade |
   | drift corrected | the last run put back something changed outside Puppet |
   | compliant | anything else |

   A run that applied new code is compliant: the node now matches it. Drift
   corrected counts as **matching** in the percentage and is always shown
   separately, since it matches now but did not before the run. A no-op run
   that found nothing to change is compliant: it has just been checked.

   A run corrected drift when one of its successful events has a message ending
   "(corrective)", or the flag itself, should openvoxdb ever keep it.

2. **The reporting limit** is one setting, 24 hours by default, from 1 hour to
   30 days, changed with `nodes:manage`.

3. **Unknown is not good.** When the last run changed something but openvoxdb no
   longer has its events, the node is compliant, with a note that drift cannot
   be told. If openvoxdb cannot be
   read the page fails; it never shows a partial fleet as the whole.

4. **History is one row per node per day**: certname, date, state. Totals
   could not be filtered by a reader's scope. 10,000 nodes for 13 months is
   about 4 million small rows, partitioned by month so that expiry is a
   dropped partition. Alternative: totals per group - rejected for scope, and
   because groups change.

5. **History by group uses present membership**, and the page says so. Past
   membership is not recorded anywhere.

6. **The daily snapshot** runs shortly after 00:00 UTC under a lease. A missed
   day is a gap, not a guess; one still possible the same day is taken when
   the console returns.

7. **Most-drifted resources** come from openvoxdb events of the past seven
   days where the change was corrective, or the time openvoxdb keeps if less.

8. **Export** is CSV, streamed, scoped as the page is. Cells beginning with
   `=`, `+`, `-` or `@` are prefixed, so a spreadsheet does not run them.

## Risks / Trade-offs

- [Readers take "compliant" to mean secure] -> the page and guide say it
  means "matches its Puppet code", and link to benchmark results once they
  exist.
- [A node with an empty catalog is compliant] -> nodes with no classes from
  any group are flagged as unmanaged beside the figures.
