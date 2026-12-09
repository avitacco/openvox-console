---
title: Classify a new kind of server
summary: Give a new kind of server, such as web servers, its own node group with the classes and parameters it needs, and check each node gets them.
day: 1
order: 2
guides: classify
---

Each kind of server your fleet runs, such as web servers, database
servers or build agents, gets a node group: a rule that picks its nodes
out of the fleet, and the classes and parameters they all need. This
task adds one, under the operating system group it belongs to, and
checks what its nodes now receive.

## Before you start

- `classifier:write`.
- The node group tree laid out. See
  [Lay out your node group tree](lay-out-node-group-tree.html).
- The class that configures this kind of server is in your deployed
  code, such as a `role::web` class or a profile. Check the class list
  offers it: open any group and start adding a class.
- A fact that tells these servers apart from the rest. A custom fact
  such as `role` is the most reliable. A hostname pattern also works.

## Create the group

1. Open **Groups** and create a group, such as **Web servers**.
2. Choose its **parent group**: the operating system group these
   servers belong to, such as **Linux Servers**. A group only ever
   contains nodes that are also in its parent.
3. Give it a **priority** no other group has.
4. Leave its environment **Not set**, so its nodes keep the environment
   from the groups above.
5. Build its rule, one condition per row, and choose whether a node must
   satisfy **all of the conditions** or **any one** of them. For example:
   fact `role`, operator `=`, value `web`. Or, by name: fact
   `networking.hostname`, operator `~`, value `^web-[0-9]+$`. A regular
   expression that does not compile is refused when you save.
6. Add the class, such as `role::web`, and fill in any parameters it
   needs. A parameter the code gives no default is noted "No default in
   the code": give it a value.
7. Save.

![](shot:group-editor)

## Confirm it worked

1. The group's page lists the nodes it matches right now. Check the
   count and the names: every server of this kind, and no other.
2. Ask enc-bridge, on the openvoxserver host, for one of them. The
   answer includes the new class with its parameters, plus everything
   from the groups above:

```sh tab="Containers"
docker compose -f docker-compose.yml exec -u puppet:0 openvoxserver \
  /usr/local/bin/enc-bridge web-01.example.com
```

```sh tab="Packages"
sudo -u puppet env ENC_BRIDGE_URL=https://console.example.com \
  ENC_BRIDGE_TOKEN_FILE=/etc/puppetlabs/enc-bridge-token \
  /usr/local/bin/enc-bridge web-01.example.com
```

3. Classification takes effect at each node's next Puppet run. To apply
   it now, run Puppet on the group from its page, with **No-op** ticked
   first to see what it would change.

## If it goes wrong

- **The group matches none of the servers.** Open one server's facts on
  its **Nodes** page and compare the exact value with the rule. Facts are
  case-sensitive, and a structured fact is named by its path, such as
  `os.family`.
- **The group matches too many.** Its parent contains more than you
  thought, or a regular expression is not anchored: `web` matches
  `webcache` too, `^web-[0-9]+$` does not.
- **A node's run fails with `Could not find class`.** The class is not in
  the code deployed to that node's environment. Check the name, and that
  the code defining it is deployed.
- **The group page warns that it overrides a higher priority.** The new
  group sets a parameter or environment that a group above it also sets,
  with a higher priority. Its value is still the one used. Give it the
  higher priority, or set the value in only one place.
