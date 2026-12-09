---
title: Connect your control repository and deploy production
summary: Point the console at your control repository, give it the access it needs, and deploy the production environment that openvoxserver compiles from.
day: 0
order: 1
guides: deploy-code
---

The console deploys Puppet code with g10k: it reads your control
repository's Puppetfile, fetches every module, and swaps the finished
environment into the directory openvoxserver compiles from. This task
connects one control repository and deploys its `production` branch, so
the first node to run gets your code.

## Before you start

- A control repository with a `production` branch holding a Puppetfile,
  and a `manifests/site.pp` or modules your node groups will name.
- `code:deploy`, to start the deploy.
- The console and openvoxserver share one code directory. The container
  stack does this with a shared volume, added below. With packages, both
  run on one host and use `/etc/puppetlabs/code`.
- For a repository reached over SSH: a deploy key with read access to
  it, and the repository host's SSH host key. A public repository over
  HTTPS needs neither.

## Describe the repository

Write a sources file naming the repository. With one repository this is
short; `control` is the name the console uses for its default source,
and a source without a prefix deploys branch `production` as environment
`production`:

```yaml
sources:
  control:
    remote: git@github.com:example/control-repo.git
    private_key: /etc/openvox-code/keys/control
```

For a public HTTPS repository, leave out `private_key`.

`private_key` is the path **inside the console's environment**: the
container's path with the container stack, or a path on the host with
packages. Adjust it in the next step to match where you put the key.

## Give the console the key and host key

g10k runs `git` and `ssh` as the console's user. `ssh` refuses a host it
has never seen and a key file others can read, so both need to be in
place before the first deploy.

```sh tab="Containers"
cd /opt/openvox-console
mkdir -p code/keys
cp <deploy key> code/keys/control
chmod 600 code/keys/control
ssh-keyscan github.com > code/known_hosts
```

```sh tab="Packages"
sudo install -d -m 0750 -o root -g openvox-console /etc/openvox-console/code
sudo install -m 0600 -o openvox-console -g openvox-console <deploy key> /etc/openvox-console/code/control
ssh-keyscan github.com | sudo tee -a /etc/ssh/ssh_known_hosts
```

Use your repository host's name in place of `github.com`, and compare
the fingerprints `ssh-keyscan` printed with the ones your host publishes
before trusting them.

On packages the console's user has no home directory, so its host keys
go in the system-wide `/etc/ssh/ssh_known_hosts`, and `private_key` in
the sources file becomes `/etc/openvox-console/code/control`.

## Turn code deployment on

```yaml tab="Containers"
# compose.code.yml, beside docker-compose.yml
services:
  console:
    environment:
      CONSOLE_CODE_SOURCES_PATH: /etc/openvox-code/sources.yml
      CONSOLE_CODE_DIR_PATH: /etc/puppetlabs/code
    volumes:
      - openvoxserver-code:/etc/puppetlabs/code
      - ./code/sources.yml:/etc/openvox-code/sources.yml:ro
      - ./code/keys/control:/etc/openvox-code/keys/control:ro
      - ./code/known_hosts:/root/.ssh/known_hosts:ro
```

```sh tab="Packages"
# Save the sources file as /etc/openvox-console/code/sources.yml, then
# let the console's user create its staging area and swap environments.
sudo install -d -o openvox-console -g openvox-console /etc/puppetlabs/code/.deploys
sudo chown openvox-console /etc/puppetlabs/code/environments

# Add to /etc/openvox-console/console.env:
#   CONSOLE_CODE_SOURCES_PATH=/etc/openvox-console/code/sources.yml
#   CONSOLE_CODE_DIR_PATH=/etc/puppetlabs/code
```

Save the sources file from the first step as `code/sources.yml` for
containers. Then restart the console, with the container stack naming
both compose files, as from now on in every command:

```sh tab="Containers"
docker compose -f docker-compose.yml -f compose.code.yml up -d console
```

```sh tab="Packages"
sudo systemctl restart openvox-console
```

> [!WARNING]
> Keep `CONSOLE_PUPPET_SERVER_URL` set. After every deploy the console
> uses it to tell openvoxserver to drop its cached copy of the
> environment. Without it, openvoxserver keeps compiling the code it
> loaded before the deploy until it is restarted. Both install guides set
> it; the container stack's compose file sets it unless `.env` blanks it.

## Deploy production

1. Open **Code**. The **Repositories** tab lists `control`.
2. Choose **Deploy** on it. The deploy runs while you wait.
3. Open the **Deploy history** tab: the deploy is listed as succeeded,
   with your name.

The first deploy fetches every module and is the slowest. Later ones
reuse what they fetched.

On packages, the first deploy replaces the `production` directory the
openvoxserver package installed with the deployed environment.

## Confirm it worked

1. **Deploy history** shows the deploy succeeded, and **Activity** shows
   no `deploy.cache_flush_failed` entry after it.
2. Open any node group and add a class: the class list offers the
   classes your code defines. The list comes from openvoxserver, so this
   proves it is compiling the deployed code.
3. If the list is empty or unavailable, look at what openvoxserver has
   on disk. The listing should be your control repository's files:

```sh tab="Containers"
docker compose -f docker-compose.yml exec openvoxserver \
  ls /etc/puppetlabs/code/environments/production
```

```sh tab="Packages"
ls /etc/puppetlabs/code/environments/production
```

## If it goes wrong

- **`Host key verification failed`.** The host key is missing from the
  known hosts file the console's `ssh` reads: `/root/.ssh/known_hosts`
  in the container, `/etc/ssh/ssh_known_hosts` with packages.
- **`Permission denied (publickey)`, or a warning about an unprotected
  private key.** The deploy key is not the one the repository trusts, or
  its file is readable by others: it must be mode `0600`.
- **A permission error creating `.deploys` or the environment.** The
  console's user cannot write to the code directory. On packages, repeat
  the `install` and `chown` above.
- **The deploy succeeded but nodes still get the old code.** See the
  warning above, and the **Activity** page for a
  `deploy.cache_flush_failed` entry, which names the server and why.
- **`Trailing comma or invalid setting for module`, quoting a line that
  starts with `forge`.** The g10k in current console images does not
  accept r10k's `forge "https://forgeapi.puppet.com"` declaration. Delete
  that line from the Puppetfile: the public Forge is where modules come
  from anyway. To use another Forge, write
  `forge.baseUrl 'https://forge.example.com'` instead, which g10k
  accepts.
- **`unTar(): error while Create() file`, naming a Forge module.** That
  module's release archive lacks a directory entry g10k needs. Take the
  module from its git repository in the Puppetfile instead, or use a
  release that unpacks cleanly.
