---
title: Preview a code change
summary: See which nodes a branch of your Puppet code would change, how, and which it would break, before any node uses it.
order: 13
---

A change preview compiles each node's catalog twice, from the environment
with your change and from the one it will be merged into, and shows what
differs. No node is contacted, nothing is applied, and openvoxdb keeps
the catalogs and facts it had.

Both sides are compiled now, with the facts the node last reported and
the same node groups. What differs therefore comes from the code, not
from a node that changed in the meantime.

Starting a preview needs `code:preview`. Reading its results needs
`nodes:read` as well. A role limited to some node groups previews, and
sees, only the nodes in them.

## Before you start

- openvoxserver has to let the console compile catalogs. It does not from
  the start, and the **Change previews** page shows the rule to add while
  it is missing. See the guide for
  [containers](containers.html#change-previews-optional) or
  [packages](packages.html#let-the-console-preview-code-changes-optional).
- Your change has to be deployed as an environment of its own. Push it to
  a branch and [deploy that branch](deploy-code.html). Do not assign the
  environment to a node group: nodes would start to use it.

## Start a preview

1. Open **Code** and choose **Preview a change**.
2. Under **Environment with the change**, choose your branch's
   environment. **Compare with** is `production` unless you change it.
3. Choose the nodes: a list, a PQL query or a node group.
4. Choose **Preview nodes** to see which nodes that means, then **Start
   preview**.

A preview covers up to 2,000 nodes. For more, or to have an answer
sooner, tick the sample: it compares one node for each combination of
node groups. Two nodes in the same groups can still differ through their
facts, so a sample can miss something a full preview shows.

One preview runs at a time. A second one waits, and says so.
**Cancel preview** stops one after the catalogs being compiled at that
moment, and keeps the results so far.

## Read the result

Nodes with the same differences are shown together, the ones that matter
most first:

| Result | Means |
| --- | --- |
| Broken by the change | the catalog compiles now and would not with the change; the error is openvoxserver's |
| Changed | something on the node would change |
| Repaired by the change | the catalog does not compile now and would with the change |
| Failing in both | the catalog compiles with neither, so the change is not the cause |
| Not compared | the console could not find out, for the reason shown |
| Unchanged | the catalog compiles and is the same |

For each changed resource you see the parameters that differ, `-` for the
old value and `+` for the new one. A file sent by openvoxserver
(`source => 'puppet:///modules/…'`) is shown as changed when its contents
differ, even if no manifest did.

Results are kept for 30 days.

### What is not counted as a change

The end of the page lists what was left out, so that "unchanged" is not
taken for more than it says:

- **Values that change with every compile**, such as a random password or
  the time. The console compiles some nodes twice from the same code to
  find them.
- **The environment's own name.** A file that contains `production` in one
  and `my_branch` in the other will be the same once the code is merged.
- **Directories copied whole** (`recurse => true` with a `source`). Their
  contents are not compared.

### Secrets

A value that Puppet marks as sensitive, or whose name says it is a secret
(`password`, `token`, `private_key` and the like), is never shown or
stored. You see only that it differs. A secret in an ordinary parameter
with an ordinary name cannot be recognised, so mark such parameters
`Sensitive`.

## What a preview does not show

- What an agent would do on the node. A catalog says what should be so,
  not what already is. For that, [run Puppet in no-op mode](run-jobs.html).
- Changes to node groups. Both sides use the groups as they are now.
- New facts. A fact your change adds does not exist until an agent has
  run with it.

Functions that act while a catalog is compiled, such as `generate`, do run
on openvoxserver, as in any compile.

## The load on openvoxserver

Compiling is the most expensive thing openvoxserver does, and a preview
compiles every node at least twice. The console asks for two catalogs at
a time. A stock openvoxserver compiles at most four at once, and fewer on
a small machine, so agents and previews share it.

Set `CONSOLE_PREVIEW_CONCURRENCY` on the console to change that. Keep it
below the server's `max-active-instances`: at the same number, agents'
runs wait while a preview is under way.

## From a pipeline

A pipeline can preview each branch and fail when the change would break a
node. [Issue a service token](access.html#issue-a-token-for-a-program)
with `code:preview` and `nodes:read`. This script needs `curl` and
`jq`, and the token in `PREVIEW_TOKEN`:

```sh
#!/bin/sh
# preview.sh <environment>
set -eu
api=https://console.example.com/api/v1/previews
auth="Authorization: Bearer $PREVIEW_TOKEN"

id=$(curl -fsS -X POST "$api" -H "$auth" \
  -H 'Content-Type: application/json' \
  -d "{\"base\":\"production\",\"candidate\":\"$1\",
       \"query\":\"nodes[certname] { }\",\"sample\":true}" | jq -r .id)

while :; do
  result=$(curl -fsS "$api/$id" -H "$auth")
  case $(echo "$result" | jq -r .status) in
    queued | running) sleep 5 ;;
    *) break ;;
  esac
done

echo "$result" | jq '{status, error, counts}'
echo "https://console.example.com/preview.html?id=$id"
echo "$result" | jq -e \
  '.status == "finished" and .counts.broken == 0 and .counts.notCompared == 0' \
  >/dev/null
```

The environment has to be deployed before the script runs; a preview of
one that is not on openvoxserver is refused.

| Request | Does |
| --- | --- |
| `POST /api/v1/previews` | starts a preview. `base` and `candidate` name the environments; the nodes are `targets` (a list), `query` or `group` (an id); `sample` is optional |
| `POST /api/v1/previews/targets` | says which nodes a choice means, without starting anything |
| `GET /api/v1/previews` | lists previews, newest first |
| `GET /api/v1/previews/<id>` | its `status`, its `counts` and its nodes in `groups` that share a difference |
| `GET /api/v1/previews/<id>/differences/<digest>` | one difference in full; the digest is in the group |
| `POST /api/v1/previews/<id>/cancel` | stops it |
| `GET /api/v1/previews/availability` | whether openvoxserver allows previews, and the environments it has |

`status` is `queued`, `running`, `finished`, `cancelled` or `failed`. A
request that is refused has a `reason`: `not_allowed` (the rule is
missing), `unavailable` (openvoxserver does not answer), `environment`,
`target` or `too_many_nodes`.
