---
title: Install with containers
summary: Run openvoxserver, openvoxdb, both databases and the console with Docker Compose, from an empty host to a console ready for nodes.
order: 2
---

This guide runs the whole stack from the project's production compose
file and published images. Nothing is built on the host. Settle the names
in [Plan a deployment](plan.html) before you start.

You need a Linux host with Docker Engine and the Compose plugin, and a
user that can run `docker` without `sudo`.

## Get the compose file

`docker-compose.yml` in the project repository is the production stack:
the console, both databases, openvoxserver and openvoxdb. Copy that one
file to the host, into a directory of its own, owned by your user:

```sh
sudo mkdir -p /opt/openvox-console
sudo chown "$USER": /opt/openvox-console
mkdir -p /opt/openvox-console/secrets /opt/openvox-console/certs
cd /opt/openvox-console
curl -fsSLO https://raw.githubusercontent.com/avitacco/openvox-console/main/docker-compose.yml
```

> [!WARNING]
> Do not deploy from a checkout of the repository. A checkout also
> carries `docker-compose.override.yml`, the development stack, which a
> bare `docker compose up` loads silently: throwaway passwords, open
> database ports and automatic certificate signing. Every command in
> this guide passes `-f docker-compose.yml` so that only the production
> file is ever read.

## Set the deployment's own values

Create `.env` beside the compose file. The compose file refuses to start
while any of the first three is unset, so a deployment cannot come up on a
placeholder:

```sh
CONSOLE_BASE_URL=https://console.example.com
CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR=console.example.com:8142
OPENVOXDB_POSTGRES_PASSWORD=<a strong password>

# Every name nodes or the console use to reach openvoxserver, beyond its
# own name "openvoxserver" - see Plan a deployment.
OPENVOXSERVER_DNS_ALT_NAMES=puppet.example.com

# The Puppet server a node should enroll against, written into the node
# install script. Must be one of the names above.
CONSOLE_PUPPET_SERVER_PUBLIC_ADDR=puppet.example.com

# The first admin user, created only while there are no users. Its
# password is a secret file, below. Without this name no admin is
# created and nobody can log in.
CONSOLE_BOOTSTRAP_ADMIN_USERNAME=admin

# The console's plain-HTTP port, published on loopback only, so the
# TLS proxy in front of it is the only way in. See "Put TLS in front of
# the console" below.
CONSOLE_HTTP_PORT=127.0.0.1:8080
```

