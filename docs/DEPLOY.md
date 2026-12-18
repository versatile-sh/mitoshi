# Deploying mitoshi

Three ways to run it, from one person to a team. Every example uses placeholder hosts and empty secrets: fill them in your own secret store, never in a file you commit.

| Mode | Command | Storage | Auth |
| --- | --- | --- | --- |
| Local | `mitoshi serve --repo owner/name` or `watch <run-url>` | memory, or `file:<dir>` for history | your own token, kept inside the binary, never sent to the browser |
| Single host | `mitoshi server --config config.json` | Postgres | GitHub App, sessions, OIDC for samples |
| Kubernetes | Helm chart `deploy/helm/mitoshi` | Postgres | same |

## Local

```
export GH_TOKEN=...            # or rely on `gh auth token`
mitoshi serve --repo example-org/example-repo --open
mitoshi watch https://github.com/example-org/example-repo/actions/runs/123
```

The server listens on `127.0.0.1:7788` only. History is in memory by default and gone on exit. To keep it, give the store a directory: `file:/home/me/.local/share/mitoshi`. The directory holds one folder per `owner/name` with append-only JSONL files (`runs.jsonl`, `analyses.jsonl`, `samples/`), plus `audit.jsonl` at the root. Files are `0600`, directories `0700`. One process at a time may use a directory.

## Configuration

`deploy/config/server.example.json` lists every key. Values that are secrets are never in the file: the file names the environment variable (`webhook_secret_env`, `client_secret_env`, `session_key_env`) or a file path (`private_key_file`).

