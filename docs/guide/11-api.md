# HTTP API

The portal uses the same JSON API that you can call. The reference with every shape is [CONTRACT.md](../CONTRACT.md#http-api); this page is how to use it.

## Try it

Start the server in one terminal:

```sh
mitoshi serve --repo owner/name
```

Ask in another one:

```sh
api=http://127.0.0.1:7788/api
curl -s "$api/runs?repo=owner/name&limit=5"
curl -s "$api/run/diagnosis?repo=owner/name&id=123"
```

Right after the start the list can be empty for a second or two, because the server reads the repository then: ask again. `id` is that of a run in the first answer. `attempt` names one attempt of the run; without it you get the newest. An answer is plain JSON, never wrapped.

## One call for each question

| You want to know | Ask |
|---|---|
| Which runs there are, newest first | `GET /api/runs?repo=owner/name&limit=50` |
| The same over every repository you can read, in one answer | `GET /api/fleet/runs?limit=50` |
| The jobs and steps of a run, and how long each took | `GET /api/run?repo=owner/name&id=123` |
| Why a run failed | `GET /api/run/diagnosis?repo=owner/name&id=123` |
| The same as a prompt for an agent | `GET /api/run/analysis?repo=owner/name&id=123&format=prompt` |
| The log of a job, as text. The ids of the jobs are in the answer of `/api/run` | `GET /api/run/logs?repo=owner/name&id=123&job=456` |
| Where a word is in the logs that were read so far | `GET /api/logs?query=panic%20repo:owner/name` |
| Which tests fail, are slow or are flaky | `GET /api/tests?repo=owner/name&since=7d` |
| How long jobs wait for a machine | `GET /api/queue?repo=owner/name&since=7d` |
| What the runs cost | `GET /api/cost?repo=owner/name&since=7d` |
| What to change, with what it saves | `GET /api/tuning?repo=owner/name&since=7d` |
| Which pull requests are red | `GET /api/prs?repo=owner/name` |
| Every change as it happens | `GET /api/stream?repo=owner/name`, with `curl -N` |

`since` and `until` take a time (`2026-12-01T00:00:00Z`) or how far back (`24h`, `7d`). A long list comes in pages: while the answer has `next`, there is more, and the same call with `cursor=` and that value gets it. `/api/runs` gives 200 at most: `until=` with the time of the last one gets older ones. `coverage` in an answer says from how many runs or logs it was made. A team server wants a token with each call: `curl -H "Authorization: Bearer $TOKEN" ...` ([Authentication](#authentication)).

## Endpoints

| Endpoint | Returns |
|---|---|
| `GET /api/config` | Mode, followed repositories, signed-in user, features, dashboard panels, destinations (`sinks`), exports |
| `GET /api/setup` | Where the GitHub token came from, its scopes and rate limit (never the token) |
| `POST /api/refresh` | Local server: sync the named repositories from GitHub once (`?repo=o/a,o/b`), deduplicated and rate-limited to one sync per repository every 5 seconds; with one repository, `id` and `attempt` it asks for that run alone, with `pull` for that pull request, and with `look` it lists again only the repositories whose time has come; `next_s` says after how many seconds it is worth asking again |
| `POST /api/runs/read` | Local server: read a few finished runs of a window that nobody opened yet, at most 10 at a time, newest first; `failed=true` keeps to the failed ones. Answers how many it started and how many are left |
| `GET /api/findings` | Findings grouped by detector, repository, workflow and target, with savings per week, trend and `new`; `coverage` says how many runs were analysed |
| `GET /api/failures` | Why the runs of a window failed: the causes, grouped across repositories, and which runs, jobs and steps each hit; never calls GitHub, and `coverage` says how many failed runs were read |
| `GET /api/sync` | How fresh the stored runs of each repository are (`synced_at`, `syncing`, `stored`) and why the last reading of one failed (`problem`); never calls GitHub |
| `GET /api/runs` | Run summaries of a repository, newest first; `ref=default\|pr\|other` keeps one class of ref |
| `GET /api/cost` | Billable minutes and cost of the recent runs of a window, per repository, workflow and runner class, with a daily trend, the top cost drivers and `format=csv` |
| `GET /api/cost/window`, `/api/cost/month` | What every finished run of a window cost by day, with an estimate for the runs whose jobs were not read, what was lost, and the cost of a merged pull request; the calendar month with its forecast and budget |
| `GET /api/trends/fleet` | Duration, success and results of every repository and workflow over time against the period before, and the runs at which a workflow got slower or faster |
| `GET /api/delivery` | Deployment frequency, lead time, change failure rate and time to restore, with the definition of a deploy each of them used and the lists they were counted from |
| `GET /api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners`, `/api/tuning/storage` | Where the machine time went and what to change; the model of one workflow and what a change would do to it; the runner each job needs; caches and artifacts. See [What to change](28-tuning.md) |
| `GET /api/stats` | Jobs (usual time as `p50`, slowest 5% as `p95`, failures) and runners (time, billed minutes, cost) of the recent runs of a window |
| `GET /api/queue` | Waiting time (usual as `p50`, slowest 5% as `p95`, longest) and run time per runner label and per repository, and concurrent running and waiting jobs per runner label over the window, with the self-hosted runners online and busy when the token can list them |
| `GET /api/queue/plan` | The wait by weekday and hour, and the wait each runner label would have had with another number of runners |
| `GET /api/tests` | Slowest, most failing and flakiest tests of the recent runs, read from JUnit artifacts and [vtc run records](26-vtc.md), with the vtc cache totals |
| `GET /api/tests/timings` | The timing file [vtc](26-vtc.md) reads, built from the vtc run records of one repository and branch |
| `GET /api/flaky` | Tests that failed and passed on the same commit, flakiest first, with flip rate and last seen; the quarantined ones come apart |
| `GET /api/flaky/history` | Every run a test appeared in, newest first, with the commits that flipped |
| `GET /api/flaky/quarantine` | The tests set aside: who, why and until when, the ones that are over included |
| `PUT` / `DELETE /api/flaky/quarantine` | Admin only: set a test aside, change its reason or its end, or lift it; audited |
| `POST /api/admin/erasure/user`, `/repo`, `/org` | Admin only: count (`dry_run`) or run the erasure of a person, a repository or an organisation; a real run needs `confirm` with the name and is audited with counts only |
| `GET /api/run` | One run view: jobs, steps, shards, analysis |
| `GET /api/run/samples` | Runner samples of one job |
| `GET /api/run/analysis` | The analysis as JSON, or `format=md` or `format=prompt` |
| `GET /api/run/logs` | The log of a completed job, as text |
| `GET /api/logs`, `GET /api/logs/around` | Search of the job logs the server has, and the lines before and after one of them |
| `GET /api/run/cache` | What each step did with a cache: a hit, a partial hit, a miss or a save, with its key, size and time |
| `GET /api/run/diagnosis` | Failures, annotations and delivery issues |
| `GET /api/run/graph` | Jobs and `needs:` edges of a run |
| `GET /api/trends` | Duration points per run, oldest first |
| `GET /api/overview` | Repository cards and a summary; each card says its health with the rule behind it and what its runs did slot by slot; `org=` keeps one organization |
| `GET /api/me/preferences`, `PUT /api/me/preferences` | The signed-in person's workspace: organization, favourites and dashboards |
| `GET /api/dashboards`, `GET /api/dashboards/{id}` | Team server: the dashboards that everybody sees, and one of them with its panels |
| `PUT` / `DELETE /api/dashboards/{id}` | Share, change or remove one; needs `share_dashboards`, and the version it was made from, so nobody overwrites the change of somebody else; audited |
| `GET /api/follows`, `POST /api/follows`, `DELETE /api/follows` | The runs the signed-in person [follows](03-the-portal.md#follow-a-run): how far each one is and how it ended, and the destinations that can be told; `POST` takes `{"repo","id","sinks"}` |
| `GET /api/prs`, `GET /api/pr` | Pull requests with check rollups |
| `GET /api/pr/runs` | The workflow runs of the branch of a pull request, commit by commit |
| `GET /api/pr/files`, `GET /api/pr/context` | Changed files with patches; closing issues and review state |
| `GET /api/run/e2e/compare`, `/api/pr/e2e` | What a run, or the runs of a pull request, did to the tests: new, known and fixed failures, flaky tests, tests that were added or are gone |
| `GET /api/run/interface`, `/api/run/interface/view` | Which controls of the [interface](30-interface-and-accessibility.md) the tests of a run used, the views no test opened and what the run changed; one view with the places of its controls. The first takes `format=csv` |
| `GET /api/run/a11y` | The accessibility problems of the pages that the tests of a run checked: new, known and fixed. Takes `format=csv` |
| `GET /api/pr/interface` | What the runs of a pull request changed: new controls without a test, new accessibility problems |
| `GET /api/interface` | The share of controls in use over time, the views that tests use least and the rules that come back, each row with the run it was read from; `format=csv` with `list=runs`, `views` or `rules` |
| `GET /api/run/workflow` | Workflow file of a run at its commit |
| `GET /api/run/artifacts` | Artifacts a run uploaded (metadata; downloads stay on GitHub) |
| `GET /api/run/e2e` | The [tests](27-end-to-end-tests.md) of a run, of any stack: totals, shards, files, the first 5,000 tests and failure groups; `format=csv` gives all its tests |
| `GET /api/run/e2e/tests` | The tests of a run that a filter takes, a page at a time |
| `GET /api/run/e2e/causes` | Why the tests of a run failed, each cause with the text of one failure. Needs `export` |
| `GET /api/run/e2e/test`, `/api/run/e2e/media` | One test with its attempts, errors, steps and media; the bytes of one media item. Need `export` |
| `GET /api/run/e2e/replay` | The [steps](27-end-to-end-tests.md#replay-a-test) of one recorded attempt with their errors, pages, console and requests ([REPLAY.md](../REPLAY.md)). Needs `export` |
| `GET /api/run/e2e/timeline` | One lane per machine and worker slot, and how long the run would take on another number of machines |
| `GET /api/e2e` | Stored runs with tests, pass and flaky rate, trend by day or hour with the size of the suite. This and the next four rows take `format=csv` and the [same filters](../CONTRACT.md#filters-of-the-test-lists): workflow, branch, stack, project, tag, system and author |
| `GET /api/e2e/suites` | Each stack of each repository: how many of its runs failed or were flaky, its time and its size |
| `GET /api/e2e/specs`, `/api/e2e/tests` | Test files and tests, slowest, most failing or flakiest first; a list of tests in one of these orders holds only the tests that have a time, failed or are flaky |
| `GET /api/e2e/errors`, `/api/e2e/errors/tests` | The most common errors with their counts, first and last time and newest run; the tests that had one of them. The text needs `export` |
| `GET /api/e2e/history` | Past results of one test, newest first, and the same test under each project |
| `GET /api/run/annotations` | Check-run annotations of the jobs of a run |
| `GET /api/stream` | Server-Sent Events: run lists and run views as they change, an `answer` event when GitHub was asked behind an answer you got and it has changed, and a `follows` event when a run you follow changed; `answers=true` gives those two alone |
| `GET`, `POST /api/tokens`, `DELETE /api/tokens/{id}` | Your own API tokens: list, create (the secret is shown once), revoke ([AUTH.md](../AUTH.md#api-tokens)) |
| `GET /api/admin/tokens`, `DELETE /api/admin/tokens/{id}` | Admin only: every token, and revoke any |
| `GET`, `PUT`, `DELETE /api/admin/service-accounts[/{name}]`, `POST .../{name}/tokens` | Admin only: service accounts and their tokens |
| `POST /api/ingest` | Sampler push (NDJSON) |
| `POST /api/webhook` | GitHub webhook, server mode only |
| `GET /badge/{owner}/{repo}.svg` | The [badge](27-end-to-end-tests.md#a-badge-for-a-readme) of the browser tests: public, for the repositories the configuration lists |
| `GET /card/run/{owner}/{repo}/{id}/{attempt}.png`, `/card/pr/{owner}/{repo}/{number}.png`, `/card/repo/{owner}/{repo}.png`, `/card/mitoshi.png` | The picture of the [card of a link](03-the-portal.md#the-card-of-a-link): of what anybody who reaches the server may read, and the general one for everything else |
| `GET /healthz`, `GET /readyz`, `GET /metrics` | Liveness, readiness (database ping) and Prometheus text |

## How fresh an answer is

A `GET` is answered at once from what the server has, also after a restart, and GitHub is asked behind the answer. Only what was never read is waited for, the list of the runs of a repository for 1.5 seconds at most, and as long a run that was still going when it was last read: `GET /api/run` never says that a run goes on when the server knows its end. An answer about a run or a pull request says in `at` when GitHub last confirmed it, and in `reading` how many checks go on. A script that needs what GitHub says now sends the header `Mitoshi-Read: fresh`: the answer then comes after GitHub was asked. With `Mitoshi-Read: ahead` GitHub is never asked: the answer is what the server has, or an empty `204` with the header `Mitoshi-Held: no` when a part of it is missing.

```sh
curl -s -H 'Mitoshi-Read: fresh' "http://127.0.0.1:7788/api/pr?repo=owner/name&number=42"
```

When the runs of a repository are still not known after that time, the answer comes without them and says so in two headers: `Mitoshi-Unread: pending`, and `Retry-After` with the seconds after which to ask again. `paused` says that the limit of GitHub holds the reading back, and `refused` that GitHub did not give the runs; without `Retry-After` another try would end the same. An empty list without `Mitoshi-Unread` means that the repository has no runs.

## Errors

Every error is `application/problem+json` (RFC 9457) and every response carries `X-Request-Id`:

```json
{"type":"https://mitoshi.versatile.sh/problems/not_found","title":"Not Found","status":404,"detail":"not found","code":"not_found","instance":"/api/run","request_id":"..."}
```

`code` is one of `not_found`, `forbidden`, `unauthenticated`, `rate_limited`, `upstream_unavailable`, `timed_out`, `bad_request`, `too_many_values`, `not_linked`, `conflict`, `internal`. `rate_limited` is 429 and adds `retry_after_s`. `timed_out` is 504: the answer was not ready within 28 seconds. After a `GET`, `retry_after_s` says when to ask again, and that request goes on from what was read so far. After a change there is no `retry_after_s`: part of it may have happened, so look before you repeat it. A job log requested before the job completes is `409 not_ready` (log endpoint), described in [DIAGNOSIS.md](../DIAGNOSIS.md). The files of a browser test add `expired`, `disabled`, `too_large`, `unsupported`, `damaged` and `503 not_ready`, which says when to ask again ([CONTRACT.md](../CONTRACT.md)).

A read refuses a parameter that it does not take, so that a mistyped name is never taken for an answer. The `detail` says which name was meant, or which ones there are:

```text
unknown parameter "limt", did you mean "limit"?
limit must be a whole number from 1 to 200, not "100000"
```

## Authentication

| Mode | How a call is authorized |
|---|---|
| `serve`, `watch` | No sign-in, loopback only. With `--allow-remote`, open the one-time URL once to get a cookie |
| `server` | A session cookie from `/auth/login`. Without a valid session the answer is `401`. With an identity provider, until the GitHub account is linked the answer is `403`. Each endpoint needs an action of the policy ([auth and access](07-auth-and-access.md)) |
| Sampler ingest | `Authorization: Bearer <OIDC token>` in server mode; a per-process token in local mode; an `ingest` API token in either |
| Scripts and automation | `Authorization: Bearer mts_...`, an API token with `read`, `ingest`, `metrics` or `admin` scopes, optional repository limits and a required expiry. It can do what its scopes and its owner's role both allow ([AUTH.md](../AUTH.md#api-tokens)) |

The GitHub token never leaves the server and no endpoint returns it.
