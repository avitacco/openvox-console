---
title: Deploy automatically when you push
summary: Add a webhook so every push to a branch of your control repository deploys that branch's environment, without anyone opening the console.
day: 0
order: 2
guides: deploy-code
---

With a webhook, your git host tells the console about every push, and
the console deploys the branch that was pushed into the environment of
the same name. A merge to `production` reaches openvoxserver without
anyone opening the console, and a new feature branch becomes an
environment you can point a test node at.

## Before you start

- The repository deploys by hand. See
  [Connect your control repository and deploy production](connect-control-repo.html).
- Your git host can reach the console's base URL over HTTPS. A hosted
  service such as GitHub needs the console to be reachable from the
  internet, at least on `/api/v1/code-deploys/webhook/`.
- Your git host signs deliveries the way GitHub does, with an HMAC-SHA256
  signature in the `X-Hub-Signature-256` header. GitHub does; check
  before relying on another host. GitLab's `X-Gitlab-Token` is not
  accepted.

## Create the secret

The console accepts a delivery only when it is signed with a secret you
share with the git host. Generate one:

```sh tab="Containers"
cd /opt/openvox-console
openssl rand -hex 32 > secrets/code_webhook_secret
chmod 600 secrets/code_webhook_secret
```

```sh tab="Packages"
openssl rand -hex 32 | sudo tee /etc/openvox-console/code/webhook_secret >/dev/null
sudo chown openvox-console: /etc/openvox-console/code/webhook_secret
sudo chmod 600 /etc/openvox-console/code/webhook_secret
```

## Give the secret to the console

Name the file in the repository's entry in the sources file, so this
repository has a secret of its own:

```yaml
sources:
  control:
    remote: git@github.com:example/control-repo.git
    private_key: /etc/openvox-code/keys/control
    webhook_secret_file: /etc/openvox-code/webhook_secret
```

The path is inside the console's environment, as `private_key` is. With
packages, it is `/etc/openvox-console/code/webhook_secret`. With
containers, mount the file in `compose.code.yml`:

```yaml
services:
  console:
    volumes:
      - ./secrets/code_webhook_secret:/etc/openvox-code/webhook_secret:ro
```

Restart the console:

```sh tab="Containers"
docker compose -f docker-compose.yml -f compose.code.yml up -d console
```

```sh tab="Packages"
sudo systemctl restart openvox-console
```

## Add the webhook

In the repository's webhook settings on your git host (on GitHub,
**Settings**, then **Webhooks**, then **Add webhook**):

- **Payload URL:** `https://console.example.com/api/v1/code-deploys/webhook/control`,
  ending in the source's name from the sources file.
- **Content type:** `application/json`.
- **Secret:** the contents of the secret file.
- **Events:** just the push event.

The first delivery is a ping, which the console answers with
`400 unsupported ref` because a ping names no branch. That is expected:
the signature was accepted, or the answer would have been `401`.

The console answers a push within a few seconds, whatever the deploy's
size: with the deploy's outcome when it has already finished, or with
`202` while it carries on. Git hosts stop waiting after a few seconds
(GitHub after ten), and a long deploy, such as the first after adding
modules, keeps running after they do.

## Confirm it worked

1. Push a small commit to `production`, such as a comment in
   `site.pp`.
2. On the git host, the delivery for that push shows response `200`, or
   `202` if the deploy was still running when the console answered.
3. In the console, **Code**, then **Deploy history**, lists a deploy
   started by `webhook`, with the commit you pushed.

## If it goes wrong

The git host's delivery log shows the console's answer to each push:

| Response | Meaning |
| --- | --- |
| `200` | deployed |
| `202` | the deploy is still running; its outcome appears in **Deploy history** when it finishes |
| `400` | not a push to a branch: a ping, a tag, or a payload that is not JSON |
| `401` | the signature does not match: the secret differs between the git host and the file, or the URL names a source that does not exist |
| `409` | a deploy of that environment was already running; push again or deploy by hand |
| `502` | the deploy failed; the **Deploy history** tab says why |
| no answer, or timed out | the git host cannot reach the console: check the URL, and any firewall or proxy in front of the console |

A secret file is read when the console starts, so after changing one,
restart the console.