| Key | Meaning |
| --- | --- |
| `listen`, `public_url` | Bind address and the external HTTPS URL (used for OAuth callbacks) |
| `tls_cert`, `tls_key` | Serve TLS directly. Leave empty behind a TLS-terminating proxy |
| `trusted_proxies` | CIDRs whose `X-Forwarded-*` headers are believed |
| `store` | `memory`, `file:<dir>` or a `postgres://` URL |
| `repos` | Repositories (or owners) the server accepts events for |
| `retention_days` | `samples` (default 30) and `analyses` (default 365); zero selects the default. See [retention limitations](SECURITY-MODEL.md#retention) |
| `github` | API URL, App id, private key file, installation id, webhook secret and OAuth client |
| `session_key_env` | Name of the variable holding at least 32 random bytes that sign session cookies |
| `oidc` | Issuer and audience that sampler tokens must carry. The audience defaults to `mitoshi`; the sampler action input `audience` (flag `--audience`, variable `MITOSHI_AUDIENCE`) must equal it, or the otlp relay gets 401 and the dashboard stays empty |
| `ai` | Assistant providers and defaults; keys are named by environment variable. See [Configuration](CONFIG.md#server-ai-block-assistant-providers) |

The store DSN accepts one extra query parameter, `mitoshi_role=<role>`. The server connects as the owner of the schema, runs the embedded migrations, then issues `SET ROLE` to that role on every connection. Use `mitoshi_role=mitoshi_app` (created by the migrations): that role has no `BYPASSRLS`, so row-level security always applies to the server's own queries. Give the DSN no password; set `PGPASSWORD` (or a `~/.pgpass`) instead.

## Postgres

- Version 14 or newer; CI tests 17.
- Create a database and an owner role that is **not** a superuser (a superuser bypasses row-level security when it is the connected role, and the owner role needs `CREATEROLE` for the first migration to create or rename `mitoshi_app`).
- Migrations run at startup under an advisory lock (mode `auto`), so several replicas can start together; see [Migration modes](#migration-modes-and-the-migrate-command) to run them as a job instead. Applied versions are in `schema_migrations`.
- `audit` is append-only: the app role holds only `SELECT` and `INSERT` on it, and triggers refuse `UPDATE`, `DELETE` and `TRUNCATE` even for the owner. To go further, revoke `TRUNCATE` and `DROP` from everybody except a break-glass role.

```sql
CREATE ROLE mitoshi_owner LOGIN CREATEROLE PASSWORD '<from your secret store>';
CREATE DATABASE mitoshi OWNER mitoshi_owner;
```

### Migration modes and the migrate command

`platform.postgres.migrate` picks what a server does about the schema: `auto` (default, the behaviour above), `verify` or `off`. In `verify` the pods never run DDL: run `mitoshi migrate --config server.json` (or `--store <dsn>`, or `MITOSHI_STORE`) as a job with the schema-owner credential before the rollout. It takes the same advisory lock, applies what is pending, prints the versions it applied and exits 0; a second run is a no-op and two concurrent runs apply each version once. Use `direct_dsn` when `store` goes through a transaction pooler, because the advisory lock needs one session.

A migration file named `NNNN_name.notx.sql` runs statement by statement outside a transaction, so it can hold `CREATE INDEX CONCURRENTLY` or a table copy-and-swap. It must be safe to run again (`IF NOT EXISTS`, or its own `BEGIN` … `COMMIT` that also inserts its row into `schema_migrations`). Do not run `.notx.sql` migrations from `auto` on a large table: the pod waits for them.

### Runtime login role

To keep the owner credential out of the pods, run migrations as a job and let the pods connect as a login role that holds no DDL:

```sql
CREATE ROLE mitoshi_runtime LOGIN PASSWORD '<from your secret store>';
GRANT mitoshi_app TO mitoshi_runtime;
```

Point `store` at that user with `mitoshi_role=mitoshi_app` and set `migrate: verify`. The role can read and write the tables only through `mitoshi_app` (row-level security applies), reads `schema_migrations`, and runs the partition functions, which are `SECURITY DEFINER`. Behind a transaction pooler leave `mitoshi_role` out and rely on the membership alone, because `SET ROLE` is session state; tenant scope uses `set_config(..., true)` per transaction and survives a pooler.

### Upgrading a database that predates the role rename

Releases before the rename used roles and a DSN parameter with the `va_` prefix (owner role, app role and the role query parameter). Migration `0003_rename_app_role` renames the app role to `mitoshi_app` in place, so grants and row-level security policies are kept. Do these steps in order:

1. As a superuser, rename the owner role while no session uses it: `ALTER ROLE <old owner> RENAME TO mitoshi_owner;`. Postgres refuses to rename the connected role, and a password hashed with SCRAM must be set again afterwards: `ALTER ROLE mitoshi_owner PASSWORD '<from your secret store>';`.
2. Change the DSN user to `mitoshi_owner` and the query parameter to `mitoshi_role=mitoshi_app`, and the same in compose, helm values and Render.
3. Start the new server. The migration renames the app role under the advisory lock; stop old replicas first, because their pooled connections use the old role name.

## Blob store

Stored job logs (and later large artifacts) live behind `platform.blobs`; keys are in [CONFIG.md](CONFIG.md#blob-store-and-job-logs). It is off by default. Objects are content-addressed and keyed `t/<tenant>/<kind>/<sha256>`, so one tenant never shares an object with another.

- `file`: a directory on a persistent volume (`0700`). One host only; use it for a single-node deployment or a test.
- `s3`: one private bucket. Give the pod access through IRSA or an instance role (`credentials: chain`), scoped to `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject` and `s3:ListBucket` on that bucket and prefix, plus `kms:GenerateDataKey` and `kms:Decrypt` on the key when `sse: kms`. Static keys (`credentials: static`) are read from environment variables whose names you configure; put them in a secret, never in the config file.

Bucket policy to deny what the application would never send. Replace the bucket name and key ARN:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {"Sid": "DenyInsecureTransport", "Effect": "Deny", "Principal": "*", "Action": "s3:*",
     "Resource": ["arn:aws:s3:::mitoshi-prod", "arn:aws:s3:::mitoshi-prod/*"],
     "Condition": {"Bool": {"aws:SecureTransport": "false"}}},
    {"Sid": "DenyUnencryptedPut", "Effect": "Deny", "Principal": "*", "Action": "s3:PutObject",
     "Resource": "arn:aws:s3:::mitoshi-prod/*",
     "Condition": {"StringNotEquals": {"s3:x-amz-server-side-encryption": "aws:kms"}}}
  ]
}
```

Keep Block Public Access on. Add a lifecycle rule that expires objects after the longest `retention.logs_days` plus 7 days: it is a backstop, because the server deletes expired objects itself (the sweeper runs hourly) and removes orphans (objects with no reference older than 24 hours). Abort incomplete multipart uploads after 1 day.

Network: the pod needs egress on 443 to the S3 endpoint (and the KMS endpoint). With the Helm `NetworkPolicy` on, add that CIDR or an egress rule for it; the chart's default allows 443 to any public address.

Downloads are streamed by the server through the same checks as before. A presigned URL (default 120 s, at most 300 s, bound to one key, `Content-Disposition: attachment`) is issued only for objects above `proxy_max_bytes`, and only after the audit row `blob.presign` is written.

The sweep and the sealing of samples run inside the server process (a small bounded worker pool) until the job queue lands; nothing extra needs deploying. Metrics: `mitoshi_blob_ops_total{op,result}`, `mitoshi_blob_bytes_total{dir}`, `mitoshi_samples_sealed_total`, `mitoshi_platform_tasks_dropped_total`.

## Single host

### Binary and systemd

1. Install the binary at `/usr/local/bin/mitoshi` (build the dashboard first, `cd web && pnpm install --frozen-lockfile && pnpm build`, then `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" ./cmd/mitoshi` from the repository root; a binary built without the dashboard serves no UI and logs a warning at start).
2. Put the configuration at `/etc/mitoshi/config.json`, the secrets as `NAME=value` lines in `/etc/mitoshi/server.env` (`0600`, root-owned) and the App key at `/etc/mitoshi/github-app.pem` (`0600`).
3. In `config.json` set `private_key_file` to `/run/credentials/mitoshi.service/github-app.pem`: the unit passes the key through `LoadCredential`, so the service user never needs read access to `/etc`.
4. Install `deploy/systemd/mitoshi.service`, then `systemctl enable --now mitoshi`.

The unit runs with `DynamicUser`, `ProtectSystem=strict`, `NoNewPrivileges`, a system-call filter and no capabilities.

### Docker Compose

```
cd deploy/compose
cp .env.example .env                   # fill in the secrets: POSTGRES_PASSWORD and the three MITOSHI_ values
$EDITOR server.json                    # public_url, client_id, repos
docker compose up -d
```

The shipped `server.json` passes validation with placeholders and has no GitHub App key. To use an App installation, add `app_id`, `installation_id` and `"private_key_file": "/run/secrets/github-app.pem"` under `github`, then give the container the key. The image runs as uid 65532, so the key must be readable by it:

```
cp /path/to/app-key.pem github-app.pem
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

The compose file binds the port to `127.0.0.1`: put a TLS proxy in front. Both containers drop all capabilities, forbid privilege escalation, and the server has a read-only root filesystem. The official `postgres` image creates `POSTGRES_USER` as a superuser; that is fine here because the server switches to `mitoshi_app`, but a managed Postgres with a non-superuser owner is better.

The image is built by `deploy/Dockerfile` (distroless, non-root). Both base images are pinned by digest (Dependabot's docker ecosystem proposes the bumps). `--build-arg VERSION=X.Y.Z` stamps the binary. To reuse a prebuilt linux binary instead of compiling, build `--target prebuilt --build-arg BINARY=<path inside the build context>`.

## Kubernetes

```
kubectl create secret generic mitoshi-env \
  --from-literal=MITOSHI_WEBHOOK_SECRET="$(...)" --from-literal=MITOSHI_CLIENT_SECRET="$(...)" \
  --from-literal=MITOSHI_SESSION_KEY="$(openssl rand -hex 32)" --from-literal=PGPASSWORD="$(...)"
kubectl create secret generic mitoshi-github-app --from-file=private-key.pem=./app-key.pem
helm install va deploy/helm/mitoshi -f my-values.yaml
```

The chart references secrets by name only; it never renders a value. The pod runs as non-root with a read-only root filesystem, all capabilities dropped and the `RuntimeDefault` seccomp profile. The `NetworkPolicy` (on by default) allows ingress on 7788, DNS, Postgres and HTTPS to GitHub; set `networkPolicy.githubCIDRs` to the ranges from `https://api.github.com/meta` for a tight allow-list, otherwise it allows 443 to any public address. The Ingress is off by default; enable it and set `ingress.host`, `ingress.className` and a TLS secret.

## Render

The blueprint `render.yaml` at the repository root builds `deploy/Dockerfile` and creates a Postgres database. It sets the secrets as environment variable names only: fill `MITOSHI_WEBHOOK_SECRET` and `MITOSHI_CLIENT_SECRET` in the dashboard; `MITOSHI_SESSION_KEY` is generated and `PGPASSWORD` comes from the database.

1. Create the blueprint from the "Deploy to Render" button of the README.
2. In the service, add two Secret Files: `config.json` (the config of `deploy/config/server.example.json` with your `public_url`, App ids and the internal database host Render shows, `sslmode=require`) and `github-app.pem`. Set `private_key_file` to `/etc/secrets/github-app.pem`.
3. Redeploy, then register the GitHub App with the service URL as `public_url`.

The blueprint is written to Render's documented format and has not been deployed by the maintainers yet.

## Registering the GitHub App

`deploy/github-app/manifest.json` is the App manifest. Its permissions are read-only; any feature that writes to GitHub (a check run with the sampler series, a pull request comment) is a separate opt-in permission that is off in the manifest. Review the manifest's permission list before you submit it.

1. Replace the placeholder URLs in a copy of the manifest with your `public_url`.
2. Open `https://github.com/settings/apps/new?state=<random>` (or the organization equivalent) and submit the manifest, or paste its fields in the form.
3. Generate a private key, store it as the secret `github-app.pem` above, and set `app_id` and `client_id` in the config.
4. Set the webhook URL to `<public_url>/api/webhook` and a long random webhook secret; export it as the variable named in `webhook_secret_env`. Subscribe the App to `workflow_run`, `workflow_job`, `check_run` and `pull_request` (read-only permissions Actions, Checks and Pull requests): they are the primary source of run state, and a repository with a delivery in the last 15 minutes is no longer polled, only reconciled every 10 minutes. Without them the server polls with ETag and backs off while idle. **Integrations** shows per repository whether it is fed by webhook or polling, the last delivery and the billed calls, free conditional reads and store hits per hour.
5. Install the App on the organization and note the installation id (`installation_id`).

## Own GitHub App for a local `serve`

`serve` can use a dedicated GitHub App instead of your personal `gh` token, so its quota is its own and is not shared with every other `gh` or agent call you make.

```sh
mitoshi app create [--org my-org]
```

1. The command listens on `127.0.0.1` on a random port and opens your browser on a page that posts the App manifest to GitHub (read-only Actions, Checks, Pull requests and Metadata; no webhook). Use `--no-open` to print the URL instead.
2. You approve the App on GitHub. GitHub redirects to the local callback with a one-time code; the command checks the state value, exchanges the code and stores the App id and private key under `$XDG_STATE_HOME/mitoshi` (default `~/.local/state/mitoshi`) as `app.json` and `app.pem`, both mode 0600. The key is never printed or logged, and `serve` refuses a key file readable by group or others.
3. Install the App on each organization or account you follow (the command prints the install link). The command times out after 10 minutes; `--force` replaces a stored App.

From then on `mitoshi serve` mints an installation token per owner, caches it until 5 minutes before it expires and uses it for every repository of an owner where the App is installed. Owners without the App keep using your `gh` token, so both can coexist. With only the App stored and no `gh` token, `serve --repo` still works for installed owners. **Integrations** (`/api/integrations`) lists, for each repository, the identity in use (`app` or `token`) and its remaining quota. GitHub GraphQL calls and `/user` lookups still use the `gh` token.

The team server keeps using `github.app_id`, `private_key_file` and `installation_id` from its config; its repositories report the `app` identity in the same view.

## Webhooks for a local `serve`

A local `serve` has no public URL, so GitHub cannot call it. Without a webhook it polls (fast only while a run is in progress, backing off while idle, paused near the rate limit). To get push-first behaviour, forward deliveries from GitHub with the GitHub CLI extension:

```
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo owner/name
gh webhook forward --repo=owner/name --events=workflow_run,workflow_job,check_run,pull_request \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

Set the variable before `mitoshi serve` (at least 16 bytes) or the endpoint answers `404`. Deliveries are signed with that secret and verified like a team server's. A smee-style relay that forwards the raw body and the `X-Hub-Signature-256`, `X-GitHub-Event` and `X-GitHub-Delivery` headers works the same way. The forward runs only while the command runs; when it stops, the repository returns to polling after 15 minutes.

## GitHub Enterprise Server

- Set `github.api_url` to `https://<ghes-host>/api/v3`.
- Set `oidc.issuer` to `https://<ghes-host>/_services/token` (the GHES OIDC issuer) and keep `oidc.audience` equal to the `audience` input of the sampler action (default `mitoshi`).
- Register the App on the GHES instance, not on github.com. The server needs egress to the GHES host instead of `api.github.com`: change `networkPolicy.githubCIDRs` accordingly.
- A GHES version older than the one that introduced OIDC for Actions cannot use the OIDC sample relay; use the `checkrun` or `none` relays.

## TLS

Either terminate TLS in front (Ingress, Caddy, nginx) and list the proxy in `trusted_proxies`, or set `tls_cert` and `tls_key`. Sessions and the sampler's bearer tokens must never cross plain HTTP. Webhooks require HTTPS on GitHub's side when the host is public.

## Backups

- Postgres is the only state. Use `pg_dump -Fc mitoshi` on a schedule, or your provider's point-in-time recovery; restore into a fresh database and start the server, which runs any missing migration.
- The data is derived from GitHub: losing it loses history and trends, not source or logs. Monitor growth and verify deletion independently. The server applies retention once a day (`retention`, `retention_days`); see [retention limitations](SECURITY-MODEL.md#retention).
- Back up the `audit` table with the same schedule and keep the dump at least as long as your audit policy.
- A `file:` store is a directory: copy it while the process is stopped, or use a filesystem snapshot.

## Upgrades

1. Read the release notes for schema changes.
2. Take a database backup.
3. Roll out the new image or binary. Migrations are forward-only and run at startup; with several replicas the first one migrates under an advisory lock and the rest wait.
4. Roll back by redeploying the previous version only if the release notes say the migration is backward compatible; otherwise restore the backup.
5. Check `GET /healthz` (liveness, no database) and `GET /readyz` (readiness, pings Postgres within one second) and the audit log for the restart.
