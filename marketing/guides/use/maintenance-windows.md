---
title: Set maintenance windows and blackouts
summary: Say when the nodes of a node group may be changed and when they may not, and have every job held to it.
order: 12
---

A **maintenance window** says when the nodes of a node group may be
changed. A **blackout** says when they may not. The console refuses a job
that would change a node outside its window or during a blackout, whether a
person, a [schedule](schedule-jobs.html) or an approved
[AI agent request](agents.html) starts it.

> [!WARNING]
> Windows do not stop the runs Puppet starts by itself on each node, every
> half hour unless you changed it. Those are started by the node, not by
> the console, and carry on as usual: code you deploy during a blackout
> still reaches the nodes. To freeze those too, hold back the
> [deploy](deploy-code.html).

With no windows, jobs can start on any node at any time.

## What is held

| Held to windows | Never held |
| --- | --- |
| Puppet runs | No-op runs |
| Tasks | Plans in which every step is a no-op run |
| [Plans](run-plans.html) and [plans from code](code-plans.html) | Dry runs of a patch run or a Puppet agent upgrade |
| [Patch runs](patching.html#patch-nodes) | Scans for pending updates |
| Upgrades of the Puppet agent | A new node's first run, and enrolling an agentless host |

A task is always held, even one that only reads, because the console cannot
tell which those are. Upgrades of the console's own
[node agent](agent-upgrades.html) are not held.

A window or a blackout can cover **every job**, or **patch runs only**.

## Create a window

Managing windows needs `windows:manage`, and seeing them needs
`orchestrator:read`. If your role is granted on particular node groups,
you can attach windows only to those groups.

Open **Jobs**, then **Maintenance windows**, then **New window**.

1. Give it a **Name**. Refusals show it.
2. Choose whether it is a **maintenance window** or a **blackout**.
3. Choose its **node groups**. It applies to every node in them, and in the
   groups beneath them.
4. Choose whether it covers every job or only patch runs.
5. Choose when it recurs: every week on the days you tick, every month on
   the first, second, third, fourth or last such weekday, or once.
6. Choose the **start time**, how long it **lasts** (15 minutes to 7 days)
   and the **time zone**.

"Patch Tuesday" is every month, second Tuesday. A window may run past
midnight, and belongs to the day it starts on.

The start time is local to the time zone you choose. A window at 02:00 in
Europe/Berlin opens at 02:00 there in summer and in winter. On a day when
the clocks skip its start time, it starts at the first moment after the
skip.

> [!WARNING]
> A maintenance window that happens **once** keeps its nodes closed after it
> is over, because there is no later opening. The list marks it **Over**.
> Change it or delete it when you are done. A one-off blackout has no such
> effect: when it ends, it no longer matters.

A node group that has a window cannot be deleted. Remove the group from the
window first.

## Whether a node is open

The console decides in this order:

1. If any blackout of any of the node's groups is under way, the node is
   **closed**.
2. If no maintenance window applies to it, it is **open**.
3. Otherwise it is open while it is inside one of its maintenance windows.

Two rules cover a node in several groups:

- **A group's own maintenance windows replace those of the groups above
  it.** If All Nodes opens every night and its child Databases opens on
  Sundays only, a database node is closed on Monday night. Blackouts are
  not replaced: one on All Nodes closes every node.
- **A node in unrelated groups must be open in each.** If Web and Payments
  both have maintenance windows, a node in both is open only when a window
  of each is.

A node's page shows whether it is open for jobs and for patch runs, why
not, and when that next changes. If a node's windows never coincide in the
next year, its page and the **Maintenance windows** page say so.

## What happens on a closed node

- **Nodes you name** in a list are all or nothing. If one is closed,
  nothing starts, and the refusal names it, its window and when it next
  opens.
- **A query or a node group** starts on the nodes that are open. The job
  lists the ones left out, and why. If all are closed, nothing starts.
- **A schedule** that comes due on closed nodes is recorded as
  **Skipped**, naming the window. It is not started later, when the window
  opens. See [Schedules and windows](#schedules-and-windows).
- **A plan** is judged when it starts. A window closing halfway does not
  stop the steps that remain.
- **A patch run**, and an upgrade of the Puppet agent, check again before
  each batch. When the window closes, nodes already being patched finish,
  and the rest are recorded as not started. Those nodes count as failed, so
  the job does too.

If windows exist and the console cannot work out which nodes are open,
because openvoxdb cannot be reached, for example, it refuses the job rather
than guess.

## Override a window

In an emergency, someone with `windows:override` for the nodes can start a
job on closed ones. The dialog shows which nodes are closed and asks for a
**reason**. The reason is kept with the job, shown on its page and written
to the audit log. A patch run that was started with a reason also carries on
when the window closes.

Schedules and AI agents can never override a window.

## Schedules and windows

When you save a schedule, the console warns you if one of its coming starts
would fall while its nodes are closed. It saves the schedule all the same.

> [!NOTE]
> A schedule that repeats every day or week keeps its time in UTC, while a
> window keeps its local time. Where the clocks change, the schedule moves by
> an hour against the window. Start it at least an hour inside the window,
> on the side it will move towards, or it will be skipped for half the year.
> For example, for a window from 02:00 to 06:00, a schedule at 04:00 stays
> inside all year.

## Through the API

```sh
curl -X POST https://console.example.com/api/v1/windows \
  -H "Authorization: Bearer <access token>" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Patch Tuesday",
       "kind":"maintenance",
       "covers":"patch",
       "groupIds":[12],
       "timeZone":"Europe/Berlin",
       "recurrence":"monthly",
       "weekdays":[2],
       "week":2,
       "startTime":"22:00",
       "durationMinutes":240}'
```

`kind` is `maintenance` or `blackout`, and `covers` is `all` or `patch`.
`recurrence` is `weekly` (with `weekdays`, where 0 is Sunday), `monthly`
(with one of `weekdays`, and `week` from 1 to 4, or -1 for the last) or
`once` (with a `date` such as `2026-12-24`).

| Request | Does |
| --- | --- |
| `GET /api/v1/windows` | lists the windows, with whether each is under way and when it next is |
| `GET`, `PUT` and `DELETE /api/v1/windows/<id>` | reads, replaces or deletes one |
| `GET /api/v1/windows/nodes/<certname>` | whether a node is open, why not, and when that changes |
| `GET /api/v1/windows/never-open` | the nodes that do not open in the next year |

A job held by a window is refused with `409`, with `reason` set to
`window-closed` and the closed nodes in `closed`. To override, send the
request again with an `overrideReason`.
