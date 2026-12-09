---
title: Sign in with your identity provider
summary: Let people sign in through OpenID Connect and receive their console roles from the groups your identity provider already keeps.
day: 0
order: 2
guides: access
---

With single sign-on, people sign in with the account they already have,
and the console gives them roles from the groups your identity provider
puts them in. When someone joins or leaves a team in the provider, their
console roles follow at their next sign-in. Local sign-in and service
tokens keep working alongside it.

## Before you start

- The roles people will be mapped to already exist. See
  [Set up roles for your teams](set-up-roles.html).
- You can register an OpenID Connect client with your identity
  provider, and edit the console's configuration and restart it.
- The console's base URL, such as `https://console.example.com`. It must
  be the address people's browsers use, because the provider sends them
  back to it.

## Register the console with your provider

Create an OpenID Connect client (often called an application) in your
identity provider:

- **Redirect URL:** `https://console.example.com/api/v1/auth/oidc/callback`.
  The path is fixed; only the host is yours.
- **Grant type:** authorization code.
- **Scopes:** `openid`, `profile`, `email` and the scope that releases
  group membership, usually `groups`.

> [!WARNING]
> The username and group claims must be in the ID token itself. Some
> providers put them only behind the user-info endpoint unless told
> otherwise, and the console then sees no groups. Look for a setting such
> as "include groups in ID token" or "always include user claims in ID
> token".

Note the provider's issuer URL, the client ID and the client secret.

## Configure the console

Set these, then restart the console:

| Setting | Value |
| --- | --- |
| `CONSOLE_OIDC_ISSUER` | the provider's issuer URL |
| `CONSOLE_OIDC_CLIENT_ID` | the client ID |
| `CONSOLE_OIDC_CLIENT_SECRET` | the client secret, or put it in a file and set `CONSOLE_OIDC_CLIENT_SECRET_FILE` |
| `CONSOLE_OIDC_REDIRECT_URL` | the redirect URL you registered |
| `CONSOLE_OIDC_SCOPES` | the scopes to ask for, separated by spaces; `openid profile email groups` unless set. Change it if your provider names the group scope differently |
| `CONSOLE_OIDC_USERNAME_CLAIM` | the claim to name new users by; `email` unless set. `preferred_username` is common |
| `CONSOLE_OIDC_ROLE_CLAIM` | the claim listing groups; `groups` unless set |
| `CONSOLE_OIDC_ROLE_MAPPING` | JSON mapping group names to role names |

The role mapping names each provider group and the console role it
grants. Every role named must already exist, and a group with no entry
is ignored:

```json
{"platform-admins": "admin", "platform-engineers": "Engineer", "service-desk": "Viewer"}
```

With the container stack, the compose file already passes all of these
through from `.env`, so put them there:

```sh
CONSOLE_OIDC_ISSUER=https://id.example.com
CONSOLE_OIDC_CLIENT_ID=<client id>
CONSOLE_OIDC_CLIENT_SECRET=<client secret>
CONSOLE_OIDC_REDIRECT_URL=https://console.example.com/api/v1/auth/oidc/callback
CONSOLE_OIDC_USERNAME_CLAIM=preferred_username
CONSOLE_OIDC_ROLE_MAPPING={"platform-admins":"admin","platform-engineers":"Engineer"}
```

```sh
docker compose -f docker-compose.yml up -d console
```

## Sign in

1. Open the console's base URL. The sign-in page now offers **Log in
   with SSO**.
2. Sign in as someone in one of the mapped groups.
3. Back in the console, as an administrator, open **Admin**, then
   **Users**: the person has an account named by the username claim,
   with the mapped role ticked.

## Confirm it worked

- A person in a mapped group signs in and sees what their role allows.
- Remove them from that group in the provider, have them sign out and
  sign in again, and the role is gone.
- A role you tick by hand on the **Users** page survives their next
  sign-in: the mapping only adds and removes the roles it names.

## If it goes wrong

- **No Log in with SSO button.** Single sign-on is off, and the
  console's log from start-up says why. It stays off, with the rest of
  the console working, when:
  - `CONSOLE_OIDC_ISSUER` did not reach the console;
  - the provider could not be reached at start-up: `OIDC provider
    discovery failed; OIDC login is inactive`. The console looks the
    provider up only when it starts, so restart it once the provider
    answers;
  - the role mapping is not valid JSON: `invalid
    CONSOLE_OIDC_ROLE_MAPPING (must be a JSON object); OIDC login is
    inactive`.
- **The provider says the redirect URL is not allowed.** The URL
  registered with the provider and `CONSOLE_OIDC_REDIRECT_URL` must match
  exactly, including `https` and any port.
- **Signed in, but with no roles.** The group claim is missing from the
  ID token (see the warning above), or the group names in the mapping do
  not match the claim's values exactly. Group names are case-sensitive.
- **Signed in, but one mapped role is missing.** The role named in the
  mapping does not exist. The console skips it and logs `OIDC role
  mapping references a role that does not exist`, naming it. Create the
  role, or correct its name in the mapping.
