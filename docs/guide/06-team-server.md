# Team server

`mitoshi server --config config.yaml` (or `.json`) runs one shared instance. The fastest start is [simple mode](20-quick-start-team.md#the-short-way-simple-mode): `public_url`, `org` and `mitoshi server --config <file> --setup`. It receives GitHub webhooks, acts as a read-only GitHub App, keeps history in storage, signs people in, checks access per repository and appends every sign-in and administrative action to an audit log. Samplers push to it with the job's own OIDC token, so no shared secret sits in a workflow.

The full reference with every command is [DEPLOY.md](../DEPLOY.md). This page is the short path.

## Config file

```json
{
  "listen": ":7788",
  "public_url": "https://actions.example.org",
  "trusted_proxies": ["10.0.0.0/8"],
  "store": "postgres://mitoshi_owner@postgres:5432/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app",
  "repos": ["example-org/example-repo"],
  "retention_days": { "samples": 30, "analyses": 365 },
  "github": {
    "api_url": "https://api.github.com",
    "app_id": 123456,
    "private_key_file": "/run/secrets/github-app.pem",
    "installation_id": 7890123,
    "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
    "client_id": "Iv1.0000000000000000",
    "client_secret_env": "MITOSHI_CLIENT_SECRET"
  },
  "session_key_env": "MITOSHI_SESSION_KEY",
  "oidc": { "audience": "mitoshi" },
  "actions_config": "/etc/mitoshi/mitoshi.yaml"
}
```

The file is JSON or YAML (the same subset as `mitoshi.yaml`, decoded strictly: an unknown key or a wrong type is reported as `server.yaml:LINE: message`). Secrets are never in the file. It names the environment variable (`*_env`) or a file path (`private_key_file`, `webhook_secret_file`, `client_secret_file`, `session_key_file`; set one of the two for each secret). `github.installation_id` may be omitted when `org` is set: the server finds the installation on that organization at start. The variable names are yours to choose; `session_key_env` must hold at least 32 random bytes. A complete example is `deploy/config/server.example.json`.

| Key | Meaning |
|---|---|
| `listen`, `public_url` | Bind address and external HTTPS URL (OAuth callbacks) |
| `tls_cert`, `tls_key` | Serve TLS directly; leave empty behind a TLS proxy |
| `trusted_proxies` | CIDRs whose `X-Forwarded-*` headers are believed |
| `store` | `memory`, `file:<dir>` or a `postgres://` URL |
| `org` | Simple mode: one organization or a list; shorthand for `repos: ["<org>/*"]` plus `discover.orgs` |
| `repos` | Repositories (or owners) the server accepts events for |
| `access` | `default_role` (`viewer` by default, `maintainer`, `none`) and `admins` (GitHub logins) when there is no policy file or binding |
| `setup` | `secrets_dir` where first-run setup keeps the secrets GitHub returns |
| `discover` | Per-person repository discovery, on unless `enabled` is `false` (`discover.orgs` fixes the organization scope); see [Repository discovery](#repository-discovery) |
| `retention_days` | `samples` (default 30) and `analyses` (default 365) |
| `github` | API URL, App id and key, installation id, webhook secret, OAuth client |
| `oidc` | Issuer and audience that sampler tokens must carry. The issuer follows from `github.api_url`; the action input `audience` must equal it (default `mitoshi`) |
| `identity`, `policy_file` | Sign-in provider and access policy: [auth and access](07-auth-and-access.md) |
| `actions_config` | Path of a `mitoshi.yaml` for [detectors, rules and destinations (`sinks`)](08-configuration.md) |

## Storage

| Store | Use | Notes |
|---|---|---|
| `memory` | trials | Gone on exit |
| `file:<dir>` | one host | Append-only JSONL, files `0600`; one process per directory |
| `postgres://...` | teams | Postgres 14 or newer. Forward-only migrations run at start under an advisory lock. Row-level security per owner. Add `mitoshi_role=mitoshi_app` to the DSN, give it no password and set `PGPASSWORD` |

## Webhooks and the GitHub App

`deploy/github-app/manifest.json` is the App manifest. It asks for [six rights](#the-rights-of-the-app), all of them read only, and its events are `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` and `membership`. An App that was registered earlier keeps its old list: add what is missing at GitHub, in the settings of the App under **Permissions & events**.

1. Copy the manifest and replace the placeholder URL with your `public_url`.
2. Create the App from it and generate a private key.
3. Set the webhook URL to `<public_url>/api/webhook` and a long random secret.
4. Install the App on the organization and note the installation id.

Every delivery is checked by HMAC.

### The rights of the App

What each right is for, and what stops working without it, also when you take it away from the App at GitHub later. If your rules ask for less, leave out a right together with its events: GitHub sends an event only to an App that has the right for it.

The App that [`mitoshi app create`](../DEPLOY.md#own-github-app-for-a-local-serve) makes for one machine asks for the same rights without **Members**, and gets no events.

| Right | What it is for | Its events | Without it |
|---|---|---|---|
| **Actions** | Runs with their jobs, steps, logs, artifacts and caches | `workflow_run`, `workflow_job` | There is nothing to show: every page is made from the runs |
| **Checks** | The checks of a pull request, the annotations of a job, the samples that a job keeps in a check run, and the signs of a run that never started | `check_run` | Pull requests show no checks, and the reason for a failure comes from the log alone |
| **Contents** | One file: the workflow file of a run, as it was at its commit. GitHub grants the right for the whole repository; Mitoshi asks for no other file | `push` | The pipeline has no lines between its jobs, the time limit of a job is not known, **Workflow file** is empty, and **What to change** works out the order of the jobs from their times. A push reaches an open pull request with the next look at GitHub |
| **Members** (organization) | Roles that you give to a GitHub team, for people who sign in through this App | `member`, `membership` | Nobody gets a role by team. A person who lost access keeps it for up to 60 seconds; with the events it ends at once |
| **Metadata** | The names, visibility and topics of the repositories, and whether a person may read them | `repository` | It cannot be left out: GitHub gives it to every App |
| **Pull requests** | Pull requests with their files and reviews | `pull_request`, `pull_request_review` | There are no pull requests, no run is compared with the branch it goes into, and **Delivery** has no lead time |

The App does not ask for the rights below. Add one at GitHub when you want what it brings.

- **Deployments**, read: **Delivery** counts the deploys to a GitHub environment. Without it, name a workflow or a branch there.
- **Administration**, read: which checks a branch requires, and the self-hosted runners of a repository.
- **Self-hosted runners** of the organization, read: how many of them are busy.
- The rights to write that the [actions of the portal](../DEPLOY.md#opt-in-write-actions-from-the-portal) need. They are off, and `deploy/github-app/manifest.json` never has them.

## Deploy

| Target | How |
|---|---|
| Docker Compose | In `deploy/compose`, copy `.env.example` to `.env` and fill it, then fill `server.json` and `github-app.pem`, then `docker compose up -d`. It binds `127.0.0.1`; put a TLS proxy in front |
| Helm | `helm install mitoshi deploy/helm/mitoshi -f my-values.yaml`. Secrets are referenced by name only (`secrets.envSecretName`, `secrets.privateKeySecretName`) |
| systemd | Binary at `/usr/local/bin/mitoshi`, config in `/etc/mitoshi/`, unit `deploy/systemd/mitoshi.service` |

Check it:

```sh
curl -fsS https://actions.example.org/healthz
```

`GET /metrics` serves Prometheus text. For GitHub Enterprise Server set `github.api_url` to `https://<ghes-host>/api/v3`; see [GitHub Enterprise Server](../DEPLOY.md#github-enterprise-server) and [without internet access](../DEPLOY.md#without-internet-access).

## Samplers pushing to the server

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://actions.example.org
```

## Backups and upgrades

Postgres holds the state: run `mitoshi backup` on a schedule (a dump, the blob directory and a manifest), and `mitoshi restore` into an empty database, which applies migrations and verifies the audit chain. To upgrade, back up, roll out the new image or binary (migrations run at start) and check `/healthz`. The runbook, with RPO, RTO and a quarterly drill, is in [DEPLOY.md](../DEPLOY.md#backup-and-restore).

## Repository discovery

Each signed-in person sees exactly the repositories their own GitHub identity can read, inside the `repos` allowlist. With a GitHub token in the session (GitHub sign-in, or an OIDC session linked to GitHub) the server lists `GET /user/repos` with that person's token, keeps the answer 5 minutes per person, and starts following the allowed repositories it did not follow yet. A repository the person cannot read on GitHub is never listed and answers `404`, even when the server follows it for someone else. Roles and policy still apply on top.

```json
"discover": {"enabled": true, "orgs": ["acme"], "max_repos": 100, "api_budget": 3000}
```

| Key | Effect |
|---|---|
| `enabled` | `false` turns discovery off; the server follows only what `repos` names |
| `orgs` | Limit discovery to these owners; empty means every owner `repos` allows. When set it wins over the choice saved in Settings, Organizations, which then shows it read-only |
| `max_repos` | Cap of discovered repositories per person, most recently pushed first (default 100, at most 200) |
| `api_budget` | REST requests per hour the followed repositories may use; polling slows to stay under it (default 3000, `0` removes the bound) |

Organization scope: an administrator can also pick the owners from Settings, Organizations. The choice is the global settings key `org_scope`; it is stored in the settings database with `platform.settings: database` (replicas pick a change up within 30 seconds) and held in memory otherwise, so without the database it is lost on restart. Precedence: `discover.orgs`, then the saved choice, then every owner. Narrowing applies at once: discovery filters its cached answer without another GitHub call and the repositories that fall out of scope stop being polled. The change is audited as `settings.update`.

The whole server also keeps to a share of its GitHub token's hourly limit: `github.budget_percent` (default 20) is how much of the hourly limit its own background polling may spend (only its own requests count), polling slows as that share runs out and pauses until the window resets, requests a person asks for are always sent unless GitHub's own limit is spent, and `/api/sync` and the portal say so (see [CONFIG.md](../CONFIG.md#github-budget)).

A discovered repository must also match `repos`: discovery never widens the allowlist. When the session has no GitHub token (an OIDC session that is not linked), `GET /api/config` reports `"discovery": "rbac-only"` and the person sees the followed repositories filtered by roles and policy. `"discovery": "github"` means the list comes from GitHub; `"off"` means it is disabled. Followed repositories stay followed until restart.
