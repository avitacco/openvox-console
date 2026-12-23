---
title: Move nodes off Puppet Enterprise
summary: Keep Puppet Enterprise's certificate authority, bring its nodes under this console over SSH without re-enrolling them, then replace puppet-agent with openvox-agent a few nodes at a time.
order: 6
---

Nodes managed by Puppet Enterprise (PE) can move to this console
without new certificates. The steps, in order:

1. Give openvoxserver PE's certificate authority (CA), so every PE
   node's certificate is valid here as it is.
2. Import PE's node groups from a file.
3. Register the PE nodes as [agentless targets](agentless.html).
4. **Enroll** a canary: the console points it at openvoxserver and
   installs its node agent, keeping its certificate and its PE agent.
5. Check the canary, then enroll the rest.
6. [Upgrade the Puppet agent](openvox-agent.html) on them, replacing
   PE's `puppet-agent` with `openvox-agent` in the same release
   collection.
7. Move from collection 7 to 8, on a canary group first.

Each node keeps working throughout. Until step 6, it still has PE's
agent, including its `pxp-agent`. By the time that goes, the console's
orchestration already works on the node.

## Before you start

- The console and openvoxserver are installed, but **openvoxserver has
  not been started for the first time yet**. Its first start creates a
  CA, and you want it to use PE's instead. If it already has its own CA,
  see [If openvoxserver already has a CA](#if-openvoxserver-already-has-a-ca).
- Your Puppet code is [deployed](deploy-code.html) to openvoxserver. A
  node takes its catalog from openvoxserver from the moment it is
  enrolled, so its node groups have to be here before it is: see
  [Bring PE's node groups over](#bring-pe-s-node-groups-over).
- `CONSOLE_PUPPET_SERVER_PUBLIC_ADDR` is set to the name nodes use to
  reach openvoxserver, and openvoxserver's certificate carries that name.
- Each PE node can reach the console's base URL, its node transport and
  openvoxserver, and you have an SSH login on it that can use `sudo`.
- You hold `agentless:manage` and `nodes:manage` for the nodes.

## Give openvoxserver PE's CA

On the PE primary server, the CA lives in
`/etc/puppetlabs/puppetserver/ca`. Copy that directory, with its
permissions, to the same place on the openvoxserver host:

```sh
# On the PE primary server
sudo tar -C /etc/puppetlabs/puppetserver -czpf pe-ca.tar.gz ca
```

```sh
# On the openvoxserver host, with pe-ca.tar.gz copied across
sudo tar -C /etc/puppetlabs/puppetserver -xzpf pe-ca.tar.gz
sudo chown -R puppet:puppet /etc/puppetlabs/puppetserver/ca
sudo systemctl enable --now puppetserver
```

> [!CAUTION]
> The CA's private key is in that archive. Copy it over a channel you
> trust, and delete the archive from both hosts afterwards.

openvoxserver finds a CA in place on its first start and issues its own
certificate from it. Then the console's certificates come from the same
CA, as in [the installation guide](packages.html).

### Check it before any node moves

On the openvoxserver host, the CA must be PE's: its fingerprint matches
the one on the PE primary, and it knows PE's nodes.

```sh
sudo openssl x509 -noout -fingerprint -sha256 -in /etc/puppetlabs/puppetserver/ca/ca_crt.pem
sudo /opt/puppetlabs/bin/puppetserver ca list --all
```

Run the first command on the PE primary as well and compare. The list
should show the PE nodes' certificates as signed.

Then, as root on one PE node, ask openvoxserver for something only a
trusted node may read, with the node's own certificate. Use the name
nodes will use for openvoxserver:

```sh
P=/opt/puppetlabs/bin/puppet
curl --cacert $($P config print localcacert) \
  --cert $($P config print hostcert) --key $($P config print hostprivkey) \
  https://openvox.example.com:8140/puppet/v3/environments
```

A list of environments means each side trusts the other. This changes
nothing on the node and sends no report.

## Bring PE's node groups over

On the PE primary server, as root, save PE's node groups to a file:

```sh
P=/opt/puppetlabs/bin/puppet
umask 077
curl --fail --cacert $($P config print localcacert) \
  --cert $($P config print hostcert) --key $($P config print hostprivkey) \
  -o pe-groups.json https://$($P config print certname):4433/classifier-api/v1/groups
```

Do not add `?inherited=true` to the address: every group would then
carry its parents' settings as its own.

> [!CAUTION]
> The file holds every class parameter in PE, passwords included. Copy it
> over a channel you trust, and delete it afterwards. The console keeps
> only the groups you import. As for any node group, whoever may read
> node groups can read their parameters.

In the console, choose **Import from Puppet Enterprise** on **Groups**,
then the file. You need `classifier:write` for every node, not only for
some node groups. Nothing is created until you choose **Import**. Before
that, the page shows:

- **The groups**, in PE's hierarchy, with the nodes each would contain.
  Untick one to leave it out along with those beneath it, or give it
  another name. PE's own infrastructure groups start unticked.
- **What does not carry over exactly**, beneath the group concerned.
  A finding marked **Must be settled** blocks the import, such as a name
  the console already has, or a rule with a regular expression only PE
  understands. Leave the group out, rename it, or edit its rule.
- **The nodes that would change**, of those the console already knows. PE
  nodes that have not reported here yet are not among them.

These things work differently here:

- **Priorities.** PE reports an error when two unrelated groups set the
  same parameter differently for a node. Here the group with the higher
  priority wins. The import gives every group a priority, and says where
  groups disagree about a node it knows.
- **Groups without a rule.** In PE, one passes its classes on to the
  groups beneath it. Here a group only contains nodes that are in its
  parent, so the import gives it a rule matching the same nodes as those
  groups. Change it when you add a group there.
- **Facts in values.** PE fills in `$fact` and `${...}` in a parameter.
  The console sends them as written. Move such values to your code or
  Hiera.
- **Array facts.** The console's rules cannot test what an array
  contains. Such a rule has to be replaced.

The import has been tested with exports written to PE 2023.8's
documentation, not with one from a running PE. Compare a few nodes'
classes with PE's before you enroll them.

## Register the PE nodes as targets

On **Agentless targets**, add each PE node as described in
[Run tasks on hosts without an agent](agentless.html): its address, the
SSH login, `root` as the run-as user, then trust its host key and check
it. Name each target by its certname, so it is the name you know.
[Shared credentials](agentless.html) save entering one login many times.

The console refuses a target named like a node it already has. A PE node
reports to PE's PuppetDB, not to this console's, so this only happens
if the node has reported here already.

## Enroll a canary

Select one target and choose **Enroll…**. The dialog names the Puppet
server the node will be pointed at. Then choose **Enroll**.

The console runs the Linux install script on the node over SSH, as the
run-as user. On a node that already has a certificate, the script:

- keeps the certificate and the Puppet agent as they are;
- sets `server` in `puppet.conf` to openvoxserver, and removes any
  `server_list` and `ca_server` left by PE;
- installs and starts the node agent.

When the node agent connects, the target is replaced by the node: its
node group pins move to the node, and the target and its own login are
deleted. The enroll job shows each target's outcome and the script's
output. A target whose script fails, or whose node does not connect
within ten minutes, is kept, so you can fix the cause and enroll it
again.

### Check the canary

- On its node page, the node agent is connected, and **Puppet agent**
  shows `puppet-agent` with the version PE installed.
- **Run now** applies a catalog from openvoxserver.
- Its certificate is unchanged: compare
  `sudo openssl x509 -noout -fingerprint -sha256 -in $(sudo /opt/puppetlabs/bin/puppet config print hostcert)`
  with what it was before.

Then enroll the rest, a batch at a time. The dialog's **Nodes at a time**
and **Stop after failed nodes** work as they do for a patch run.

## Replace puppet-agent with openvox-agent

Upgrade within the collection the nodes run: PE 2021 ships Puppet 7,
PE 2023 Puppet 8. On **Agent versions**, set the target to that
collection, then upgrade a canary node, check it as above, and then the
rest. [Upgrade the OpenVox agent](openvox-agent.html) describes the run,
its dry run and its results.

Moving from 7 to 8 is a separate step: set the target to collection 8,
upgrade a canary node group, check its Puppet runs, then the rest. The
dialog asks you to confirm the change of collection.

## Roll a node back

The console does not put `puppet-agent` back. To do it by hand, on the
node, with Puppet's or PE's repository still reachable:

1. Re-enable only the repository the old package came from. The upgrade
   disabled it by renaming its file in `/etc/apt/sources.list.d` or
   `/etc/yum.repos.d` with the suffix `.disabled-by-openvox-console`.
   Leave any disabled `openvox*-release` file as it is.
2. Remove the OpenVox repositories, then swap the package back:

   ```sh tab="Debian and Ubuntu"
   sudo apt-get purge 'openvox*-release'
   sudo rm -f /etc/apt/sources.list.d/openvox*-release.list.disabled-by-openvox-console
   sudo apt-get update
   sudo apt-get install puppet-agent openvox-agent-
   ```

   ```sh tab="RHEL, Rocky and AlmaLinux"
   sudo dnf remove 'openvox*-release'
   sudo rm -f /etc/yum.repos.d/openvox*-release.repo.disabled-by-openvox-console
   sudo dnf swap openvox-agent puppet-agent
   ```

3. Check that the certificate and `puppet.conf` are as they were. The
   upgrade's copy of both is in
   `/var/lib/node-agent-client/agent-upgrade/<time>/` for seven days.
4. Swapping the package leaves the Puppet service stopped. Start it again
   if it was running: `sudo systemctl enable --now puppet`.

To send the node back to PE as well, set `server` back to the PE
primary: `sudo /opt/puppetlabs/bin/puppet config set server <pe primary> --section main`.

## If openvoxserver already has a CA

Then its certificates, and the console's, were issued by a different CA,
and PE's nodes are not trusted by it. Copying PE's CA over it replaces
that CA: every certificate it issued stops being valid, including
openvoxserver's, openvoxdb's and the console's, and any node enrolled
with it has to enroll again.

Only do this before any node depends on the new CA. Stop openvoxserver,
replace `/etc/puppetlabs/puppetserver/ca` as above, remove
openvoxserver's own certificate so that it issues a new one on its next
start, then issue openvoxdb's and the console's certificates again as in
[the installation guide](packages.html).

## Not covered

Moving PE's roles and users, which you set up again in the
console; Windows and macOS nodes, which the console can neither enroll
nor upgrade (point them at openvoxserver and run their install script
by hand, as in [Add nodes](add.html)); and rolling back automatically.
