# Governance: audit, retention, policy, compliance

Team server only. Every admin endpoint answers `401` without a session and `404` when the policy denies the caller, so the endpoint's existence is not revealed.

## Audit log

`GET /api/admin/audit` needs `admin_audit` on a tenant (the repository owner, or `_system`). Without `tenant` it merges every tenant the caller may audit.

| Parameter | Meaning |
| --- | --- |
| `actor` | Case-insensitive substring of the actor (`<idp subject>/<github login>`), or of the `name` below |
| `action` | Exact action, such as `read_runs`, `login`, `audit.export` |
| `decision` | `allow` or `deny`, read from the detail of policy decisions |
| `resource` | Case-insensitive substring of the target (`owner/name`) |
| `since`, `until` | RFC 3339 or `YYYY-MM-DD`; `until` as a date includes that day |
| `order` | `desc` (default) or `asc` |
| `limit`, `cursor` | Page size (1 to 500, default 100) and the opaque `next` of the previous page |

The answer is `{"entries":[{seq,tenant,t,actor,name,action,target,detail,decision,prev,hash}],"next":"...","more":true}`. A malformed filter or cursor is `400`.

`name` is the email address of an actor who has no GitHub login, so that a reader does not face a bare subject id. It comes from the live sessions: it is there only while that person is signed in and only for a caller who holds `admin_access`, and it stands in no row, no hash and no export.

The page (**Settings, Audit log**) shows each event as a sentence, puts the same decision made again within ten minutes on one line with the number of times, and keeps the codes of the row (actor, action, target, detail, request, hash) under it with a button that copies each one.

`GET /api/admin/audit/export?format=csv|ndjson` takes the same filters and streams every match, per tenant, oldest first. It needs both `admin_audit` and `export`, which only the `admin` role holds, and writes an `audit.export` row (format, tenants, filters) to the `_system` chain before the first byte (a failed audit write refuses the export). CSV cells that start with `=`, `+`, `-`, `@`, tab or carriage return are prefixed with `'`. A store failure mid-stream aborts the connection instead of ending a truncated file as if complete.

### What is recorded

Every row has an actor, an action, a target and a detail. The detail of every row ends with `req=<request id> ip=<client address>`; the request id is the `X-Request-Id` of the response, so a row can be matched to a client report. Admin changes carry before and after digests (the first 16 hex characters of a SHA-256 over the canonical JSON), never the values:

