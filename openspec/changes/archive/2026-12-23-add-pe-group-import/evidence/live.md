# Live import (task 4.2), 2026-12-22

A throwaway console and openvoxdb with 60 nodes of varied facts, not the
dev stack's own, whose openvoxdb has almost no nodes.

`live-export.json`, 12 groups in PE's documented format, was imported through
the page in Chromium: 9 groups created, PE's own two left out by default, the
root setting nothing. `expected.py` works out from PE's documentation, apart
from the importer, what each node gets.

| Compared for all 60 nodes | Differ |
|---|---|
| Classes, parameters, variables, configuration data and environment the console answers | 0 |
| Classes and parameters in a catalog compiled by openvoxserver's Puppet from that answer, with stub classes | 0 |

There were 10 different sets of classes among them.

Also seen: a file that is not JSON or not an export is refused; a lookahead
blocks until the rule is replaced; leaving a group out leaves out those
beneath it; a group added by someone else after the preview refuses the
import and shows a new preview; a password in the export was in no log and
in no table but the class parameters of its group.

5,000 nodes and 400 groups took about 5 seconds to preview, nearly all of it
matching rules.

Not checked: an export from a running Puppet Enterprise. See `format.md`.
