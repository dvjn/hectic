# Deployment

Hectic ships as a container image, `ghcr.io/dvjn/hectic`, for `linux/amd64` and `linux/arm64`, and as release tarballs holding the binary and its assets. It needs Postgres.

- [Compose](compose.md): one host, in one container or a container per role.
- [Kubernetes](kubernetes.md): a Deployment per role.

## Tags

`latest`, and each release as `1.2.3` and `1.2`. Pin a release tag in production.

## Roles

Hectic runs as three long-running processes and a migration step:

- `serve`: the web server, on port 8000. `GET /up` answers `200` once it's up.
- `queue:work`: runs queued jobs.
- `schedule:work`: queues projects' scheduled jobs as they come due. Several may run; each run starts once.
- `migrate --force`: applies database migrations. Run it before the others on each upgrade.

The image's default command, `start`, runs the migrations and then all three roles in one container. If one stops, the others stop too and the container exits, for its restart policy to bring back. Any other command runs that one role instead, so a larger deployment runs a container per role and scales each on its own.

All roles stop gracefully on `SIGTERM`: the server finishes requests in progress for up to `SERVER_SHUTDOWN_TIMEOUT` seconds (20 by default), and workers finish their current job.

## Configuration

Settings come from the environment; [`.env.example`](../../.env.example) lists them. Hectic defaults to production, with sessions, the cache and the queue in Postgres, and the image listens on port 8000 behind HTTPS, so a deployment sets:

- `APP_KEY`: generate one with `echo "base64:$(openssl rand -base64 32)"`, and keep it.
- `APP_URL`: the public address, such as `https://hectic.example.com`.
- `DATABASE_URL`: such as `postgres://hectic:secret@db:5432/hectic`.
- `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`: optionally, the instance's own sign-in provider. Also `OIDC_REDIRECT_URI` (by default `APP_URL` followed by `/auth/oidc/callback`), `OIDC_AUTO_PROVISION` (`true` creates accounts for people the provider signs in), `OIDC_DOMAINS` (the email domains it signs in, separated by commas; by default every email not on a workspace's verified domain) and `OIDC_ENABLED` (`false` turns the provider off without removing it; by default on). Each of these wins over the same setting under **Admin → Sign-In**, where an instance admin sets the ones left out here, with no restart. Workspaces add their own providers in their settings; see [Accounts and Access](../access.md).
- `MCP_ENABLED`: `false` turns agents off for the instance; by default on. It wins over the switch under **Admin → Agents**. See [Agents](../agents.md).
- `TRUSTED_PROXIES`: the TLS proxy's addresses, so generated URLs keep `https`.

Hectic looks up DNS TXT records to verify workspaces' email domains, so the containers need outbound DNS.

## Building

`mise run dist` builds static binaries and the frontend assets into `dist/`; `mise run package` makes the tarballs; `mise run image` builds the image for this machine. Publishing a GitHub release builds and publishes both.
