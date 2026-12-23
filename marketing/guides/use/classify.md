---
title: Classify nodes
summary: Decide which classes, parameters and environment each node gets, with a tree of node groups matched by facts or pinned by name.
order: 1
---

openvoxserver asks the console what each node should be: which classes it
includes, with which parameters, and which environment its code comes
from. The console answers from its **node groups**. Classification
reaches openvoxserver only once it is connected, which both install
guides cover.

Viewing groups needs `classifier:read`; creating, changing and deleting
them needs `classifier:write`.

## Groups form a tree

Every group has a **parent**. At the top is **All Nodes**, a built-in
group that every node belongs to. You cannot delete, rename or move it,
and it has no rule or pinned nodes, but you can give it classes,
parameters and an environment, and they then apply to the whole fleet.

A group can only contain nodes that are also in its parent. So a group
under **Linux Servers** never picks up a Windows node, whatever its own
rule says, and a group's nodes are always a subset of its parent's. A
new group goes directly under All Nodes unless you choose another
parent.

A group cannot be moved under itself or under one of the groups beneath
it, and a group that still has groups beneath it cannot be deleted: move
or delete those first.

A group that a role is granted on cannot be deleted either, because
that would silently take away the access the role gives. Remove the
group from the role first, on the **Roles** page - see
[Users, roles and tokens](access.html).

## How a group decides which nodes it applies to

A group applies to a node when the node is in the group's parent and
either:

