---
title: Approve a waiting node
summary: Check that a pending certificate request really comes from the node you are enrolling, then sign it from the console and see the node connect.
day: 1
order: 2
guides: add, certificates
---

A node enrolls by asking the CA for a certificate. Until someone signs
the request, the node can do nothing. Signing it lets that machine
authenticate as the name it asked for from then on, so sign only
requests you expect, and check each one came from the machine you think
it did.

## Before you start

- The console manages certificates: the certificate-admin credential is
  configured, and the **System** page shows `ca-client` healthy. See
  [Manage node certificates](../guides/certificates.html).
- `nodes:certs:manage`, granted on a node group the node is in. A node
  waiting to be signed has no facts yet, so to a role limited to some
  groups it is only visible if it is pinned to one of them. See
  [Add one node to a group by name](pin-a-node.html).
- A shell on the node, or someone there who can read you a line.

> [!WARNING]
> `nodes:certs:manage` lets its holder sign any request they can see, and
> revoke and clean certificates too. It is the same as administering the
> CA. Give it only to people trusted with that.

## Find the request

1. Start the node's enrollment: run its install script, as in
   [Add nodes](../guides/add.html). The script waits up to five minutes
   for the request to be signed.
2. Open the **Nodes** page. The node is listed by its certname, with its
   certificate `requested`.

## Check it came from the node

On the node, print the fingerprint of the request it sent:

```sh tab="Linux and macOS"
sudo /opt/puppetlabs/bin/puppet agent --fingerprint
```

```powershell tab="Windows"
& 'C:\Program Files\Puppet Labs\Puppet\bin\puppet.exe' agent --fingerprint
```

On the openvoxserver host, list the waiting requests with theirs:

```sh tab="Containers"
docker compose -f docker-compose.yml exec openvoxserver puppetserver ca list
```

```sh tab="Packages"
sudo /opt/puppetlabs/bin/puppetserver ca list
```

The two fingerprints must be identical. If they differ, the request on
the CA did not come from this node: do not sign it. Clean it instead,
from the **Nodes** page, and find out who sent it.

## Sign it

On the **Nodes** page, choose **Sign** on the node.

If the install script was still waiting, it carries on by itself and
finishes the install. If its wait ran out first, run the script again:
the request is now signed, so it goes straight through.

## Confirm it worked

- The node's certificate shows `signed`, and the node shows as
  connected.
- **Jobs** lists a Puppet run started by `system:initial-run`: the
  console runs Puppet on a new node as soon as it connects. When it
  finishes, the node's page shows its facts and its first report.
- Each signing is in the audit log as `node.certificate.signed`, with
  who signed it.

## If it goes wrong

- **The node is not on the Nodes page.** Either the request never reached
  the CA, or you cannot see it. The install script stops with a
  connection or TLS error if it could not reach the CA. Check name
  resolution and port 8140 from the node. If the request is in
  `puppetserver ca list` but not on the page, your role does not cover
  it; pin the certname to your group, or ask someone whose role covers
  **All Nodes**.
- **Sign fails.** The CA refused it, and the console shows why, such as
  the request no longer waiting. Nothing changed.
- **The node is signed but never connects.** It cannot reach the node
  transport. Check the address in `CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR`
  is reachable from the node, as in
  [Check a new installation end to end](check-new-installation.html).
