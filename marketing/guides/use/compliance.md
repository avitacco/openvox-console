---
title: Report on compliance
summary: See how much of the fleet matches its Puppet code, what keeps drifting, and how that changes over time, and export it.
order: 14
---

The **Compliance** page answers three questions from the reports your nodes
already send: how many nodes match their Puppet code, what Puppet keeps
having to put back, and whether that is better than last month.

"Compliant" here means only that a node does what its code says. Whether
that code makes the node secure is a different question. For that, the
**Benchmarks** tab [scans nodes against a security
benchmark](benchmark-scans.html).

Reading the page needs `nodes:read`. A role limited to some node groups
sees figures, history and exports for the nodes in them only. Choosing a
group on the page needs `classifier:read` as well.

## What each state means

Every node is in one state, the first of these that applies:

| State | When |
| --- | --- |
| Not reporting | It has never sent a report, or the last is older than the [reporting limit](#change-the-reporting-limit). What that report said no longer counts. |
| Failed | Its last run failed. |
| Changes pending | Its last run was no-op, or some of its resources were, and left changes unmade. |
| Drift corrected | Its last run put back something that had been changed outside Puppet. |
| Compliant | Anything else. A run that applied new code is compliant: the node matches it now. |

Compliant and drift corrected nodes both match their code, and make up the
percentage at the top. A node with corrected drift matches now, but did not
before the run, so it is always counted separately too.

The page also points out two kinds of node whose state says less than it
seems to:

- **Unmanaged** nodes get no class from any node group. They match code
  that asks nothing of them. A node that gets its classes only from
  `site.pp` or Hiera is listed here as well, since the console does not
  see those.
- Nodes that **changed something, with the details gone**. openvoxdb can
  drop what a run changed before it drops the report. Such a node counts
  as compliant, and whether it had drifted cannot be told.

## Find what keeps drifting

**What drifted** lists the resources Puppet corrected on most nodes in the
past seven days. **Show nodes** gives the nodes, each with a link to the
report that says what was changed back.

The same file on many nodes usually means that something else manages it: a
package's own scripts, another tool, or a person with a habit. A resource
corrected on every run of one node is more often a mistake in its code.

If openvoxdb keeps reports for less than seven days, only what it still has
is counted.

## Follow it over time

The console records every node's state once a day, just after midnight UTC,
and keeps 13 months. The history starts on the day you install a version
with this page. Earlier days cannot be worked out.

- A break in the line is a day on which nothing was recorded, because no
  console, or no openvoxdb, was running all that day. It is never filled in.
  If the console comes back later the same day, the day is recorded then.
- With a group chosen, past days show the nodes that are in the group now.
  Which nodes were in it then is not recorded.

If you split the console into several instances, one of them has to run in
`all` or `worker` mode for days to be recorded. See
[Run modes](run-modes.html).

## Export it

Both exports are CSV files, limited as the page is: to your nodes, the
group and the state chosen.

- **Export these nodes** has one row per node: its state, last report,
  the reason, and whether it is managed.
- **Export the daily history** has one row per node per day, for the period
  chosen above the chart.

A value that a spreadsheet would run as a formula is written with a quote
in front of it, so it shows as text.

To fetch the same file from a script, use a [service
token](access.html) whose role has `nodes:read`:

```sh
curl -fsS -H "Authorization: Bearer $COMPLIANCE_TOKEN" \
  -o compliance.csv \
  "https://console.example.com/api/v1/compliance/policy/export/history?days=30"
```

`export/nodes` gives the current states. Both take `group`, a node group's
ID, and `state`: `compliant`, `corrected`, `pending`, `failed` or
`not_reporting`. Keep the `-f`: a file that breaks off part way is then an
error, not a short file.

## Change the reporting limit

A node with no report for 24 hours is not reporting. If your nodes run
Puppet less often than daily, raise the limit under **Reporting limit**,
from 1 hour to 30 days. That needs `nodes:manage`.

The limit is the same for every node and everyone. Days already in the
history keep the state they were given.
