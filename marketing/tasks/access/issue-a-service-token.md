---
title: Issue a service token for automation
summary: Give a script or pipeline its own token with only the permissions it needs, use it, and know how to revoke it.
day: 1
order: 4
guides: access
---

A program that calls the console, such as a CI pipeline that deploys code
after its tests pass, should not use a person's account. A service token
carries a fixed set of permissions chosen when it is created, belongs to
no person, and can be revoked on its own. This task issues one for a
pipeline that deploys code, and uses it.

## Before you start

- `rbac:admin`.
- Somewhere safe for the program to keep a secret, such as your CI
  system's secret variables.
- The least the program needs. For deploying code, that is `code:deploy`
  alone.

## Create the token

1. Open **Admin**, then **Service tokens**.
2. Under **New service token**, name it after the program, such as
   `ci-deploy`, and tick only `code:deploy`.
3. Leave **Tasks it may run** empty: this token runs no tasks.
4. Choose **Create service token**.
5. Copy the token now. It is shown once, and cannot be shown again.

Store it in your CI system as a secret variable, such as
`DEPLOY_TOKEN`.

## Use it

The program sends the token as a bearer token. To deploy the
`production` branch of the `control` repository:

```sh
curl -fsS -X POST https://console.example.com/api/v1/code-deploys \
  -H "Authorization: Bearer $DEPLOY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"source":"control","environment":"production"}'
```

The console answers when the deploy has finished, with the deploy as
JSON. `-f` makes `curl` fail the pipeline step when the deploy fails.

## Confirm it worked

- Run the pipeline. **Code**, then **Deploy history**, lists the deploy,
  started by `ci-deploy`.
- Ask for something the token does not allow, such as the node list,
  and it is refused with `403`:

```sh
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $DEPLOY_TOKEN" \
  https://console.example.com/api/v1/nodes
```

## Revoke it

When the program is retired, or the token may have leaked, open
**Admin**, then **Service tokens**, and choose **Delete** on it. Every
console instance refuses it from then on. Issue a new one for the program
if it still needs access.

## If it goes wrong

- **`401`.** The token is wrong, was deleted, or the header is not
  `Authorization: Bearer <token>`.
- **`403`.** The token lacks the permission the call needs. A token's
  permissions cannot be changed after it is created: issue a new one with
  the right permissions, and delete the old one.
- **`502` from a deploy.** The token worked and the deploy failed; the
  **Deploy history** tab says why.
