---
title: Check a new installation end to end
summary: Prove every connection the console depends on works, from the database to the node transport, before the first node or person relies on it.
day: 0
order: 1
guides: plan, containers, packages, run-modes
---

An installation can look healthy while one connection is quietly
missing: classification that never reaches openvoxserver, a CA the
console cannot ask about pending nodes, a node transport no node can
reach. Each shows up much later, as something else. This task checks
each connection once, in the order they depend on each other, so a fault
is found while it is still the only one.

## Before you start

- The console installed by [Install with containers](../guides/containers.html)
  or [Install from packages and binaries](../guides/packages.html).
- A shell on the console's host and on the openvoxserver host, and an
  account with `status:read`, such as the admin you created.
- A machine that will become a node, or one on the same network, for the
  last check.

## Check the console itself

```sh
curl -fsS http://127.0.0.1:8080/health
curl -fsS https://console.example.com/health
```

Run the first on the console's host and the second from anywhere. Both
answer with every dependency `ok`. If only the second fails, the console
is fine and the TLS proxy in front of it is not.

## Check the System page

Sign in and open **System**. The **Stack status** page lists what this
console instance depends on, each with its state:

| Dependency | Expect |
| --- | --- |
| `postgres` | Healthy |
| `nats` | Healthy |
| `openvoxdb` | Healthy |
| `ca-client` | Healthy, or **Not configured** if you chose not to manage certificates from the console |

**Not configured** for `ca-client` means a node waiting for its
certificate to be signed never appears on the **Nodes** page, because
only the CA knows about it. Set it up as in your install guide before
enrolling nodes, unless you will sign every certificate on the CA host.

## Check openvoxserver and openvoxdb

```sh tab="Containers"
docker compose -f docker-compose.yml exec openvoxserver \
  curl -ksS https://127.0.0.1:8140/status/v1/simple
docker compose -f docker-compose.yml exec openvoxdb \
  curl -ksS https://127.0.0.1:8081/status/v1/simple
```

```sh tab="Packages"
curl -ksS https://puppet.example.com:8140/status/v1/simple
H=$(hostname -f)
sudo curl -sS --cert /etc/puppetlabs/puppet/ssl/certs/$H.pem \
  --key /etc/puppetlabs/puppet/ssl/private_keys/$H.pem \
  --cacert /etc/puppetlabs/puppet/ssl/certs/ca.pem \
  https://$H:8081/status/v1/simple
```

Each answers `running`. Run the openvoxdb check on the openvoxdb host:
its port insists on a client certificate.

## Check classification

Ask enc-bridge, on the openvoxserver host, exactly as openvoxserver
does. Any certname works; one that is not a node yet is fine:

```sh tab="Containers"
docker compose -f docker-compose.yml exec -u puppet:0 openvoxserver \
  /usr/local/bin/enc-bridge test.example.com
```

```sh tab="Packages"
sudo -u puppet env ENC_BRIDGE_URL=https://console.example.com \
  ENC_BRIDGE_TOKEN_FILE=/etc/puppetlabs/enc-bridge-token \
  /usr/local/bin/enc-bridge test.example.com
```

It prints what openvoxserver would be told, such as `{}` for a
certname no group matches, or the environment and classes your groups
give every node. An error is the failure to catch: `permission denied`
means openvoxserver's user cannot read the token, and `401` means the
token is wrong or lacks `enc:read`.

## Check the console reaches openvoxserver

The console asks openvoxserver which classes and tasks your code
defines, and tells it to reload code after each deploy. Open any node
group on **Groups** and add a class:

- With code deployed, the class list offers your classes.
- With no code yet, it offers few or none, or says the Puppet server has
  no environment by that name. Either way the console reached
  openvoxserver, which is what this checks.
- If it says the list is unavailable, it says why: the console has no
  connection to the Puppet server (`CONSOLE_PUPPET_SERVER_URL` is not
  set), openvoxserver refuses it (its `auth.conf` rule for the console's
  certificate is missing), or it could not be reached at all.

## Check nodes can reach the node transport

Nodes keep a connection open to the console on port 8142, and the
console runs Puppet, tasks and patches through it. From the machine
that will become a node:

```sh tab="Linux and macOS"
curl -s --max-time 3 telnet://console.example.com:8142 </dev/null
```

```powershell tab="Windows"
Test-NetConnection console.example.com -Port 8142
```

On Linux and macOS, the console answers with a line starting
`INFO {"server_id":`, and `curl` then waits until its three seconds run
out; that is expected. On Windows, `TcpTestSucceeded` is `True`. Use the
address from
`CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR`: it is the one the install script
gives nodes, and its host name must be in the node transport
certificate.

## Confirm it worked

Every check above passed:

| Check | Result |
| --- | --- |
| `/health`, direct and through the proxy | every dependency `ok` |
| **System** | each dependency Healthy, `ca-client` Healthy or deliberately Not configured |
| openvoxserver and openvoxdb status | `running` |
| enc-bridge | an answer, not an error |
| class list on a group | your classes, or a note that the environment does not exist yet |
| port 8142 from a node's network | the console answers |

The console is ready for [Set up roles for your teams](set-up-roles.html)
and for nodes.

## If it goes wrong

Fix the first check that fails before looking at later ones: each
depends on those before it. The install guide you followed has a
verification step after each service, with what its failures mean.
