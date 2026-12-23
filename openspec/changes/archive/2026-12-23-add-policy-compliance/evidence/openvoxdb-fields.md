# Which openvoxdb fields say what (task 1.1)

Checked 2026-12-23 on a throwaway stack (openvoxserver, openvoxdb and
openvoxagent `latest`, openvox 8.29.0), since the dev openvoxdb held no nodes.
Each node made one kind of run.

| Run | status | noop | noop_pending | corrective_change |
| --- | --- | --- | --- | --- |
| nothing to do | unchanged | false | false | null |
| applied new code | changed | false | false | null |
| file edited by hand, then run | changed | false | false | **null** |
| `--noop` with changes to make | unchanged | true | true | null |
| `--noop` with nothing to change | unchanged | true | **false** | null |
| one resource with `noop => true` out of step | unchanged | **false** | true | null |
| failed resource | failed | false | false | null |

## corrective_change is never stored

The agent sets it (`corrective_change: true` in `last_run_report.yaml`, and
"(corrective)" in its log) and openvoxserver sends it. openvoxdb discards it:
`store-corrective-change?` in `puppetdb/scf/storage.clj` is `false` and nothing
in the open source build sets it; the column was for Puppet Enterprise. So it is
null on every node, report and event, whatever happened.

What survives is the event's message. The agent's `resource_harness.rb` ends it
with ` (corrective)`, a literal that is not passed through translation:

    events[certname, count()] {
      latest_report? = true and status = "success" and
      message ~ "\(corrective\)$" group by certname }

returned exactly the two nodes that had been edited by hand, and none of the
others. A no-op run's message ends `(noop) (corrective)`, so `status` is needed.

openvoxdb can drop events before reports (`resource-events-ttl`), so a changed
report with no events at all is the case where drift cannot be told.
