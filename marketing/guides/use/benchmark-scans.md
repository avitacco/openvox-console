---
title: Scan nodes against a security benchmark
summary: Check Linux nodes against CIS, STIG and other published benchmarks with OpenSCAP, accept risks until a date, and export the evidence.
order: 15
---

The **Benchmarks** tab of the **Compliance** page shows how your Linux nodes
measure up to published security benchmarks, such as the CIS benchmarks and
the DISA STIGs. The checks run on each node with
[OpenSCAP](https://www.open-scap.org/), using the profiles of the
[SCAP Security Guide](https://github.com/ComplianceAsCode/content).

A scan only looks. It never fixes a rule that fails, downloads nothing, and
changes nothing on the node. To fix what it finds, change your Puppet code.

> [!NOTE]
> The profiles are *aligned with* a benchmark. Passing one is not a
> certification by CIS, DISA or anyone else.

For whether nodes match their own Puppet code, see
[Report on compliance](compliance.html).

## Before you start

**Permissions.** Nobody but the bootstrap admin can use this until you grant
these on the **Roles** page. See [Users and permissions](access.html).

| Permission | Allows |
| --- | --- |
| `compliance:read` | seeing results, for the nodes in the role's node groups |
| `compliance:manage` | having node groups scanned, and accepting failures |
| `orchestrator:run` | starting a scan by hand |

`compliance:read` is separate from `nodes:read` because a list of what is
weak on a node is worth more to an attacker than a list of nodes. Assigning
a benchmark also needs `classifier:read`, to choose a group.

**Node agents.** A node's agent must be as new as this console. Agents
[upgrade themselves](agent-upgrades.html) unless you turned that off.

**Operating systems.** Each node needs the scanner, and content written for
its own release:

| System | Scanner | Content |
| --- | --- | --- |
| Rocky 8, 9 and 10 | `openscap-scanner` | `scap-security-guide`, from the same repositories |
| Debian 12 and 13, Ubuntu 24.04 | `openscap-scanner` | A file you provide: the system's own packages stop at an older release |
| Ubuntu 22.04 | `libopenscap8` | A file you provide: there is no package |

RHEL, AlmaLinux, CentOS Stream and Oracle Linux should work as Rocky does,
but have not been tested. Other systems, Windows and macOS are not supported.

**Memory.** A scan can use a little over 400 MB on the node while it runs.
On a node with less than that free, leave it out.

## Install the scanner with Puppet

### Get the content for Debian and Ubuntu

Skip this if you only have the RHEL family.

1. Download `scap-security-guide-0.1.83.zip` from the
   [project's releases](https://github.com/ComplianceAsCode/content/releases/tag/v0.1.83).
   It is about 210 MB.
2. Take out the file for each release you run: `ssg-debian12-ds.xml`,
   `ssg-debian13-ds.xml`, `ssg-ubuntu2204-ds.xml` or
   `ssg-ubuntu2404-ds.xml`.
3. Put them on a web server your nodes can reach.
4. Note the checksum of each, with `sha256sum ssg-*-ds.xml`.

The checksum matters: the scanner runs as root and does what the content
says.

### Add the class

```puppet
class profile::benchmark_scanner (
  Optional[String]     $content_url    = undef,
  Hash[String, String] $content_sha256 = {},
) {
  case $facts['os']['family'] {
    'RedHat': {
      package { ['openscap-scanner', 'scap-security-guide']:
        ensure => installed,
      }
    }
    'Debian': {
      # Ubuntu 22.04 has the scanner in a package of another name.
      $scanner = $facts['os']['release']['full'] ? {
        '22.04' => 'libopenscap8',
        default => 'openscap-scanner',
      }
      package { $scanner:
        ensure => installed,
      }

      # ssg-debian12-ds.xml, ssg-ubuntu2404-ds.xml
      $release = regsubst($facts['os']['release']['major'], '\.', '')
      $file    = "ssg-${facts['os']['name'].downcase}${release}-ds.xml"

      file { ['/usr/share/xml', '/usr/share/xml/scap', '/usr/share/xml/scap/ssg', '/usr/share/xml/scap/ssg/content']:
        ensure => directory,
      }
      file { "/usr/share/xml/scap/ssg/content/${file}":
        ensure         => file,
        owner          => 'root',
        group          => 'root',
        mode           => '0644',
        source         => "${content_url}/${file}",
        checksum       => 'sha256',
        checksum_value => $content_sha256[$file],
      }
    }
    default: {
      notice("No benchmark scanner for ${facts['os']['name']}")
    }
  }
}
```

Set the address and the checksums in Hiera:

```yaml
profile::benchmark_scanner::content_url: https://mirror.example.com/scap
profile::benchmark_scanner::content_sha256:
  ssg-debian12-ds.xml: <the file's checksum>
  ssg-ubuntu2404-ds.xml: <the file's checksum>
```

[Deploy it](deploy-code.html) and [give the class](classify.html) to the
nodes you want to scan. The console asks each node what it can be scanned
for once a day, and once an hour while something is missing. A node that has
just been set up can therefore take an hour to appear. Scanning it by hand
updates it at once.

## Have a group scanned

1. Open **Compliance**, then **Benchmarks**, and choose
   **Assign a benchmark**.
2. Choose the node group and a profile. The form says how many of the
   group's nodes have that profile, and why others do not.
3. Choose how often, from every day to every 30 days, and save.

Profiles have different names on different systems, so a mixed fleet needs
one group, and one assignment, for each:

| Profile | RHEL family | Debian and Ubuntu |
| --- | --- | --- |
| CIS Level 1, server | `cis_server_l1` | `cis_level1_server` |
| CIS Level 2, server | `cis` | `cis_level2_server` |
| STIG | `stig` | `stig`, on Ubuntu only |

The console looks every 15 minutes for nodes whose last scan is older than
the interval. A small fleet is scanned within the first pass or two; a large
one is spread over the interval. A node that is offline or busy is scanned
when it is free. One whose scan failed is tried again after a day. When
several assignments give a node the same profile, the shortest interval
counts.

Scans run at low priority and are not held back by
[maintenance windows](maintenance-windows.html), since they change nothing.
Automatic scans appear under **Jobs** but not in the activity log.

## Scan now

Choose **Scan now** on the Benchmarks tab, on a benchmark's page, or on a
node's own **Benchmarks** tab. It starts a job, 10 nodes at a time unless you
change that. The job says which nodes were scanned; how they did is on the
benchmark's page, for those with `compliance:read`.

If a scan fails or is cut short, the node keeps its earlier results, with
their date.

## Read the results

Choose a benchmark to see its page.

- **The percentage** is of the rules that passed or failed. Rules that do
  not apply are left out.
- **Errors** and **Not checked** are rules that gave no answer. They are
  never counted as passes, so look at them before you quote the percentage.
- **Nodes not scanned** are listed with the reason, and are not in the
  figures.
- **Rules that did not pass** has the worst first. **Show** says what the
  rule checks, why it matters and which nodes fail it.
- **Rules passed, by day** keeps 13 months. A dashed line is a day on which
  nodes were first scanned with other content. New content can have other
  rules, so a jump there may not be a change on your nodes.

The group filter covers the whole page.

## Accept a failure

Some rules cannot be met, or not yet. Accepting a failure records that
someone decided so.

1. Under **Rules that did not pass**, choose **Show** on the rule.
2. Choose **Accept** beside a node, or **Accept for a node group**.
3. Give the reason, and the last day it applies: at most a year away.

The rule still shows as failing, marked as accepted with the reason, and the
page gives the percentage both with and without accepted failures. The chart
always counts them as failures.

An exception ends with its last day, in UTC. The rule then counts as an
ordinary failure again, without anyone having to remember.

## Export the evidence

**Export results** on a benchmark's page gives a CSV file with a row for each
node and rule: outcome, severity, exception and its end, when the node was
scanned, and the version of the content. It covers the nodes you may see and
the group chosen. A node that was not scanned has one row that says why.

To fetch it from a script, use a [service token](access.html) whose role has
`compliance:read`:

```sh
curl -fsS -H "Authorization: Bearer $COMPLIANCE_TOKEN" \
  -o benchmark.csv \
  "https://console.example.com/api/v1/compliance/benchmarks/results/cis_server_l1/export"
```

Add `?group=` and a node group's ID for one group.

Assignments, exceptions and scans started by hand are in the
[activity log](access.html), with who made them.

## If a node is not scanned

| The page says | What to do |
| --- | --- |
| OpenSCAP is not installed on it | [Install the scanner](#install-the-scanner-with-puppet). |
| No benchmark content for its operating system is installed on it | Install the content for its release. Content for another release is never used in its place. |
| Its benchmark content does not have this profile | Assign the profile its system has. See [Have a group scanned](#have-a-group-scanned). |
| Its node agent is too old to scan | [Upgrade the agent](agent-upgrades.html). |
| It has not been connected yet | It has not been connected since you installed this version of the console. |
| The last scan failed | The reason follows. The scan stops after an hour at most. |
