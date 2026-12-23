# Live checks, 23 December 2026

A throwaway stack: openvoxserver, openvoxdb and Postgres in containers, 8
real nodes with the Puppet agent, and 10,000 generated nodes with facts and
reports loaded through openvoxdb's command API. The console ran as a built
binary against its own Postgres.

## Drift on a real node

`same.test`, from the export, around a hand edit of `/etc/app.conf`:

| Moment | State | Reason |
| --- | --- | --- |
| Before | compliant | its last run had nothing to change |
| File edited, then `puppet agent -t` | drift corrected | its last run put back something changed outside Puppet |
| Next run | compliant | its last run had nothing to change |

The drift list named `File[/etc/app.conf]` with a link to that report. The
other real nodes covered failed, no-op with and without changes, and partly
no-op runs, each in the state the spec gives it.

## Not reporting

Seven real nodes ran Puppet last at 13:40 UTC and `same.test` at 13:57. With
the limit at 1 hour, all eight kept their states at 14:04. At 14:41 the seven
were "not reporting, its last report is older than the limit", whatever they
had been (failed, corrected, pending, compliant), and `same.test` was still
compliant. The 200 generated nodes with old reports were not reporting at the
24 hour default.

## 10,008 nodes, 13 months of history (3.95 million rows, 589 MB)

| Request | Time |
| --- | --- |
| Figures and first page of nodes | 1.2 s |
| The same, one group of 2,500 nodes | 2.0 s |
| What drifted | 0.09 s |
| Trend, 90 days / 13 months | 0.1 s / 0.4 s |
| Trend, 13 months, one group | 3.8 s |
| Export of nodes (0.9 MB) | 1.1 s |
| Export of the whole history (175 MB) | 3.2 s |
| Daily record of 10,008 nodes, from starting the console | 0.5 s |

The console used 210 MB of memory after the 175 MB export.

A user limited to one group first waited 7.7 s, and again whenever the 30
second scope cache ran out, on any page: the scope lookup fetched every fact
of every node. It now fetches only the facts that rules use, as the group
filter does: 1.9 s. The nodes in scope were compared before and after, and
with the group's own list, and are the same 2,500.

## Also seen

- Two instances started together with the day not yet recorded: one
  recorded it, once, with 10,008 nodes.
- openvoxdb stopped: figures, drift and exports answer 502 and the page says
  so, with no figures shown. The history still shows.
- A user with `nodes:read` on one group saw 2,500 nodes on the page and in
  the export, no settings, and got 403 for changing the limit.
- Browser: English, German, Arabic, dark theme, tablet width. At phone width
  the console's side menu leaves no room for any page, this one included.
- Demo history written twice to an empty database: 119 days both times.
