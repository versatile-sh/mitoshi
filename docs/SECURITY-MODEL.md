# Security model

What versatile-actions stores, who can read it, what can go wrong and which control answers each risk. To report a vulnerability, follow [SECURITY.md](../SECURITY.md).

The storage controls (row-level security, tenant guard, append-only audit, retention) live in `internal/store`. The HTTP-layer controls (sessions, webhook and OIDC checks, limits, audit events) are requirements `internal/server` must meet and are tested there.

## Data inventory

| Stored | Where it comes from | Why |
| --- | --- | --- |
| Run metadata: workflow, branch, commit SHA, title, actor login, status, timestamps, URLs | GitHub API and webhooks | The runs list and trends |
| Job and step names, timings, conclusions, runner labels | GitHub API | Durations, shard balance, critical path |
| Runner samples: CPU, memory, disk and network counters, pressure stall figures, the **executable names** of the heaviest processes, test progress counters | The `sample` command in the job | Footprint per step, saturation findings |
| Analyses: the findings and their evidence numbers | Computed by the server | History, "better or worse than before" |
| Audit entries: time, actor, action, target | The server | Accountability |

Never stored: workflow logs, secrets and variables, environment values, process **arguments** or environment, file contents, source code, diffs, artifacts, GitHub tokens, the App private key. The sampler records a process name only; it drops everything after the executable. Text that came from CI (step names, titles) is kept as data and never rendered as markup or fed into an action the tool performs.

## Permissions per mode

| Mode | Credential | Can read | Can write to GitHub |
| --- | --- | --- | --- |
| `serve` and `watch` | The user's own token (`GH_TOKEN`, `gh auth token`) | What that token can read | Nothing |
| `server` | GitHub App installation (read-only permissions) and the visitor's OAuth identity | Repositories where the App is installed **and** the visitor has access | Nothing by default; opt-in per feature |
| `sample` in a job | The job's OIDC token, audience-bound | Nothing | Pushes its own samples to the server |
| `analyze`, `mcp` | The caller's token | Same as `serve` | `analyze --comment` only when asked |

## Token handling

- In local mode the token lives in the process. The browser talks to the local server; it never receives the token, and the server never echoes it.
- In server mode the App private key is read from a file, installation tokens are minted in memory and expire in an hour, the webhook secret and OAuth client secret come from the environment. None is written to the store, to logs or to error messages.
- A visitor's identity comes from the OAuth sign-in; each request is authorized by asking GitHub whether that user can see the repository.
- Sampler ingest accepts only a valid OIDC token from the configured issuer and audience. The **claims** (repository, run id, job, attempt, workflow ref) define which run the samples belong to; a body that names another run is ignored. Tokens are compared in constant time where they are shared secrets (webhook HMAC).
- Session cookies are signed with the key from `session_key_env`, `HttpOnly`, `Secure` and `SameSite=Lax`.

## Tenant isolation

The tenant is the repository owner (organization or user). Every table has a `tenant` column with a `CHECK` that it equals the owner part of `repo`. Row-Level Security is enabled and **forced** on all tables, with the policy `tenant = current_setting('app.tenant', true)`. Every store call sets `app.tenant` with `set_config(..., true)` inside its own transaction, so the value cannot leak to the next use of a pooled connection. A connection that sets nothing sees no rows.

The server connects as the schema owner and issues `SET ROLE va_app`, a role without `BYPASSRLS` and without `UPDATE` or `DELETE` on the audit table. A superuser or a `BYPASSRLS` role skips the policies, so do not run the application as one. The Go layer adds a second check: a context bound to one tenant (`store.WithTenant`) is refused for any repository of another owner. Retention jobs run under a reserved internal scope that no caller can request. CI runs a test that connects as the app role and proves tenant A reads nothing of tenant B in every table.

## Retention

| Data | Default | Setting |
| --- | --- | --- |
| Runner samples | 30 days | `retention_days.samples` |
| Analyses and run records | 365 days | `retention_days.analyses` |
| Audit entries | Not pruned | Archive with your own policy |

Pruning runs on a timer inside the server and deletes rows; in file mode it rewrites the affected files atomically.

## Audit log

Sign-ins, views of a run, ingest rejections and administrative actions append one row to `audit`. The table is append-only for the app role (no `UPDATE` or `DELETE` grant) and guarded by triggers that refuse changes and truncation. Entries carry the actor login, never a token or an IP-derived identity beyond what the proxy forwards.

## Threat model (STRIDE)

| Threat | Example | Control |
| --- | --- | --- |
| Spoofing | Forged webhook; a job pushing samples for another run; stolen session | Webhook HMAC checked in constant time; OIDC token with issuer and audience pinned, run identity from claims; signed `Secure` cookies; short-lived installation tokens |
| Tampering | Editing history or audit rows; a malicious step name altering the UI | Append-only audit with grants and triggers; the app role cannot rewrite the audit table; CI text escaped and kept out of action text |
| Repudiation | A user denies viewing a private run | Audit entry per view and administrative action, with actor and target |
| Information disclosure | Tenant A reads tenant B; secrets in samples; token to the browser | Forced RLS plus the Go tenant guard; samples hold process names only; no logs stored; token never leaves the server |
| Denial of service | Flooding ingest or the webhook | Body size limits, per-run sample caps, per-token rate limits, bounded in-memory store, request timeouts |
| Elevation of privilege | App role writes everywhere; a compromised pod | Read-only GitHub permissions; app role without `BYPASSRLS`; non-root, read-only filesystem, no capabilities, seccomp, `NetworkPolicy` egress allow-list |

## Supply chain

- GitHub Actions in this repository are pinned to commit SHAs.
- Dependencies are permissive only (MIT, BSD, Apache-2.0, ISC); a copyleft dependency fails review. The Postgres driver is `pgx` (MIT).
- Binaries are static (`CGO_ENABLED=0`, `-trimpath`) in a distroless non-root image. An SBOM and signed binaries and images are planned for the first release; until then verify builds from source at a tag.
- Dependabot updates are reviewed and merged by the maintainers.

## Control mapping

| Framework | Requirement | Where it is met |
| --- | --- | --- |
| SOC 2 CC6 (logical access) | Least privilege, authentication, tenant separation | Read-only App permissions, OAuth identity checked against GitHub, OIDC for machines, forced RLS, app role without bypass |
| SOC 2 CC7 (operations and monitoring) | Detect and respond to anomalies | Append-only audit log, `/healthz` and `/metrics`, ingest rejection entries, vulnerability reporting through SECURITY.md |
| SOC 2 CC8 (change management) | Controlled, reviewed changes | Pull-request-only changes, CI with race detector and Postgres suite, pinned actions, forward-only versioned migrations, tagged releases |
| LGPD art. 6 (minimisation, purpose) | Collect only what is needed | No logs, arguments, secrets or source; process names only; the actor login is the only personal datum |
| LGPD art. 15-16 (end of processing) | Delete when the purpose ends | Retention defaults and `retention_days`; pruning deletes rows |
| LGPD art. 18 and 46 (rights, security) | Access, deletion, safeguards | Audit and run data are queryable per actor for access requests; deletion by actor or repository through the database; the controls above are the technical safeguards |

These mappings describe how the controls line up; they are not a certification.
