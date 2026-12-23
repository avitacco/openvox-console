# What OpenSCAP does on each OS, 23 December 2026

Containers of seven releases, scanned as root with `nice -n 19 oscap xccdf
eval --profile P --results F DATASTREAM`. `/.dockerenv` was removed first:
with it the content sees a container and calls most rules not applicable.

## Content

| OS | Scanner package | Content for this release in the OS's own packages |
| --- | --- | --- |
| Rocky 8, 9, 10 | `openscap-scanner` 1.3.16, 1.3.16, 1.4.6 | yes: `scap-security-guide` 0.1.83, `ssg-rl8`, `rl9`, `rl10` |
| Debian 12 | `openscap-scanner` 1.3.7 | **no**: up to Debian 11 |
| Debian 13 | `openscap-scanner` 1.4.2 | **no**: up to Debian 12 (0.1.76) |
| Ubuntu 22.04 | `libopenscap8` 1.2.17 | **no**: no content package at all |
| Ubuntu 24.04 | `openscap-scanner` 1.3.9 | **no**: up to Ubuntu 22.04 |

The project's own release 0.1.83 (`ssg-debian12`, `debian13`, `ubuntu2204`,
`ubuntu2404`), copied into `/usr/share/xml/scap/ssg/content`, works with each
of those scanners. The guide has to say so. Content for another release must
not be used in its place: its rules would be about another system.

## Profiles

Names are common within a family, not across families: CIS Level 1 for
servers is `cis_server_l1` on Rocky and `cis_level1_server` on Debian and
Ubuntu; Level 2 is `cis` and `cis_level2_server`. STIG is `stig` on Rocky and
Ubuntu, and is not there for Debian.

## Runs

| OS, profile | Time | Memory | Results | pass | fail | not applicable | not checked | unknown |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Rocky 8 `stig` | 7.3 s | 416 MB | 20 MB | 53 | 18 | 320 | 2 | 0 |
| Rocky 9 `stig` | 4.5 s | 398 MB | 20 MB | 71 | 19 | 385 | 2 | 0 |
| Rocky 10 `cis` | 2.4 s | 317 MB | 16 MB | 80 | 16 | 343 | 0 | 0 |
| Debian 12 `cis_level2_server` | 4.2 s | 400 MB | 9 MB | 135 | 17 | 354 | 0 | 1 |
| Debian 13 `cis_level2_server` | 1.9 s | 213 MB | 9 MB | 159 | 19 | 366 | 0 | 0 |
| Ubuntu 22.04 `stig` | 4.9 s | 197 MB | 8 MB | 25 | 10 | 193 | 2 | 0 |
| Ubuntu 24.04 `cis_level2_server` | 3.6 s | 295 MB | 9 MB | 136 | 18 | 355 | 0 | 1 |

Real machines take longer: they have more files to walk and more rules apply.

Reduced, the outcomes of one scan are at most 24 KB of JSON. The texts of a
profile's rules are up to 420 KB, the longest single rule 2.5 KB; the
transport's limit is 1 MB a message.

- Rule texts depend on the profile, not only the content: they contain values
  the profile sets. They are kept per content digest and profile.
- Debian's content refers to a remote file. Without
  `--fetch-remote-resources` the scanner warns and skips it: those rules come
  out as unknown or not checked, and nothing is downloaded.
- Exit status 0 is all passed, 2 is some failed, 1 is an error.

## Supported

Tested: Rocky 8, 9 and 10; Debian 12 and 13; Ubuntu 22.04 and 24.04. The
agent also looks for the content of RHEL, AlmaLinux, CentOS Stream and Oracle
Linux under the names the project gives it; those are not tested.
