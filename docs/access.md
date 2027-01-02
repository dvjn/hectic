# Accounts and Access

## Signing In

People sign in with an email and a password, with a code sent to their email, through the install's OpenID Connect provider, or through their workspace's own provider.

On an install with SSO anywhere (its own provider, or any workspace's), the sign-in page goes by steps:

1. It asks for an email.
2. When the email's domain has SSO (a workspace verified the domain, or else the install's provider signs in that domain), it offers **Continue with SSO**, named for the workspace, **Use Password** and **Email Me a Code**. Otherwise it goes straight to the password.
   When SSO doesn't work out (the provider doesn't answer, the person cancels, or nobody here has that sign-in), they're back at this step, with the reason.
3. The password step takes the password, and still offers **Email Me a Code**, and **Use SSO** when the domain has it. **Change** goes back to the email.

What the page offers depends on the email's domain alone, never on whether an account exists or has a password; a wrong password and an unknown email both get "Wrong email or password."

An install with no SSO at all shows one form, email and password, with **Email Me a Code** under it. One with [SSO only](#sso-only) shows one button.

### The First Account

The first account is an instance admin. With the install's SSO already set up, by the environment, the first visit goes to it, and whoever signs in first gets the account, even with **Create accounts** off. Without, the first visit has a form that creates it.

### Sign-In Codes

**Email Me a Code** emails a 6-digit code to the address, if an account has it; the page reads the same either way. A code works once, for 10 minutes, and stops working after five wrong tries; a new one replaces it. An address gets at most three codes a minute from one client. A member whose workspace requires SSO is sent to it after a right code, as after a right password.

A [queue worker](deployment/README.md#roles) sends codes, through the mailer `MAIL_MAILER` names: `resend` (with `RESEND_API_KEY`) or `ses`. The default, `log`, only writes them to the worker's log. Without email, or as a way in when email fails, a shell prints one:

```sh
hectic users:code someone@example.com
```

The code goes in at the address printed with it, which works even while codes by email are off.

### Turning Passwords Off

**Admin → Sign-In** turns passwords off for the install, or `PASSWORDS_ENABLED=false` does, which locks the switch. Off, people sign in with codes and SSO: the sign-in page goes from the email straight to a code (or to the SSO options), the first account and new accounts get no password, **Admin → Users** creates an account by emailing its owner that it's there, and nothing offers to set or reset a password. Passwords already set are kept, and work again once passwords are back on. Set up email before turning passwords off; the page warns while `MAIL_MAILER` is `log`.

### SSO Only

**Email codes** on the same page, or `EMAIL_CODES_ENABLED=false`, turns off codes by email. With passwords off too, SSO is the only way in:

- The sign-in page is one button, straight to the install's provider. When a workspace has its own provider, the page asks for an email first, to know which provider to go to.
- Turning both off needs the install's SSO on, and an admin who has signed in with it.
- While the install's SSO is off, codes go out by email again, so there's always a way in.
- If the provider breaks, `hectic users:code` prints a code that signs in.

### Connecting SSO to an Account

**Account → Sign-In** holds a person's password and the SSO connected to their account. An account with no password, such as one SSO created, sets its first one there.

**Connect** goes to a provider and connects whoever signs in there, even with another email: the install's provider, or that of a workspace they belong to. From then on that sign-in opens this account. It never makes an account or joins a workspace, and it's refused when another account already uses the sign-in. Connecting a workspace's provider also counts as signing in through it, for **Require SSO**. Whoever runs a provider can sign in to the accounts connected to it, so connect only ones you trust.

**Disconnect** stops a sign-in from opening the account, unless nothing else would: a password while passwords are on, codes by email, or other connected SSO that the sign-in page offers for the account's email. SSO whose provider is gone is listed by its issuer URL, and can be disconnected too. Signing in through a provider again reconnects an account whose email it gives, as on the first sign-in.

An account with a password confirms it before either, while passwords are on.

## Instance Admins

Instance admins manage the install's accounts under **Admin → Users**: create one, which shows a generated password once, reset a password, suspend or restore an account, and make others admins. Only instance admins create accounts. From a shell, the same is:

```sh
hectic users:create someone@example.com --name "Someone"   # prints the password (none with passwords off)
hectic users:password someone@example.com                    # a new one, signing them out everywhere
hectic users:code someone@example.com                        # a sign-in code, for 10 minutes
```

In a container, run them with `docker compose exec hectic hectic users:create …`.

**Admin → Sign-In** turns passwords and email codes on or off; see [Turning Passwords Off](#turning-passwords-off) and [SSO Only](#sso-only).

**Admin → SSO** holds the install's own SSO provider; see [The Install's Provider](#the-installs-provider).

**Admin → Agents** turns agents on or off for the install; see [Agents](agents.md#turning-agents-off).

**Admin → Workspaces** lists every workspace on the install with its admins, member count, whether it has SSO and its verified domains. An instance admin can make one of a workspace's members an admin there (**Make Admin**), for when its admins have gone. Being an instance admin opens no workspace: they see a workspace's projects only as a member of it.

## The Install's Provider

The install can sign people in through its own OpenID Connect provider. An instance admin sets it under **Admin → SSO**, or the environment does:

- Issuer URL (`OIDC_ISSUER`), client ID (`OIDC_CLIENT_ID`) and client secret (`OIDC_CLIENT_SECRET`). SSO is on once all three are set, unless switched off. The secret is stored encrypted and never shown again.
- Redirect URI: `APP_URL` followed by `/auth/oidc/callback`, unless `OIDC_REDIRECT_URI` sets another. Register it with the provider.
- Create accounts (`OIDC_AUTO_PROVISION`): someone the provider signs in gets an account, if no account uses their email. Turn it on only for a provider that lets in just the people you intend.
- SSO (`OIDC_ENABLED`): the switch at the top of the form, on by default. Switched off and saved, the install signs in as if it had no provider, and keeps the other settings.
- Domains (`OIDC_DOMAINS`, separated by commas): the email domains the provider signs in. With none, that is every email not on a workspace's verified domain. With some, an email on another domain goes straight to the password step, and the provider creates no account for it. A workspace's verified domain always goes to that workspace's provider.

Someone who already has an account signs in to it the first time the provider gives its email as verified. It isn't linked when the account already belongs to someone else at the provider, or its email is on a domain of a workspace with its own provider. Anyone who can set a verified email at the provider can open the account with that email, so use a provider you trust with that.

The environment wins: a setting with its variable set shows locked on the page, with the variable's name, and only the others are saved from there. When the environment sets all of them, the section is read only. Changes saved on the page hold from the next request, with no restart. **Remove Provider** deletes what the page saved, leaving what the environment sets.

## Workspaces

Each workspace keeps its own members, with a role each:

- **Admin**: manages the members and settings, maintains every project, and can delete the workspace, after typing its name.
- **Member**: creates projects and works in the ones open to them.

Whoever creates a workspace is its first admin. A workspace always keeps at least one admin: its last admin can't leave, be removed or be made a member until someone else is an admin.

Admins add people under **Workspace Settings → Members** by the email of their account. An admin can change their own row there too: making themselves a member or removing themselves asks first.

## Projects

A project is open or restricted:

- **Open**: every workspace member works in it as an editor.
- **Restricted**: only the members given a role on it, and the workspace's admins, can open it. Others don't see it at all. Its user fields, such as an assignee, offer and take only the people who can open it.

On either kind, **Project Access** gives a member a role of their own:

- **Viewer**: reads the project's work items and views.
- **Editor**: creates, changes, moves and deletes work items.
- **Maintainer**: also opens the project's settings: its config and its access. Only maintainers see the config.

Whoever creates a project maintains it.

## A Workspace's Own Provider

A workspace can sign its people in through its own OpenID Connect provider. Under **Workspace Settings → SSO**, an admin adds the provider (its issuer URL, client ID and secret, registered with `APP_URL` followed by `/auth/oidc/callback` as the redirect URI) and the email domains it speaks for.

Each domain is verified with a DNS TXT record that the page shows:

```
_hectic-challenge.example.com  TXT  "hectic-verify=<token>"
```

The token belongs to this install, so a domain used with several Hectic installs holds one record for each. Hectic checks verified domains daily; a record missing for three days unverifies its domain. An instance admin can verify a domain by hand under **Admin → Domains**, for one on DNS the install can't see, or revoke one.

Once a domain is verified, people with an email on it:

- are offered the workspace's provider when they sign in;
- get an account the first time they sign in through it, or keep the one that already uses their email, and join the workspace with the role the settings choose.

With **Require SSO**, a member with an email on one of the workspace's verified domains can't sign in with a password: the right one gets "Your workspace requires SSO." and the provider to continue with. A member who signed in another way (an email on another domain, another provider) is sent to the provider before opening the workspace. The workspace's admins and instance admins can always come in, so a broken provider can't lock everyone out.

The provider form starts with an **SSO** switch; turning it on shows the provider's settings, and **Save** stores them. Switching it off and saving turns the provider off but keeps its settings; **Remove Provider** clears them. While it's off, sign-in goes on as if the workspace had no provider: its domains go to the install's provider or the password step, and Require SSO doesn't apply.
