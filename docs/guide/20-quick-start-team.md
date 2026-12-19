# Quick start (team)

Run one shared Mitoshi for an organization: a team server with Postgres, a read-only GitHub App, sign-in and webhooks. This is the shortest path with Docker Compose. Other targets (systemd, Helm, Render) are in [Deploy Mitoshi](../DEPLOY.md); the full key list is in the [team server guide](06-team-server.md).

For one person on one machine use the [local quick start](02-quick-start-local.md) instead.

## You need

- A host that can run Docker Compose and a public HTTPS URL for it. The Compose file binds `127.0.0.1`, so put a TLS proxy in front.
- Owner rights on the GitHub organization, to create and install an App.
- A checkout of this repository, or its `deploy/` directory.

## 1. Register the GitHub App

`deploy/github-app/manifest.json` is the App manifest. Its permissions are read-only. Copy it, replace the placeholder URLs with your public URL and create the App from it on GitHub. Then:

1. Generate a private key and keep it as `github-app.pem`.
2. Set the webhook URL to `https://<your-host>/api/webhook` and a long random secret.
3. Install the App on the organization and note the installation id.

Details: [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).

## 2. Fill the configuration

```sh
cd deploy/compose
cp .env.example .env
```

Put the secrets in `.env`: `POSTGRES_PASSWORD`, `MITOSHI_WEBHOOK_SECRET`, `MITOSHI_CLIENT_SECRET` and `MITOSHI_SESSION_KEY` (at least 32 random bytes, for example from `openssl rand -hex 32`). Secrets never go in `server.json`; the file only names the variables.

In `server.json` set `public_url`, `github.client_id` and `repos` (the repositories or owners the server may follow). To read through the App, add `app_id`, `installation_id` and `"private_key_file": "/run/secrets/github-app.pem"` under `github`, make the key readable by uid 65532 and start with the key override:

```sh
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

Without an App key, `docker compose up -d` starts the server with the placeholders only.

## 3. Check it

```sh
curl -fsS https://<your-host>/healthz
curl -fsS https://<your-host>/readyz
```

`/healthz` is liveness and never touches the database. `/readyz` pings Postgres. Migrations run at start.

## 4. Sign in and look

Open `https://<your-host>`. With GitHub sign-in, each person sees the repositories their own GitHub account can read inside the `repos` allowlist ([repository discovery](06-team-server.md#repository-discovery)). Roles and policy apply on top: [auth and access](07-auth-and-access.md).

Open **Settings, Integrations**. Each followed repository shows whether it is fed by webhook or by polling and when the last delivery arrived; see [data sources](22-data-sources.md). A Webhook state confirms the App and the secret are right.

## 5. Add the sampler

Samplers push to the server with the job's own OIDC token, so no shared secret sits in a workflow.

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://<your-host>
```

The action input `audience` must equal `oidc.audience` of the server (default `mitoshi`). More in [the sampler](04-sampler-action.md).

## Next

- Use a managed database and more replicas: [Deploy Mitoshi](../DEPLOY.md).
- Set up single sign-on and roles: [auth and access](07-auth-and-access.md).
- Review what is stored and for how long: [security model](../SECURITY-MODEL.md) and [audit and governance](../GOVERNANCE.md).
