# Security model

What mitoshi stores, who can read it, what can go wrong and which control answers each risk. To report a vulnerability, follow [SECURITY.md](../SECURITY.md).

The storage controls (row-level security, the reach of a request, append-only audit, retention) live in `internal/store` and `internal/reach`. The HTTP-layer controls (sessions, webhook and OIDC checks, limits, audit events) live in `internal/server` and are tested there. The [checklist](SECURITY-HOMOLOGATION.md) names where each control is enforced and the test that proves it.

## Data inventory

| Data | Where it comes from | Why |
| --- | --- | --- |
| Run metadata: workflow, branch, commit SHA, title, actor login, status, timestamps, URLs | GitHub API and webhooks | The runs list and trends |
| Run revision (`rev`) and GitHub's last update time (`github_updated_at`) on each stored run, and bus hints made of ids and the revision | The server | Replicas agree on what changed and an older update never overwrites a newer one; in `platform.mode: ha` every pod reads runs from Postgres instead of GitHub |
| Job and step names, timings, conclusions, runner labels | GitHub API | Durations, shard balance, longest path |
| Runner samples: CPU, memory, disk and network counters, pressure stall figures, the **executable names** of the heaviest processes, test progress counters | The `sample` command in the job | Footprint per step, saturation findings |
| Results of tests: names, outcomes, durations, error text and steps, and for browser tests an index of their screenshots, videos and traces | The reports that a job uploads as artifacts | The Tests tab, flaky tests, comparisons between runs |
| Job logs, only with a [blob store](#blob-store-logs-and-sealed-samples), and by default only those of failed jobs | GitHub API | Search in the logs |
| Analyses: the findings and their evidence numbers | Computed by the server | History, "better or worse than before" |
| People: subject at the sign-in provider, GitHub login, email address and groups; the names and addresses of the directory when the provider sends them by SCIM | GitHub, the sign-in provider | Sign-in and permissions |
| Credentials: the GitHub token of a session, encrypted; session ids and API tokens, only as SHA-256 | The sign-in, the settings | To check a request; a copy of the table opens nothing |
| Choices of a person: followed repositories, dashboards, view settings, under a hash of the login | The dashboard | The same view on every device |
| Questions to the assistant and its answers | The person and the model | A conversation can go on later |
| Audit entries: time, actor, action, target, client address | The server | Accountability |

[Every table](#every-table) says what the database holds and what ends a row. In `platform.mode: ha` the server persists every run it reads or receives (same tenant policy, no new table); in single mode only the local `run` command writes the run table.

A runner sample has no field for log lines, credentials, process arguments, environment variables, source code or artifacts: the sampler records the name of a program and drops everything after it.

Titles, names of tests, error text and log lines are free text of other people. They can still hold sensitive information, and they are untrusted. The dashboard shows them as text: it writes no HTML from data (`TestTheDashboardWritesNoHTMLFromData`), and the policy of the page runs only the script files of the server (`TestSecurityHeadersAreComplete`). The description of a pull request comes from GitHub as HTML. It is built again from a list of allowed elements, without scripts, styles and pictures (`web/src/features/prs/HtmlBody.test.tsx`).

## Permissions per mode

| Mode | Credential | Can read | Can write to GitHub |
| --- | --- | --- | --- |
| `serve` and `watch` | The user's own token (`GH_TOKEN`, `gh auth token`) | What that token can read | Nothing by itself. A person can set up the webhook of a repository ([**Set up events**](guide/22-data-sources.md#register-the-webhook-from-settings)) and, when `github.actions.write` is on, rerun, cancel, dispatch, approve and merge ([github actions](CONFIG.md#github-actions)) |
| `server` | GitHub App installation ([six rights, read only](guide/06-team-server.md#the-rights-of-the-app)) and the visitor's GitHub identity | Repositories where the App is installed **and** the visitor has access ([one exception](AUTHZ.md#people-without-a-github-account), off until a binding asks for it) | Nothing by itself. The webhook and the actions need rights to write that the App does not ask for, and an action runs with the token of the person who asks for it |
| `sample` in a job | With `relay: otlp` the job's OIDC token, audience-bound; with `relay: checkrun` the GitHub token of the job | Nothing, except the jobs of its own run where the runner does not say its number | Nothing by itself: the samples go to an artifact of the run or to your server. With `relay: checkrun` they go into a check run, which needs `checks: write` ([relays](guide/04-sampler-action.md#relays)) |
| `analyze`, `mcp` | The caller's token | Same as `serve` | A pull request comment with `analyze --comment` and a commit status with `analyze --status`, only when asked |

## Token handling

- In local mode the token lives in the process. The browser talks to the local server; it never receives the token, and the server never echoes it. The token goes into the requests to its own GitHub and nowhere else. Tests put a made-up token through failing requests and search every output, every answer and every file for it, also after a crash (`TestACommandThatFailsNeverSaysTheTokenOfTheGitHubCLI`, `TestAServerWhoseGitHubFailsNeverSaysTheTokenOfTheGitHubCLI`, `TestACrashNeverPrintsTheTokenOfTheGitHubCLI`).
- In server mode the App private key is read from a file, and installation tokens are minted in memory and expire in an hour. The webhook secret and the client secret come from an environment variable or a file; a configuration that holds a secret itself is refused (`TestParseConfigRefusesLiteralSecrets`). None is written to the store, to logs or to error messages.
- A person signs in with GitHub or with the sign-in provider of the company. The decision about a repository is cached for up to 60 seconds. A live event stream checks access when it opens and again at every ping, 15 seconds apart (`TestStreamEndsWhenTheSessionIsRevoked`).
- The OIDC token of a job is checked for its signature, issuer, audience and end, and it says which repository, run and attempt the samples belong to. A sample that names another run is refused (`TestIngestOIDC`). The sampler supplies the job ID, and a job that is not part of the run is refused. Webhooks use constant-time HMAC verification.
- Session cookies are signed, HttpOnly and SameSite=Lax. Configure the public URL with HTTPS to enable Secure, HSTS and the `__Host-` prefix of the names, with which a browser takes a cookie from this host only and not from another site of the same domain. Sessions end at an absolute limit (12 hours by default) and, when configured, after an idle period; the id is replaced at sign-in and when roles change. Writes that carry the cookie must come from the server's own origin.

## Tenant isolation

The tenant is the repository owner. Four layers keep one apart from another, and each of them has to fail for data to cross:

1. **The decision.** Every route asks the guard for one action on one repository, one tenant or the whole server ([the route matrix](AUTHZ.md#route-authorization-matrix)).
2. **The reach of the request** (`internal/reach`). In team mode a request starts with an empty reach, and only a decision adds to it: an allowed action on a repository adds that repository, a verified run token adds the repository of its run, an allowed audit action adds the rows of that tenant, the right to use the assistant adds the rows of that organization for its conversations, a badge that the operator opened adds its repository, the right to change shared dashboards adds the rows of the server itself, and an allowed action on the whole server adds everything. Each method of each store that takes a repository or a tenant, and each read with the token of the GitHub App, asks the reach first. So a route that forgets its check, or checks one repository and reads another, gets an error and no data. That is a defect and never a normal answer: it is counted in `mitoshi_out_of_reach_total` and logged with the name of the route, and the tests fail when any of their requests causes one.
3. **The scope of the statement.** Store transactions set `app.tenant` locally, from the owner in the repository name, and refuse a repository of another owner. Work of the server itself has no request: the poller and the sweepers reach every tenant, and a job of the queue is bound to one with `store.WithTenant`.
4. **Forced row-level security** in Postgres on every table that holds data of a tenant, for the role `mitoshi_app`, which owns no table and cannot bypass a policy. A maintenance wildcard permits cross-tenant reads and deletes for the sweepers; a request that was not allowed on the whole server cannot use it.

`audit` and `audit_head` have no wildcard policy: the only way to read the entries of a tenant is to name it. Two functions of the schema owner look at all chains, and neither gives an entry: `audit_tails()` gives the last number and the last hash of each chain, for the [audit stream](GOVERNANCE.md#audit-stream), and `audit_actor_scan()` gives the names in each chain that belong to a person who is erased.

Local mode is not bound to a reach: one person owns the machine, the token and the files.

`samples` is a partitioned table: the parent, `samples_default` and every daily partition force row-level security with the tenant policy, so a direct read of any partition is isolated too. The app role has privileges on the parent only. It creates and drops partitions through two `SECURITY DEFINER` functions (`samples_ensure_partition(date)`, `samples_drop_partitions_before(timestamptz)`) owned by the schema owner, with a fixed `search_path`, `EXECUTE` revoked from `PUBLIC` and granted to `mitoshi_app`; they take dates and timestamps only and build names from them with `%I`. Pods can therefore run as a login role with no DDL (see [runtime login role](DEPLOY.md#runtime-login-role)).

Configure `mitoshi_role=mitoshi_app` to switch roles after migration. The server checks at start that the effective role has neither superuser nor BYPASSRLS and refuses to run otherwise (`MITOSHI_ALLOW_PRIVILEGED_DB=1` overrides it for development).

## Blob store, logs and sealed samples

Optional (`platform.blobs`, `platform.logs`, see [CONFIG.md](CONFIG.md#blob-store-and-job-logs)); off by default.

- **Tenancy.** An object key is `t/<tenant>/<kind>/<sha256>`; the key is content-addressed, so two tenants never share an object, and the reference row in `blob_refs` carries the tenant. `blob_refs`, `job_logs`, `log_chunks` and `sample_chunks` force row-level security with the tenant policy like the other tables; the maintenance wildcard is used only by the sweepers, which then act per tenant.
- **Log content.** Job logs are untrusted CI output and may hold secrets the runner failed to mask. By default (`failed`) only the logs of failed jobs are stored. The object is the log as the diagnosis path already reads it (ANSI stripped, at most 5 MB), gzipped; the search index holds an excerpt of it (step names, error and warning lines and failure excerpts; every line with `all`), cut at 2048 bytes per line and 20000 lines per job. On S3 the object is encrypted with SSE-KMS (the bucket policy in [DEPLOY.md](DEPLOY.md#blob-store) refuses unencrypted writes and plain HTTP). Search is scoped to the repositories the caller may read, per tenant, and never crosses a tenant.
- **Presigned downloads.** At most 300 s, bound to one key, `attachment` disposition, issued only for large objects and only after an audit row (`blob.presign`) is written. The server never logs a URL.
- **Credentials.** The S3 settings hold the names of environment variables, never values; the error for a missing variable names the variable only.
- **Partitions.** `sample_chunks` and `log_chunks` are partitioned like `samples`, created and dropped through `SECURITY DEFINER` functions with a fixed `search_path`, `EXECUTE` granted to `mitoshi_app` only.
- **Known limit.** An object whose reference was renewed while the sweeper was deleting it can leave a reference with no object; readers fall back to the source (GitHub) when the object is missing, so nothing is returned wrongly.

## End-to-end results and media

[End-to-end reports](guide/27-end-to-end-tests.md) come from CI and may be written by a pull request from a fork, so every byte is treated as hostile.

- **Reading.** Archives are read with caps on entries, on unpacked bytes counted while reading (never the declared size), on tests, steps and text. Absolute paths, `..`, backslashes, links, encrypted entries and duplicate names are left out, and no entry is written under its own name. Text loses its control and escape codes and is shown as text. A ranking reads stored runs up to a limit of runs, results and text, so many such reports do not fill the memory of the server.
- **Storage requests.** The short-lived URL GitHub signs for an artifact stays in memory and never reaches a log, an error or the browser. The GitHub token is not sent to it, only HTTPS is followed, and with github.com a private or loopback address is refused.
- **Media.** A client sends an opaque media id, which only the stored index of the authorised run resolves; it can name no path, artifact or URL. PNG, JPEG, WebP, GIF, WebM and MP4, recognised by their bytes, are shown; anything else is an attachment. Every answer has `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff` and a same-origin resource policy. No report page and no viewer of another tool is served. Requests are limited per person, and a download is audited as `e2e.download`.
- **Replays.** A trace or a recording holds whole pages written by somebody else; they are shown as [still documents](#pages-of-a-replay).
- **Permission.** Results need `read_runs`; error text, steps and media need `export` too, because a screen can show data that GitHub does not mask.
- **CSV.** The name of a test or a branch can be a spreadsheet formula. A cell that starts like one has an apostrophe in front of it, in every CSV file of these results.
- **At rest.** `e2e_runs`, `e2e_tests` and `e2e_media` force row-level security with the tenant policy and are part of the erasure of a repository and of an organisation, together with the cached reading of each artifact. `tests.media: off` serves no media and no replay.

### Pages of a replay

A [replay](REPLAY.md) shows the pages of a browser test at each step. Such a page is the most hostile input Mitoshi has: a pull request can put any markup, style or picture in it, and the person who opens it is signed in.

| What could go wrong | What prevents it | Proven by |
| --- | --- | --- |
| A script of the page runs | The page is taken apart and written again from a list of allowed elements and attributes: no script, no handler, no `javascript:`, no plug-in, no `<meta>` or `<base>`. The policy of the document has `default-src 'none'` and no `script-src`, and the frame is sandboxed without `allow-scripts` | `TestHostileDocumentsBecomeStillPictures` and `FuzzPage`, `web/e2e/replay.e2e.ts` |
| It reads the session or the portal | `sandbox` in the header and on the frame gives it an opaque origin: no cookie, no storage, no access to the parent. The policy of the portal is unchanged; its frames are its own origin only | `web/e2e/replay.e2e.ts` |
| It sends something out, or tells somebody that the page was opened | Styles, pictures and fonts are `data:` addresses inside the document. Every other address is replaced, in attributes and in style sheets, and the policy refuses what is left. No form, no link, no `ping`, no DNS prefetch, `no-referrer` | `TestRewriteCSS` and `FuzzRewriteCSS`, `web/e2e/replay.e2e.ts` |
| It is opened alone, or in a frame of another site | It is served only to a frame (`Sec-Fetch-Dest`), with `frame-ancestors 'self'`, `X-Frame-Options` and a same-origin resource policy. Opened alone it would still have the `sandbox` of the header | `TestAPageOfAReplayIsServedAsAHostileDocument`, `web/e2e/replay.e2e.ts` |
| It looks like Mitoshi and asks for a password | It is drawn inside a labelled frame of the viewer, takes no key and no focus, and no form in it can be sent | `web/e2e/replay.e2e.ts` |
| A small archive fills the memory or the disk | Limits on entries, on unpacked bytes counted while reading, on events, steps, elements, attributes, depth, styles that import each other and inner documents; what a page may read and write is counted before it is done. Four replays stay open at most, two are read at a time, and the private file has no name | `TestPagesThatGrowWithoutEndAreRefused`, `TestSheetsThatImportEachOtherEnd`, `TestATraceThatUnpacksWithoutEndStopsAtItsLimit`, `TestHostileRecordings`, `FuzzTrace` and `FuzzRecording` |
| A path of the archive or a source file leads elsewhere | Entries are looked up by name in the archive and never written under it; a source file is one that the recording carries, never a file of the server | `TestPathsInsideATraceNeverLeaveIt` |
| A client asks for the replay of another run | The route takes the ids of a test and of a file, which only the stored index of the authorised run resolves; the rules are those of the media | `TestAReplayNeedsExport`, `TestOnlyARecordedAttemptOpens` |
| A password typed in a test is shown | The recorder writes `••••••••` for the value of a password field and of what the configuration names, in the page and in the step, before anything leaves the browser. Playwright writes traces without that, so the reader hides the value of password fields and of the step that filled one | `TestSecretsStayOutOfPagesAndSteps`, `web/e2e/replayRecorder.e2e.ts` |

What stays: a page can show whatever the test had on its screen, so a replay needs `export`, like a screenshot. The style parser of the browser still reads what the page brought; it does so in a sandboxed frame, as with any picture. The still page was checked in Chromium; Firefox and Safari have the same rules for `sandbox` and the policy, but no test of ours runs there.

## The interface files

The files about [the interface and its accessibility](guide/30-interface-and-accessibility.md) come from the same artifacts and are treated in the same way: caps on files, lines, elements, text and memory, text without control codes, a spreadsheet cell that never starts a formula.

- **What a collector sends.** Names, places and addresses of controls, to a file on the machine that runs the tests. It opens no connection, and it never writes the value of a field, a query string that is not one of its rules, a cookie or a header.
- **What is kept of a result.** The HTML that an accessibility tool quotes is read for the role and the accessible name and then dropped. Values, numbers and e-mail addresses are not part of a name. A help address is kept only on the documented domain of the rules.
- **Permission.** Views, controls and rules need `read_runs`; the text of a tool about an element needs `export` too.
- **At rest.** `interface_runs` forces row-level security with the tenant policy and is part of the erasure of a repository and of an organisation. It is kept as long as the browser test results.

## The badge

`GET /badge/<owner>/<repo>.svg` is the one route that gives a result without a session, for the repositories the operator lists under [`badges`](CONFIG.md#badges).

- **What is open.** An entry opens one repository, by its exact name in ASCII; there is no pattern, and a file found by name in a working directory cannot hold one. The repository must also be followed by the server, so the badge closes when it is unfollowed.
- **Finding out names.** Every other address gets one and the same `404`, also when no badge is open, and a branch or workflow that is not listed gets the `unknown` picture. Both are decided from the configuration, before a store, a run or a cache is read. Only the spelling of the configuration goes on to a query.
- **What it tells.** One of `passed`, `unknown` and a number of failed tests. Nothing of the request, the repository or the run is in the picture, its headers or its error.
- **Cost.** Nothing is read from GitHub. A result is kept for a minute, for up to 512 addresses, and is worked out one at a time under a limit of 5 seconds. A request that is given up does not leave a wrong answer behind.
- **Browser.** `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff`, no cookie and no CORS header. `Cross-Origin-Resource-Policy` is `cross-origin` for this route only, because a README is another site.
- **Known limit.** The class of a run comes from its event: `workflow_run` and `issue_comment` runs count as the branch they run on, so a workflow that tests the code of a pull request there can change the badge of that branch.

## The card of a link

A chat reads a link with a robot that has no session, and shows what it read to everybody in the chat. So the [card of a link](guide/03-the-portal.md#the-card-of-a-link), the tags in the head of a page and the picture under `/card/`, is public on every server.

- **What is open.** A run, a pull request or a repository is shown only where `GET /api/run`, `GET /api/pr` or `GET /api/overview` answers for it without a session and without the one-time URL of a local server: in local mode, when no such URL is asked for, for a repository the server follows. A card closes when the repository is unfollowed, also the picture that was drawn before. In team mode every card is the general one, for a public repository and for a signed-in reader too, because the reader of a card is not the person who sent the link.
- **Finding out names.** For every other address the page and the picture are the general ones: same status, headers and bytes. That is decided from the address alone, before a store, a list, a policy or GitHub is asked, and it writes no audit row, so neither the answer nor its time tells whether a repository, a pull request or a run exists. An address of another form under `/card/` is one and the same `404`.
- **The one-time URL.** A robot of a link preview gets the general card before the `access` parameter is looked at, so a URL sent in a chat still works for the person. It stays out of `/api/`. The `User-Agent` that names a robot opens nothing: it leads to the general card.
- **Text from CI.** Titles, branches and names of jobs lose control and direction characters, are cut to 300 signs and escaped as HTML. In the picture they are only outlines from the fonts in the binary; a sign those fonts do not have is left out. Nothing is loaded from outside, and no part of a request is a file name.
- **Cost.** Nothing is read from GitHub, and a run is not watched for its card. A card is kept for 5 seconds and pictures for an hour within 16 MiB; at most four runs are read and two pictures drawn at once, and a request waits at most 5 seconds for each. The general picture is drawn once and never waits. A picture shows at most 1,000 jobs.
- **Browser.** The pictures have `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff`, no cookie, no CORS header, and `Cross-Origin-Resource-Policy: cross-origin`.
- **Known limit.** The address in a card comes from the request when the server has no `public_url`. A proxy on the same machine that passes on an `X-Forwarded-Host` of its caller lets that caller choose it, for the one answer that the caller gets; it is never kept.

## The link to a dashboard

**Copy link** on a dashboard puts its layout into the address: the names of its panels, their sizes, the repositories that panels are held to, a title, the time range and the filters of the page. There is no data in it, no token and no name of a person, and the server stores nothing for it.

- **The address is untrusted.** `web/src/features/board/layoutCode.ts` reads it as a layout and as nothing else. A part that is missing or too much, a size or a name that cannot be, more than 24 panels, more than 6 rows and columns inside each other or more than 6,000 characters, and the page refuses it as a whole and says so. The title is shown as text, one line of at most 60 characters, without control characters and without those that turn the direction of the text.
- **It gives no access.** Every panel asks the same API as every other page, with the session of the person who reads it. A panel about a repository that this person cannot read asks for nothing and says so, and so does a panel that this version does not know. Opening a link changes nothing that is stored for the account.
- **What it tells.** Whoever gets the link reads the names of the repositories in it, and so does the access log of a proxy in front of the server. A panel whose repository the sender cannot see is left out.

## Assistant retrieval

`search_logs` in the assistant uses `internal/ai/retrieval` over `log_chunks` and, when embeddings are on, `chunk_embeddings`.

- **Authorization before ranking.** The tenant of the conversation and the repositories the caller may read (`read_runs` and `export`, checked per repository) go to the store as SQL predicates, inside the query that is ranked and limited; nothing is filtered in Go after the top results are chosen, so an unreadable repository can neither appear nor push a readable line out of the list. The package refuses an empty, wildcard (`*`, `_system`) or malformed tenant and any repository whose owner is not the tenant. The tenant policy of `log_chunks` and `chunk_embeddings` (forced row-level security) is a second layer.
- **Embeddings are derived data.** `chunk_embeddings` has the same tenant column, check constraint and forced policy as `log_chunks`; the app role holds table privileges only, and the index is created through a `SECURITY DEFINER` function with a fixed `search_path` that accepts a model name and a dimension and nothing else. Vectors travel as text literals bound as parameters; the model name that is inlined into the index predicate is checked against a fixed pattern first.
- **Redaction and egress.** Text is redacted (`internal/redact`) before it is embedded, and the query text is redacted before it is embedded. An `external` embeddings provider is subject to `ai.egress.allowed_hosts`, and a tenant is embedded, and its queries are embedded, only when its `ai` setting is enabled and ticks `log_excerpts`; a `private` provider needs only the opt-in. Any other tenant gets the lexical list and never reaches the embedder. Embeddings can still leak meaning of the text they came from: treat the table with the sensitivity of the log lines.
- **Retention.** Embedding rows whose line was removed by log retention are deleted by the next embedding job of the tenant; the start-up fan-out lists tenants from `job_logs` and `chunk_embeddings`, so a tenant whose lines all expired is still cleaned.
- **Prompt injection.** Lines returned by the tool are untrusted CI output and stay under the `untrusted` key of the tool result like every other log text.

## Extensions

An [extension](guide/31-extensions.md) is a folder on the disk of the server that adds detectors, test readers, destinations of alerts, panels, prices or links. Whoever can write in that directory decides what Mitoshi does with the runs, so it has the trust of the configuration file.

| An extension can | An extension cannot |
| --- | --- |
| Raise findings, always under its own name, and add test results to runs | Change or hide what another extension or a built-in detector says |
| Send what its template says of a run to an address that the operator put in a variable `MITOSHI_EXT_*` or in the directory of secrets | As data, read any other variable or a file outside its folder and that directory, or follow a redirect with a secret |
| Add a chart over data the reader of the page may already see, and a link whose values are escaped | Run a script in the page, or show a person a repository they may not read |
| Run a program of its own, when the operator allows programs: no shell, an empty environment, limits on time, output and how many run at once | Be installed, or allowed to run a program, through the page or the API |

- A program is not in a sandbox: it has the rights of the user that runs the server. Programs are off on a team server until `extensions.programs: true`; `pins` and `pinned_only` accept only content that was reviewed.
- The directory is never one of a repository, and a configuration that was found by its name in a working directory may not name one.
- Every load, change, removal, refusal, switch and reading by hand is an audit entry with the digest of the folder.
- Reports and texts that came from a run are data: a mapping has limits on size, depth and results, and a template escapes each value for the place it stands in.

## Retention

| Data | Default | Setting |
| --- | --- | --- |
| Runs, analyses, test results and the assistant's usage figures | 365 days | `retention.runs_days` |
| Runner samples | 30 days | `retention.samples_days` |
| Job logs | 7 days | `retention.logs_days` |
| End-to-end results: outcomes, error text, steps, media metadata | 90 days | `retention.e2e_days` |
| Audit entries, and API tokens after they ended | 365 days, at least 30 | `retention.audit_days` |
| Assistant conversations and messages | 30 days | the organization's `retention_days` setting (`PUT /api/admin/ai`); swept hourly |

Zero or an omitted field selects the default and `-1` keeps that kind forever; the legacy `retention_days.samples` and `.analyses` still seed `samples_days` and `runs_days`. Any other value must be at least 1 day, and `audit_days` at least 30 (`internal/server/retention/retention.go`).

The team server starts a sweeper at start-up and runs it once a day, on every store but `memory`, which ends with the process. It writes a `retention.sweep` audit entry with the rows removed. In Postgres the audit prune runs through the `audit_prune(cutoff)` function (see [GOVERNANCE.md](GOVERNANCE.md#retention)). Stored blobs are swept hourly. In-memory audit is capped at 10,000 entries.

Still owned by the operator: backups and database snapshots, which keep data past these windows, and anything copied out through exports or the [audit stream](GOVERNANCE.md#audit-stream).

### Every table

What each table of the database holds, and what ends a row of it. The erasure of a repository, an organization or a person ends its rows at any time ([Governance](GOVERNANCE.md#data-erasure)). A test compares this list with the migrations, so a new table cannot appear without a line here.

| Table | Holds | A row ends |
| --- | --- | --- |
| `runs`, `analyses`, `test_results` | Runs with their jobs, the findings, the tests of each job | `runs_days` |
| `run_completions` | Which runs were already announced to the destinations, so that two replicas do not announce one twice | `runs_days` |
| `ai_usage` | Tokens and cost of the assistant, for each person, model and day | `runs_days` |
| `samples`, `sample_chunks` | Runner samples, as they arrive and sealed | `samples_days` |
| `job_logs`, `log_chunks` | Index of stored job logs and the excerpts that search reads | `logs_days` |
| `chunk_embeddings` | Vectors of those excerpts, when embeddings are on | With the excerpt |
| `blob_refs` | Address, size and kind of each stored object | With the log it belongs to; the hourly sweep then deletes the object |
| `e2e_runs`, `e2e_tests`, `e2e_media` | Results, error text, steps and the index of screenshots and videos | `e2e_days` |
| `interface_runs` | Which controls the tests of a run used, and the accessibility problems of its pages | `e2e_days` |
| `test_quarantine` | Muted tests: who, when, why | When a person lifts it |
| `audit` | The audit log | `audit_days` |
| `audit_actors` | The salt that ties a name to its rows in the audit log | With the last of those rows |
| `audit_head`, `audit_marks` | The last hash of each chain; how far each audit stream has sent | Never; one row for each organization and stream, no person in it |
| `ai_conversations`, `ai_messages` | Questions and answers of the assistant | The organization's `retention_days`, or when the person deletes them |
| `ai_turns` | An answer that is being written | Minutes |
| `sessions` | Signed-in people and personal API tokens: name, subject, hashed session id; GitHub token encrypted | At sign-out, or after `session.ttl_minutes` (12 hours); the row behind an API token ends with that token, at the latest after `tokens.max_days` |
| `login_states`, `device_flows` | A sign-in that is in progress | 10 and 15 minutes |
| `mcp_sessions` | Connected agents | An hour without a call |
| `identity_links` | Which GitHub account belongs to a person of a sign-in provider: issuer, subject, login and day | When an administrator releases it, or the person is erased |
| `identity_revocations` | People whose sessions were ended | When no older session can be valid |
| `scim_users`, `scim_groups`, `scim_group_members` | The directory that the identity provider writes | When the provider deletes them |
| `api_tokens` | Name, owner, scopes and SHA-256 of each token | `audit_days` after it was revoked or expired |
| `service_accounts` | Accounts for automation | When an administrator deletes them |
| `settings_versions` | Every version of the settings and bindings, with who changed them | Kept, because it is the way back to an older version |
| `user_preferences` | Followed repositories, view settings and dashboards of a person, under a hash of the login | When the person is erased |
| `shared_dashboards` | Dashboards that everybody on the server sees: name, layout and the repositories of its panels, no person | When somebody with `share_dashboards` deletes it |
| `run_follows` | Which runs a person follows, what was last seen of each and the destinations that hear how it ends, under a hash of the login | A day after the run ended, or when the person stops following it |
| `webhook_deliveries` | Ids of handled deliveries | 48 hours |
| `jobs` | Background work: ids, never content | When done; a failed one after 14 days |
| `cache_entries` | Answers of GitHub, and what each job did with its caches as its log told, in local mode only | The oldest first, above 256 MB; job logs already above 128 MB |
| `schema_migrations` | Versions of the schema | Never |
| `server_beat` | One row: when a server last wrote to this database, and a counter, by which a server notices a database that was brought back from a backup | Never |

## Limits of a request

A team server bounds every route (`LimitRequests` in `internal/server/guard/limits.go`, `LimitAuth` in `internal/server/guard/security.go`). Local mode has one person and only the limits on size and time.

| What | Limit | Answer |
| --- | --- | --- |
| Requests of one address | 500 per second, burst 5,000 | `429` |
| Requests of one session or token | 50 per second, burst 600 | `429` |
| Requests of one address answered at the same time | 1,024 | `429` |
| Requests of one session or token answered at the same time | 64 | `429` |
| All requests answered at the same time | 4,096 | `503` |
| Body | 1 MiB; the routes that machines write to have their own, 25 MiB at the most (the webhook) | `413` |
| Headers | 64 KiB | `431` |
| Time to ask | 10 seconds to send the headers, 30 seconds for the whole request | The connection closes |
| Time to answer | 28 seconds for the server to answer, 30 seconds until the caller has the answer | `504` with the code `timed_out`, then the connection closes. A read says when to ask again and goes on from what was read; a change says that part of it may have happened |
| Reading that goes on behind an answer | A run 5 minutes, 64 runs at a time per poller; the runs of a statistics page 15 minutes, four reads of a kind at a time | It ends, and the next request goes on from what was read |
| Live stream | Ends when its reader takes nothing for 15 seconds, however slow it reads otherwise, and at the next ping when the session is over | The connection closes and its place is free |

Some routes have a time of their own (`internal/server/patience.go`), because their work is long by nature: 10 minutes for a video, a trace and a recording of a test, 5 minutes for the check of the audit log and 30 minutes for its download, 16 minutes for an erasure, and 11 minutes for a turn of the assistant. A change goes on when its caller leaves, so that it is never half done because somebody closed a page, and it still ends with the time of its request.

Some routes are stricter: sign-in and the changes of an administrator (2 per second for each address, burst 60), samples, webhook deliveries, reports and SCIM (10 per second for each address, burst 20). The routes that machines write to count by address and not by token, because many jobs share one token.

A refusal carries `Retry-After`, counts in `mitoshi_requests_refused_total` by reason, and a `429` goes to the audit log as `ratelimit.request`, rate limited itself. `/healthz` and `/readyz` always pass, so a flood cannot make the orchestrator restart a server that works; all the probes of one second share one question to the database.

What these limits do not do: every replica counts for itself, everybody behind a proxy that is not in `trusted_proxies` counts as one address, and a flood from many addresses is for the network in front of the server to stop.

## Audit log

Authentication, policy decisions, admin changes, denied credentials, cross-site write refusals, throttling, retention sweeps and webhook events are written to the audit log, each with the request id and the client address ([what is recorded](GOVERNANCE.md#what-is-recorded)). Denials are rate limited. A change of an administrator whose entry cannot be written answers `500` (`TestSettingsPatchFailsClosedWhenTheAuditWriteFails`); any other entry that cannot be written leaves a warning in the log of the server.

The table is append-only for the app role (no `UPDATE` or `DELETE` grant) and guarded by triggers that refuse changes and truncation. An entry names the person by the subject at the sign-in provider and the GitHub login, never by a token; the client address is the one the trusted proxies forward.

## Threat model (STRIDE)

| Threat | Example | Control |
| --- | --- | --- |
| Spoofing | Forged webhook; a job pushing samples for another run; stolen session | Webhook HMAC checked in constant time; OIDC token with issuer and audience pinned, run identity from claims; signed cookies with Secure under HTTPS; short-lived installation tokens |
| Tampering | Editing history or audit rows; a malicious step name altering the UI | Append-only audit with grants and triggers; the app role cannot rewrite the audit table; text from CI is shown as text, in a page that runs only the scripts of the server |
| Repudiation | A user denies viewing a private run | Each allowed decision of a request is in the audit log with the person, the action and the repository (`TestAuditRecordsEveryDecision`); refused ones are too, up to 30 at once and then one a second for each caller and action (`TestDeniedDecisionsAreAuditedButRateLimited`). Which run was opened is not, and a check that repeats by itself writes nothing: that of an open stream, and that of a list that leaves out what a person may not read |
| Information disclosure | Tenant A reads tenant B; secrets in samples; token to the browser | Forced RLS with maintenance exception; samples hold process names only; job logs are stored only when `platform.logs.index` is on, under a tenant-scoped key, KMS-encrypted on S3, with only an excerpt indexed; token never leaves the server; an answer is compressed only for the dashboard itself, so its size tells another site nothing (BREACH) |
| Denial of service | Flooding a route, ingest or the webhook | [Limits of a request](#limits-of-a-request) on every route, per-run sample caps, bounded in-memory store |
| Elevation of privilege | App role writes everywhere; a compromised pod | Read-only GitHub permissions; app role without `BYPASSRLS`; non-root, read-only filesystem, no capabilities, seccomp, configure explicit GitHub CIDRs for egress |

## Supply chain

- GitHub Actions in this repository are pinned to commit SHAs.
- Dependencies are permissive only (MIT, BSD, Apache-2.0, ISC). A release stops when a Go module or a package of the dashboard has another licence (`tools/release/archives.sh`, `tools/release/web-sbom.sh`). The Postgres driver is `pgx` (MIT).
- Binaries are static (`CGO_ENABLED=0`, `-trimpath`) in a distroless non-root image. A release is started by hand and builds the dashboard from its lockfile. It has signed archives, image signatures, provenance, and SBOMs of the program and of the dashboard. [Verify the evidence](VERIFY.md) before use.
- Dependabot proposes the updates (Go, npm, Bun, GitHub Actions, Docker, Docker Compose and Helm). The maintainers review and merge them.

## Control mapping

| Framework | Requirement | Where it is met |
| --- | --- | --- |
| SOC 2 CC6 (logical access) | Least privilege, authentication, tenant separation | Read-only App permissions, OAuth identity checked against GitHub, OIDC for machines, forced RLS, app role without bypass |
| SOC 2 CC7 (operations and monitoring) | Detect and respond to anomalies | Append-only audit log, `/healthz` and `/metrics`, vulnerability reporting through SECURITY.md |
| SOC 2 CC8 (change management) | Controlled, reviewed changes | CI with race detector and Postgres suite, pinned actions, forward-only versioned migrations, tagged releases |
| LGPD art. 6 (minimisation, purpose) | Collect only what is needed | Samples hold process names, and no logs, arguments, secrets or source. Job logs are stored only with a blob store, by default those of failed jobs, for 7 days. Logins, free text and identifiers may contain personal data |
| LGPD art. 15-16 (end of processing) | Delete when the purpose ends | Daily retention sweep with configurable windows for runs, samples, logs and audit, plus on-demand erasure; retention of the audit log is by age, not by person; backups stay with the operator |
| LGPD art. 18 and 46 (rights, security) | Access, deletion, safeguards | Audited admin erasure of a person, a repository or an organisation with a dry run and a typed confirmation ([Governance](GOVERNANCE.md#data-erasure)); a person's audit rows are pseudonymised so the hash chain still verifies. Operators still assess requests against backups, exports and the identity provider, which the server does not reach |

These mappings describe how the controls line up; they are not a certification.
