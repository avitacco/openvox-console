# Live verification

2026-12-23 (UTC), on a throwaway console with its own database, against the
dev stack's openvoxserver and openvoxdb, with two real node agents in
containers (Ubuntu, apt). MW Web holds both nodes, MW Databases only
`mwlive-a.test`. "Year-end freeze" was a blackout on MW Databases.

| Scenario | Result |
| --- | --- |
| A run naming both nodes, one in the freeze | 409, naming the node, the blackout and when it next opens; nothing started |
| A run on MW Web in the freeze | started on `mwlive-b.test`; the job lists `mwlive-a.test` as left out (`job-left-out.png`) |
| Override with a blank reason | 400 on `overrideReason` |
| Override with a reason | job 5 patched the node; the reason is on the job and in its `patch.triggered` audit entry |
| A dry run in the freeze | job 6 ran |
| A scheduled patch run due in the freeze | saved with a warning; the firing was skipped, naming the blackout |
| A scheduled patch run inside a window | firing started job 7, which patched both nodes in two batches |
| The window closes at 02:09 during a run begun at 02:08:54, batches of one | job 8: the first node finished at 02:09:09; the second was never started and names the window |

The patch runs asked for `tzdata`, which was current, so the nodes ran apt
and reported nothing to apply. Puppet runs on these nodes failed to compile,
because the dev server's ENC bridge points at another console; whether they
started, and on which nodes, is what was checked.

Not checked live: an AI agent request approved during a blackout, plans, and
windows across a clock change. Tests cover them.

## Transcript

Job 8's second node recorded:
`not started: mwlive-b.test is outside maintenance window "Closing", and does not open in the next year`

```
02:05:35 refused (409, {'closed': [{'certname': 'mwlive-a.test', 'window': 'Year-end freeze', 'windowId': 2, 'blackout': True, 'opensAt': '2026-12-25T00:00:00Z', 'timeZone': 'UTC'}], 'error': 'not allowed to change now: mwlive-a.test is in blackout "Year-end freeze", next open 2026-12-25 00:00 UTC', 'reason': 'window-closed'})
02:05:35 patch, blank reason (400, {'error': 'give a reason for overriding the maintenance window', 'field': 'overrideReason'})
02:05:36 override 200
02:05:54 JOB 5 succeeded {"id": 5, "kind": "patch", "status": "succeeded", "overrideReason": "CVE fix, change 4711"}
02:05:54    mwlive-a.test batch 1 succeeded  started 2026-12-22T21:05:36.026075-05:00 finished 2026-12-22T21:05:51.030628-05:00
02:05:54 dry run in the freeze
02:05:54 200
02:06:12 JOB 6 succeeded {"id": 6, "kind": "patch", "status": "succeeded"}
02:06:12    mwlive-a.test batch 1 succeeded  started 2026-12-22T21:05:54.065754-05:00 finished 2026-12-22T21:06:09.070349-05:00
02:06:12 schedule Freeze patching 201 warning: its next start, 2026-12-23 02:06 UTC, would be skipped: mwlive-a.test is in blackout "Year-end freeze", and does not open in the next year
02:06:39 firing {"id": 1, "dueAt": "2026-12-22T21:06:37-05:00", "firedAt": "2026-12-22T21:06:38.774984-05:00", "outcome": "skipped", "detail": "every matching node is closed: mwlive-a.test is in blackout \"Year-end freeze\", and does not open in the next year"}
02:06:39 delete window Patch Tuesday 204
02:06:39 delete window Spent window 204
02:06:39 delete window Year-end freeze 204
02:06:39 window Tonight 01:56 240 min 201
02:06:39 schedule Patching in the window 201 warning: None
02:07:21 firing {"id": 2, "dueAt": "2026-12-22T21:07:04-05:00", "firedAt": "2026-12-22T21:07:18.774477-05:00", "outcome": "started", "jobId": 7}
02:07:51 JOB 7 succeeded {"id": 7, "kind": "patch", "status": "succeeded"}
02:07:51    mwlive-a.test batch 1 succeeded  started 2026-12-22T21:07:18.876067-05:00 finished 2026-12-22T21:07:33.880836-05:00
02:07:51    mwlive-b.test batch 2 succeeded  started 2026-12-22T21:07:33.917449-05:00 finished 2026-12-22T21:07:48.922421-05:00
02:08:02 window Closing 01:54 15 min 201
02:08:54 patch run, window closes at 02:09 200
02:09:12 JOB 8 failed {"id": 8, "kind": "patch", "status": "failed"}
02:09:12    mwlive-a.test batch 1 succeeded  started 2026-12-22T21:08:54.09221-05:00 finished 2026-12-22T21:09:09.096493-05:00
02:09:12    mwlive-b.test batch 2 failed  started None finished 2026-12-22T21:09:09.130899-05:00
```
