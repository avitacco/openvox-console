---
title: Back up the console
summary: Take a backup of everything the console cannot rebuild, its database, keys, certificates and configuration, together with the CA it depends on.
day: 0
order: 2
guides: containers, packages, rotate-signing-key
---

Most of what the console shows can be rebuilt: node facts come back at
each node's next run, and deployed code comes back from git with a
deploy. What cannot be rebuilt is the console's own database, the keys
it signs and seals with, and the CA every node's certificate comes from.
This task backs those up, and checks the backup can be read, before
anyone depends on the console.

## Before you start

- A shell on the console's host, the openvoxserver host and, with
  packages, the Postgres host.
- Somewhere to keep backups that is not the console's host.

## What to back up

| What | Why | Rebuild without it? |
| --- | --- | --- |
| The console's database | users, roles, node groups, jobs, schedules, deploy history, activity, stored credentials | no |
| The console's files: certificates, the token signing key, secrets and configuration | the console cannot start, or nobody stays signed in | no |
| The secrets key (`CONSOLE_SECRETS_KEY_FILE`), if you set one | it seals stored credentials: vulnerability providers, agentless SSH targets, AI agent requests | no: they become unreadable |
| openvoxserver's CA | every node's certificate, and the console's own | no: every node must enroll again |
| openvoxdb's database | report history | partly: facts come back at the next runs, old reports do not |
| Deployed code | | yes: deploy again from git |

## Dump the console's database

`pg_dump` takes a consistent copy while the console keeps running:

```sh tab="Containers"
cd /opt/openvox-console
mkdir -p backup
docker compose -f docker-compose.yml exec -T console-postgres \
  pg_dump -U console -Fc console > backup/console.dump
```

```sh tab="Packages"
# On the Postgres host
sudo -u postgres pg_dump -Fc console > console.dump
```

If you set `CONSOLE_POSTGRES_USER` or `CONSOLE_POSTGRES_DB` in `.env`,
use those names in place of `console`.

## Copy the CA

```sh tab="Containers"
docker compose -f docker-compose.yml cp \
  openvoxserver:/etc/puppetlabs/puppetserver/ca backup/ca
```

```sh tab="Packages"
# On the openvoxserver host
sudo tar czf ca.tgz -C /etc/puppetlabs/puppetserver ca
```

> [!CAUTION]
> The CA directory holds the CA's private key. Anyone with this copy can
> issue certificates your whole fleet trusts. Store it encrypted, and
> with no more people able to read it than can administer the CA itself.

## Copy the console's files

```sh tab="Containers"
# Everything beside docker-compose.yml: .env, the compose files,
# certs/, secrets/ and code/, except the backup itself.
tar czf backup/console-files.tgz --exclude=./backup -C /opt/openvox-console .
```

```sh tab="Packages"
sudo tar czf console-files.tgz \
  /etc/openvox-console /etc/systemd/system/openvox-console.service
```

These include the token signing key; see
[Rotate the token signing key](../guides/rotate-signing-key.html) for
why it matters.

## Keep the secrets key apart

If you set `CONSOLE_SECRETS_KEY_FILE`, copy that file to a different
place from the database dump, such as a password manager. A stolen dump
alone then reveals no stored credential, and a lost dump alone loses
none.

## Dump openvoxdb, if you want its history

```sh tab="Containers"
docker compose -f docker-compose.yml exec -T openvoxdb-postgres \
  pg_dump -U openvoxdb -Fc openvoxdb > backup/openvoxdb.dump
```

```sh tab="Packages"
# On the Postgres host
sudo -u postgres pg_dump -Fc puppetdb > openvoxdb.dump
```

## Confirm it worked

1. List the console dump's contents. A readable dump starts with its
   archive header and lists the console's tables:

```sh tab="Containers"
docker compose -f docker-compose.yml exec -T console-postgres \
  pg_restore --list < backup/console.dump | head
```

```sh tab="Packages"
pg_restore --list console.dump | head
```

2. Check the CA copy holds the CA's certificate and key, `ca_crt.pem`
   and `ca_key.pem`:

```sh tab="Containers"
ls backup/ca
```

```sh tab="Packages"
tar tzf ca.tgz | grep -E 'ca_(crt|key)\.pem'
```

3. Move the files off the host, and note the date. A backup that only
   exists on the machine it protects is lost with it.

Run the same steps on a schedule, such as nightly from cron, and before
every upgrade.

## If it goes wrong

- **`pg_dump: error: connection ... failed`.** The user or database name
  differs from the defaults; check `CONSOLE_POSTGRES_USER` and
  `CONSOLE_POSTGRES_DB` in `.env`, or the DSN in `console.env`.
- **The dump file is empty or tiny.** The command failed and the shell
  still created the file. Run it again without the redirect to see the
  error.
- **`pg_restore: error: input file does not appear to be a valid
  archive`.** The dump was not taken with `-Fc`, or was cut short.
  Take it again.
