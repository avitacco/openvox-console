---
title: Install from packages and binaries
summary: Install openvoxserver, openvoxdb and Postgres from packages, build the console, and run it as a systemd service.
order: 3
---

This guide installs openvoxserver, openvoxdb and Postgres from the
OpenVox and distribution packages, and runs the console as a single
binary under systemd. Settle the names in [Plan a deployment](plan.html)
before you start.

The commands are for Debian and Ubuntu, with the RHEL, Rocky Linux and
AlmaLinux equivalent alongside where it differs. The parts can live on
one host or several; where a step belongs on a particular host, it says
so.

## Install openvoxserver

openvoxserver is the certificate authority every other part's
certificate comes from, so it comes first. Add the OpenVox 8 repository
and install it:

```sh tab="Debian and Ubuntu"
. /etc/os-release
curl -fsSL -o /tmp/openvox8-release.deb \
  "https://apt.voxpupuli.org/openvox8-release-${ID}${VERSION_ID}.deb"
sudo apt-get install -y /tmp/openvox8-release.deb
sudo apt-get update && sudo apt-get install -y openvox-server
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo dnf install -y https://yum.voxpupuli.org/openvox8-release-el-9.noarch.rpm
sudo dnf install -y openvox-server
```

The package does not create the CA itself. Its **first start creates the
CA and this server's own certificate**, issued for the host's certname,
normally its fully qualified name. In the common case there is nothing
more to do than start it:

```sh
sudo systemctl enable --now puppetserver
```

> [!CAUTION]
> Do not run `puppetserver ca setup` on a host that already has a CA. It
> only creates a CA that does not exist yet, and on an existing one it
> stops with "Existing file at .../ca_crt.pem". Deleting those files as
> the message suggests destroys your CA and every certificate it has ever
> issued, including every enrolled node's.

### Let the CA sign alternative names

The console's node transport certificate, and this server's own if you
reissue it below, carry more than one name. Out of the box the CA refuses
to sign such a request and leaves it waiting, so allow it once. In
`/etc/puppetlabs/puppetserver/conf.d/ca.conf`, add the setting inside the
`certificate-authority` block:

```text
certificate-authority: {
    allow-subject-alt-names: true
    ...
}
```

```sh
sudo systemctl restart puppetserver
```

### Check its certificate's names

A certificate is always valid for its own certname. If nodes and the
console both reach this server by its certname, there is nothing to
change. Otherwise, check which names the certificate already covers:

```sh
sudo openssl x509 -in /etc/puppetlabs/puppet/ssl/certs/$(hostname -f).pem \
  -noout -subject -ext subjectAltName
```

If a name from your plan is missing, reissue **only this server's own
certificate**, never the CA. Setting `dns_alt_names` afterwards does not
change a certificate that already exists, so clean and regenerate it
while the server is running:

```sh
sudo /opt/puppetlabs/bin/puppetserver ca clean --certname $(hostname -f)
sudo /opt/puppetlabs/bin/puppetserver ca generate --certname $(hostname -f) \
  --subject-alt-names puppet.example.com,openvoxserver
sudo systemctl restart puppetserver
```

> [!TIP]
> On a fresh host, you can set the names before the first start instead,
> and let that start create the certificate with them:
> `sudo /opt/puppetlabs/bin/puppet config set --section server dns_alt_names puppet.example.com,openvoxserver`

### Check it is running

```sh
curl -ksS https://puppet.example.com:8140/status/v1/simple
```

The reply is `running`.

## Install openvoxdb and its database

### Enroll openvoxdb's host

openvoxdb does not request a certificate itself: its setup copies the one
its host already has. If openvoxdb has a host of its own, enroll that host
with the CA first, then sign its request on the CA if the CA does not sign
automatically:

```sh
sudo /opt/puppetlabs/bin/puppet ssl bootstrap --server puppet.example.com

# on the CA host:
sudo /opt/puppetlabs/bin/puppetserver ca sign --certname <openvoxdb host>
```

Skip this when openvoxdb shares a host with openvoxserver, which already
has a certificate.

### Create its database

openvoxdb needs a Postgres database of its own, which the package does not
create:

