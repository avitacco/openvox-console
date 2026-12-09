---
title: Add a second control repository
summary: Deploy a second team's control repository alongside the first, into environments of its own, and move that team's nodes onto them.
day: 1
order: 3
guides: deploy-code, classify
---

One control repository is enough until a second team wants to ship its
own Puppet code on its own schedule. The console can deploy any number of
repositories. Each one's branches become environments under a prefix of
its own, such as `team_a_production`, so the repositories never overwrite
each other. This task adds a second repository and moves its team's nodes
onto it.

## Before you start

- The first repository is connected through a sources file. See
  [Connect your control repository and deploy production](connect-control-repo.html).
- The second repository's address, and a deploy key for it if it is
  reached over SSH.
- A node group holding the team's servers. See
  [Give a team access limited to its node groups](limit-a-team-to-its-nodes.html).
- `code:deploy` and `classifier:write`.

## Declare the repository

Add it to the sources file beside the first. Its name may contain only
lower-case letters, digits and `_`, because it becomes part of each
environment's name:

```yaml
sources:
  control:
    remote: git@github.com:example/control-repo.git
    private_key: /etc/openvox-code/keys/control
  team_a:
    remote: git@github.com:example/team-a-control.git
    prefix: true
    private_key: /etc/openvox-code/keys/team_a
```

`prefix: true` deploys branch `production` as `team_a_production`. At
most one repository may be unprefixed; the console refuses to start
otherwise.

Give the console the new key as you did the first: copy it beside the
first one, mode `0600`, and with the container stack add a line for it
under `volumes:` in `compose.code.yml`:

```yaml
      - ./code/keys/team_a:/etc/openvox-code/keys/team_a:ro
```

If the repository is on a different host from the first, add that host's
key to the known hosts file too. Then restart the console:

```sh tab="Containers"
docker compose -f docker-compose.yml -f compose.code.yml up -d console
```

```sh tab="Packages"
sudo systemctl restart openvox-console
```

## Deploy it

1. Open **Code**. The **Repositories** tab lists `team_a` beside
   `control`.
2. Choose **Deploy** on `team_a`. It deploys the repository's
   `production` branch as environment `team_a_production`.

A deploy of a new prefixed repository succeeds and changes nothing yet:
no node is classified into its environments.

To deploy it on every push too, give it a webhook of its own, with
`/api/v1/code-deploys/webhook/team_a` and a `webhook_secret_file` in its
entry. See [Deploy automatically when you push](deploy-on-push.html).

## Move the team's nodes onto it

1. Open **Groups** and the team's group.
2. Set its **environment** to `team_a_production`. The list offers it
   once openvoxserver reports it; otherwise choose **Other...** and type
   it. Save.

## Confirm it worked

- The **Repositories** tab shows `team_a` with its nodes counted under
  **Assigned**.
- After the team's nodes next run Puppet, they also count under
  **Reporting**. To see it straight away, run Puppet on the group from
  its page.
- Ask enc-bridge for one of the team's nodes, on the openvoxserver host:
  it answers `environment: team_a_production`.

## If it goes wrong

- **The console will not start after the change.** The sources file is
  invalid: a name with characters other than lower-case letters, digits
  and `_`, two unprefixed repositories, or two with the same prefix. The
  log says which.
- **Nodes counted under Assigned but never Reporting.** Their runs fail.
  The team's repository must contain everything those nodes' classes
  need: nodes in `team_a_production` compile only from its code, not
  from the first repository's.
- **Nodes Reporting with nothing Assigned.** Something other than the
  group chooses their environment, usually an `environment` set in each
  node's own `puppet.conf`.
