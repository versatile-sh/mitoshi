# mitoshi Helm chart

Runs the mitoshi team server. The chart creates a Deployment, Service, ConfigMap, a NetworkPolicy and, when enabled, an Ingress, a PodDisruptionBudget and a migrations Job. It creates no Secret and renders no secret value.

There is no published release yet, so build the image from `deploy/Dockerfile`, push it to your registry and set `image.repository` and `image.tag`.

```sh
kubectl create secret generic mitoshi-env \
  --from-literal=MITOSHI_WEBHOOK_SECRET="$WEBHOOK_SECRET" \
  --from-literal=MITOSHI_CLIENT_SECRET="$CLIENT_SECRET" \
  --from-literal=MITOSHI_SESSION_KEY="$(openssl rand -hex 32)" \
  --from-literal=PGPASSWORD="$DB_PASSWORD"
kubectl create secret generic mitoshi-github-app --from-file=private-key.pem=./app-key.pem
helm install mitoshi ./deploy/helm/mitoshi -f my-values.yaml
```

Every value is documented in [values.yaml](values.yaml). The values you must set: `config.publicURL`, `config.store`, `config.repos`, `config.github.appID`, `config.github.installationID`, `config.github.clientID` and `ingress.host`. Registering the GitHub App and the rest of the setup: [docs/DEPLOY.md](../../../docs/DEPLOY.md).

## Operating notes

- One replica is the default. `ha.enabled: true` with a Postgres `config.store` lets replicas work as one server: the chart sets `platform.mode: ha`, leader election and the bus, so sessions, settings and runs live in Postgres and one pod at a time polls GitHub. The template fails for `replicaCount` above 1 without it. `TestTwoReplicas` (`internal/server/replicas_test.go`) runs two server processes on one database: one poller, a session and its end on both, one webhook handled once, live events on both, the death of the leader and a lost database connection. The default strategy brings up no extra pod during a rollout (`maxSurge: 0`).
- Readiness uses `/readyz`, which pings Postgres within one second; liveness uses `/healthz` and never touches the database. A startup probe covers migrations.
- `config.extra` is deep-merged over the generated server config, so `identity`, `auth`, `session`, `policy_file`, `actions_config`, `ai`, `tls_cert`, `tls_key` and `retention` can be set. Mount policy files with `extraVolumes` and `extraVolumeMounts`, and pass per-provider secrets with `extraEnv`.
- `trustedCA.configMap` names a ConfigMap that holds the certificate authority of your company. The server and the migrations job trust it next to the public ones, and the backup job finds it at `/etc/mitoshi-ca`. `imagePullSecrets` names the Secrets of a registry that asks for a sign-in. The rest of an installation in a closed network: [Without internet access](../../../docs/DEPLOY.md#without-internet-access).
- A managed database is allowed by `networkPolicy.postgres.cidrs` and `.port` (set `podSelector` to `null` when there is no in-cluster database). When `networkPolicy.githubCIDRs` is set, add the OIDC issuer host and any AI provider through `networkPolicy.extraEgress`; `networkPolicy.dns.to` replaces the DNS peers for NodeLocal DNS.
- `image.digest` pins the pod to the signed artifact. The pod template carries a checksum of the two Secrets read at upgrade time, so a rotated Secret restarts the pods on the next `helm upgrade`; between upgrades run `kubectl rollout restart`.
- `migrations.job.enabled` with `migrations.mode: verify` runs `mitoshi migrate` as a pre-install and pre-upgrade hook Job from the Secret `migrations.job.secretName` (key `MITOSHI_STORE`, the schema-owner DSN). With several replicas the chart renders topology spread constraints and pod anti-affinity (`antiAffinity`), and `podDisruptionBudget.maxUnavailable` is available.
- `backup.enabled` renders a CronJob (off by default) that writes a `pg_dump` custom-format dump of the database to the PersistentVolumeClaim `backup.persistence.existingClaim`, from the Secret `backup.secretName` (key `MITOSHI_BACKUP_STORE`, the DSN of a role with `BYPASSRLS`), and deletes dumps older than `backup.keepDays`. It covers the database only; the runbook, with blobs, secrets and the restore, is in [docs/DEPLOY.md](../../../docs/DEPLOY.md#backup-and-restore).
- `metrics.serviceMonitor.enabled` (off by default) renders a Prometheus Operator `ServiceMonitor` that scrapes `/metrics` with an API token of the scope `metrics` from the Secret `metrics.serviceMonitor.tokenSecret`; the chart never creates that Secret. See [Scraping /metrics](../../../docs/DEPLOY.md#scraping-metrics).
- `goMemLimit` (384MiB) sets `GOMEMLIMIT` for the server to three quarters of `resources.limits.memory` (512Mi), so that it collects garbage sooner instead of growing past the limit of the pod. Change both together.
- `/tmp` is a volume on the disk of the node, capped by `tmp.sizeLimit` (16Gi). The server unpacks the archives of end-to-end reports there while it reads them, and keeps up to 256 MB of opened screenshots and videos. It needs 12Gi at most; Kubernetes evicts a pod that goes over the limit, so keep it above that.
- `preStop.sleepSeconds` and `terminationGracePeriodSeconds` leave the server the 13 seconds it may take to stop; `autoscaling.*` renders an optional HPA that obeys the `ha` guard; `networkPolicy.s3`, `networkPolicy.ai` and `networkPolicy.audit` open egress for the blob store, the AI providers and the systems that take the audit log. `values.schema.json` rejects unknown keys. See `docs/DEPLOY.md`.