```sh tab="Debian and Ubuntu"
sudo apt-get install -y postgresql
sudo systemctl enable --now postgresql
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo dnf install -y postgresql-server postgresql-contrib
sudo postgresql-setup --initdb
# Accept passwords over local connections, which are refused by the
# default "ident" rules, and store passwords to match.
sudo sed -i -E 's/^(host .*)(ident)$/\1scram-sha-256/' /var/lib/pgsql/data/pg_hba.conf
echo "password_encryption = 'scram-sha-256'" | sudo tee -a /var/lib/pgsql/data/postgresql.conf
sudo systemctl enable --now postgresql
```

On RHEL and its rebuilds, `pg_trgm` below comes from `postgresql-contrib`,
and the password change has to come before the users are created: a
password stored before it cannot be checked by the new rules.

```sh
sudo -u postgres createuser --pwprompt puppetdb
sudo -u postgres createdb --owner=puppetdb puppetdb
# openvoxdb refuses to start without this extension, and creating it
# needs superuser rights - so it is run as postgres, not as puppetdb.
sudo -u postgres psql -d puppetdb -c 'CREATE EXTENSION IF NOT EXISTS pg_trgm;'
```

Check Postgres is accepting connections:

```sh
pg_isready
```

The reply ends in `accepting connections`.

> [!NOTE]
> On Debian and Ubuntu, `systemctl status postgresql` reads
> `active (exited)`, and that is normal: that unit only starts the real
> per-cluster one. `pg_lsclusters` shows the cluster itself as `online`.

### Install and start openvoxdb

```sh tab="Debian and Ubuntu"
sudo apt-get install -y openvoxdb
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo dnf install -y openvoxdb
```

Tell it where its database is. Without this file it will not start, and
exits with `No subname set in the "database" config.`:

```ini
[database]
subname = //localhost:5432/puppetdb
username = puppetdb
password = <the password you set above>
```

Save that as `/etc/puppetlabs/puppetdb/conf.d/database.ini`, using the
database host's name instead of `localhost` if it is elsewhere, and
restrict it:

```sh
sudo chown puppetdb:puppetdb /etc/puppetlabs/puppetdb/conf.d/database.ini
sudo chmod 640 /etc/puppetlabs/puppetdb/conf.d/database.ini
```

Say which certificates may use it. **Do not skip this**: without the
list, every node's certificate can write to openvoxdb, so someone with
root on one node could store false facts about any node, including the
certificate extensions that node groups can match on.

```ini
[puppetdb]
certificate-allowlist = /etc/puppetlabs/puppetdb/certificate-allowlist
```

