# Deploying mitoshi

Three ways to run it, from one person to a team. Every example uses placeholder hosts and empty secrets: fill them in your own secret store, never in a file you commit.

| Mode | Command | Storage | Auth |
| --- | --- | --- | --- |
| Local | `mitoshi serve --open` or `watch <run-url>` | a folder on your machine, or memory only | your own token, kept inside the binary, never sent to the browser |
| Single host | `mitoshi server --config config.json` | Postgres | GitHub App, sessions, OIDC for samples |
| Kubernetes | Helm chart `deploy/helm/mitoshi` | Postgres | same |

## Local

```sh
export GH_TOKEN=...            # or rely on `gh auth token`
mitoshi serve --repo example-org/example-repo --open
mitoshi watch https://github.com/example-org/example-repo/actions/runs/123
```

The server listens on `127.0.0.1:7788` only. What it read is kept in `~/.local/state/mitoshi/store` and is there again after a restart. `--store file:<dir>` takes another directory, and `--store memory` keeps nothing: see [what is kept](guide/33-which-repositories-appear.md#what-is-kept). The directory holds one folder per `owner/name` with append-only JSONL files (`runs.jsonl`, `analyses.jsonl`, `samples/`), plus `audit.jsonl` at the root. Files are `0600`, directories `0700`. One process at a time may use a directory.

The container image starts the server of a team. For yourself alone, give it the command `serve`: see [the quick start](guide/02-quick-start-local.md#other-ways-to-install-it).

## Configuration

`deploy/config/server.example.json` lists every key. Values that are secrets are never in the file: the file names the environment variable (`webhook_secret_env`, `client_secret_env`, `session_key_env`) or a file path (`private_key_file`).

| Key | Meaning |
| --- | --- |
| `listen`, `public_url` | Bind address and the external HTTPS URL (used for OAuth callbacks) |
| `tls_cert`, `tls_key` | Serve TLS directly. Leave empty behind a TLS-terminating proxy |
| `trusted_proxies` | CIDRs whose `X-Forwarded-*` headers are believed |
| `store` | `memory`, `file:<dir>` or a `postgres://` URL |
| `repos` | Repositories (or owners) the server accepts events for |
| `retention_days` | `samples` (default 30) and `analyses` (default 365); zero selects the default. See [Retention](SECURITY-MODEL.md#retention) |
| `github` | API URL, App id, private key file, installation id, webhook secret and OAuth client |
| `session_key_env` | Name of the variable holding at least 32 random bytes that sign session cookies |
| `oidc` | Issuer and audience that sampler tokens must carry. The issuer defaults to the one that belongs to `github.api_url`, so only jobs of that GitHub can send. The audience defaults to `mitoshi`; the sampler action input `audience` (flag `--audience`, variable `MITOSHI_AUDIENCE`) must equal it, or the otlp relay gets 401 and the dashboard stays empty |
| `ai` | Assistant providers and defaults; keys are named by environment variable. See [Configuration](CONFIG.md#ai-server-config-only) |

The store DSN accepts one extra query parameter, `mitoshi_role=<role>`. The server connects as the owner of the schema, runs the embedded migrations, then issues `SET ROLE` to that role on every connection. Use `mitoshi_role=mitoshi_app` (created by the migrations): that role has no `BYPASSRLS`, so row-level security always applies to the server's own queries. Give the DSN no password; set `PGPASSWORD` (or a `~/.pgpass`) instead.

## Postgres

- Version 14 or newer; CI tests 17.
- Create a database and an owner role that is **not** a superuser (a superuser bypasses row-level security when it is the connected role, and the owner role needs `CREATEROLE` for the first migration to create or rename `mitoshi_app`).
- Migrations run at startup under an advisory lock (mode `auto`); see [Migration modes](#migration-modes-and-the-migrate-command) to run them as a job instead. Applied versions are in `schema_migrations`.
- `audit` is append-only: the app role holds only `SELECT` and `INSERT` on it, and triggers refuse `UPDATE`, `DELETE` and `TRUNCATE` even for the owner. To go further, revoke `TRUNCATE` and `DROP` from everybody except a break-glass role.

```sql
CREATE ROLE mitoshi_owner LOGIN CREATEROLE PASSWORD '<from your secret store>';
CREATE DATABASE mitoshi OWNER mitoshi_owner;
```

### Migration modes and the migrate command

`platform.postgres.migrate` picks what a server does about the schema: `auto` (default, the behaviour above), `verify` or `off`. In `verify` the pods never run DDL: run `mitoshi migrate --config server.json` (or `--store <dsn>`, or `MITOSHI_STORE`) as a job with the schema-owner credential before the rollout. It takes the same advisory lock, applies what is pending, prints the versions it applied and exits 0; a second run is a no-op and two concurrent runs apply each version once. Use `direct_dsn` when `store` goes through a transaction pooler, because the advisory lock needs one session.

A migration file named `NNNN_name.notx.sql` runs statement by statement outside a transaction, so it can hold `CREATE INDEX CONCURRENTLY` or a table copy-and-swap. It must be safe to run again (`IF NOT EXISTS`, or its own `BEGIN` … `COMMIT` that also inserts its row into `schema_migrations`). Do not run `.notx.sql` migrations from `auto` on a large table: the pod waits for them.

### pgvector for embeddings

Only when `ai.retrieval.embeddings.enabled` is true ([CONFIG](CONFIG.md#retrieval)); lexical search needs nothing here.

- Install the `pgvector` extension, version 0.8 or newer (the HNSW iterative scan setting `hnsw.iterative_scan` needs it), in a schema on the app role's `search_path` (`public` by default). It is under the PostgreSQL licence.
- The vector migration `0019_chunk_embeddings.notx.sql` is separate from the main set and is applied only when embeddings are enabled: by the server in `auto` mode, or by `mitoshi migrate --config server.json` (the config must enable embeddings) in `verify` mode. It runs `CREATE EXTENSION IF NOT EXISTS vector`, so either pre-create the extension as a superuser or let the owner role create it (a trusted extension on managed Postgres). The numbering of the main set may have gaps (this file is 0019): the runner applies every file it carries that `schema_migrations` lacks, in version order, and never requires contiguous numbers.
- The HNSW index is created per model and dimension (a partial index on `model` and `dim`) by the `SECURITY DEFINER` function `chunk_embeddings_ensure_index`, the first time a model embeds, and takes a short write lock on an empty slice of the table. Changing `model` or `dimensions` needs no migration: the queue re-embeds and the old rows are deleted once the new ones are complete. Old partial indexes stay and cost nothing.
- Memory: an HNSW index wants to fit in `shared_buffers`; plan about `dimensions * 4` bytes per indexed log line plus graph overhead.

### Queue, leader election and bus

`platform.queue`, `platform.leader` and `platform.bus` (all off by default, see [CONFIG](CONFIG.md#server-platform-keys)) are the coordination primitives for more than one pod. Two duties have a leader: `poller` reads the runs from GitHub and `audit-stream` sends the [audit log](GOVERNANCE.md#audit-stream) to other systems. The queue carries the storage of job logs, the sealing of samples and the embeddings, when those are on.

- **Session connections.** `LISTEN` and session advisory locks live on one connection. Behind PgBouncer in transaction mode they fail silently, so set `platform.postgres.direct_dsn` to a session-mode or direct endpoint. The bus holds one such connection per pod and the elector one per role it contends for. The queue itself uses the normal pool and works behind a pooler.
- **Queue.** Table `jobs`, migration `0011_jobs.sql`. It is a *system* table: forced row-level security with a policy that admits only the `_system` and `*` scopes, because its rows hold ids and opaque payloads (at most 64 KiB), never run content. A worker re-enters the job's tenant through the context before it touches tenant data. Delivery is at least once: a worker that dies, or stops heartbeating for `lease_s`, has its job rerun by another worker, so every handler must be idempotent. A failing job retries with exponential backoff (5 s doubling to 1 h) and becomes `dead` after `max_attempts`; dead jobs are kept 14 days. A job that succeeds is deleted. Metrics: `mitoshi_queue_depth{queue,state}`, `mitoshi_queue_job_seconds{kind}`, `mitoshi_queue_dead_total{kind}`.
- **Leader election.** Losing the connection frees the role at once on the server side, but the old leader notices only at its next health check (at most `retry_s` plus the ping timeout), so a deposed leader can still act for a moment. Leader duties must be idempotent and guarded by a revision. Metric: `mitoshi_leader{role}`.
- **Bus.** `NOTIFY` is a hint, delivered at most once, only to connected listeners and only when the publishing transaction commits. Payloads carry ids only and are capped at 2 KiB, far below the 8 KB limit of `NOTIFY`. A subscriber always re-reads through its normal authorized path, and treats a `resync` event, sent each time the listener begins to listen, as "re-read everything". Metrics: `mitoshi_bus_notifications_total{kind}`, `mitoshi_bus_resyncs_total`.

### Runtime login role

To keep the owner credential out of the pods, run migrations as a job and let the pods connect as a login role that holds no DDL:

```sql
CREATE ROLE mitoshi_runtime LOGIN PASSWORD '<from your secret store>';
GRANT mitoshi_app TO mitoshi_runtime;
```

Point `store` at that user with `mitoshi_role=mitoshi_app` and set `migrate: verify`. The role can read and write the tables only through `mitoshi_app` (row-level security applies), reads `schema_migrations`, and runs the partition functions, which are `SECURITY DEFINER`. Behind a transaction pooler leave `mitoshi_role` out and rely on the membership alone, because `SET ROLE` is session state; tenant scope uses `set_config(..., true)` per transaction and survives a pooler.

### Upgrading a database that predates the role rename

Releases before the rename used roles and a DSN parameter with the `va_` prefix (owner role, app role and the role query parameter). Migration `0003_rename_app_role` renames the app role to `mitoshi_app` in place, so grants and row-level security policies are kept. Migration `0027_app_role_grants` then grants `mitoshi_app` the table privileges of the original schema, so a second database in a cluster where the role already exists is not left without permissions. Do these steps in order:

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

Sealing, log storage and the sweep run as jobs (`samples.seal_run`, `samples.seal_idle`, `logs.fetch_store`, `blobs.sweep`) on the queue when `platform.queue.enabled` is true, so any replica can take them and each is retried with backoff; every replica enqueues the periodic ones with a time-bucket dedupe key. With the queue off they run in a small bounded worker pool inside the server process. Nothing extra needs deploying. Metrics: `mitoshi_blob_ops_total{op,result}`, `mitoshi_blob_bytes_total{dir}`, `mitoshi_samples_sealed_total`, `mitoshi_platform_tasks_dropped_total`.

## Single host

### Binary and systemd

1. Install the binary at `/usr/local/bin/mitoshi` (build the dashboard first, `cd web && pnpm install --frozen-lockfile && pnpm build`, then `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" ./cmd/mitoshi` from the repository root; a binary built without the dashboard serves no UI and logs a warning at start).
2. Put the configuration at `/etc/mitoshi/config.json`, the secrets as `NAME=value` lines in `/etc/mitoshi/server.env` (`0600`, root-owned) and the App key at `/etc/mitoshi/github-app.pem` (`0600`).
3. In `config.json` set `private_key_file` to `/run/credentials/mitoshi.service/github-app.pem`: the unit passes the key through `LoadCredential`, so the service user never needs read access to `/etc`.
4. Install `deploy/systemd/mitoshi.service`, then `systemctl enable --now mitoshi`.

The unit runs with `DynamicUser`, `ProtectSystem=strict`, `NoNewPrivileges`, a system-call filter that answers `EPERM` (so a blocked call such as `setrlimit` never kills the process) and no capabilities. `TimeoutStopSec=20s` covers the 3 s drain (`/readyz` answers 503) and the 10 s shutdown. After editing the unit, run `systemd-analyze security mitoshi` and start it once on a scratch host before you roll it out. The unit is `Type=simple`: put dependants behind a `/readyz` check, not `After=mitoshi.service`.

### Docker Compose

```sh
cd deploy/compose
cp .env.example .env                   # fill in the secrets: POSTGRES_PASSWORD and the three MITOSHI_ values
$EDITOR server.json                    # public_url, client_id, repos
docker compose up -d
```

The shipped `server.json` passes validation with placeholders and has no GitHub App key. To use an App installation, add `app_id`, `installation_id` and `"private_key_file": "/run/secrets/github-app.pem"` under `github`, then give the container the key. The image runs as uid 65532, so the key must be readable by it:

```sh
cp /path/to/app-key.pem github-app.pem
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

`/tmp` of the server is the volume `tmp`, on the disk of the host and not in its memory: the archives of end-to-end reports are unpacked there, up to 12 GB at once (see [Memory and scratch space](#memory-and-scratch-space)). Compose sets no limit on it.

The compose file binds the port to `127.0.0.1`: put a TLS proxy in front. Both containers drop all capabilities, forbid privilege escalation, and the server has a read-only root filesystem. The official `postgres` image creates `POSTGRES_USER` as a superuser; that is fine here because the server switches to `mitoshi_app`, but a managed Postgres with a non-superuser owner is better.

The image is built by `deploy/Dockerfile` (distroless, non-root). Both base images are pinned by digest (Dependabot's docker ecosystem proposes the bumps). `--build-arg VERSION=X.Y.Z` stamps the binary. To reuse a prebuilt linux binary instead of compiling, build `--target prebuilt --build-arg BINARY=<path inside the build context>`.

### Docker Compose, high availability example

`deploy/compose/docker-compose.ha.yml` runs two `server` replicas against shared state: Postgres, MinIO as the S3-compatible blob store (bucket created by a one-shot `minio-init`) and an nginx `edge` that balances the replicas and keeps SSE unbuffered. `server-ha.json` sets `platform.mode: ha`, turns on the queue, leader election, the bus and the S3 blob store, and sets `platform.postgres.migrate: verify`; a one-shot `migrate` service runs `mitoshi migrate` with the schema-owner login first, so the replicas never run DDL.

```sh
cd deploy/compose
cp .env.example .env                   # also fill MITOSHI_S3_ACCESS_KEY and MITOSHI_S3_SECRET_KEY
docker compose -f docker-compose.ha.yml up -d
```

Start order is `depends_on` on readiness: Postgres and MinIO must be healthy (`pg_isready`, `mc ready local`), and `minio-init` and `migrate` must complete before any replica starts. The `edge` healthcheck polls `/readyz` through the balancer. The runtime image is distroless and has no shell or HTTP client, so the `server` containers have no healthcheck of their own; readiness is the Kubernetes probe's job there. The single-host `docker-compose.yml` is unchanged. Both replicas share the volume `tmp` for `/tmp`, each with its own files, so it can take twice as much. The MinIO root login doubles as the S3 key here; use a dedicated key outside a trial.

## Kubernetes

```sh
kubectl create secret generic mitoshi-env \
  --from-literal=MITOSHI_WEBHOOK_SECRET="$(...)" --from-literal=MITOSHI_CLIENT_SECRET="$(...)" \
  --from-literal=MITOSHI_SESSION_KEY="$(openssl rand -hex 32)" --from-literal=PGPASSWORD="$(...)"
kubectl create secret generic mitoshi-github-app --from-file=private-key.pem=./app-key.pem
helm install mitoshi deploy/helm/mitoshi -f my-values.yaml
```

### Several replicas

One value of the chart makes replicas work as one server:

```yaml
replicaCount: 2
ha:
  enabled: true                      # sets platform.mode ha, leader election and the bus
config:
  store: postgres://…                # required: the replicas share this database
podDisruptionBudget:
  enabled: true
```

Outside Kubernetes set `platform.mode: ha` and `platform.bus.enabled: true` yourself and put a load balancer in front. It needs no sticky sessions, and it must not buffer `/api/stream`.

What the replicas share, and how fast:

| What | How | Delay |
| --- | --- | --- |
| Sign-ins, sessions, API tokens | Postgres; a sign-in can begin on one replica and end on another | none |
| A revoked session, a sign-out at the provider | Postgres, and a hint on the bus | at once; 5 seconds when the hint is lost |
| A permission that GitHub took back | The webhook `member`, `membership` or `repository` on any replica empties the cache of all | at once; 60 seconds without the webhook or the hint |
| A live stream that was open when its session ended | Each stream asks again | 15 seconds at most |
| Settings and bindings | Versioned in Postgres, and a hint on the bus | at once; 30 seconds when the hint is lost |
| Runs | One replica polls GitHub and writes them; the others read them | under a second |
| A webhook | The first replica that gets a delivery claims its id in Postgres; the same delivery is `duplicate` everywhere else | none |
| Live events | Each replica tells its own readers, after a hint on the bus | under a second |

When the leader stops or dies, Postgres frees its role and another replica takes it at its next try, `platform.leader.retry_s` (5 seconds) at most. A leader that only lost its database connection notices within the same time, so for that moment two can poll; every write is guarded by the time of GitHub, so a run never goes back.

`TestTwoReplicas` (`internal/server/replicas_test.go`) starts two server processes on one Postgres and proves each row above, kills the leader, brings a new replica, cuts the database connection of the leader and stops one in order; at the end every row of the audit log is in the other system and each chain verifies.

Not shared: samples that a job pushes to `/api/ingest` appear live only for the people on the replica that took them; the others see them when the job ends and its file is on GitHub. The rate limits of webhooks, sign-in and ingestion count per replica.

### Migrations job and replicas

Set `migrations.mode: verify` and `migrations.job.enabled: true` to run `mitoshi migrate` as a `pre-install,pre-upgrade` Helm hook Job before each rollout. Create the Secret named by `migrations.job.secretName` first, with the schema-owner DSN under `migrations.job.secretKey` (passed as `MITOSHI_STORE`); the pods keep the runtime login role and never run DDL. The chart refuses `migrations.job.enabled` with any mode but `verify`. The Job pod carries its own labels, so the server `NetworkPolicy` does not apply to it: allow its egress to Postgres in your cluster policy if you run a default-deny.

The template refuses `replicaCount` above 1 without `ha.enabled: true`, a `postgres://` `config.store`, and a `config.extra` that leaves `platform.mode` alone. With several replicas the chart adds topology spread constraints (`topologySpread`, per node and zone), preferred pod anti-affinity (`antiAffinity: soft|hard|none`, skipped when you set `affinity`) and, when `podDisruptionBudget.enabled`, a PodDisruptionBudget (`maxUnavailable: 1` is a valid setting).

### Shutdown, autoscaling and egress

On SIGTERM the server says no on `/readyz` and still answers for 3 seconds, so that a load balancer sends the next request elsewhere. Then it stops accepting, ends the live streams (a page opens its stream again at another replica) and what only reads, and gives a change that has begun up to 10 seconds to finish. So it stops within 13 seconds, and every deployment has to wait longer than that before it kills the process: Compose has `stop_grace_period: 30s`, the systemd unit `TimeoutStopSec=20s`. In the chart a `preStop` sleep of `preStop.sleepSeconds` (default 10, the native `sleep` action, Kubernetes 1.30 or newer; the image has no shell) lets the endpoint leave the Service before SIGTERM, and `terminationGracePeriodSeconds` (default 30) covers that sleep, the 13 seconds and a margin; the template fails below `preStop.sleepSeconds + 15`. Set `preStop.sleepSeconds: 0` to render no hook.

`autoscaling.enabled: true` renders an `autoscaling/v2` HorizontalPodAutoscaler on CPU and memory utilization (`targetCPUUtilizationPercentage`, `targetMemoryUtilizationPercentage`; 0 drops a metric; `behavior` is passed through) and removes `spec.replicas` from the Deployment so Helm does not fight the autoscaler. It is off by default and follows the same guard as `replicaCount`: a `minReplicas` or `maxReplicas` above 1 needs `ha.enabled` and a Postgres store. Spread, anti-affinity and the PodDisruptionBudget use the larger of the two bounds. Both metrics are utilization of the pod `resources.requests`, so keep the requests set.

With `networkPolicy.enabled`, three optional egress rules open only what a feature needs, each off by default and each refused when enabled without peers: `networkPolicy.s3` for the `platform.blobs` endpoint, `networkPolicy.ai` for the `ai.providers` hosts and `networkPolicy.audit` for the systems that take the [audit stream](GOVERNANCE.md#audit-stream) (port 6514 by default). They take `peers` (NetworkPolicyPeer objects: an `ipBlock` for a cloud endpoint, a `podSelector` or `namespaceSelector` for MinIO or a model server in the cluster) and `ports` (default 443). A NetworkPolicy matches addresses, not host names, so keep `ai.egress.allowed_hosts` as the server-side allow-list and list the provider address ranges here. Postgres has its own rule (`networkPolicy.postgres`). Every key is checked by `values.schema.json`, so a misspelled key fails `helm lint` and `helm template`.

### Memory and scratch space

The pod may use 512Mi (`resources.limits.memory`), and `goMemLimit` sets `GOMEMLIMIT` for the server to 384MiB, three quarters of it. Change both together: with a runtime limit close to the limit of the pod or above it, Kubernetes can kill the server while it reads several large test reports.

`/tmp` of the pod is a volume on the disk of the node, capped by `tmp.sizeLimit` (16Gi). The server unpacks the archives of [end-to-end reports](guide/27-end-to-end-tests.md) there while it reads them, and keeps up to 256 MB of opened screenshots and videos. With github.com it takes 12Gi at most: eight archives being read, three being opened for a screenshot or video and one kept, each of 1Gi. Kubernetes evicts a pod that goes over the limit, so keep `tmp.sizeLimit` above that.

### Scraping /metrics

In team mode `GET /metrics` answers only to an API token with the scope `metrics` and no repository limits, or to an admin session (`internal/server/ops.go`); anything else gets `401` and an `authz.metrics` audit entry. A token with the scope `ingest` is accepted too, for servers that were set up before `metrics` existed, but it can also write samples: prefer `metrics`.

Give the monitoring system an account of its own in **Settings, Access, Service accounts**: name `monitoring`, role `viewer`, and a token with the scope `metrics` ([AUTH.md](AUTH.md#service-accounts)). The secret is shown once. It ends after 90 days unless you choose another time, so put the date in the calendar of your team. Keep it in a Secret and reference it from the scrape config:

```yaml
scrape_configs:
  - job_name: mitoshi
    scheme: https
    metrics_path: /metrics
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/secrets/mitoshi-metrics-token
    static_configs:
      - targets: ["mitoshi.example.org"]
```

With the Prometheus Operator the chart can render a `ServiceMonitor`, off by default. Create the Secret first, then enable it:

```sh
kubectl create secret generic mitoshi-metrics --from-literal=token="$METRICS_TOKEN"
helm upgrade mitoshi deploy/helm/mitoshi -f my-values.yaml \
  --set metrics.serviceMonitor.enabled=true
```

`metrics.serviceMonitor.tokenSecret.name` and `.key` name the Secret (default `mitoshi-metrics`, key `token`); `interval`, `scrapeTimeout`, `labels` (for a Prometheus that selects monitors by label) and `namespace` are values too. Local mode serves `/metrics` open on loopback only.

### Chart and blueprint checks

Last run on the branch that added the migrations job, with `docker run --rm alpine/helm` (no Helm install needed): `helm lint` passes for the default values and for an HA values file (replicas 3, `ha.*`, verify mode with the Job); `helm template` of both renders valid objects (`kubeconform -strict`: 10 resources, 0 invalid); the guards fail with their messages for `replicaCount=2` in single mode, for `platform.mode: single` in `config.extra` with two replicas, for HA on a non-Postgres store and for the Job outside `verify`. `render.yaml` validates against Render's published JSON schema (`https://render.com/schema/render.yaml.json`, `check-jsonschema`); it has still not been deployed. The shutdown, autoscaling and egress change was checked the same way for the default, HA and HPA values (`helm lint`, `helm template`, the guard failures for autoscaling above 1 without `ha.enabled`, an enabled egress rule without peers, a short grace period and a misspelled key) and with `docker compose config` for both compose files; nothing was installed or started. Repeat these locally before changing the chart; CI workflows stay manual.

The chart references secrets by name only; it never renders a value. The pod runs as non-root with a read-only root filesystem, all capabilities dropped and the `RuntimeDefault` seccomp profile. The `NetworkPolicy` (on by default) allows ingress on 7788, DNS, Postgres and HTTPS to GitHub; set `networkPolicy.githubCIDRs` to the ranges from `https://api.github.com/meta` for a tight allow-list, otherwise it allows 443 to any public address. The Ingress is off by default; enable it and set `ingress.host`, `ingress.className` and a TLS secret.

## Render

The blueprint `render.yaml` at the repository root builds `deploy/Dockerfile` and creates a Postgres database. It sets the secrets as environment variable names only: fill `MITOSHI_WEBHOOK_SECRET` and `MITOSHI_CLIENT_SECRET` in the dashboard; `MITOSHI_SESSION_KEY` is generated and `PGPASSWORD` comes from the database.

1. Create the blueprint from the "Deploy to Render" button of the README.
2. In the service, add two Secret Files: `config.json` (the config of `deploy/config/server.example.json` with your `public_url`, App ids and the internal database host Render shows, `sslmode=require`) and `github-app.pem`. Set `private_key_file` to `/etc/secrets/github-app.pem`.
3. Redeploy, then register the GitHub App with the service URL as `public_url`.

The blueprint is written to Render's documented format and has not been deployed by the maintainers yet.

## Registering the GitHub App

`deploy/github-app/manifest.json` is the App manifest. Its permissions are read-only; any feature that writes to GitHub (a check run with the sampler series, a pull request comment) is a separate opt-in permission that is off in the manifest. The portal actions (rerun, cancel, dispatch, approve, merge) are one of them: leave `github.actions.write` false unless you also grant the permissions below. Review the manifest's permission list before you submit it.

It is the same App that the first-run page creates. It reads Actions, Checks, Contents, Members, Metadata and Pull requests, and it subscribes to `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` and `membership`. [The rights of the App](guide/06-team-server.md#the-rights-of-the-app) says what each right is for and what stops working without it. An App that was registered earlier keeps its old list: add what is missing at GitHub, in the settings of the App under **Permissions & events**.

1. Replace the placeholder URLs in a copy of the manifest with your `public_url`.
2. Open `https://github.com/settings/apps/new?state=<random>` (or the organization equivalent) and submit the manifest, or paste its fields in the form.
3. Generate a private key, store it as the secret `github-app.pem` above, and set `app_id` and `client_id` in the config.
4. Set the webhook URL to `<public_url>/api/webhook` and a long random webhook secret; export it as the variable named in `webhook_secret_env`. The manifest brings the events with it. In a form that you fill by hand, tick the rights above and subscribe the App to `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` and `membership`. The first six move the open pages and are the primary source of run state: a repository with a delivery in the last 15 minutes is no longer polled, only reconciled every 10 minutes. The last three end the access of a person who lost it at once. Without events the server polls with ETag and backs off while idle. **Integrations** shows per repository whether it is fed by webhook or polling, the last delivery and the billed calls, free conditional reads and store hits per hour.
5. Install the App on the organization and note the installation id (`installation_id`).

### Opt-in: write actions from the portal

Set `github.actions.write` to `true` in the server config and extend the App permissions in a copy of the manifest, never in `deploy/github-app/manifest.json`:

```json
"default_permissions": {
  "actions": "write",
  "checks": "read",
  "contents": "write",
  "members": "read",
  "metadata": "read",
  "pull_requests": "write"
}
```

Install the App on selected repositories only, never on all repositories of the organization. `contents: write` lets the App token push to any repository it is installed on, so the blast radius of a leaked or abused installation token is every installed repository, even though the portal never calls a contents endpoint. Because the portal acts with the signed-in person's own token, GitHub also limits each action to what that person may do. Approving is a separate switch (`github.actions.approve`, off by default) because an approval can satisfy branch protection.

`actions: write` is for rerun, cancel and dispatch; `pull_requests: write` and `contents: write` are for approving and merging. The organization owner approves the new permissions on the installation. Without them GitHub answers 403 and the portal says which permission is missing. Only `maintainer` and `admin` roles (action `act_github`) can use the buttons, and each use is audited.

## Own GitHub App for a local `serve`

`serve` can use a dedicated GitHub App instead of your personal `gh` token, so its quota is its own and is not shared with every other `gh` or agent call you make.

```sh
mitoshi app create [--org my-org] [--web-url https://github.example.com] [--no-open]
```

`--org` creates the App under an organization, `--web-url` points at a GitHub Enterprise Server, and `--no-open` prints the URL instead of opening the browser.

1. The command listens on `127.0.0.1` on a random port and opens your browser on a page that says what the App asks for: Actions, Checks, Contents, Metadata and Pull requests, all of them read only, and no webhook. [The rights of the App](guide/06-team-server.md#the-rights-of-the-app) says what stops working without one of them. **Continue to GitHub** sends the App manifest there. Use `--no-open` to print the URL instead.
2. You approve the App on GitHub. GitHub redirects to the local callback with a one-time code; the command checks the state value, exchanges the code and stores the App id and private key under `$XDG_STATE_HOME/mitoshi` (default `~/.local/state/mitoshi`) as `app.json` and `app.pem`, both mode 0600. The key is never printed or logged, and `serve` refuses a key file readable by group or others.
3. Install the App on each organization or account you follow (the command prints the install link). The command times out after 10 minutes; `--force` replaces a stored App.

An App that you created before it asked for Contents draws pipelines without lines between the jobs. Add **Contents**, read only, at GitHub, in the settings of the App under **Permissions & events**, and accept it where the App is installed.

From then on `mitoshi serve` mints an installation token per owner, caches it until 5 minutes before it expires and uses it for every repository of an owner where the App is installed. Owners without the App keep using your `gh` token, so both can coexist. With only the App stored and no `gh` token, `serve --repo` still works for installed owners. **Integrations** (`/api/integrations`) lists, for each repository, the identity in use (`app` or `token`) and its remaining quota. GitHub GraphQL calls and `/user` lookups still use the `gh` token.

The team server keeps using `github.app_id`, `private_key_file` and `installation_id` from its config; its repositories report the `app` identity in the same view.

## Webhooks for a local `serve`

A local `serve` has no public URL, so GitHub cannot call it. Without a webhook it polls (fast only while a run is in progress, backing off while idle, paused near the rate limit). To get push-first behaviour, forward deliveries from GitHub with the GitHub CLI extension:

```sh
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo owner/name
gh webhook forward --repo=owner/name --events=workflow_run,workflow_job,check_run,pull_request,pull_request_review,push \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

Set the variable before `mitoshi serve` (at least 16 bytes) or the endpoint answers `404`. Deliveries are signed with that secret and verified like a team server's. A smee-style relay that forwards the raw body and the `X-Hub-Signature-256`, `X-GitHub-Event` and `X-GitHub-Delivery` headers works the same way. The forward runs only while the command runs; when it stops, the repository returns to polling after 15 minutes. A `serve` that reads on demand takes the deliveries too: the open pages of runs and pull requests go on by themselves, without a request to GitHub for what a delivery says.

## GitHub Enterprise Server

- Set `github.api_url` to `https://<ghes-host>/api/v3`. For an enterprise on GHE.com it is `https://api.<name>.ghe.com`.
- Leave `oidc.issuer` out. The server then takes the one that signs the tokens of jobs on that GitHub: `https://<ghes-host>/_services/token`, or `https://token.actions.<name>.ghe.com`. It refuses to start with the issuer of github.com beside another GitHub, because a job of anybody on github.com could then send measurements for a repository of the same name. Keep `oidc.audience` equal to the `audience` input of the sampler action (default `mitoshi`).
- Register the App on the GHES instance, not on github.com. The server needs egress to the GHES host instead of `api.github.com`: change `networkPolicy.githubCIDRs` accordingly.
- A GHES version older than the one that introduced OIDC for Actions cannot use the OIDC sample relay; use the `checkrun` relay.
- An Enterprise Server counts no requests until its administrator sets a limit. The dashboard then says **No limit** where it shows a number with github.com, and `github.budget_percent` has no effect. `mitoshi serve` still reads the repositories that it found slowly enough for `--api-budget`.
- The commands `serve`, `watch`, `tui`, `analyze`, `mcp` and `doctor` take the same address with `--api-url`. In a job they know it by themselves. They ask the `gh` CLI for the token of that GitHub and of no other, so sign in there once: `gh auth login --hostname <ghes-host>`.
- People and organizations have their initials in place of a picture. Mitoshi asks github.com for pictures only when it works with github.com, so no name leaves your network.
- Version 3.19, the oldest that GitHub supports, has all that Mitoshi asks for, with one exception: it does not say how much a repository may keep in caches. The page **Caches** then counts with 10 GB and calls it the usual limit. This was compared on 2026-12-23 with the description that GitHub publishes of the REST and GraphQL API of that version, not with a running server.

### What your workflows need there

The examples in these guides are written for github.com. On an Enterprise Server some of the things that they name are missing or older:

| In a workflow | On an Enterprise Server |
| --- | --- |
| `runs-on: ubuntu-latest` | GitHub runs no machines for it. Write the label of your own runners |
| `versatile-sh/mitoshi/action` | The server has to hold this repository, and `actions/cache`, `actions/setup-go` and `actions/upload-artifact` at the commits that `action/action.yml` names. The runner fetches all of them before the first step of a job, also the ones that the job does not use, and the job stops when one is missing. Without GitHub Connect copy them with [`actions-sync`](https://github.com/actions/actions-sync), or [do without the action](guide/04-sampler-action.md#without-the-action) |
| The relay `none` of the action | It hands the measurements over in an artifact, and the version of `actions/upload-artifact` in the action does not work there. The upload fails, the job goes on, and Mitoshi shows no measurements. Use the relay `otlp` or `checkrun`: with them the measurements arrive while the job runs, without an artifact |
| `version` of the action | The program comes from github.com. Without a way there put it into the image of your runners and leave `version` out: then nothing is downloaded |
| `setup-go: "true"`, `actions/setup-go` and `go install` | Go comes from the tool cache of the runner, else from github.com or go.dev, and the modules come from `GOPROXY` |
| `job.check_run_id` | Empty with an older server or runner. The sampler then looks for its job by the name of the runner, which needs `actions: read` under `permissions` |
| `actions/upload-artifact@v4` | Write `actions/upload-artifact@v3.2.2`. Mitoshi reads the test reports of both |
| `actions/download-artifact@v4` | Write `actions/download-artifact@v3` |

`actions/checkout` comes with the server.

## Without internet access

Mitoshi runs in a network that is closed to the internet. It asks nobody for a license or for a newer version, it reports nothing about its use, and the dashboard brings its scripts, styles and fonts with it. `TestAServerInAClosedNetworkAsksOnlyWhomItsConfigurationNames` (`internal/server/closed_network_test.go`) proves it: a server behind a proxy that notes every host gets a sign-in, a webhook, measurements of a job and a request for every page, and it asks only the GitHub, the sign-in provider and the audit stream of its configuration.

What the server has to reach:

| Address | When |
| --- | --- |
| The host of `github.api_url` | Always |
| With github.com also `github.com` | Sign-in with GitHub |
| With github.com also `token.actions.githubusercontent.com` | The keys of the tokens with which jobs send their measurements (relay `otlp`) |
| With github.com also `*.blob.core.windows.net` and `*.actions.githubusercontent.com` | Logs, reports and artifacts: GitHub answers with an address there. An Enterprise Server can answer with an address of the storage that its administrator gave to Actions |
| Your Postgres | With a `postgres://` store |
| The issuer of a sign-in provider and the addresses that it names | Sign-in with that provider |
| What you set up in `audit.streams`, `platform.blobs.s3` and `ai.providers`, and the channels and exports of `mitoshi.yaml` | Only what you set up |

### What to carry over

| For | Carry over | Proof on the other side |
| --- | --- | --- |
| The server | The image, by its digest. With the backup job also the official image `postgres` | Your registry shows the digest that you verified |
| The installation | The tag as one file of Git. It holds the chart, the Compose files, the action and these pages in `docs/` | The commit is the one that you reviewed |
| Runners, and people who use the commands | The archive of the program, `checksums.txt`, `mitoshi_<version>_provenance.sigstore.json` and `trusted_root.jsonl`. For the check also the `gh` CLI | `gh attestation verify` and `sha256sum` |
| Workflows with the action, on an Enterprise Server | The repositories that [your workflows need](#what-your-workflows-need-there) | A workflow names a commit, and the commit names the content |

On a machine with internet access [verify the release](VERIFY.md) and stay in the folder that this page makes. It holds the files of the release. Add the other three:

```bash
git -C .. bundle create "$PWD/mitoshi.bundle" "$tag"
gh attestation trusted-root > trusted_root.jsonl
skopeo copy --all --preserve-digests "docker://$subject" dir:image
printf '%s\n' "$commit" "$digest"
```

Carry the folder over. Write the commit and the digest down and take them there on another way. In the closed network, in the same folder:

```bash
VERSION=1.2.3
git clone --branch "v$VERSION" mitoshi.bundle mitoshi
commit=$(git -C mitoshi rev-parse HEAD)
gh attestation verify checksums.txt --hostname github.com -R versatile-sh/mitoshi \
  --signer-workflow versatile-sh/mitoshi/.github/workflows/release.yml \
  --source-ref "refs/tags/v$VERSION" --source-digest "$commit" \
  --bundle "mitoshi_${VERSION}_provenance.sigstore.json" --custom-trusted-root trusted_root.jsonl
sha256sum --check --strict checksums.txt
skopeo copy --all --preserve-digests dir:image "docker://registry.example.com/mitoshi:$VERSION"
printf '%s\n' "$commit" "$(skopeo inspect --format '{{.Digest}}' "docker://registry.example.com/mitoshi:$VERSION")"
```

The last command prints both again, and they have to be the ones that you wrote down. `trusted_root.jsonl` holds the public keys behind the signatures. Fetch it again with each release, because these keys change; a key that was withdrawn later is not noticed without internet access. GitHub explains [this check](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/verify-attestations-offline).

### Images from your own registry

The pod runs exactly the image that you verified when the values name its digest. The chart is in `deploy/helm/mitoshi` of the tag and needs no other chart.

```yaml
image:
  repository: registry.example.com/mitoshi
  digest: "sha256:<the digest that you verified>"
imagePullSecrets:
  - name: registry-example
backup:
  image:
    repository: registry.example.com/postgres
```

The official `postgres` image of the backup job is the only other image of the chart. Compose reads its images from `.env`: `MITOSHI_IMAGE` and `MITOSHI_POSTGRES_IMAGE`, and for the high availability example `MITOSHI_MINIO_IMAGE`, `MITOSHI_MINIO_CLIENT_IMAGE` and `MITOSHI_NGINX_IMAGE`.

### Certificates of your own authority

The server trusts the authorities of the image, or of the host when it runs without one. Many companies sign the certificates of their GitHub, their sign-in provider or their proxy themselves. Give the server that authority too, next to the others:

```sh
kubectl create configmap company-ca --from-file=ca.crt=./company-ca.pem
helm upgrade mitoshi deploy/helm/mitoshi -f my-values.yaml --set trustedCA.configMap=company-ca
```

The server and the migrations job use it for every connection. The backup job finds the file at `/etc/mitoshi-ca/ca.crt`: name it as `sslrootcert` in the DSN of the backup. Without Kubernetes set `SSL_CERT_FILE` to the file. Restart the server after a change. A stream of the audit log can have an authority of its own ([Audit stream](GOVERNANCE.md#audit-stream)).

### Through a proxy

The server takes `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` from its environment (`extraEnv` in the chart), for every connection except Postgres and syslog. Write the hosts of your own network into `NO_PROXY`. A proxy that opens TLS needs its authority in the list above.

The chart lets the server out to public addresses on port 443 only. A proxy, and whatever has a private address, needs a rule: `networkPolicy.githubCIDRs` for the GitHub, `s3`, `ai` and `audit` beside it for those systems, and `networkPolicy.extraEgress` for the rest.

### Runners without internet access

Put the program `mitoshi` into the image of your runners and call it in the workflow, without the action: see [Without the action](guide/04-sampler-action.md#without-the-action). The action downloads nothing either when it finds `mitoshi` on the `PATH` and has no `version`.

### Check it

```sh
kubectl exec deploy/mitoshi-mitoshi -- /mitoshi auth check --config /etc/mitoshi/config.json
```

It opens the address of every sign-in provider and the keys of the tokens of jobs from where the server runs, and says what to fix.

### Prove that it asks nobody else

1. Let the server go out through a proxy that notes every host, use the dashboard for a day, and compare the list with [what the server has to reach](#without-internet-access). Postgres and a syslog stream do not take the proxy; both stand in your configuration.
2. Close every other way out, with `networkPolicy` of the chart or with your firewall. Everything has to go on as before.
3. Look at the policy that comes with every page. It lets the browser load scripts, fonts and data from this server only, and pictures from github.com only when Mitoshi works with github.com:

```sh
curl -sI https://mitoshi.example.com/ | grep -i content-security-policy
```

4. Run the test that is named above, in the source of your version. It needs Go and an empty Postgres:

```sh
MITOSHI_TEST_POSTGRES_DSN="$DSN" go test -count=1 -run TestAServerInAClosedNetworkAsksOnlyWhomItsConfigurationNames ./internal/server
```

### Addresses that stay unused

The program and its pages hold these addresses of the internet. In a closed network with a GitHub of your own nobody asks them, unless you set up what the second column names. `TestEveryOutsideAddressIsInTheGuide` (`internal/repohygiene/outside_test.go`) keeps the list complete.

| Address | Who would ask it, and when |
| --- | --- |
| `api.github.com` | The server and the commands, without another address of the API |
| `github.com` | The server for the sign-in with GitHub and the browser for pictures, both only when Mitoshi works with github.com. A person who follows a link to these pages |
| `token.actions.githubusercontent.com` | The server for the keys of the tokens of jobs, when it works with github.com |
| `avatars.githubusercontent.com` | The browser for pictures, when Mitoshi works with github.com |
| `login.microsoftonline.com`, `accounts.google.com`, `oauth.id.jumpcloud.com`, `gitlab.com`, `cognito-idp.<region>.amazonaws.com` | The server and the browser, with a sign-in provider of that kind |
| `api.anthropic.com` | The server, with a provider of the kind `anthropic` in `ai.providers` |
| `events.pagerduty.com`, `api.opsgenie.com` | The server, with a channel of that kind |
| `s3.<region>.amazonaws.com`, `sts.<region>.amazonaws.com` | The server, with `platform.blobs.s3` and without another address there. The second gives it access when it runs with a role of AWS |
| `169.254.169.254` | The server, with `platform.blobs.s3` and without a key of its own. This address is inside a cloud machine and gives it the access; it is not on the internet |
| `docs.github.com`, `cli.github.com`, `docs.slack.dev`, `www.githubstatus.com`, `dequeuniversity.com` | A person who follows a link or a hint |
| `mitoshi.versatile.sh`, `raw.githubusercontent.com` | A person or an AI agent who runs the installation command of the setup guide |
| `adaptivecards.io`, `schemas.openid.net`, `www.w3.org` | Nobody. They are names of formats that look like addresses |

The images of the chart and of Compose come from `ghcr.io` and Docker Hub until you [name your own registry](#images-from-your-own-registry).

### What is different there

| Part | In a closed network |
| --- | --- |
| Pictures | People and organizations have their initials |
| These pages | The guides are inside the dashboard: open the account at the foot of the menu and choose **Documentation**. Links to the other pages lead to github.com; read those in the folder `docs/` that you carried over |
| Installation on a person's machine | The command and the prompt for an AI agent in the setup guide fetch from the internet. Give people the archive that you carried over |
| Assistant | It says that it is not set up until `ai.providers` names a model server. One inside your network is enough ([AI assistant](guide/18-ai-assistant.md)) |
| Messages | There are none until you set up a destination. When its address cannot be reached, the page **Alerting** says under **Lately** for each message that it failed, and why |
| Measurements of jobs | When the server cannot read the keys of your GitHub it answers 503, the sampler sends the same measurements again, and the audit log says that the keys could not be read |

## TLS

Either terminate TLS in front (Ingress, Caddy, nginx) and list the proxy in `trusted_proxies`, or set `tls_cert` and `tls_key`. Sessions and the sampler's bearer tokens must never cross plain HTTP. Webhooks require HTTPS on GitHub's side when the host is public.

## Backup and restore

This is the runbook. The data is derived from GitHub, so a total loss costs history, trends, the audit trail, access bindings, settings, the dashboards people made and quarantine decisions, not source code or CI logs. The audit trail and the access state exist nowhere else, which is why they are backed up like a database of record.

### What to back up

| What | Where it lives | How |
| --- | --- | --- |
| Database, including `audit` and its anchor `audit_head`, runs, settings and bindings (`settings_versions`), the dashboards that everybody sees (`shared_dashboards`) and those of each person (`user_preferences`), quarantine, sessions, migrations list | Postgres | `mitoshi backup` (below), or your provider's point-in-time recovery |
| Blobs: stored job logs | `platform.blobs.file.dir`, or the S3 bucket | `mitoshi backup` copies a `file` directory; protect an S3 bucket with versioning and cross-region replication, and restore it from there |
| Server config (`config.json` or the Helm `values.yaml`) | Your repository, ConfigMap or secret store | Keep it in version control; it holds names of secrets, never values |
| Secrets | Your secret store | Never in a backup directory: the session key, `platform.session_key_previous_env`, the GitHub App private key, the App webhook and client secrets, the S3 keys and the AI provider keys |

The session key (`session_key_env`) seals the GitHub token of each session and of each personal API token, the in-flight sign-in state and device-flow codes (AES-256-GCM, key derived with HKDF; see [AUTH.md](AUTH.md)), and it signs the session cookie. Losing it ends every session and every personal API token: people sign in again and make their tokens again, and the CLI needs `mitoshi login` again. Nothing else is encrypted with it, so runs, audit rows and settings stay readable. If you restore with a new session key, expect that; with the old key as `session_key_previous_env` the sealed rows stay readable. The GitHub App private key and the secrets can be regenerated in the App settings, at the cost of re-registering the key and webhook secret.

### Roles

`pg_dump` and `pg_restore` run as roles of their own, not as the application role. Every table forces row-level security, so a role without `BYPASSRLS` gets "query would be affected by row-level security policy" from `pg_dump`, and `mitoshi backup` says so.

```sql
CREATE ROLE mitoshi_backup LOGIN BYPASSRLS PASSWORD '<from your secret store>';
GRANT pg_read_all_data TO mitoshi_backup;
```

Restore runs `pg_restore` as a superuser or the provider's admin role (it needs `BYPASSRLS`, `CREATEROLE` and the right to change object owners; the drill below proves your role has them), then applies migrations and verifies the audit chain as the schema owner. The client tools (`pg_dump`, `pg_restore`) must be in `PATH` and at least the server's major version. The runtime image is distroless and carries none, so run the commands from a job or host that has them; the Helm CronJob below uses the `postgres` image instead.

### Take a backup

```sh
mitoshi backup --config server.json --out /backups/mitoshi-$(date -u +%Y%m%dT%H%M%SZ)
```

Or without a config: `MITOSHI_STORE=postgres://mitoshi_backup:...@db/mitoshi?sslmode=verify-full mitoshi backup --out DIR --blobs /var/lib/mitoshi/blobs`. With `--config` the store is the config's `store`, so point it at a dump role in a copy of the config or pass `--store` instead.

The directory holds `db.dump` (custom format, one consistent snapshot of every table, so `audit` and `audit_head` always agree), `blobs/` (a copy of the file blob directory, taken after the dump so every object the dump references exists; objects written in between are orphans that the sweeper removes after 24 hours) and `manifest.json` (format, time, binary version, the schema versions in the dump, the SHA-256 of the dump). The command writes the manifest last and refuses a directory that already has one. Dumps are `0600`; encrypt the directory at rest and copy it off the host.

### Schedule, RPO and RTO

- **Schedule.** Daily at least; hourly if losing a day of audit rows is not acceptable. Keep the daily ones for the retention of your audit policy and at least one copy outside the failure domain (another account, region or provider).
- **RPO** is the interval between backups. For minutes instead of hours use WAL archiving or your provider's point-in-time recovery for the database and keep `mitoshi backup` for the manifest-checked, restore-tested copy. A restore returns the audit chain to the state of the backup: rows written after it are gone, and the anchor in `audit_head` rolls back with them. Each chain then says that it was restored, but which rows are gone only a copy outside the database can tell: an [audit stream](GOVERNANCE.md#audit-stream), or at least each tenant's chain head (the `head` field of `GET /api/admin/audit/verify`), recorded on a schedule. The restore prints the head that the backup held; compare it with yours.
- **RTO** is the time to provision a database, `pg_restore`, apply migrations, verify the chain and copy the blobs. It grows with the dump and the blob volume: measure it in the drill and write the number down. An empty database restores in a few seconds; do not extrapolate.
- **Retention.** The server prunes samples and analyses by `retention_days`; a backup holds what existed at its time, so an old backup can still hold rows retention has since removed. Delete backups on a schedule that matches your policy.

On Kubernetes the chart can render a CronJob that writes a dump to a volume. It is off by default (`backup.enabled: false`) and covers the database only:

```sh
kubectl create secret generic mitoshi-backup --from-literal=MITOSHI_BACKUP_STORE='postgres://mitoshi_backup:...@db/mitoshi?sslmode=verify-full'
helm upgrade --install mitoshi ./deploy/helm/mitoshi -f my-values.yaml \
  --set backup.enabled=true --set backup.persistence.existingClaim=mitoshi-backups
```

It runs `pg_dump` in the `postgres` image, checks the file with `pg_restore --list`, renames it into place and deletes dumps older than `backup.keepDays`. The dump lands on the claim: put the claim on storage that survives the cluster or copy it off, and add the blobs and the manifest through `mitoshi backup` from a job that has the client tools. Restore a dump of the CronJob with `mitoshi restore --from <the file>`, as described below.

### Restore

1. **Stop the writers.** Scale the server to zero (`kubectl scale deployment/mitoshi --replicas=0`) or stop the service. A restore is into an empty database; to replace a live one, restore next to it and switch the DSN.
2. **Create the database.** `CREATE DATABASE mitoshi_restored OWNER mitoshi_owner;` The owner role and `mitoshi_app` already exist when the cluster is the same; on a new cluster create `mitoshi_owner` as in [Postgres](#postgres) (`mitoshi_app` is created for you if it is missing).
3. **Restore.**

```sh
MITOSHI_RESTORE_ADMIN_STORE='postgres://admin:...@db/mitoshi_restored?sslmode=verify-full' \
MITOSHI_STORE='postgres://mitoshi_owner:...@db/mitoshi_restored?sslmode=verify-full' \
  mitoshi restore --from /backups/mitoshi-20261219T021700Z --blobs /var/lib/mitoshi/blobs
```

`restore` says first what it will do: which database goes back to which time, whether that deletes what is there, and what happens to the sessions and the API tokens. No flag leaves that text out, and when it cannot be written nothing is changed. Then it checks the dump against the manifest checksum, reads the schema versions recorded in the dump and refuses a dump that holds a migration this binary does not know (a newer release wrote it: run the same or a newer release). It restores in one transaction (any error leaves the target empty), applies the migrations this binary carries that the dump lacks, [ends the access that must not come back](#what-comes-back-with-a-backup), counts rows, walks every audit chain against its anchored head and copies the blobs. It exits non-zero on any failure, including a broken chain or a chain it cannot see in full. When that happens after the data came back, it says that no server may start on this database, and `mitoshi restore --in-place` takes up the work when the cause is gone. At the end it prints the schema, the migrations it applied, the row counts, the length of each audit chain with its head in the backup and its head now, the blob count, and what is left for you to do. `--clean` drops existing objects first instead of refusing a non-empty database. `--from` also takes one dump alone, such as that of the CronJob; there is no manifest beside it, so its checksum is not compared.
4. **Point the server at it.** Same secrets (the session key above all), same config, `store` pointing at the restored database. Start one replica and check `GET /readyz`, then `GET /api/admin/audit/verify` as an admin: `"ok": true` for every tenant.
5. **Do the steps that the command printed** before you let people in. The first is to compare the head of each chain in the backup with the one you recorded outside the database. Note the gap between the backup and the incident. Runs that finished in the gap return when GitHub resends or the poller catches up within GitHub's own retention; replay missed webhook deliveries from the App's "Recent deliveries" page.
6. **Scale back up** and record the incident, the backup used and the measured time.

### What comes back with a backup

A backup holds the access of its time, so who lost it since would have it again. `restore` ends what it can end without knowing more, and prints the rest as steps for you. If the database that you replace still answers, restore into a fresh one instead of using `--clean`, and keep the old one until the steps are done: its audit log says what was taken away since.

| What | After a restore |
| --- | --- |
| Sessions, sign-ins in progress, connected agents | Ended, so everybody signs in once more. `--keep-sessions` keeps the sessions: only for a move that was planned, with the server stopped before the backup |
| API tokens | They work again, also one that was revoked after the backup. The command names each of them with its owner. Revoke one in the page Access, or all of them with `--revoke-tokens`. Which ones were revoked since is in the copy of the audit log outside the database, as `token.revoke` |
| People of the directory (SCIM) | As they were, also somebody who was disabled since. The identity provider refuses their sign-in, but their API tokens work again, so look at the owners that the command names. A full synchronization at the provider ends the tokens of everybody whom it reports as disabled |
| Bindings, linked GitHub accounts, service accounts, settings | As they were. Read the page Access and the settings |
| What was erased since | It is back. Erase it again, from the list of requests that you keep: the audit log never holds the name of somebody who was erased |
| Audit log | The rows since are gone. Each chain gets a row `database.restore` that names the backup and what was ended, and the rows after it have numbers above all earlier ones, so a collector never sees one number for two rows |

### A database that your provider brings back

Point-in-time recovery at a cloud provider runs no command of Mitoshi. Run this one before a server starts on that database; it does the same as above, except for reading a backup:

```sh
MITOSHI_STORE='postgres://mitoshi_owner:...@db/mitoshi_restored?sslmode=verify-full' mitoshi restore --in-place
```

When nobody runs it, the server notices such a database by itself. Every server writes a sign of life into its database once a minute (table `server_beat`), and two cases count as a database that was brought back:

- **A server starts, and none has written for more than ten minutes.**
- **A server goes on running, and the database is older than what this server wrote.** It looks every minute, and every five seconds while the database does not answer. A failover that lost the last writes counts too.

It then ends every session, writes `database.behind` with the time of the last sign of life into every audit chain, and names in its log the API tokens that work again. A server that starts does this before it answers anybody. `mitoshi_database_behind_total` counts it, for an alert.

Do not rely on that alone, because a server cannot know everything:

- It cannot tell a restore from a stop. After more than ten minutes without any server everybody signs in once more, although nothing was restored.
- It does not see a database that went back by less than ten minutes when no server went on running.
- It cannot know which tokens were revoked and who was disabled since. Look at the page Access, or end every token with `mitoshi restore --in-place --revoke-tokens`, which may also run beside a server.
- A `file:` store has no sign of life. Its sessions end with every restart, and its API tokens come back as in the table above.

### Restore drill, every quarter

A backup that was never restored is a hope. Once a quarter, on a schedule someone owns:

1. Pick the newest backup and a random older one; restore each into a scratch database with `mitoshi restore` (the same commands as above, never against production).
2. Confirm the summary: the schema matches the release you run, the row counts are plausible against production, every chain `ok`, and its head in the backup equals the one you recorded for that day.
3. Start a server on the scratch database with a copy of the config, without `audit.streams` and `sinks` so that nothing of the drill reaches other systems, and open the dashboard: a run page, the audit page, Settings, Access bindings.
4. Time the whole drill and compare it with your RTO; record the date, the backup, the time and what broke in your runbook, then drop the scratch database and blob directory.

The repository exercises the same path on every full CI run: `go test ./internal/backup/...` seeds a database (runs, audit entries for two tenants, global and tenant settings, a quarantine entry, a shared dashboard), dumps it as the backup role, restores it into a fresh database, asserts the rows and the audit chains, and checks that a newer schema, a damaged dump, a role without `BYPASSRLS` and a tampered chain are refused. `TestAServerGoesOnWithARestoredDatabase` then runs whole servers: one is backed up and goes on, another starts on the restored database, and sessions, tokens, settings, webhooks and the numbers of the audit log are as this page says. Run it locally with `mise run ci-local -- --only postgres` (it starts the CI Postgres image with Docker; it needs `pg_dump` and `pg_restore` of version 17 or newer in `PATH`, and skips the round trip otherwise).

A `file:` store is a directory: copy it while the process is stopped, or use a filesystem snapshot.

## Upgrades

1. Read the release notes for schema changes.
2. Take a backup (`mitoshi backup`, [Backup and restore](#backup-and-restore)) and keep it until the new version has run clean.
3. Roll out the new image or binary. Migrations are forward-only and run at startup; with several replicas the first one migrates under an advisory lock and the rest wait.
4. Roll back by redeploying the previous version only if the release notes say the migration is backward compatible; otherwise restore the backup into a fresh database with the previous binary.
5. Check `GET /healthz` (liveness, no database) and `GET /readyz` (readiness, pings Postgres within one second) and the audit log for the restart.

Coming from a build of before 23 December 2026 that is served over HTTPS, the session cookie gets a new name, and people stay signed in ([how](AUTH.md#session-lifetime-rotation-and-logout)). While replicas of both versions run side by side, one from before does not know a person who signed in at a new one: the person may be asked to sign in once more, and a sign-in that was under way may have to begin again.