- the node is **pinned** to it by name, or
- the node's facts satisfy the group's [match rule](#match-rules).

A group with no conditions and no pinned nodes applies to no node at all.
An empty rule deliberately does not mean "everyone", so a half-finished
group cannot take over the fleet.

A pin overrides the group's own rule, not its parent. A node pinned to a
group whose parent does not contain it is not in the group, and the
group's page lists such pins so that one with no effect is not silent.

### Match rules

A rule is a block of conditions, and the block says how many of them a
node must satisfy:

| A node must satisfy | The block holds when |
| --- | --- |
| **all of these** | every one holds |
| **any of these** | at least one holds |
| **not all of these** | at least one does not hold |
| **none of these** | not one holds |

A block can hold other blocks as well as conditions. So "Red Hat, and
either a web server or a proxy, but not in the lab" is:

```text
all of these
├─ os.family = RedHat
├─ any of these
│  ├─ role = web
│  └─ role = proxy
└─ none of these
   └─ networking.domain = lab.example.com
```

A rule can nest up to 10 levels, where **not all** and **none** count as
two, and holds up to 500 conditions.

Each condition compares one fact with a value:

| Operator | Matches when the fact |
| --- | --- |
| `=` | equals the value |
| `!=` | differs from the value, or the node has no such fact |
| `~` | matches the value as a regular expression |
| `>` `<` `>=` `<=` | compares that way, numerically where both sides are numbers |

Facts are named by their path, with dots for structured facts:
`os.family`, `os.release.major`, `networking.domain`. Put double quotes
round a name that has dots of its own:
`trusted.extensions."1.3.6.1.4.1.34380.1.2.1"`.

### Match on a node's certificate

`trusted.certname` is the node's certname, and `trusted.extensions` holds
the extensions its certificate was signed with, such as
`trusted.extensions.pp_role`. A node cannot change these by reporting a
different fact: openvoxserver takes them from the certificate.

A rule on `trusted.certname` applies to a node's very first run, before
it has reported any facts. The group's page, its count and the preview
list the node only after that run, once openvoxdb knows it. Conditions on
other facts, extensions included, start to match then too.

> [!WARNING]
> That holds only while nodes cannot write to openvoxdb directly. Before
> you decide classes, or a role's access, by a certificate extension,
> check that openvoxdb accepts only openvoxserver's and the console's
> certificates. The install guides set this up, for
> [containers](containers.html) and [packages](packages.html), but an
> older installation may not have it.

## Create a group

1. Open **Groups** and create a group.
2. Name it, choose its **parent group**, and choose its **environment**
   if it should set one. The environment is a dropdown. **Not set**
   (which says what the group then inherits from its parent) leaves the
   choice to the parent. **Chosen by the agent** lets each node run the
   environment it asks for; see
   [Let a node choose its environment](#let-a-node-choose-its-environment).
   The environments openvoxserver reports are listed below it.
   **Other...** opens a text field for a name that is not listed yet,
   such as a branch you have just pushed, or when the list could not be
   loaded.
3. Add **classes**, each with any parameters it needs, and any
   **top-scope parameters**. See [Choose classes](#choose-classes)
   below.
4. Build its **match rule**. **Add condition** adds a fact path, an
   operator and a value; **Add block** adds a block inside the one you
   are in. **Move up** and **Move down** carry a condition or a block
   into and out of the blocks they pass. **Preview matching nodes** counts
   the nodes the group would have, with its parent and pins as they are on
   the page, before you save anything. A rule that could never work, such
   as one with an empty block or a regular expression that does not
   compile, is not saved, and the page shows which part is wrong.
5. Pin any nodes by certname that should belong whatever their facts.
6. Give it a **priority**, a number no other group has, then save.

![](shot:group-editor)

The groups list shows the tree, each group beneath its parent, with how
many nodes each one matches right now, so a rule that matches nothing,
or everything, is visible straight away.

> [!NOTE]
> **Edit as JSON** shows the rule as raw JSON, for copying it to another
> group or pasting one in. A rule is `{"all": [...]}`, `{"any": [...]}`,
> `{"not": ...}` or a condition such as
> `{"factPath": "role", "operator": "=", "value": "web"}`. It is checked
> in the same way, and so is a rule set through the API, where the field
> is `ruleTree`.

## Choose classes

The console reads the classes your deployed code defines from
openvoxserver, so a group's classes are picked, not typed.

1. Under **Classes**, start typing in **Add a class**, pick the class,
   and add it.
2. To set one of its parameters, pick it under **Set a parameter**. The
   field that appears fits the parameter's type: a choice for a Boolean
   or an Enum, a number for an Integer or Float, text for a String. Its
   note shows the type and the default from the code. Any other type is
   entered as JSON, so text needs double quotes: `"value"`,
   `["a", "b"]`.
3. Leave a parameter out to keep the value the code or Hiera gives it.
   Remove a parameter to go back to that.

The classes come from the group's **environment**: its own, or else the
nearest parent's that sets one, or else `production`. A group whose
environment is **Chosen by the agent** takes its parent's here too. The page says
which, and when the list was read. A node that also matches another
group that sets a different environment compiles against that one, which
the group cannot know.

The list is reused for five minutes and read again after a code deploy.
**Refresh classes** reads it at once, and needs `classifier:write`.

> [!NOTE]
> openvoxserver keeps its own cache of each environment. If it is set to
> keep environments indefinitely, as the container image is, a class
> added by new code does not appear until that cache is flushed - the
> same flush a catalog needs to see the new code. See
> [Install with containers](containers.html).

**Edit as JSON** shows the classes as raw JSON, for pasting them in.

### Classes that do not match the code

A group can name a class the environment does not define, set a
parameter the class does not declare, or give a value that does not fit
the parameter's type. That happens when a class is renamed or removed in
the code, or when the group is saved before the code is deployed.

The group's page marks each one, and the groups list shows **Class
mismatch** on the group. These are advice only:

- The group saves as it is. Nothing is removed or changed.
- Nodes are still classified with the class. A node whose catalog needs
  a class that does not exist fails to compile, with `Could not find
  class`, until the code or the group is changed.
- Only types the console can check are checked. A value for any other
  type is never marked.

Nothing is marked as missing when one of the environment's manifests
fails to parse, since the class may be in that manifest. The page lists
the manifests and their errors instead.

### When the list is unavailable

The page says why, and classes and parameters are typed by name. Nothing
is marked, and saving and classification work as normal. The causes:

- **The console has no connection to openvoxserver.** Set
  `CONSOLE_PUPPET_SERVER_URL`.
- **openvoxserver does not allow the console to read classes.** Add the
  rule from the install guide:
  [containers](containers.html) or [packages](packages.html).
- **openvoxserver could not be reached.** If the list was read earlier,
  that earlier list is offered, marked as possibly out of date.

## When groups overlap

A node matching several groups gets everything from all of them: every
class, every parameter. Since a node in a group is also in every group
above it, a group inherits whatever those groups set and it does not.

Where two groups set the same thing differently - the same class
parameter, the same top-scope parameter, or the environment - two rules
decide, in this order:

1. **A group always wins over the groups above it.** A child's value
   beats its parent's, its grandparent's and so on, whatever their
   priorities.
2. Between groups where neither is above the other, the **higher
   priority wins**.

A group also counts as ranking at least as high as its parent. Take a
parent with priority 10, its child with priority 1, and an unrelated
group with priority 5, all matching one node. The child beats its parent
by the first rule, and it beats the unrelated group too, because it
ranks as 10: a refinement of a group outranks whatever that group
outranks.

### When a child overrides a higher priority

If a group sets something differently from a group above it that has a
**higher** priority, the child's value is still the one used, but the
priorities alone would have said otherwise. The console tells you: the
group's page names the parent and the values concerned when you open or
save it, the groups list marks the group **Overrides priority**, and the
change is noted on the **Activity** page. It is a warning, not an error.
Nothing is refused, and nodes are classified as normal. To clear it,
give the child the higher priority or remove the value from one of the
two groups.

Values set on All Nodes never raise it: every group is expected to
override those.

## Let a node choose its environment

Once a group a node is in sets an environment, openvoxserver uses that
one for the node, whatever the node asks for. Even
`puppet agent -t --environment=my_branch`, or a console run's
**Environment** option, is ignored. That is usually what you want, but
it stops you trying a branch on a real node.

Set a group's environment to **Chosen by the agent** to hand the choice
back. It takes part in the rules in
[When groups overlap](#when-groups-overlap) like any environment: it
beats the groups above it, a group below it that names an environment
beats it, and priority decides against unrelated groups. When it wins
for a node, the console gives openvoxserver no environment for that
node, so the node runs in the environment it asks for: the one given
with `--environment`, a console run's **Environment** option, or else
the one in its `puppet.conf`, which is `production` unless changed.

The usual way to use it is a group directly under **All Nodes**, set to
**Chosen by the agent**, with nodes pinned to it by name while you test
on them:

```text
All Nodes                    environment: production
└─ Branch testing            environment: Chosen by the agent, pinned: dev-01
```

In the API, and in the groups list, the value is `agent-specified`, the
same name Puppet Enterprise uses.

> [!WARNING]
> A node in such a group runs any deployed environment that someone with
> root on it asks for. Pin the nodes you are testing on rather than
> matching by a rule, and unpin them when you are done.

## Set configuration data

**Configuration data** is data your code reads with `lookup()`: a value
for `ntp::servers`, `profile::dns::resolvers` or any other Hiera key.
Setting it on a node group changes it for every node in the group without
a commit or a code deploy.

1. Open the group, and under **Classes** open **Configuration data
   (JSON)**.
2. Type a JSON object of keys and values, for example
   `{"ntp::servers": ["0.pool.ntp.org"], "dns::timeout": 5}`. A value
   can be any JSON: a string, a number, a boolean, a list, an object or
   `null`.
3. Save the group. Nodes pick it up on their next Puppet run.

A key is up to 255 characters of letters, digits and `_ : . -`. A group
holds up to 1000 keys, each value up to 64 KiB. The key `lookup_options`
is refused: it is how Hiera sets merge behavior, which configuration data
does not offer.

### Which value a node gets

Data is combined from every group the node is in by the same two rules
that combine class parameters (see [When groups
overlap](#when-groups-overlap)): a group beats the groups above it, and
between unrelated groups the higher priority wins. A key set by the
winning group replaces the same key from the others **whole**: two groups
that both set `app::opts` to an object do not have their objects merged
key by key.

### Console data beats the control repo

When a key is set both here and in your control repo's Hiera data, the
**console's value is used**. A key the console does not set is found in
the control repo as before. So configuration data is the right place for
a value you want to override per group, and the control repo remains the
place for everything else.

### Not for secrets

Configuration data is stored as plain text and shown to everyone who can
see node groups (`classifier:read`). Do not put passwords or keys in it.
The **Activity** page and the audit log record which keys changed, never
their values.

### If a node's run fails

openvoxserver asks the console for a node's data each time it compiles a
catalog. If the console cannot answer, the compile **fails** with an error
naming the console, instead of building a catalog from missing values. The
install guides show how the server is set up to ask.

## Check what a node gets

A group's page lists the nodes it matches right now. What a node finally
receives is every matching group merged, and the one place that shows
that whole answer is enc-bridge itself: ask it on the openvoxserver host,
as the install guides show, and it prints exactly what openvoxserver is
told. A node's [configuration data](#set-configuration-data) is separate:
`GET /api/v1/enc/<certname>/data`, with the same token, returns it.

Classification takes effect at the node's next Puppet run. To apply it
now, start a run from the group's page, which runs Puppet on every node
the group matches; see [Run jobs](run-jobs.html).

Every change to a group is recorded on the **Activity** page, with who
made it.

## Upgrading from a version without nested rules

Upgrading changes no node's classification: every rule keeps its
conditions, and matches the same nodes. Two things are different
afterwards:

- A rule with an empty fact path, an unknown operator or a regular
  expression that does not compile used to be accepted through JSON and
  the API, where that condition never matched. It still matches as it did,
  but the group cannot be saved again until the rule is corrected.
- Scripts that read and write a group's `rule` and `ruleMatch` carry on
  working for rules that are one list of conditions. A nested rule is
  only in `ruleTree`, and an update that sends `rule` for such a group is
  refused, so that a script cannot flatten it.

If you run several console instances, stop all of them for this upgrade:
an instance still on the old version cannot read the rules once they are
converted.

## Upgrading from a version without the tree

Upgrading changes no node's classification. Every existing group
becomes a direct child of All Nodes, keeps its rule, pins and priority,
and matches on all of its conditions as before.

If you already had a group called "All Nodes", it is renamed
**All Nodes (previous)** and carries on exactly as it was, with its own
rule. It is not turned into the built-in group, because that would apply
its classes to nodes its rule did not match. Once you have checked it,
you can move its classes onto the built-in All Nodes and delete it.

If you run several console instances, finish upgrading all of them
before you put one group under another. An instance still on the old
version ignores parents and would classify by priority alone. See
[Run more instances](cluster.html).
