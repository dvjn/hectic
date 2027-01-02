# Quick Start

Runs Hectic and Postgres on one machine with Compose. People sign in with passwords or with one-time passwords (OTPs) sent by email (set `MAIL_MAILER`; see [Email OTP](access.md#email-otp)); an OpenID Connect provider is optional.

## 1. Settings

In a new directory, write a `.env`:

```ini
APP_KEY=base64:...                 # echo "base64:$(openssl rand -base64 32)"
APP_URL=https://hectic.example.com
POSTGRES_PASSWORD=...              # any long random string
```

To sign in through an OpenID Connect provider as well, add its client, registered with `APP_URL` followed by `/auth/oidc/callback` as the redirect URI:

```ini
OIDC_ISSUER=https://sso.example.com
OIDC_CLIENT_ID=hectic
OIDC_CLIENT_SECRET=...
OIDC_REDIRECT_URI=https://hectic.example.com/auth/oidc/callback
OIDC_AUTO_PROVISION=true           # accounts for whoever the provider signs in
```

With `OIDC_AUTO_PROVISION`, anyone the provider signs in with a verified email gets an account, so limit who the provider lets into the client.

## 2. Start

Save the [one-container Compose file](deployment/compose.md#one-container) as `compose.yaml` next to the `.env`, then:

```sh
docker compose up -d
```

Hectic listens on port 8000. Put a TLS proxy in front of it at `APP_URL`.

## 3. First Project

1. Open `APP_URL` and create the first account, which is the instance admin. With a provider configured, the page goes to it, and whoever signs in first is the admin.
2. Name your workspace.
3. Create a project with New Project in the sidebar. It starts from a small working config.
4. Open Project Settings from the project menu to change it, or paste in one of the [templates](projects/README.md#templates).

Next: [accounts and access](access.md) to bring others in, [a tour of a project's config](projects/README.md#a-tour), and [deployment](deployment/README.md) for running it for real.
