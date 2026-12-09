---
title: Lay out your node group tree
summary: Set the fleet-wide defaults on All Nodes and build the first level of groups, so every node that enrolls lands somewhere sensible.
day: 0
order: 1
guides: classify
---

Every node the console classifies gets its classes, parameters and
environment from the node groups it matches. Groups form a tree, and a
node can only be in a group if it is in that group's parent. A tree laid
out before nodes arrive means the first node to enroll gets the right
environment and baseline straight away, and each later group is a small
refinement in an obvious place.

## Before you start

- `classifier:read` and `classifier:write`.
- Production code deployed, so the class list offers your classes. See
  [Connect your control repository and deploy production](connect-control-repo.html).
- A rough idea of how your fleet divides: usually by operating system
  first, then by what each server does.

## Plan the tree

This shape suits most fleets, and the steps below build its first two
levels:

```text
All Nodes                 environment production, baseline classes
├── Linux Servers         kernel = Linux
│   └── (role groups)     added as you classify each kind of server
└── Windows Servers       kernel = windows
    └── (role groups)
```

Two rules decide what a node finally gets, and the shape follows from
them:

- **A group beats the groups above it.** Put a default high in the tree
  and override it lower down.
- **Between unrelated groups, the higher priority wins.** Keep groups
  that could both match one node apart in the tree, rather than relying
  on priorities.

## Set the fleet-wide defaults

1. Open **Groups** and open **All Nodes**.
2. Set its **environment** to `production`.
3. Add the classes every node should have, such as your baseline
   profile, with their parameters.
4. Save.

All Nodes has no rule: every node is in it, which is the point.

## Create the operating system groups

1. On **Groups**, create a group named **Linux Servers**, with parent
   **All Nodes**.
2. Leave its environment **Not set**, so it inherits `production`.
3. Give it a **priority** of `100`. Every group needs a priority no
   other group has, and the console refuses a duplicate. Spacing them out
   leaves room for the groups you add later.
4. Add one rule condition: fact `kernel`, operator `=`, value `Linux`.
5. Add any classes only Linux nodes need, and save.
6. Create **Windows Servers** the same way, with priority `200` and
   `kernel` `=` `windows`.

Facts are matched as the node reports them, so the value is
case-sensitive: Linux reports `Linux` and Windows reports `windows`.
Add a group for any other kind of node you run, such as `Darwin` for
macOS.

![](shot:group-editor)

## Confirm it worked

- The **Groups** page shows the tree, each group under its parent, with
  how many nodes it matches. Before any node has enrolled, each count is
  `0`; that is expected.
- Once the first node has enrolled and run, its operating system group
  counts it, and **All Nodes** counts every node.
- Ask enc-bridge what a node is given, on the openvoxserver host, as in
  [Classify nodes](../guides/classify.html#check-what-a-node-gets). The
  answer names `production` and the classes from All Nodes and its
  operating system group.

## If it goes wrong

- **Saving says a group with this priority already exists.** Each
  group's priority must be unique. Pick a number no other group uses;
  the **Groups** page shows them all.
- **A group matches no node it should.** Open a node's facts on its
  **Nodes** page and compare the exact value with the rule. A group with
  no conditions and no pinned nodes deliberately matches nothing.
- **A node's run fails with `Could not find class`.** Classification is
  working, and the class is not in the deployed code for that node's
  environment. Check the class name, or deploy the code that defines it.
- **The group page warns that it overrides a higher priority.** A group
  sets something a group above it also sets, and the one above has the
  higher priority. The lower group still wins; give it the higher
  priority, or remove the value from one of them, to clear the warning.
