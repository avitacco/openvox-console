---
title: Add or upgrade a module
summary: Change the Puppetfile on a branch, try the change on one node without applying it, then merge it to production.
day: 1
order: 4
guides: deploy-code, run-jobs
---

Adding a module, or moving one to a new version, changes the code every
node in the environment compiles. Doing it on a branch first lets you
see exactly what the change would do on a real node before any node
applies it. Every branch of your control repository deploys as an
environment of the same name, and a no-op run can ask a node to compile
against it.

## Before you start

- Code deployment set up. See
  [Connect your control repository and deploy production](connect-control-repo.html).
- `code:deploy` and `orchestrator:run`.
- One node that uses the module, or will, to try it on. It must be
  connected to the console.
- For a no-op run against another environment, the node must not be in a
  node group that sets its environment. A group's environment wins over a
  run's request.

## Change the Puppetfile on a branch

In your control repository:

```sh
git switch -c upgrade_stdlib production
```

Add the module, or change its version:

```ruby
mod 'puppetlabs/stdlib', '9.7.0'
```

```sh
git commit -am "Upgrade stdlib to 9.7.0"
git push -u origin upgrade_stdlib
```

Use only lower-case letters, digits and `_` in the branch name: it
becomes the name of an environment, and Puppet accepts nothing else
there.

## Deploy the branch

With the push webhook set up, the push deploys it. Otherwise, deploy it
through the API, which can deploy any branch. The **Code** page deploys
only `production`:

```sh
curl -fsS -X POST https://console.example.com/api/v1/code-deploys \
  -H "Authorization: Bearer <access token>" \
  -H 'Content-Type: application/json' \
  -d '{"source":"control","environment":"upgrade_stdlib"}'
```

**Code**, then **Deploy history**, lists the deploy as succeeded.

## Try it on one node

1. On the node's page, run Puppet.
2. In the dialog, tick **No-op** and set **Environment** to
   `upgrade_stdlib`.
3. Confirm. The job opens.
4. When the node's line finishes, open **Output**: it lists every change
   the new code would make, and the node changed nothing.

If the job marks the node as having run in a different environment, a
node group sets its environment. Try another node, or see the warning in
[Run jobs](../guides/run-jobs.html#run-options).

## Merge it

When the no-op shows only the changes you expect:

```sh
git switch production
git merge upgrade_stdlib
git push
git push origin --delete upgrade_stdlib
```

The push to `production` deploys it, by the webhook or with **Deploy** on
the **Code** page, and nodes pick it up at their next run. Deleting the
branch stops new deploys of it, but its environment stays on disk until
you remove it.

## Confirm it worked

- **Deploy history** shows the `production` deploy succeeded, with no
  `deploy.cache_flush_failed` entry on **Activity** after it.
- Run Puppet on the node you tried, without options: its report shows
  the changes the no-op predicted, and no others.

## If it goes wrong

- **The deploy fails naming the module.** The version does not exist on
  the Forge, or the module's name is misspelt. The deploy history shows
  g10k's message.
- **The no-op fails to compile.** The new version needs another module,
  or a newer one, that the Puppetfile does not have. Add it on the branch,
  push, and try again.
- **The production deploy fails after the merge.** Nothing changed on
  any node: the previous code stays live until a deploy succeeds. Fix the
  branch, or revert the merge, and push again.
