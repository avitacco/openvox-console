# Live checks, 23 December 2026

A throwaway stack: the console in a container with its own Postgres and
openvoxdb, and the node agent with its own certificate in containers of Rocky
8, 9 and 10, Debian 12 and 13, and Ubuntu 22.04 and 24.04, plus a Rocky 9
that began without a scanner. Content 0.1.83.

## Figures against `oscap`'s own report

Each node was scanned through the console, then by hand with `oscap xccdf
eval`, and the results counted from its XML. All eight were the same, and so
were the scores.

| Node | Profile | pass | fail | unknown | not applicable | score |
| --- | --- | --- | --- | --- | --- | --- |
| rocky8 | `cis_server_l1` | 82 | 10 | 0 | 248 | 85.381943 |
| rocky9 | `cis_server_l1` | 72 | 9 | 0 | 214 | 84.635414 |
| rocky10 | `cis_server_l1` | 77 | 10 | 0 | 237 | 83.506943 |
| bare9 | `cis_server_l1` | 70 | 5 | 0 | 220 | 87.847221 |
| deb12 | `cis_level1_server` | 133 | 12 | 1 | 257 | 74.720238 |
| deb13 | `cis_level1_server` | 157 | 13 | 0 | 256 | 80.720238 |
| ubu22 | `cis_level1_server` | 131 | 12 | 0 | 255 | 82.220238 |
| ubu24 | `cis_level1_server` | 134 | 13 | 1 | 260 | 76.863098 |

## An exception

One rule accepted for the group "Rocky" (5 nodes, 4 scanned): 34 failures
before and after, 4 of them accepted, 89.85 percent and 90.94 without them.
The export gave the reason and end date on those rows. Its end was then set 2
seconds ahead in the database: 3 seconds later the figures were as before, the
export had no exception, and the list showed it as ended. No end date, one in
the past and one more than a year away were refused.

## Scans

- By hand: a group with a node that lacks OpenSCAP and one never connected.
  Both failed with that reason, and are shown as not scanned.
- Automatic: two nodes' last scans were put back 8 days and the console was
  restarted. 66 seconds later one job had scanned those two and no others. It
  left no audit entry.
- The agent and scanner killed during the evaluation: the job failed after 7
  seconds because the agent restarted, and the earlier results stayed.
- The agent killed in the instant before it accepted a scan: the job failed
  after the 2 minutes a node has to answer, as for patch runs.
- A profile the node does not list was refused.

## The guide's Puppet class

Applied with openvox-agent 8.34 on Rocky 9, Ubuntu 22.04 and Debian 12, with
the content from a web server. The second run changed nothing, and the Rocky 9
node that had no scanner could be scanned.

## Access and pages

- A user with only `nodes:read` got 403 from the overview, results, export and
  node routes, and saw no Benchmarks tab.
- Used in a browser: assigning, changing and removing, the coverage message,
  scanning a node, the group filter, a rule's text and nodes, accepting and
  removing, export, the node tab, the job page, and German.

## Found and fixed

- A profile's name is shared by systems whose titles differ, and the
  commonest title was shown for all. A title is now shown only when the nodes
  concerned agree on it, and otherwise every one.
- The first automatic pass ran before nodes had connected again after a
  restart. It now runs a minute later.
- A scan by hand did not refresh what the node has, so its reasons and titles
  could be a day old.