Choose which release to run, and set it for both images the project
publishes: the console and its openvoxserver. Use the newest release on
the project's
[releases page](https://github.com/avitacco/openvox-console/releases):

```sh
CONSOLE_IMAGE_TAG=0.5.0
OPENVOXSERVER_IMAGE_TAG=0.5.0
```

> [!WARNING]
> Image tags drop the release's leading `v`: release `v0.5.0` is image tag
> `0.5.0`, and asking for `v0.5.0` fails with `not found`. Images are
> published only when a release is cut, so leave neither setting unset:
> both default to `main`, which is not kept up to date.

## Write the secrets

Secrets are files in `secrets/`, one value per file, rather than
environment variables, so they never appear in `docker inspect`:

```sh
printf '%s' '<console database password>' > secrets/console_postgres_password
printf 'postgres://console:%s@console-postgres:5432/console?sslmode=disable' '<console database password>' \
  > secrets/console_postgres_dsn
printf '%s' '<a strong password, 12 characters or more>' > secrets/console_bootstrap_admin_password
chmod 600 secrets/*
```

The console's database connection string must use the same password as
`console_postgres_password`. `sslmode=disable` is deliberate: the
Postgres container runs without TLS, and the connection never leaves the
compose network, so asking for TLS would only make the console fail to
connect.

openvoxserver also needs a token file, `enc_bridge_token`, which you
fill in once the console is running. Create it empty for now, because
openvoxserver will not start without it:

```sh
: > secrets/enc_bridge_token
```

## Start the certificate authority

openvoxserver is the CA every other part's certificate comes from, so it
starts first and on its own:

```sh
docker compose -f docker-compose.yml up -d openvoxserver
```

Its first start creates the CA, which takes a minute or two. Wait until
it reports itself running:

```sh
docker compose -f docker-compose.yml exec openvoxserver \
  curl -ksS https://127.0.0.1:8140/status/v1/simple
```

The reply is `running`.

> [!CAUTION]
> The `openvoxserver-ca` volume *is* your certificate authority. Losing
> it means every node has to enroll again. Back it up, and never remove it
> with `docker compose down -v`.

## Issue the console's certificates

The console needs two certificates from the CA, and optionally a third.
Issue them inside the running openvoxserver container and copy them
into `certs/`, where the compose file mounts them for the console.

### The openvoxdb client certificate

This is how the console authenticates to openvoxdb:

```sh
docker compose -f docker-compose.yml exec openvoxserver \
  puppetserver ca generate --certname console

docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/certs/console.pem certs/console-cert.pem
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/private_keys/console.pem certs/console-key.pem
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/certs/ca.pem certs/ca.pem
```

<!-- include: generate-error-note.md -->

The compose file lets only this certificate and openvoxserver's use
openvoxdb. A node's certificate is refused, so a node cannot store false
facts there. If you issue the certificate under another name, set
`OPENVOXDB_CLIENT_CERTNAME` to it.

An installation made before the compose file had this list gets it when
openvoxdb is next recreated:

```sh
docker compose -f docker-compose.yml up -d openvoxdb
```

### The node transport certificate

Nodes check this certificate when they connect to the console, so it
must carry the exact name they dial: the host part of
`CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR`.

```sh
docker compose -f docker-compose.yml exec openvoxserver \
  puppetserver ca generate --certname node-transport \
  --subject-alt-names console.example.com,node-transport

docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/certs/node-transport.pem certs/node-transport-cert.pem
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/private_keys/node-transport.pem certs/node-transport-key.pem
```

Nodes authenticate back with their own certificates from the same CA,
which is why the console needs no other file for them.

<!-- include: rbac-key.md -->

Generate it straight into `certs/`:

```sh
openssl ecparam -genkey -name prime256v1 -noout -out certs/rbac-signing-key.pem
```

<!-- include: ca-client-intro.md -->

Issuing it writes to CA state that a running openvoxserver also writes,
so stop openvoxserver first and issue it from a one-off container using
the same volumes. Compose names volumes after the project directory, so
check the exact names first:

```sh
docker volume ls | grep openvoxserver
```

Then, using the two names it printed:

```sh
docker compose -f docker-compose.yml stop openvoxserver

docker run --rm --entrypoint "" \
  -v openvox-console_openvoxserver-ssl:/etc/puppetlabs/puppet/ssl \
  -v openvox-console_openvoxserver-ca:/etc/puppetlabs/puppetserver/ca \
  ghcr.io/avitacco/openvox-console-server:0.5.0 \
  puppetserver ca generate --ca-client --force --certname console-ca-client

docker compose -f docker-compose.yml start openvoxserver
```

> [!WARNING]
> `--force` is required here. Before signing, the command checks that
> the server is really stopped, and inside a bare container it cannot
> tell, so without `--force` it prints "Could not determine whether
> Puppet Server is online" and exits having created nothing. Read its
> output rather than assuming it worked.

It reports writing its files under a long `.puppetlabs` path. Ignore
that: in the volumes they land in the usual place. Copy them out:

```sh
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/certs/console-ca-client.pem certs/ca-client-cert.pem
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppet/ssl/private_keys/console-ca-client.pem certs/ca-client-key.pem
```

Then tell the console where the CA is, in `.env`. Inside the compose
network the console reaches openvoxserver by its container name, which
is always in openvoxserver's certificate:

```sh
CONSOLE_CA_CLIENT_URL=https://openvoxserver:8140
```

Confirm the credential is accepted, from inside openvoxserver:

```sh
docker compose -f docker-compose.yml exec openvoxserver \
  curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  --cert /etc/puppetlabs/puppet/ssl/certs/console-ca-client.pem \
  --key /etc/puppetlabs/puppet/ssl/private_keys/console-ca-client.pem \
  --cacert /etc/puppetlabs/puppet/ssl/certs/ca.pem \
  https://openvoxserver:8140/puppet-ca/v1/certificate_statuses/all
```

`HTTP 200` means the CA accepts it.

### Tasks

Running Puppet tasks needs nothing more. The console asks openvoxserver
which tasks your deployed code contains, at
`https://openvoxserver:8140`, using the openvoxdb client certificate you
already issued; openvoxserver lets any certificate from its CA read
tasks. To turn tasks off, set the address to nothing in `.env`:

```sh
CONSOLE_PUPPET_SERVER_URL=
```

See [Run jobs](run-jobs.html) for running them.

### New code and the class list

openvoxserver keeps each environment's code in memory, so after a deploy
the console tells it to load the new code. The console also reads the
classes your code defines from it, so that a node group's page offers
them, with their parameters, rather than have you type them. Both use the
same connection as tasks.

openvoxserver allows neither by default. The server image in the compose
file adds the rules on every start, for the certificate named `console` -
the openvoxdb client certificate you issued above - so there is nothing
to configure. If you issued it under another name, set that name in
`.env`:

```sh
CONSOLE_CERTNAME=my-console-cert
```

An install that already sets `CLASS_DISCOVERY_CERTNAME`, the older name
of this setting, keeps working.

Check it from inside openvoxserver, with the console's certificate.
`HTTP 200` means the list can be read:

```sh
docker compose -f docker-compose.yml exec openvoxserver \
  curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  --cert /etc/puppetlabs/puppet/ssl/certs/console.pem \
  --key /etc/puppetlabs/puppet/ssl/private_keys/console.pem \
  --cacert /etc/puppetlabs/puppet/ssl/certs/ca.pem \
  'https://openvoxserver:8140/puppet/v3/environment_classes?environment=production'
```

`HTTP 403` means the rules do not name this certificate. The group page
then says the list is unavailable, and classes are entered by name.
Deployed code is not used until openvoxserver restarts either, which the
**Code** page warns about: see
[When deployed code is not live](deploy-code.html#when-deployed-code-is-not-live). See
[Classify nodes](classify.html).

### Change previews (optional)

The console can show what a branch of your Puppet code would change on
your nodes before you merge it. It does that by having openvoxserver
compile their catalogs, which openvoxserver allows nobody by default.
To allow the console's certificate, name it in `.env`:

```sh
CATALOG_PREVIEW_CERTNAME=console
```

> [!WARNING]
> Whoever holds that certificate's private key can then compile the
> catalog of any node, and read the secrets in it. Leave this unset if
> you do not use previews.

The rule is added when the openvoxserver container is created. If it is
running already, recreate it, which interrupts agent runs for about a
minute:

```sh
docker compose -f docker-compose.yml up -d openvoxserver
```

To take the permission away again, remove the setting and recreate the
container the same way. See [Preview a code change](change-previews.html).

## Start everything else

```sh
docker compose -f docker-compose.yml pull
docker compose -f docker-compose.yml up -d
```

openvoxdb requests its own certificate from the CA on first start. The
compose file signs exactly that one request automatically, through an
allow list holding only `openvoxdb`; nodes are never signed that way.
openvoxdb then waits for its database, and the console waits for both.
Watch them come up:

```sh
docker compose -f docker-compose.yml ps
```

Every service reaches `healthy` within a few minutes.

### If openvoxdb never becomes healthy

openvoxdb gives up if its certificate request is not signed within two
minutes, and when it does, it writes the failure into its own certificate
file. Every restart after that sees a certificate file, skips enrolling,
and fails with `No certs found in 'ssl-cert' file`. It does not recover
on its own. Reset its identity rather than restarting it:

```sh
docker compose -f docker-compose.yml rm -sf openvoxdb
docker volume rm openvox-console_openvoxdb-ssl
docker compose -f docker-compose.yml exec openvoxserver \
  puppetserver ca clean --certname openvoxdb
docker compose -f docker-compose.yml up -d openvoxdb
```

The volume name follows the project directory's name; check it with
`docker volume ls`. Skipping the `ca clean` leaves the CA holding a signed
certificate for `openvoxdb` with no key to match, and the fresh start
fails with `No keypair on disk and CA already has signed certificate`.

<!-- include: tls-proxy.md -->

<!-- include: first-start.md -->

<!-- include: enc-token.md -->

### Give openvoxserver the token

The openvoxserver image already contains `enc-bridge`, the Puppet
configuration that uses it, and the Hiera function that lets nodes read
[configuration data](classify.html#set-configuration-data), so all
it needs is the token. Write it to the
secret file you created empty earlier:

```sh
printf '%s' '<the enc:read service token>' > secrets/enc_bridge_token
```

openvoxserver does not run as root inside its container, and Compose
mounts secret files with their ownership on the host. A file readable only
by your own user is therefore unreadable to openvoxserver, and
classification fails. Give group 0 read access and protect the directory
instead:

```sh
sudo chgrp 0 secrets/enc_bridge_token
chmod 640 secrets/enc_bridge_token
chmod 700 secrets
```

Recreate openvoxserver so it reads the new token:

```sh
docker compose -f docker-compose.yml up -d --force-recreate openvoxserver
```

### Check classification

Ask enc-bridge directly, as openvoxserver runs it. This checks the
program, the token, the file permissions and the console's answer in one
command:

```sh
docker compose -f docker-compose.yml exec -u puppet:0 openvoxserver \
  /usr/local/bin/enc-bridge <a certname>
```

<!-- include: enc-verify.md -->

openvoxserver caches environments. Code deployed from the console flushes
that cache automatically. Code placed on the server any other way, such as
by hand or by a script, needs a manual flush, or the same error persists:

```sh
docker compose -f docker-compose.yml exec openvoxserver sh -c \
  'curl -ksS -X DELETE \
     --cert /etc/puppetlabs/puppet/ssl/certs/openvoxserver.pem \
     --key /etc/puppetlabs/puppet/ssl/private_keys/openvoxserver.pem \
     https://127.0.0.1:8140/puppet-admin-api/v1/environment-cache'
```

### Do without the environment cache

If the console cannot tell openvoxserver about new code, for example
because something else manages its `auth.conf`, you can turn the cache
off. In a compose file of your own, passed after the main one:

```yaml
services:
  openvoxserver:
    environment:
      OPENVOXSERVER_ENVIRONMENT_TIMEOUT: "0"
```

New code is then used at once, without anyone telling the server. The
cost is that openvoxserver loads and parses the whole environment again
for every catalog, which takes more time and CPU the more modules you
have. Prefer the default.

## Upgrade later

To move to a newer release, set both `CONSOLE_IMAGE_TAG` and
`OPENVOXSERVER_IMAGE_TAG` in `.env` to it, without the `v`, and bring the
stack up again. Compose recreates only what changed:

```sh
docker compose -f docker-compose.yml pull
docker compose -f docker-compose.yml up -d
```

The compose file does not publish openvoxdb's port, so for the check
below, ask it from inside its container:
`docker compose -f docker-compose.yml exec openvoxdb curl -ksS https://127.0.0.1:8081/status/v1/simple`

<!-- include: checklist.md -->