| Action | Detail |
| --- | --- |
| `flaky.quarantine`, `flaky.unquarantine` | `suite`, `test` and, when it has an end, `until`; the target is the repository. No digest: the quarantine list itself is the record |
| `settings.update` | changed fields, `before_digest`, `after_digest` |
| `settings.ingest_token.rotate` | `outcome`, `before_digest`, `after_digest` (a truncated hash of each token, never the token) |
| `settings.cache.clear` | `entries_before`, `entries_after` |
| `preferences.update` | `favourites` and `boards` (counts), `before_digest`, `after_digest`; the target is `preferences` and the actor is the person, never the content |
| `dashboard.share`, `dashboard.update`, `dashboard.delete` | a dashboard that everybody on the server sees: `panels` (count), `before_digest`, `after_digest`; the target is its id, never its name or its content |
| `access.bindings.replace` | `before`, `after` (counts), `before_digest`, `after_digest`, `persisted` |
| `access.revoke`, `scim.deprovision` | sessions dropped |
| `link`, `link.refused` | the provider; for a refusal also the `reason`. The target is the GitHub account |
| `access.release` | `issuer` and `subject` of the person whose link is taken away; the target is the GitHub account. With `via=command` and the actor `operator` when it was `mitoshi access release` |
| `scim.user.create`, `scim.user.update`, `scim.user.patch`, `scim.user.delete`, `scim.user.reactivate` | `userName` and `active`; the actor is `scim` |
| `scim.group.create`, `scim.group.update`, `scim.group.patch`, `scim.group.delete` | `displayName`, members added and removed (counts); the actor is `scim` |
| `retention.sweep` | rows removed, outcome (actor `system`) |
| `ai.turn` | provider, model, token counts, cost, tool-call count, stop reason, SHA-256 digests of the redacted prompt and answer (the text only with `audit_content: full`) |
| `ai.denied`, `ai.budget` | refusal category, policy code or budget scope; no text |
| `ai.conversation.delete` | tenant (target is the conversation id) |
| `session.rotated`, `session.revoked` | the reason |
| `database.restore`, `database.behind` | a database that was [brought back from a backup](DEPLOY.md#what-comes-back-with-a-backup), by a command (actor `operator`) or noticed by a server (actor `system`): `backup` (its name, or `in place` for one that your provider brought back) or `reason`, `until` (the last sign of life in it), `sessions_ended`, `tokens_revoked`, `tokens_kept`; in the chain `_system` also `tokens`, the names of those that work again. One row in every chain |

A decision about a repository that was read with the GitHub App for somebody without a GitHub account carries `via=github-app`, and the sign-in of that person carries `access=without-github` ([People without a GitHub account](AUTHZ.md#people-without-a-github-account)).

A page over many repositories, such as the list of runs, decides on each of them. Every refusal is a row of its own. What was allowed is a row for each repository up to 20 of them; past that it is one row for each organization, with the target `<organization>/*` and a detail that ends with `repos=<how many> page=<which answer>`, for example `allow rule=binding-viewer reason=allowed by rule repos=588 page=fleet/runs`. What a person opens after that, a run or its log, is a row with its repository as always.

A request that asks for a repository that none of its checks allowed is not in this log: it is a defect of Mitoshi, counted in `mitoshi_out_of_reach_total` and written to the log of the server ([Tenant isolation](SECURITY-MODEL.md#tenant-isolation)).

Failed attempts are recorded too and rate limited, so a flood of denials cannot fill the log (`mitoshi_audit_denials_dropped_total` counts what was dropped): policy denials, `authz.unauthenticated`, `authz.repo-not-allowed`, `csrf.denied`, `ratelimit.auth`, `ratelimit.request`, `ingest.denied`, `webhook.denied`, `mcp.report.denied`, `scim.denied`, `authz.metrics`. The rate limit is per person and action, or per address and action, at 1 per second with a burst of 30.

### Tamper evidence

Each tenant has its own chain: a row's `hash` is SHA-256 over its `prev` (the previous row's hash), the tenant and the row's time (microseconds), actor, action, target and detail, each length-prefixed. `GET /api/admin/audit/verify` walks every allowed tenant and answers `{"ok":bool,"tenants":[{tenant,ok,entries,legacy,anchored,broken_seq,reason,head}]}`. It reports the first row whose hash does not match its content (an edit), or whose `prev` does not match the row before it (a deletion or reorder), or an unhashed row after the chain started.

What it does not prove: a writer that can rewrite the whole store can recompute every hash. Store `head` outside the server (a ticket, a log line, a second system) at known times; a later chain that no longer contains that head was rewritten. Rows pruned by retention make the first remaining row an anchor (`anchored: true`); its `prev` is trusted, not checked. Rows written before the chain existed are `legacy` and are not covered.

Postgres rows are append-only by trigger, and the application role holds no `DELETE` on `audit`. Retention runs through the `audit_prune(cutoff)` function, which executes as the migration role, refuses a cutoff newer than one day and records the highest pruned sequence per tenant. A trigger keeps `audit_head` (newest sequence and hash per tenant) outside the application role's reach (`SELECT` only); `GET /api/admin/audit/verify` compares the walked chain with it, so a truncated tail or a wiped chain is reported, and only rows removed by `audit_prune` are accepted as gone. The memory and file stores have no such anchor. Row-level security still isolates tenants.

### Audit stream

`audit.streams` in the server file sends the audit log to other systems as it is written, up to five of them:

```yaml
audit:
  streams:
    - id: siem
      kind: syslog
      address: siem.example.org:6514
      ca_file: /etc/mitoshi/siem-ca.pem
      cert_file: /etc/mitoshi/siem-client.pem
      key_file: /etc/mitoshi/siem-client.key
    - id: collector
      kind: https
      address: https://collector.example.org/services/collector/event
      token_file: /etc/mitoshi/collector-token
      scheme: Splunk
    - id: otel
      kind: otlp
      address: https://otel.example.org
      token_env: MITOSHI_OTEL_TOKEN
```

| Kind | What it sends |
| --- | --- |
| `syslog` | RFC 5424 messages over TLS with the framing of RFC 5425. Facility 13 (log audit), severity 6, or 4 for a refusal. The message is the JSON record. `cert_file` and `key_file` give mutual TLS |
| `https` | JSON lines, one event on each: `{"time","host","source":"mitoshi","sourcetype":"mitoshi:audit","event":{…}}`, the shape of the HTTP Event Collector of Splunk, with `Authorization: <scheme> <token>` (`Bearer` unless `scheme` says another word) |
| `otlp` | OpenTelemetry logs as JSON to `<address>/v1/logs`, with the record as the body and its fields as `mitoshi.audit.*` attributes |

Each record holds what a row of the export holds: `server`, `tenant`, `seq`, `t`, `actor`, `action`, `target`, `detail`, `decision`, `prev`, `hash`, and `actor_ref`. A field longer than 8 KiB is cut and the record says `clipped`.

What it promises:

- **Nothing is lost while the other side is down.** The audit log is the buffer. A stream keeps one mark per tenant chain, the last row that the other side took (table `audit_marks`, or `audit-marks.json` of the file store), and goes on from there after a refusal, a restart or a change of leader. Waits between attempts grow from one second to one minute. The memory store forgets the marks with the audit log.
- **At least once.** A row can arrive twice, for example when a connection breaks before its answer. `tenant` and `seq` name a row.
- **In the order of each chain.** There is no order between two tenants.
- **A gap shows.** `prev` is the `hash` of the row before it in the same tenant, so a reader checks that each record follows the last one, and can compute `hash` again as [above](#tamper-evidence) (over `ref:<actor_ref>` in place of the actor when `actor_ref` is there). When rows are missing, because retention removed them before they were sent or because somebody did, the stream itself adds a record with the action `audit.stream.gap` that says which.
- **A restored database shows too.** The chain goes on from the state of the backup, so `prev` of the next record is an older hash than the last one you know, and that record is `database.restore` or `database.behind`. Records of before keep their numbers for themselves: the numbers after a restore begin above them, at the time in milliseconds.
- **Bounded.** What waits is the audit log, which `retention.audit_days` bounds. A side that stays down longer than that loses the oldest rows, with a gap record.
- **One sender.** With `platform.mode: ha` one replica leads the role `audit-stream`; the others take over when it is gone.

Syslog has no answer that says "I have it". A batch counts once the kernel of the other side confirmed it and the connection still stands five seconds later; if the connection breaks before that, the batch goes out again. Prefer `https` or `otlp` where a loss inside the collector must show.

`from: start` sends the rows that the server still has; the default is to begin with the next one. The name in `id` holds the position: another name begins a new stream. The start of a stream is itself in the audit log, as `audit.stream.added`.

`GET /api/admin/audit/streams` needs `admin_audit` and answers `{"streams":[{id,kind,target,state,behind_rows,behind_seconds,last_sent,since,error}]}` with the state `on_time`, `behind` (a row waits for more than a minute), `failing` or `not_started`. Every replica answers the same. `/metrics` has:

| Series | Meaning |
| --- | --- |
| `mitoshi_audit_stream_behind_seconds{stream}` | Age of the oldest row that was not sent. Alert above 300 |
| `mitoshi_audit_stream_behind_rows{stream}` | Rows that were not sent, counted up to 10000 |
| `mitoshi_audit_stream_failing{stream}` | 1 while the other side does not take records |
| `mitoshi_audit_stream_sent_total`, `_failures_total`, `_gaps_total`, `_refused_total` | What this process sent, retried, announced as missing, and what an OTLP receiver refused for good |

The records leave the server with the names of people and their addresses. Erasing somebody here does not reach a copy there. A token never goes over plain HTTP, except to this machine, and never follows a redirect.

## Versioned settings

With `platform.settings: database` (implied by `platform.mode: ha`) the access bindings and the `detectors`, `polling`, `dashboard` and `sinks` sections are stored in Postgres (`settings_versions`, migration `0013`) instead of the files. Each key is append-only and versioned: a change inserts version `n+1` only when the editor saw version `n`, so two concurrent edits cannot both win; the loser gets `409` and reloads. Every change writes its audit entry in the same step and a failed audit abandons the change.

- `PUT /api/admin/access/bindings` accepts `expected_version`; `GET /api/admin/access` returns `version`. The first start seeds version 1 (actor `config`) from `auth.bindings`; `auth.bindings_file` is refused in `ha` mode.
- `PATCH /api/settings` writes the keys it changed with their expected versions. A key the file already sets is managed by the file and answers `409`. `GET /api/settings` returns `source`, `versions` and `managed`.
- `GET /api/settings/versions?key=<detectors|polling|dashboard|sinks>` lists the history (version, digest, actor, time); `POST /api/settings/rollback` with `{key, version, expected_version}` writes an old body as a new version and audits `settings.rollback`.
- Replicas reload on a `platform.bus` hint and re-check versions every 30 seconds, then apply detectors, polling and bindings live.
- The CI price table is the global key `cost`, edited through `GET` and `PUT /api/settings/cost` with the same version check and an audit row (`settings.update`, digests before and after); every request reads the current version, so replicas agree without a reload. Without `platform.settings: database` it is held in memory.
- The per-organization AI policy opt-in reads the same store (key `ai`, scope = the organization), with the same version check and audit.

## Retention

```json
"retention": {"runs_days": 365, "samples_days": 30, "logs_days": 7, "audit_days": 365, "e2e_days": 90}
```

A field left out or `0` takes the default (the legacy `retention_days.samples` and `.analyses` still seed `samples_days` and `runs_days`). `-1` keeps that kind forever. Every other value must be at least 1, and `audit_days` at least 30. `runs_days` also removes the analyses and test results of the runs, the note that a run was announced, and the daily usage figures of the assistant. `audit_days` also removes API tokens that ended that long ago, and the salt of each name that no row of the audit log uses any more. `e2e_days` removes the stored end-to-end results (outcomes, error text, steps and media metadata; the media themselves live in GitHub artifacts).

In Postgres `samples` is partitioned by day (UTC): the sweeper creates `platform.postgres.partitions.ahead_days` (default 7) partitions ahead and drops each partition whose whole day ends at or before the `samples_days` cutoff, so expiry costs no row deletes and leaves no bloat. A sample therefore lives up to one day longer than `samples_days`. A sample whose day has no partition (a skewed runner clock, or a day before the first partition) goes to the `samples_default` partition; the sweeper deletes the rows of that partition older than the cutoff. The maintainer runs at start and daily on every pod; both calls take an advisory lock, so it is idempotent and safe to run concurrently. File and memory stores still prune rows. `audit` and `runs` are not partitioned: the audit chain must not be dropped by partition and the `runs` primary key has no time column.

What each table holds and what ends a row of it is in [the security model](SECURITY-MODEL.md#every-table).

A daily sweeper (first run at start) applies it in the file and Postgres stores and records the last outcome. The memory store is never swept. `logs_days` is enforced when `platform.blobs` and `platform.logs.index` are on (see [CONFIG.md](CONFIG.md#blob-store-and-job-logs)): the stored log of a job gets an expiry of `logs_days`, the sweeper drops the day partition of the indexed lines (`log_chunks`, up to one day later, like `samples`), deletes the `job_logs` rows older than the cutoff, and removes the expired object and its reference from the blob store. `-1` keeps logs forever. With blobs off, raw job logs are not stored and only a bounded in-memory cache holds them.

Finished jobs have their samples sealed into one compressed chunk (`sample_chunks`, gzip over the same JSON) a run after it completes, or after an hour without new samples. Sealing changes the storage, not the answers: `samples_days` applies to chunks by the day of their first sample, so a chunk is dropped with that day's partition. A late batch lands in the hot table and is merged into the chunk by the next seal. `GET /api/retention` (any signed-in user) reports the settings, whether the sweeper is enforced and the last sweep; it is also the `retention` block of `GET /api/config`, which the Settings page reads.

## Data erasure

`POST /api/admin/erasure/user`, `/repo` and `/org` (action `admin_erasure`, the `admin` role) remove a person, a repository or an organisation. Open **Settings, Access, Erase** for the same flow in the portal.

| Scope | Body | Removes |
| --- | --- | --- |
| Person | `{"login":"octocat"}` or `{"sub":"..."}` | live sessions (and the sign-in is blocked for ten minutes), the identity link, MCP sessions, assistant conversations, messages and usage, the personal settings document with the person's own dashboards, the runs the person follows, and the person's name in the audit log, the settings history and the quarantine list |
| Repository | `{"repo":"acme/web"}` | runs, jobs, samples and their chunks, log lines and log index, analyses, completion claims, quarantine state, who follows its runs, queued jobs that name it, embeddings, everything that is kept of what GitHub answered about it (the answers, job logs, pull requests, the views and lists of its runs and what was read from its artifacts), and the log objects no other repository of the tenant uses (objects are content-addressed, so a shared one stays) |
| Organisation | `{"owner":"acme"}` | everything of the tenant, what is kept of what GitHub answered about its repositories, every object under `t/<tenant>/`, the assistant data of the tenant and the tenant's settings versions |

Every call takes `"dry_run":true` and then answers `{scope,target,dry_run,tables,blobs,total,confirm}` and changes nothing. A real run needs `"confirm"` equal to the `confirm` value the preview returned (the login, `owner/name` or the owner, case-insensitive). An admin cannot erase the account they are signed in with.

Take a repository out of the list the server follows before you erase it: a server that still follows it reads it from GitHub again. What the running server holds of it in memory ends when the server restarts.

Audit: a preview writes `erasure.<scope>.preview`. A real run writes `erasure.<scope>.start` first and refuses to run when that row cannot be written, then `.done` with the counts (`table=n` pairs and `blobs=n`), or `.failed` after an error. Nothing erased is ever written. A person is named in these rows only by `user:` and the first twelve hex digits of the SHA-256 of the identity, so a request to prove an erasure can be answered by recomputing it. Person and repository rows go to the tenant chain or `_system`; organisation rows go to `_system`.

A dashboard that the person shared with everybody stays as it is: it is the company's, and its row names nobody. That this person shared, changed or deleted it stands only in the audit log, where the erasure puts a pseudonym in place of the person. The title of a dashboard is text that somebody typed: when it names a person, whoever has `share_dashboards` gives it another one.

A run is not one transaction. Each table is its own statement and objects are deleted after their references, so a failure part-way leaves a smaller remainder: repeat the request and it continues from there, and an object whose reference is gone is also caught by the orphan sweeper. Only one erasure runs at a time per server.

### Audit and erasure

The chain hashes a row's actor, so the actor cannot simply be overwritten. Since migration `0025`, new rows hash a per-actor **reference** instead of the actor text: `ref = SHA-256(salt, actor)` with a random 16-byte salt kept in `audit_actors`, one row per tenant and actor. The row also stores the readable actor for display. Verification checks that the actor text still matches `ref` through the salt.

Erasing a person runs `audit_redact_actor` (a function that executes as the migration role, like `audit_prune`; the trigger lets it change only the actor columns) to replace the actor of each of their rows by `erased:<first 16 digits of ref>`, then deletes their salt. The `ref`, every other field and every hash stay as they were, so the chain, the links and the `audit_head` anchor verify exactly as before, the pseudonym is stable across the person's rows of a tenant, and nothing links it back to the person once the salt is gone. An edited actor after an erasure is still caught: a row whose actor is neither bound to a salt nor the erased label fails verification.

Rows written before `0025` hash the raw actor and cannot be rewritten without breaking their own hash. Erasure marks such a row `redacted`: its actor becomes the pseudonym, its link to the previous row is still checked, but its own hash is no longer recomputed, because the original text is gone by design. `GET /api/admin/audit/verify` reports the count as `redacted` per tenant. The existing chains are not re-anchored or rewritten, so every export and every `head` recorded outside the server keeps verifying. New rows never need this.

What stays on purpose: the audit chain of an erased organisation (it records the erasure itself), rows where an admin acted on someone else (for example `access.resolve` details, `access.revoke` targets and `access.release` rows name the person; erase them by retention), the global bindings (they are server-wide), the name of an erased repository in somebody's favourites, dashboards or a shared dashboard (whoever keeps it removes the panel; nobody can read anything through it), and the memory and file stores, where a person cannot be erased because their audit rows hash the actor text (`501`). Backups, exports already delivered, GitHub itself and the identity provider are outside the server.

## Policy as code

Access rules live in the server config, inline, or in `policy_file`; the two together are refused.

```json
"policy": {"version": 1, "roles": {"admin": ["platform"]}, "rules": [{"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}}]}
```

The format, deny-by-default and rule order are in [AUTHZ.md](AUTHZ.md). The Policy page reads `GET /api/admin/policy/rules` (roles, what each role grants, rules in order; account links are left out). `POST /api/admin/policy/check` evaluates a made-up request without changing anything:

```json
{"subject":{"login":"ana","email":"ana@corp.example","groups":["platform"],"claims":{}},"action":"export","resource":{"owner":"o","name":"web","topics":["x"],"visibility":"private"}}
```

It answers `{"allow":false,"rule":"default-deny","reason":"...","roles":["admin"],"matched":{...rule}}`. It needs `admin_audit` on some tenant, requires the `Origin` of the public URL, refuses unknown fields and bodies over 64 KiB, and records `policy.check` with the action only (never the subject).

## Assistant policy

The embedded assistant is off by default at the operator layer (server config `ai`) and at the organization layer (`/api/admin/ai`, action `admin_ai`). Using it needs `use_ai` on the tenant. `ai/policy.Decide` is a pure function of operator config, tenant setting, caller and a usage meter: it denies on any doubt (disabled layer, provider or model outside the allowlist, spent budget, unreadable meter) and returns the data classes a provider may see. Every settings write is audited as `ai.settings.update` with before and after digests and fails closed.

CI text reaches a model only inside the tool-result envelope of `internal/ai/envelope`: one JSON string under a fixed `untrusted` marker and notice, redacted by `internal/redact` first and then cut at a byte cap, so no byte of a log can open or close a section.

## Compliance

`GET /api/admin/compliance` returns the build version and commit (ldflags, else Go build info), the Go version, the provenance status, the SBOM summary, the dependency policy and the review links.

- Version, commit and provenance: set at link time with `-ldflags "-X github.com/versatile-sh/mitoshi/internal/server/governance.buildVersion=1.2.3 -X .../governance.buildCommit=<sha> -X .../governance.buildProvenance=<attestation url>"`. `declared` means the build says it has provenance; verify it with [VERIFY.md](VERIFY.md). The server cannot verify itself.
- SBOM: a build with `-tags sbom` and the CycloneDX file at `internal/server/governance/sbom.cdx.json` embeds it and the summary counts components and licences. The release archives do not do this yet: they ship the SBOM files next to the binary, and the page says "not embedded" for them.
- Dependency policy: permissive licences only (MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, ISC), no copyleft, standard library first. The module list comes from the binary's build information; the per-package review is [DEPENDENCIES.md](DEPENDENCIES.md).

This is evidence to review, not a certification; see [SECURITY-HOMOLOGATION.md](SECURITY-HOMOLOGATION.md).