Save that as `/etc/puppetlabs/puppetdb/conf.d/allowlist.ini`. Then write
the list itself, one certname per line: the openvoxserver host's, which
stores the data, and `console`, the certificate the console gets
[further on](#issue-the-console-s-certificates):

```sh
printf '%s\n' <openvoxserver host> console \
  | sudo tee /etc/puppetlabs/puppetdb/certificate-allowlist
```

Then copy the host's certificates into place and start it:

```sh
sudo /opt/puppetlabs/bin/puppetdb ssl-setup
sudo systemctl enable --now puppetdb
```

If it fails to start, `/var/log/puppetlabs/puppetdb/puppetdb.log` holds
the real reason; systemd's own error is usually just the consequence.

### Send catalogs and reports to it

On the openvoxserver host, install the terminus that sends catalogs and
reports to openvoxdb:

```sh tab="Debian and Ubuntu"
sudo apt-get install -y openvoxdb-termini
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo dnf install -y openvoxdb-termini
```

### Check it is running

openvoxdb's HTTPS port insists on a client certificate, so ask with the
host's own. Without one, the reply is `certificate required`:

```sh
H=$(hostname -f)
sudo curl -sS --cert /etc/puppetlabs/puppet/ssl/certs/$H.pem \
  --key /etc/puppetlabs/puppet/ssl/private_keys/$H.pem \
  --cacert /etc/puppetlabs/puppet/ssl/certs/ca.pem \
  https://$H:8081/status/v1/simple
```

The reply is `running`. The log may report that "the read-database user
is not configured properly". That is about a separate read-only user
this guide does not set up, and openvoxdb runs without one.

## Create the console's database

The console keeps its own data in a database separate from openvoxdb's.
It creates its schema itself on first start; all it needs is an empty
database and a role that owns it. On the Postgres host:

```sh
sudo -u postgres createuser --pwprompt console
sudo -u postgres createdb --owner=console console
```

If the console will run on a different host, Postgres also has to listen
on the network. It listens on `localhost` only by default, so a remote
connection is refused even though `pg_isready` passes locally. Allow the
console's host or subnet, adjusting the address range:

```sh tab="Debian and Ubuntu"
sudo -u postgres psql -c "ALTER SYSTEM SET listen_addresses = '*';"
echo 'host console console 10.0.0.0/24 scram-sha-256' \
  | sudo tee -a /etc/postgresql/*/main/pg_hba.conf
sudo systemctl restart postgresql@*-main.service
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo -u postgres psql -c "ALTER SYSTEM SET listen_addresses = '*';"
echo 'host console console 10.0.0.0/24 scram-sha-256' \
  | sudo tee -a /var/lib/pgsql/data/pg_hba.conf
sudo systemctl restart postgresql
```

Check the console's role can connect, from the console's host (`psql`
comes with the `postgresql-client` package there):

```sh
PGPASSWORD='<password>' psql -h <postgres host> -U console -d console -c 'select 1;'
```

> [!TIP]
> Keep the single quotes. A password containing `$` is otherwise expanded
> by the shell before psql sees it.

## Issue the console's certificates

The console needs two certificates from the CA, and optionally a third.
Generate them on the openvoxserver host, then copy them to the console's
host, into `/etc/openvox-console/`. Create that directory first, on the
console's host, with the user the console will run as:

```sh
sudo useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin openvox-console
sudo install -d -m 0750 -o root -g openvox-console /etc/openvox-console
```

### The openvoxdb client certificate

This is how the console authenticates to openvoxdb:

```sh
sudo /opt/puppetlabs/bin/puppetserver ca generate --certname console
```

<!-- include: generate-error-note.md -->

It writes three files the console needs. Copy them across under these
names:

| On the openvoxserver host | On the console host |
| --- | --- |
| `/etc/puppetlabs/puppet/ssl/certs/console.pem` | `/etc/openvox-console/console-cert.pem` |
| `/etc/puppetlabs/puppet/ssl/private_keys/console.pem` | `/etc/openvox-console/console-key.pem` |
| `/etc/puppetlabs/puppet/ssl/certs/ca.pem` | `/etc/openvox-console/ca.pem` |

### The node transport certificate

Nodes check this certificate when they connect to the console, so it must
carry the exact name they dial: the host part of
`CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR`.

```sh
sudo /opt/puppetlabs/bin/puppetserver ca generate --certname node-transport \
  --subject-alt-names console.example.com,node-transport
```

Copy `certs/node-transport.pem` and `private_keys/node-transport.pem`
across the same way, as `node-transport-cert.pem` and
`node-transport-key.pem`. Nodes authenticate back with their own
certificates from the same CA, so the console needs nothing else for
them.

<!-- include: rbac-key.md -->

Generate it on the console's host, into `/etc/openvox-console/`.

<!-- include: ca-client-intro.md -->

Issuing it writes to CA state that the running server also writes, so
stop openvoxserver while it is issued:

```sh
sudo systemctl stop puppetserver
sudo /opt/puppetlabs/bin/puppetserver ca generate --ca-client --certname console-ca-client
sudo systemctl start puppetserver
```

Copy `certs/console-ca-client.pem` and `private_keys/console-ca-client.pem`
across as `ca-client-cert.pem` and `ca-client-key.pem`. Then confirm the
CA accepts it, from the console's host:

```sh
curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  --cert /etc/openvox-console/ca-client-cert.pem \
  --key /etc/openvox-console/ca-client-key.pem \
  --cacert /etc/openvox-console/ca.pem \
  https://puppet.example.com:8140/puppet-ca/v1/certificate_statuses/all
```

`HTTP 200` means it works.

## Build the console

The console is one binary with its web interface built in. There is no
package of it; build it from the source repository. You need Go at the
version named in `go.mod`, and git.

```sh
git clone https://github.com/avitacco/openvox-console.git
cd openvox-console
```

The console also serves the node agent that nodes install, from its own
package repository, and those agents are built into the console binary.
Build them first, or every node install fails with a 404:

```sh
make agent-binaries
make agent-packages
make build
```

That leaves `bin/console` and `bin/enc-bridge`. Install the console on its
host:

```sh
sudo install -m 0755 bin/console /usr/local/bin/console
```

## Configure the console

The console is configured with environment variables only, in a file in
the `/etc/openvox-console/` directory you created for its certificates.

Six settings are required, and the console refuses to start without them,
naming the one that is missing. Put them in
`/etc/openvox-console/console.env`:

```ini
CONSOLE_POSTGRES_DSN=postgres://console:<password>@<postgres host>:5432/console?sslmode=require
CONSOLE_OPENVOXDB_URL=https://<openvoxdb host>:8081
CONSOLE_OPENVOXDB_CERT_FILE=/etc/openvox-console/console-cert.pem
CONSOLE_OPENVOXDB_KEY_FILE=/etc/openvox-console/console-key.pem
CONSOLE_OPENVOXDB_CA_FILE=/etc/openvox-console/ca.pem
CONSOLE_RBAC_SIGNING_KEY_FILE=/etc/openvox-console/rbac-signing-key.pem
```

> [!NOTE]
> `sslmode=require` assumes your Postgres serves TLS, which it should
> once the connection leaves the host. If the console and Postgres share
> a host and Postgres has no certificate, use `sslmode=disable`.

The rest is optional, and each optional feature switches itself off
rather than blocking startup. For a real deployment, add:

```ini
# Where the console listens, and how the outside world reaches it. It
# listens on loopback only: the TLS proxy in front of it is the way in.
# On a host shared with openvoxdb, which holds 8080, use 127.0.0.1:8088.
CONSOLE_HTTP_ADDR=127.0.0.1:8080
CONSOLE_BASE_URL=https://console.example.com

# The first admin user, created only while there are no users. The
# password needs at least 12 characters.
CONSOLE_BOOTSTRAP_ADMIN_USERNAME=admin
CONSOLE_BOOTSTRAP_ADMIN_PASSWORD=<a strong password>

# The node transport. ADDR is what the console binds; PUBLIC_ADDR is what
# a node dials, and its host must be in the node transport certificate.
CONSOLE_NODE_TRANSPORT_ADDR=:8142
CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR=console.example.com:8142
CONSOLE_NODE_TRANSPORT_CERT_FILE=/etc/openvox-console/node-transport-cert.pem
CONSOLE_NODE_TRANSPORT_KEY_FILE=/etc/openvox-console/node-transport-key.pem
CONSOLE_NODE_TRANSPORT_CA_FILE=/etc/openvox-console/ca.pem

# The Puppet server a node should enroll against, written into the node
# install script.
CONSOLE_PUPPET_SERVER_PUBLIC_ADDR=puppet.example.com

# Certificate management from the Nodes page (the optional credential).
CONSOLE_CA_CLIENT_URL=https://puppet.example.com:8140
CONSOLE_CA_CLIENT_CERT_FILE=/etc/openvox-console/ca-client-cert.pem
CONSOLE_CA_CLIENT_KEY_FILE=/etc/openvox-console/ca-client-key.pem
CONSOLE_CA_CLIENT_CA_FILE=/etc/openvox-console/ca.pem

# Puppet tasks: where the console asks which tasks your deployed code
# contains. Uses the openvoxdb client certificate above unless you name
# another with CONSOLE_PUPPET_SERVER_CERT_FILE, _KEY_FILE and _CA_FILE.
CONSOLE_PUPPET_SERVER_URL=https://puppet.example.com:8140
```

Tasks need no certificate of their own: openvoxserver lets any
certificate from its CA read tasks, so the openvoxdb client certificate
serves. Do not point them at the certificate-admin credential, which can
do far more than reading tasks needs. See [Run jobs](run-jobs.html)
for running them.

### Let the console make new code live

openvoxserver keeps each environment's code in memory. After a deploy the
console tells it to load the new code, and until it does, nodes keep
getting the previous code. OpenVox Server 9 accepts that only from
certificates with a special extension, which the console's does not have.
Version 8 accepts it from any certificate, so there the rule is not needed
yet, but you will need it when you upgrade. Adding it on version 8 also
stops other certificates from making the request. Skip this step if you do
not deploy code from the console.

On openvoxserver's host, add this rule to the `rules` list in
`/etc/puppetlabs/puppetserver/conf.d/auth.conf`. `console` is the name of
the openvoxdb client certificate you issued above. The `sort-order` puts
the rule ahead of the stock one, so it also repeats what that one allows:

```
{
    match-request: {
        path: "/puppet-admin-api/v1/environment-cache"
        type: path
        method: delete
    }
    allow: [
        "console"
        { extensions: { pp_cli_auth: "true" } }
    ]
    sort-order: 400
    name: "openvox console environment cache"
},
```

Then reload openvoxserver:

```sh
sudo systemctl reload puppetserver
```

Do the same on every compile server.

Check it from the console's host. This asks the server to forget an
environment that does not exist, so it changes nothing. `HTTP 204` means
the console may do it:

```sh
sudo curl -sS -o /dev/null -w 'HTTP %{http_code}\n' -X DELETE \
  --cert /etc/openvox-console/console-cert.pem \
  --key /etc/openvox-console/console-key.pem \
  --cacert /etc/openvox-console/ca.pem \
  'https://puppet.example.com:8140/puppet-admin-api/v1/environment-cache?environment=access_check'
```

`HTTP 403` means the rule is missing or names another certificate. Code
deployed from the console then reaches nodes only after openvoxserver
restarts, and the console says so: see
[When deployed code is not live](deploy-code.html#when-deployed-code-is-not-live).

### Let the console read the class list

A node group's page offers the classes your deployed code defines, with
their parameters, so they are picked rather than typed. The console
reads them from openvoxserver over the same connection as tasks, but
openvoxserver lets no certificate read classes until a rule says so.

On openvoxserver's host, add this rule to the `rules` list in
`/etc/puppetlabs/puppetserver/conf.d/auth.conf`, above the final
`puppetlabs deny all` rule. `console` is the name of the openvoxdb
client certificate you issued above:

```
{
    match-request: {
        path: "/puppet/v3/environment_classes"
        type: path
        method: get
    }
    allow: "console"
    sort-order: 500
    name: "openvox console class discovery"
},
```

Then reload openvoxserver:

```sh
sudo systemctl reload puppetserver
```

Check it from the console's host. `HTTP 200` means the list can be read:

```sh
sudo curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  --cert /etc/openvox-console/console-cert.pem \
  --key /etc/openvox-console/console-key.pem \
  --cacert /etc/openvox-console/ca.pem \
  'https://puppet.example.com:8140/puppet/v3/environment_classes?environment=production'
```

`HTTP 403` means the rule is missing or names another certificate.
Nothing else depends on this step: without it the group page says the
list is unavailable, and classes are entered by name. See
[Classify nodes](classify.html).

### Let the console preview code changes (optional)

The console can show what a branch of your Puppet code would change on
your nodes before you merge it. It does that by having openvoxserver
compile their catalogs, which openvoxserver allows nobody by default.

> [!WARNING]
> Whoever holds the private key of the certificate named here can
> compile the catalog of any node, and read the secrets in it. Leave the
> rule out if you do not use previews.

On openvoxserver's host, add this rule to the same list in
`/etc/puppetlabs/puppetserver/conf.d/auth.conf`. Its `sort-order` puts
it ahead of the stock rule that denies everyone:

```
{
    match-request: {
        path: "^/puppet/v4/catalog/?$"
        type: regex
        method: post
    }
    allow: "console"
    sort-order: 400
    name: "openvox console catalog previews"
},
```

Then reload openvoxserver:

```sh
sudo systemctl reload puppetserver
```

The **Change previews** page, under **Code**, says whether the rule is
in place. See [Preview a code change](change-previews.html).

### Keep secrets in files

Any setting can be read from a file instead: name the file in the
setting's name followed by `_FILE`. That keeps passwords out of the
process environment:

```ini
CONSOLE_POSTGRES_DSN_FILE=/etc/openvox-console/postgres-dsn
CONSOLE_BOOTSTRAP_ADMIN_PASSWORD_FILE=/etc/openvox-console/bootstrap-admin-password
```

A trailing newline in the file is ignored. A file that is named but
cannot be read stops the console from starting, rather than letting it
start with the value silently empty.

Finally, make every file readable by the console's user and nobody else:

```sh
sudo sh -c 'chown root:openvox-console /etc/openvox-console/* && chmod 0640 /etc/openvox-console/*'
```

The `sh -c` matters: your own shell cannot list that directory, so a
plain `sudo chown ... /etc/openvox-console/*` fails with "No such file
or directory".

## Run it under systemd

Create `/etc/systemd/system/openvox-console.service`:

```ini
[Unit]
Description=OpenVox Console
After=network-online.target
Wants=network-online.target

[Service]
EnvironmentFile=/etc/openvox-console/console.env
ExecStart=/usr/local/bin/console
Restart=on-failure
User=openvox-console
Group=openvox-console

[Install]
WantedBy=multi-user.target
```

Then start it:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now openvox-console
journalctl -u openvox-console -f
```

<!-- include: tls-proxy.md -->

<!-- include: first-start.md -->

<!-- include: enc-token.md -->

### Install enc-bridge on openvoxserver's host

Copy `bin/enc-bridge` from your build to the openvoxserver host and
install it:

```sh
sudo install -m 0755 enc-bridge /usr/local/bin/enc-bridge
```

Save the token where only openvoxserver's user can read it:

```sh
printf '%s' '<the enc:read service token>' | sudo tee /etc/puppetlabs/enc-bridge-token >/dev/null
sudo chown root:puppet /etc/puppetlabs/enc-bridge-token
sudo chmod 0640 /etc/puppetlabs/enc-bridge-token
```

enc-bridge reads where the console is, and its token, from its
environment, which it inherits from openvoxserver. Give openvoxserver
both, with `sudo systemctl edit puppetserver`:

```ini
[Service]
Environment=ENC_BRIDGE_URL=https://console.example.com
Environment=ENC_BRIDGE_TOKEN_FILE=/etc/puppetlabs/enc-bridge-token
```

enc-bridge checks the console's certificate against the openvoxserver
host's system certificate store. If the proxy's certificate comes from
your own CA, add that CA to the store, or classification fails with
`certificate signed by unknown authority`:

```sh tab="Debian and Ubuntu"
sudo cp <your CA>.crt /usr/local/share/ca-certificates/
sudo update-ca-certificates
```

```sh tab="RHEL, Rocky and AlmaLinux"
sudo cp <your CA>.crt /etc/pki/ca-trust/source/anchors/
sudo update-ca-trust
```

Then point Puppet at it, in the `[server]` section of
`/etc/puppetlabs/puppet/puppet.conf`, and restart openvoxserver:

```ini
[server]
node_terminus = exec
external_nodes = /usr/local/bin/enc-bridge
```

```sh
sudo systemctl restart puppetserver
```

### Let nodes read configuration data

Optional. This lets nodes read the **configuration data** set on node
groups with `lookup()`, ahead of your control repo's Hiera data. The
function runs `enc-bridge --data`, so it uses the same console address and
token as classification and needs nothing more configured. It needs an
enc-bridge built from this version.

The function has to be installed in Puppet's own function directory,
the only place openvoxserver loads a global Hiera function from. From
your build's checkout:

```sh
sudo install -m 0644 openvoxserver-init/console_config_data.rb \
  /opt/puppetlabs/puppet/lib/ruby/vendor_ruby/puppet/functions/console_config_data.rb
```

Then add it to the **global** Hiera configuration,
`/etc/puppetlabs/puppet/hiera.yaml`, first in the hierarchy so that
console data wins. The package installs a placeholder file there; if you
have not changed it, replace it with this:

```yaml
---
version: 5
hierarchy:
  - name: "Console configuration data"
    data_hash: console_config_data
```

If you already have a global `hiera.yaml`, add the entry to it and keep
your own entries after it.

```sh
sudo systemctl restart puppetserver
```

Check after upgrading the `openvox-agent` package that the file is still
there, and install it again if not. If a node's run fails with "Unable to find 'data_hash'
function named 'console_config_data'", the function is not in that
directory. The container image does all of
this itself on every start.

### Check classification

Run enc-bridge the way openvoxserver does: as its user, with the same
settings. This checks the program, the token, the file permissions and
the console's answer in one command:

```sh
sudo -u puppet env ENC_BRIDGE_URL=https://console.example.com \
  ENC_BRIDGE_TOKEN_FILE=/etc/puppetlabs/enc-bridge-token \
  /usr/local/bin/enc-bridge <a certname>
```

<!-- include: enc-verify.md -->

## Upgrade later

To move to a newer console, pull the source, rebuild in the same order,
install the new binary and restart:

```sh
git pull
make agent-binaries
make agent-packages
make build
sudo install -m 0755 bin/console /usr/local/bin/console
sudo systemctl restart openvox-console
```

<!-- include: checklist.md -->
