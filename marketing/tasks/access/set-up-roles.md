---
title: Set up roles for your teams
summary: Replace the single bootstrap admin with a role for each kind of job and an account for each person, before anyone starts relying on the console.
day: 0
order: 1
guides: access
---

A new console has one role, **admin**, holding every permission, and one
account, the bootstrap admin, holding that role. If everyone signs in as
that account, nobody can be given less than everything, and the
**Activity** page cannot say who did what. This task gives each kind of
job its own role and each person their own account.

## Before you start

- Sign in as the bootstrap admin, or anyone else with `rbac:admin`.
- Decide what each kind of person does. If you have no plan of your own,
  this split covers most teams and is used in the steps below:

| Role | Permissions | For |
| --- | --- | --- |
| Viewer | `nodes:read`, `classifier:read`, `code:read`, `orchestrator:read`, `activity:read`, `status:read`, `vulnerabilities:read` | people who look but do not change anything |
| Operator | Viewer's, plus `orchestrator:run` | people who run Puppet, tasks and patches |
| Engineer | Operator's, plus `classifier:write` and `code:deploy` | people who change what nodes get and ship code |
| admin | every permission (already exists) | the few people who manage the console itself |

> [!WARNING]
> `nodes:certs:manage` lets its holder sign, revoke and clean any node's
> certificate, which is the same as administering the CA. Give it only to
> people who would be trusted with the CA itself.

## Create the roles

1. Open **Admin**, then **Roles**.
2. Under **New role**, type the name, tick its permissions, and choose
   **Create role**.
3. Repeat for each role in your plan.

A new role covers every node. Leave it that way for now: limiting a team
to its own servers needs node groups first, and is covered in
[Limit a role to some of your nodes](../guides/access.html#limit-a-role-to-some-of-your-nodes).

## Give each person an account

1. Open **Admin**, then **Users**.
2. Under **New user**, fill in the username and a password, and choose
   **Create user**.
3. In the new user's **Roles** column, tick their role. The change is
   saved as you tick.

Give at least two people **admin**, so the console is never one locked
account away from having no administrator.

If people will sign in through your identity provider instead of with a
password, do [Sign in with your identity provider](sign-in-with-sso.html)
next. Its role mapping gives people their roles at sign-in, so you do
not create their accounts here.

## Retire the bootstrap admin

The console refuses to delete a user, untick a role or change a role if
that would leave nobody with `rbac:admin`, so it will not let you delete
the bootstrap admin before another administrator exists. Sign in as that
other administrator first anyway: it proves the account works before you
depend on it.

1. Sign out, and sign in as one of the new administrators. Open
   **Admin**, then **Roles**, to prove the account can.
2. Open **Admin**, then **Users**, and choose **Delete** on the
   bootstrap admin.
3. Remove `CONSOLE_BOOTSTRAP_ADMIN_USERNAME` and
   `CONSOLE_BOOTSTRAP_ADMIN_PASSWORD` (or its `_FILE` form) from the
   console's configuration. They are only read while there are no users,
   but there is no reason to keep the password.

## Confirm it worked

- The **Roles** page lists your roles, and each one's permissions are
  what you planned.
- Signed in as a Viewer, the console shows nodes and groups but no way to
  start a job or change a group.
- Make a small change as an Engineer, such as renaming a test group, and
  open **Activity**: the entry names that person, not the bootstrap
  admin.

## If it goes wrong

- **A person cannot see something they should.** A person's permissions
  are all their roles combined. Check their **Roles** column, and note
  that a role change reaches someone already signed in within 15
  minutes, or straight away if they sign out and back in.
- **A permission added by an upgrade is missing.** New permissions are
  never added to existing roles. Tick them on the **Roles** page for the
  roles that should have them.
