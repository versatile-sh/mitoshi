# Configuration

mitoshi works with no configuration. Add `mitoshi.yaml` (or `.json`) to the repository root, or pass any file with `--config`, to tune detectors, add your own rules, plug in external detectors, send notifications and lay out the dashboard.

- `serve`, `watch` and `analyze` read `--config <file>`; without it they use `mitoshi.yaml`, `.yml` or `.json` in the working directory when one exists.
- `server` reads the path from the `actions_config` key of its JSON config file (it already uses `--config` for that file).
- Editor completion: point your editor at [`config.schema.json`](config.schema.json).
- Decoding is strict. An unknown key, a wrong type or an invalid value stops start-up with every problem listed as `file:line: message`.
- The YAML dialect is a strict subset: block mappings and sequences, flow `{}` and `[]` (also over several lines), plain, single and double quoted scalars, comments. Anchors, tags, block scalars (`|`, `>`) and tabs are rejected. A value that starts with `>` or `|` must be quoted. JSON is accepted unchanged.

## A change takes effect at once

`mitoshi serve` and `mitoshi server` follow the file. A saved change is in force about two seconds later, without a restart, and an open page stays open. `kill -HUP <pid>` reads the file now, also when nothing about it seems to have changed. The other commands read it once, when they start.

- A run that is open is analysed again at once, and an older one when its page is opened. Insights count a run that was analysed before the change as not read: the newest ones that had findings are analysed again when the page opens, the others when you ask that page for more. Until then the list of runs says how many findings a run had before. Why a run failed does not depend on this file, so the failures stay.
- Everything is checked before anything changes. A file with a mistake changes nothing: the last good configuration stays in force, and the log and Settings name every line that is wrong.
- What a key held before is let go of. A destination of alerts that is gone from `sinks` sends nothing more, an export that is gone stops, and a repository that is gone from `repos` is no longer followed, unless `--repo` names it.
- A new destination hears only of runs that end after it appeared, so a change never replays history. An alert that a `pagerduty`, `opsgenie` or `incident_io` destination opened is still closed after the destination changed, as long as it keeps its `name`.
- A flag wins over the file: `--fast`, `--slow`, `--sync`, `--github-budget` and `--repo`. A change of a key that a flag overrides is named in the log and in Settings.
- On a team server that keeps its settings in the database, the [stored sections](#mode-and-settings) win where they win at the start: a section the file does not set.
- The variables of a process do not change while it runs. For a secret that is exchanged without a restart, name a file with the `*_file` form of the key: it is read again for every message.
- Each change that was applied is one `settings.file` entry of the audit log, with the names of the keys and the SHA-256 of the file.

These wait for a restart, and say so in the log and in Settings:

| Key | Why |
| --- | --- |
| `github.actions.write`, `github.actions.approve` | the access token of the dashboard and its write routes are made at the start |
| `polling.sync` | the pollers are made at the start |
| Every key of the server's own file (`mitoshi server --config`) | it is read at the start; the file that its `actions_config` names is followed |

An editor may write the file in place or replace it, and the file may appear after the start or be a symlink, so a volume of a Kubernetes ConfigMap is followed. Kubernetes does not update a file that is mounted with `subPath`. A process that was started in a terminal still stops when that terminal closes, which is what the same signal means there; a service, a container and `nohup` keep running.

## Example

```yaml
thresholds:
  PAR001: { ratio: 1.5, gap_s: 45 }
  REG001: { pct: 25 }
disable: [PAR004]

rules:
  - id: ORG001
    title: "Docker build without cache"
    when: { step_name: "(?i)docker build", duration_s: ">120" }
    severity: medium
    action: "Use cache-from"

sinks:
  - { type: webhook, url_env: MITOSHI_HOOK_URL, on: [failure, regression] }
  - { type: slack, url_env: MITOSHI_SLACK_URL, on: [failure, "finding:high"] }
  - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }

exports:
  prometheus: { enabled: true }

dashboard:
  panels:
    - { id: runs, type: runs, span: 8 }
    - { id: trend, type: trend, repo: acme/app, span: 4 }

features: { prs: true, logs: true, diagnosis: true, graph: true, cards: true }

repos: [acme/app]
polling: { fast_s: 3, slow_s: 15, reconcile_s: 600, idle_max_s: 300, hook_window_s: 900, sync: on-demand }
```

## thresholds

`thresholds.<DETECTOR>.<key>` overrides one number. A key that is not named keeps its default, and a file without `thresholds` changes nothing.

| Detector | Keys | Default |
| --- | --- | --- |
| PAR001 uneven split | `ratio` (>= 1), `gap_s` (> 0) | 1.25, 30 |
| PAR004 one long step | `ratio` (0 to 1), `min_s` (>= 0) | 0.5, 120 |
| PAR006 waiting for a machine | `min_s` (> 0) | 60 |
| QUE001 long waits, of the slowest 5% of the jobs | `p95_s` (> 0), `min_jobs` (whole, >= 1) | 120, 3 |
| REL003 close to the time limit | `ratio` (0 to 1) | 0.85 |
| REG001 slower than usual | `pct`, `min_s`, `history_runs` (whole, 1 to 100) | 15, 20, 10 |
| REG001, severity high | `high_s`, `high_pct`, `high_pct_s` (> 0) | 300, 100, 60 |
| REG001, severity medium | `medium_s`, `medium_pct`, `medium_pct_s` (> 0) | 120, 50, 20 |
| CST001 cost | `budget_usd` (>= 0, 0 is off) | 0 |
| CAC001 cache cost | `step_min_s`, `total_min_s` (>= 0) | 30, 60 |
| RES001 idle machine | `min_job_s` (>= 0), `cpu_avg_pct` (0 to 100), `min_cores` (whole, >= 1) | 120, 25, 4 |
| SET001 getting ready | `share` (0 to 1), `min_job_s` (>= 0) | 0.25, 60 |
| any detector | `min_saving_s`: drop findings that save fewer seconds (findings with unknown savings stay) | off |

A job or step that is slower than usual gets its severity from the time it lost, now minus usual, and the percentage only helps:

- `high` when it lost `high_s` seconds or more, or when it took at least `high_pct` percent longer than usual and lost `high_pct_s` seconds or more.
- `medium` by the same two ways, with `medium_s`, or `medium_pct` and `medium_pct_s`.
- `low` for the rest of what passes `pct` and `min_s`.

So a step that went from 2 s to 47 s is `medium`, and a job that lost ten minutes at 40% is `high`.

RES002, RES003 and RES004 (saturation) and PAR002, PAR005 have no tunable number yet: they accept only `min_saving_s`, and `disable` switches them off. An unknown detector or key is an error that lists the allowed keys. `disable` takes detector ids, including your own rules and external detectors.

## cost

```yaml
cost:
  prices:
    ubuntu-latest: 0.006
    my-gpu-runner: 0.4
```

`cost.prices` maps a runner label (case-insensitive) to USD per billed minute and overrides the GitHub hosted list price used for `cost_usd` of runs and of the overview. A family key (`linux`, `windows`, `macos`) prices the unsized runners of that family. Self-hosted runners cost 0 unless one of their labels is priced. Values must be >= 0. The overview, the run list and the detectors (`cost_usd`, the CST and PAR005 findings) all read these prices through `internal/cost`. The [CI cost](guide/25-ci-cost.md) page does not read them: it uses the price table edited in Settings, which starts from the same list prices below.

### Monthly budget

`cost.budget` says what a calendar month may cost, in US dollars and in UTC. The [CI cost](guide/25-ci-cost.md) page holds the spend of the month and its forecast against it.

```yaml
cost:
  budget:
    monthly_usd: 400
    repos:
      acme/shop: 120
```

| Key | Meaning |
| --- | --- |
| `monthly_usd` | Every repository together, from 0 to 10000000. 0 is no budget |
| `repos` | Budgets of single repositories, by `owner/name`. They are held against the spend of that repository and are not added to `monthly_usd` |

An administrator can set the same budget on the page. What is saved there wins over the file, because it is stored with the price table and keeps its versions. It is a figure to look at: nothing is stopped when it is reached. The budget of a single run is the threshold `budget_usd` of [CST001](#thresholds).

### List prices

Without an override, a billed minute costs the GitHub-hosted list price of the runner, verified on 2026-12-18 against https://docs.github.com/en/billing/reference/actions-runner-pricing (USD per minute, public-repository discounts not applied):

| Runner | 2 cores | 4 | 8 | 16 | 32 | 64 | 96 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Linux x64 | 0.006 | 0.012 | 0.022 | 0.042 | 0.082 | 0.162 | 0.252 |
| Linux arm64 | 0.005 | 0.008 | 0.014 | 0.026 | 0.050 | 0.098 | none |
| Windows x64 | 0.010 | 0.022 | 0.042 | 0.082 | 0.162 | 0.322 | 0.552 |
| macOS | 0.062 standard | 0.077 large | 0.102 xlarge | | | | |

Windows arm64 runners are priced as Windows x64.

## rules

A rule compiles to a detector. No code runs.

| `when` field | Meaning |
| --- | --- |
| `step_name`, `job_name` | RE2 regular expression, matched anywhere in the name (max 256 characters) |
| `conclusion` | one value or a list: `success`, `failure`, `cancelled`, `skipped`, `timed_out`, `neutral` |
| `duration_s` | seconds of the step, or of the job in a job rule |
| `pct_of_job` | step seconds over job seconds, times 100 (step rule only) |
| `cpu_p95`, `mem_peak_pct` | from runner samples, inside the step window (or the whole job in a job rule); a rule that uses them needs samples |
| `queue_s` | seconds the job waited for a runner |

Numeric fields take a quoted comparison: `">120"`, `">=10"`, `"<5"`, `"<=5"`, `"=="`, `"!="`. A bare number is an error. All fields of one `when` must hold.

A rule is a step rule when it uses `step_name` or `pct_of_job`, else a job rule. `id` must start with a capital letter and not collide with a built-in detector. `severity` is `critical`, `high`, `medium`, `low` or `info`. Findings carry `"source": "rule"`.

## detectors (external)

```yaml
detectors:
  - exec: ./tools/my-detector
    args: ["--strict"]
    id: EXT:mine
```

- The program gets one JSON line on stdin: `{"schema":"mitoshi/external/1","run":...,"history":[...],"samples":{...},"now":...,"config":...}` (types of `internal/model`).
- A job with `"kept":true` ran in [an earlier attempt](CONTRACT.md#the-jobs-of-a-run-that-was-started-again) of the run: leave it out of every sum.
- It prints one finding JSON object per stdout line (`target`, `title` and `severity` are required; unknown fields are rejected).
- Budget 5 s, stdout at most 1 MiB, at most 500 findings. No shell. The environment holds only `PATH`, `LANG`, `LC_ALL`, `TZ` and `MITOSHI_EXTERNAL=1`; no token reaches it.
- Findings are tagged `"source": "external"`; links and action params are dropped, strings are clipped, ids are recomputed.
- A timeout, a non-zero exit or invalid output produces one `info` finding that says why, and no other output of that run. Results are cached per distinct input.
- A relative `exec` with a path separator is resolved from the directory of the config file.
- External detectors run only from a file passed with `--config`. A file found by name in the working directory that declares them is refused, so cloning a repository never runs its programs.

## sinks

The places that hear of a run. The interface calls them destinations.

| Key | Meaning |
| --- | --- |
| `type` | `webhook` (signed JSON), `slack` (incoming webhook, `{"text": ...}`), `teams` (a card, see [Microsoft Teams](#microsoft-teams)), `generic` (unsigned JSON), or the incident tools `incident_io`, `pagerduty` and `opsgenie` (see [EXPORT.md](EXPORT.md#incident-tools)) |
| `url_env` | name of the environment variable that holds the URL. The URL is a secret and cannot be written in the file. It must be `https` (`http` only for loopback). Optional for `pagerduty` and `opsgenie`, which have a default endpoint |
| `url_file` | in place of `url_env`: the path of a file that holds the URL and nothing else, relative to the configuration file. It is read again for every message, so the address can be exchanged while the server runs. `token_file`, `routing_key_file` and `secret_file` do the same for the keys below |
| `token_env` | `incident_io` and `opsgenie`: variable with the API token, required |
| `routing_key_env` | `pagerduty`: variable with the Events v2 routing key, required |
| `secret_env` | webhook only: variable with the signing secret, default `<url_env>_SECRET`. A webhook with `url_file` has no default: name `secret_env` or `secret_file`. Start-up fails when the secret is empty |
| `on` | `failure` (conclusion failure or timed out), `regression` (a REG001 finding), `finding:<severity>` (a finding at or above it), `broken_test` and `flaky_rate:<0-99>` (see [Browser tests](#browser-tests)); default `failure` |
| `repos` | the repositories the destination is told about, at most 200: `owner/name`, or `owner/*` for every repository of an owner. Without it the destination takes every repository the server follows, whichever organization owns it. An empty list is an error |
| `name` | label in logs and in the interface; two destinations cannot have the same one |

A server that follows several organizations keeps them apart with `repos`: a run never reaches a destination that does not name its repository, and it does not count toward what that destination makes Mitoshi read.

```yaml
sinks:
  - { type: slack, url_env: ACME_SLACK_URL, on: [failure], repos: ["acme/*"] }
  - { type: slack, url_env: BETA_SLACK_URL, on: [failure], repos: [beta/shop, beta/api] }
```

Delivery:

- A run notifies when it completes, whether or not somebody has it open. A local `serve` reads GitHub on demand by default, and there only the runs somebody opens notify; `--sync background` reports every run. How a [followed run](#followed-runs) ended is told in both modes.
- Only runs that complete after the process started notify, each event once per destination and run attempt, so a restart does not replay history.
- While the [GitHub budget](#a-completed-run) is low, a failed run nobody opened still notifies, with what GitHub's listing says of it. Its findings are then not read: the body carries `"findings_unread": true`, and `regression` and `finding:<severity>` send nothing for it.
- Analysis never waits for a destination: events go to a bounded queue per destination and are dropped when it is full.
- Up to 4 attempts, backoff 1 s, 2 s, 4 s (`Retry-After` honoured, capped at 30 s) on network errors, 408, 425, 429 and 5xx; other 4xx are final. Redirects are not followed. Each attempt has a 10 s timeout.
- Logs name the destination, never the URL.
- [`analyze`](guide/10-cli-tui-mcp.md#analyze) tells the destinations about its run when it runs in a job of GitHub Actions; `--notify=false` stops it. Typed by hand it tells nobody, unless you add `--notify`.

Webhook body (`mitoshi/notify/1`):

```json
{"schema":"mitoshi/notify/1","event":"failure","sent_at":"2026-12-18T12:00:00Z",
 "run":{"repo":"acme/app","id":7,"attempt":1,"workflow":"ci","branch":"main","conclusion":"failure","url":"https://github.com/acme/app/actions/runs/7"},
 "findings":[{"id":"FAIL001:ab12cd34","detector":"FAIL001","severity":"high","title":"...","target":"build/2"}]}
```

`broken_test` and `flaky_rate` add one key each, and their `findings` are empty:

```json
"broken_tests":{"total":1,"tests":[{"id":"9f86d081884c7d659a2feaa0c55ad015","framework":"playwright","spec":"tests/pay.spec.ts",
  "title":"checkout › pays by card","project":"chromium","url":"https://mitoshi.example.com/tests/results/acme/app/test/9f86d081884c7d659a2feaa0c55ad015",
  "failing_since":{"run_id":6,"attempt":1,"sha":"0a1b2c3d4e5f60718293a4b5c6d7e8f901234567","at":"2026-12-18T10:00:00Z"}}]}
"flaky_rate":{"percent":22,"above":20,"flaky_runs":11,"runs":50,"total":1,"tests":[{"id":"...","framework":"playwright","spec":"...","title":"...","flaky_runs":9}]}
```

`tests` has at most ten entries and `total` counts all of them. `url` is there when the server has a `public_url`, `project` when the test has one.

`followed` says how a [followed run](#followed-runs) ended; its `findings` are empty too:

```json
"followed":{"number":1117,"started_at":"2026-12-22T21:10:00Z","ended_at":"2026-12-22T21:31:40Z","duration_s":1300,"jobs_total":28,"jobs_failed":1,
  "first_failure":"test (28), step Run the tests","page":"https://mitoshi.example.com/run/acme/app/50322554217/1"}
```

`first_failure` is there when a job failed, and `page` is the address of the run in this Mitoshi.

Headers: `X-Versatile-Event`, `X-Versatile-Delivery` (same value on every retry, use it to deduplicate), `X-Versatile-Timestamp` (Unix seconds) and `X-Versatile-Signature: sha256=<hex>`, the HMAC-SHA256 of `<timestamp>.<body>` with the secret. Verify in constant time and reject old timestamps:

```go
ok := notify.Verify(secret, r.Header.Get("X-Versatile-Timestamp"), body, r.Header.Get("X-Versatile-Signature"))
```

### Browser tests

`broken_test` and `flaky_rate:<0-99>` look at the [tests](guide/27-end-to-end-tests.md) of the default branch. They are sent when the results of a run are stored, so they come after the `failure` of the same run.

- `broken_test` is sent when a test becomes broken: it failed in at least the last two runs of the default branch that ran it, after one that passed. The runs that fail after that send nothing; the next message about the same test needs a pass and two failures more.
- `flaky_rate:20` is sent when more than 20% of the newest 50 runs had a flaky test. Only runs that can tell count (a JUnit file knows no retries), and there must be 20 of them. It is sent when the rate goes above the number and was not above it at any of the 20 runs before, so a rate that moves around the number sends one message. A rate that is already above the number when you add the event sends nothing until it has come down.
- One run sends at most one message per event and destination. It names up to ten tests, for `flaky_rate` the ones that were flaky in most runs, and says how many more there are.
- A test in [quarantine](CONTRACT.md#quarantine-of-tests) is never reported as broken, and a run in which only such tests were flaky counts as a run without one.
- What was sent follows from the stored results, so a restart repeats nothing. The runs that a server catches up after it was off do count here, unlike for the other events. Without a store that lasts (`--store memory`), the runs that ended before the start are only the history of the next ones.
- A run whose results are read more than 6 hours after it ended is stored and sends nothing. While the GitHub budget is low the results of a run are not read, and that run counts for nothing here.
- Neither event costs a GitHub request: the results are read and stored anyway.

### Followed runs

Somebody who [follows a run](CONTRACT.md#following-a-run) can choose destinations that hear how it ends. The message says the result, the workflow, how long the run took, which job failed first, and links to the run in Mitoshi and on GitHub.

- It goes only to the chosen destinations, whatever their `on` says, and `on` cannot name it: following is a wish of one person for one run.
- A destination can be chosen when it takes the repository of the run. The incident tools (`incident_io`, `pagerduty`, `opsgenie`) cannot: the end of a run is no incident.
- It is sent on a server that reads GitHub on demand too.
- One message leaves for each destination and run attempt, whoever chose the destination, also after a restart and with several replicas. When it cannot be delivered it is tried again every five minutes for an hour, and the follow says so.

### Microsoft Teams

`teams` posts an [Adaptive Card](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/connectors-using) to a webhook of the Workflows app. In Teams, open the menu of the channel, choose **Workflows**, take the template **Send webhook alerts to a channel**, save it and copy the webhook URL into the variable that `url_env` names. The template must be the one that accepts a request from anyone who has the URL: Mitoshi signs in to nothing.

```yaml
sinks:
  - { type: teams, url_env: MITOSHI_TEAMS_URL, on: [failure, broken_test, "flaky_rate:20"] }
```

- The URL holds its own key, so treat it as a password. The address of an Office 365 connector (`*.webhook.office.com`) stops start-up with a message, because Microsoft retired them in May 2026.
- A message is at most 28 KB. A card that would be larger names fewer tests and counts the rest.
- The names of tests, workflows and branches are plain text in the card: Markdown in them is not read. A link is made only from an `https` address.
- An answer of 2xx means that the workflow took the message. What the workflow does with it is in its run history in Power Automate.

## exports

Opt-in export of CI data to Prometheus and OTLP collectors; off unless declared. Read by `serve` and `server`. Like external detectors, `exports` and the destinations with a `token_env` or a `routing_key_env` are refused in a file found by name in the working directory; pass the file with `--config`. Setup, series and payloads are in [EXPORT.md](EXPORT.md).

| Key | Meaning |
| --- | --- |
| `prometheus.enabled` | `true` adds the `mitoshi_ci_*` series to `/metrics` |
| `otlp.endpoint_env` | variable with the base URL of an OTLP/HTTP collector (`https`, or `http` on loopback), required |
| `otlp.headers_env` | variable with `name=value` pairs separated by commas |
| `otlp.endpoint_file`, `otlp.headers_file` | in place of the two above: the path of a file with the same content, read again for every request |
| `otlp.traces`, `otlp.metrics` | signals to send, default `true`, at least one |
| `otlp.batch` | runs per traces request, 1 to 1000, default 64 |
| `otlp.flush_s` | partial batch wait, 1 to 3600, default 15 |
| `grafana_url` | address of the Grafana dashboard (for example the imported `mitoshi-ci-fleet`); the portal shows `Open in Grafana` with the filters of the page when an export is on. An `http` or `https` URL without credentials, at most 512 characters. Not a secret and sends nothing |

```yaml
exports:
  prometheus: { enabled: true }
  otlp: { endpoint_env: MITOSHI_OTLP_ENDPOINT, headers_env: MITOSHI_OTLP_HEADERS }
  grafana_url: https://grafana.example.com/d/mitoshi-ci-fleet
```

## tests

`tests.artifact_globs` lists the artifact name patterns (at most 16, case-insensitive, `*` and `?`) that Mitoshi reads as test reports (JUnit XML, TRX, Jest and Vitest JSON, TAP, libtest JSON, `go test -json`, Playwright blob and JSON reports, the [Cypress result files](guide/27-end-to-end-tests.md#cypress), the `vtc.spec.results` of a shard of [any stack](guide/27-end-to-end-tests.md#every-other-stack); the format is told from the content). The default is `["*junit*", "*test-results*", "*playwright*", "*blob-report*", "*cypress*"]`. Only artifacts that match and are not expired are read. Artifacts over 20 MiB are read over byte ranges, so only the reports inside them are transferred; one that was not read before is left out of the per-test ranking over 128 MiB and of the end-to-end pages over 1 GiB, and the coverage of the page says so.

The files about the [interface and its accessibility](guide/30-interface-and-accessibility.md) are read from the same artifacts, and also from those with `interface`, `a11y`, `accessib`, `axe` or `pa11y` in their name, which need no pattern.

Each completed run costs one GitHub request for its artifact list, plus one per matching artifact, to store its end-to-end results in the background, whether or not somebody opens it; on the pages of one run the stored results are used. See [a completed run](#a-completed-run) for the runs that are left out.

`tests.media` is `on_demand` (default) or `off`. On demand, a screenshot, video or trace of an end-to-end test is fetched from its artifact when a person who has the `export` permission opens it, and kept in a private directory of at most 256 MiB (in the state directory of `mitoshi serve`, else in the temporary directory). `off` serves none.

`tests.limits` says how many tests may fail before the [commit status](guide/27-end-to-end-tests.md#a-status-that-a-branch-rule-can-require) of `mitoshi analyze --status` turns red. Each key is optional and is a whole number of 0 or more; the status stays green up to that number.

| Key | Counts |
| --- | --- |
| `failed` | every failed test |
| `new_failed` | failed tests that did not fail on the base branch, and those that nobody can compare |
| `flaky` | tests that needed a retry |

Without limits, or with `flaky` alone, any failed test turns it red. `new_failed: 0` alone lets the failures pass that the base branch already has. A limit never excuses missing data: without a report, a shard or an artifact the status is red whatever the numbers are.

```yaml
tests:
  artifact_globs: ["*junit*", "*test-results*", "*playwright*", "*blob-report*", "*cypress*"]
  media: on_demand
  limits: { failed: 5, new_failed: 0, flaky: 10 }
```

## issues

The page of a failed or flaky end-to-end test has **New issue**: it opens the form of a new issue with its title and text filled in. GitHub needs no configuration and is always offered, for the repository of the run. `issues.jira` adds a Jira project.

| Key | Meaning |
| --- | --- |
| `site` | The https address of the Jira site, with its path when it has one |
| `project` | The number (`id`) of the project, not its key |
| `issue_type` | The number (`id`) of the issue type |
| `repos` | Optional. The repositories this project is for, as `owner/name` or `owner/*`; without it, every repository. The first entry that covers a repository is the one offered |

```yaml
issues:
  jira:
    - { site: "https://jira.example.com", project: 10000, issue_type: 10004, repos: ["acme/*"] }
```

- Mitoshi only builds the address. It holds no credential of a tracker and calls none: a person reads the text and sends it in their own session.
- To find both numbers, open `<site>/rest/api/2/issue/<KEY-1>?expand=names` for an issue that exists and read `fields.project.id` and `fields.issuetype.id`.
- The address is the one of an [Atlassian article](https://confluence.atlassian.com/jirakb/how-to-create-issues-using-direct-html-links-in-jira-159474.html), and Atlassian does not support it: the article is for Jira Data Center before 9.0, later versions turned it off, and Jira Cloud makes no promise about it. Try it once with your site. Where the form opens empty, **Copy the text** in the same menu has the whole text.
- Like `exports`, `issues` is refused in a file found by name in the working directory; pass the file with `--config`.

## badges

`badges` opens one picture per repository to anybody who has its address, **without a login**: how the browser tests of its newest completed run ended, at `/badge/<owner>/<repo>.svg`, for a README. There is none until a repository is listed here.

| Key | Meaning |
| --- | --- |
| `repo` | One repository, as `owner/name`, that this server follows. There is no `owner/*`: each repository is opened by its own entry |
| `workflows` | Optional. The workflows the address may name with `?workflow=`. Without a name, the newest run of any workflow with browser tests counts |
| `branches` | Optional. The branches the address may name with `?branch=`. Without a name, the default branch counts |

```yaml
badges:
  - { repo: acme/shop, workflows: [e2e], branches: [release] }
```

- A private repository in this list shows its result to everybody who can reach the server, which is what a badge is for. It says `passed`, `unknown` or how many tests failed, and nothing else: no name, error, commit or date.
- A name that is not in `workflows` or `branches` answers `unknown`, whether or not it exists, so that nobody finds out the names of a private repository by trying them.
- Up to 200 repositories, with up to 20 workflows and 20 branches each.
- The page of the browser tests of a listed repository gives the Markdown to paste. When it says what, and how to use it, is in [Test results](guide/27-end-to-end-tests.md#a-badge-for-a-readme); what it cannot do is in [Security](guide/12-security-and-verification.md#the-badge).
- Like `exports`, `badges` is refused in a file found by name in the working directory; pass the file with `--config`.

## delivery

`delivery` says what counts as a deploy of a repository, for the [Delivery](guide/29-delivery.md) page. Without an entry, the GitHub deployments of the repository decide when there are any, and the page asks a person to choose when there are none.

```yaml
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
  acme/docs: "branch:main"
```

| Value | A deploy is |
| --- | --- |
| `environment:NAME` | A GitHub deployment to that environment that ended |
| `workflow:NAME` | A run of that workflow that succeeded or failed, except for pull requests |
| `branch:NAME` | A push to that branch: its runs together, failed when one of them failed |

At most 500 repositories, each named as `owner/name`. A person can choose another definition on the page, for themselves and in the address they share.

## github actions

`github.actions.write` (default `false`) switches the portal actions that write to GitHub: rerun a run, rerun its failed jobs, cancel it, dispatch a workflow, approve a pull request and merge it. While it is false the buttons are hidden and the routes answer 404. The local file reads it under `github`; the team server reads `github.actions.write` in its JSON configuration. A change needs a restart.

`github.actions.approve` (default `false`, needs `write`) switches approving a pull request on its own, because an approval counts toward branch protection. While it is false the approve route answers 404 `approve_off` and the button is hidden. Approve refuses with 403 `self_approval` when the pull request author is the person acting, and a merge by the author needs an approval from another person (never one from a bot).

```yaml
github: { actions: { write: true, approve: false } }
```

On a team server the actions need a configured GitHub App and run with the signed-in person's own GitHub user token: GitHub applies the intersection of the App's and the person's permissions and attributes the action to the person. A person with no `push` on the repository gets 404, and a merge also needs `maintain` or `admin`; a missing permission field is treated as no permission. A session with no user token is refused. Locally the action uses the local token, and the write routes then need the one-time access link that `serve` opens, the same cookie gate as a non-loopback `serve`.

Before it sends a merge the server reads the pull request: it must be open, not a draft, still at the head SHA the person saw, with a mergeable state of `clean`, `has_hooks` or `unstable`. `blocked`, `dirty`, `behind` and `unknown` are refused with their own problem and there is no override. The routes allow 10 actions a minute per person and repository (burst 3, then 429 `rate_limited`, audited as `.denied reason=rate`) and refuse the same action sent twice at once (409 `in_flight`). A dispatch `ref` is a bare branch or tag name, `refs/heads/...` or `refs/tags/...`; pull refs, `..`, a leading `-`, a trailing `/`, `@{` and `.lock` are refused. The actions also refuse to run with no audit store (503 `audit_off`).

The credential needs the matching permissions: `actions: write` for rerun, cancel and dispatch, `pull_requests: write` and `contents: write` for approve and merge (for a local token, the `repo` and `workflow` scopes or a fine-grained token with the same two permissions). In a team server the person must also hold `act_github` (the `maintainer` and `admin` roles, see [AUTHZ.md](AUTHZ.md)). Every attempt is audited, branch protection and required reviews are never bypassed, and merge always sends the head SHA the person saw. GitHub requests from these actions count against the rate limit and are never held back by the budget below.

## github budget

`github.budget_percent` (1 to 100, default 20; the flag `--github-budget` wins) is the share of the hourly GitHub request limit that Mitoshi itself may spend on background polling. Only Mitoshi's own billed requests in the current rate-limit window count (a 304 is free); what other tools spent of the same token does not. Past half of its share Mitoshi stretches every poll interval, up to 20 times as its own spend approaches the share, and at the share it pauses background polling until the window resets (`X-RateLimit-Reset`). With a GitHub that sets no limit, as an Enterprise Server until its administrator sets one, there is no share, and this key has no effect. When background polling is paused, `GET /api/sync` marks each repository `stale: "budget"` with `paused_until`, and the portal says background refresh is paused and when it resumes. Requests caused by a person opening a page (a run, its jobs, pull requests, logs) are always sent. The only hard stop is GitHub's own limit: when `X-RateLimit-Remaining` is nearly zero or GitHub answers 403 or 429, Mitoshi sends nothing until the reset, `GET /api/sync` marks repositories `stale: "rate_limit"`, read endpoints answer 429 with `paused_until`, and the portal shows the stored data with "GitHub rate limit reached, resumes at HH:MM". The team server reads the same key under `github` in its configuration. `GET /metrics` exposes `mitoshi_github_budget_allowance`, `mitoshi_github_budget_spent`, `mitoshi_github_budget_paused` and `mitoshi_github_budget_stretch`.

```yaml
github: { budget_percent: 20 }
```

### A completed run

Every completed run of a repository that is read in the background is reported once: to the destinations, to the exports, and to the store of browser test results. What is configured decides how much of it is read. Billed requests for one run with one page of jobs:

| Configured | Requests |
| --- | --- |
| Nothing, or a destination with `broken_test` or `flaky_rate` | 3: the run list, its jobs and its artifact list. One more per artifact that matches `tests.artifact_globs` or is named after the [interface or its accessibility](#tests) |
| A destination with `failure` | The same 3 for a run that did not fail. 10 for a failed run, which is read in full: also the workflow file, the earlier green runs, the check runs, the newest attempt, and the log and the annotations of the failed job (2 per failed job, at most 12 jobs) |
| A destination with `regression` or `finding:<severity>` that takes the run, or an export | 7 for a run that did not fail, 10 for a failed one |

The first run read in full of a workflow and branch also reads the jobs of up to ten earlier green runs (`history_runs` of `thresholds.REG001`), which are kept from then on. It starts no other earlier run after 20 seconds, which only a workflow with hundreds of jobs reaches; the analysis then says how many it read. `logs.index` of a team server adds the logs it stores.

These requests are background work and use the same share. Runs are read one at a time, and nothing is read for a run nobody opened while less than a quarter of the share is left, fewer than 100 requests remain, or the repository waits after an error. Its browser results are then stored when somebody opens the run.

After a start, or when a repository is read again after a long pause, Mitoshi does not catch up on everything it missed. A run that ended before the process started, or more than 20 minutes before it was seen, is late: late runs are taken newest first, at most 20 an hour for the whole server, and only when they ended in the last 6 hours. The log says when runs are left out.

- A run that ended more than 6 hours before the server came back gets no alert and no export, now or later. Its browser results are stored when somebody opens it.
- After a restart the destinations and the exports take no run that ended before the start, however recent. Of a run that ended while the server was off, only the browser results are caught up, and with them `broken_test` and `flaky_rate`.

## extensions

An extension is a folder with a file `extension.yaml` that adds detectors, test readers, destinations of alerts, panels, runner prices or links; the schema of that file is [`extension.schema.json`](extension.schema.json). `mitoshi serve` and `mitoshi server` look at one directory once a second. A folder that is put there works about two seconds later, one that changed is exchanged as a whole, and one that is taken away leaves nothing behind. This section says where the directory is and what an extension may do:

```yaml
extensions:
  dir: /etc/mitoshi/extensions
  secrets: /etc/mitoshi/extension-secrets
  programs: true
  pins:
    our-chat: "sha256:5f0c7f1b3a0e2a7d7f1a3f6f1e0d9c8b7a69584736251403f2e1d0c9b8a79685"
  pinned_only: false
```

| Key | Meaning |
| --- | --- |
| `enabled` | `false` loads no extension at all |
| `dir` | The directory. Without it: `extensions` beside the configuration of the user (`$XDG_CONFIG_HOME/mitoshi/extensions`) for `serve`, and `extensions` beside the file that `actions_config` names for `server` |
| `secrets` | The directory of the files that an extension may name for an address or a header. Default: `extension-secrets` beside `dir` |
| `programs` | Whether an extension may bring programs of its own. Default: `true` for `serve`, where the person who put the folder there is the one who runs the server, and `false` for `server` |
| `pins` | The SHA-256 that the extension of a name must have, as Settings, Extensions shows it. Another content is refused |
| `pinned_only` | `true` refuses every extension that `pins` does not hold |

- The directory is never the one of a repository. A `mitoshi.yaml` that was found by its name in the working directory and has this section is refused, as one with `detectors` is; pass it with `--config`.
- The digest covers the names, the sizes and the contents of all the files of the folder, and whether each one may be executed. Files and folders whose names start with a dot are not part of an extension. A link that leaves the folder is refused.
- An extension with a mistake is not applied. Its last good version stays in force, and the log and Settings, Extensions say the file, the line and what is wrong. Another extension is not touched by it.
- One that was switched off in Settings stays off, also when its folder is replaced or comes back, until it is switched on there. The switch is kept in `extensions.json` of the state directory of `serve`, and in the settings of a team server (`platform.settings: database`; without a database it lasts as long as the process).
- An extension reads only the variables whose names start with `MITOSHI_EXT_`, and only for what its manifest names. Its programs get an empty environment, as the ones of [`detectors`](#detectors-external) do.
- On a team server every load, change, removal and refusal is an entry of the audit log with the digest: `extension.load`, `extension.change`, `extension.remove`, `extension.broken`, `extension.refuse` and `extension.off` by `system`, and `extension.switch` and `extension.reload` by the person.

| Limit | Value |
| --- | --- |
| Extensions in the directory | 64 |
| Files of one extension | 256, at most 4 folders deep, 64 MiB together |
| Things that one extension adds, of each kind | 50 |
| A detector program | 5 s and 1 MiB of output for each run |
| A test reader | 16 MiB for a report and 20,000 results of it; a program has 10 s and 4 MiB of output |
| The body of a message | 64 KiB for the template, 256 KiB for what it writes |
| Programs at once, of all extensions and external detectors | 4 |

Only `serve`, `watch` and `server` load extensions; `analyze`, `tui`, `mcp` and the GitHub Action do not.

## repos and polling

`polling.sync` (`on-demand`, the default, or `background`; the flag `--sync` wins) decides whether a local `serve` or `watch` polls GitHub on a timer. On demand, GitHub is read for the pages somebody opens and for nothing else: a page that was read before is answered at once from the store and checked behind the answer, one that was never read waits for GitHub, and a refresh, by the button or by the auto-refresh interval of the UI (default off), always asks. `fast_s`, `slow_s`, `reconcile_s`, `idle_max_s` apply only to `background`. A refresh of a repository within 5 seconds of its last sync is answered from the store. `GET /api/config` reports the mode as `sync` on a local server (absent on the team server, which keeps webhooks plus reconcile polling). `repos` lists the repositories a local `serve` follows (at most 200, `owner/name`), merged with `--repo`. `polling` sets `fast_s` (running runs) and `slow_s` (idle repositories), each 1 to 3600 with `fast_s` not above `slow_s`; the flags `--fast` and `--slow` win. `reconcile_s` (default 600) is the only poll of a repository whose webhook is healthy, and `idle_max_s` (default 300) is where the idle backoff of a polled repository stops; `hook_window_s` (default 900) is how long a repository stays webhook-fed after its last verified delivery before polling resumes; all three are 1 to 3600 and `reconcile_s` and `idle_max_s` are not below `fast_s`. See "Data path" in [CONTRACT.md](CONTRACT.md#data-path).

## Organization scope

Which owners Mitoshi shows is not a key of this file. Precedence: `discover.orgs` of the team server config or `serve --org` (repeatable) when set, which fixes the scope and makes Settings, Organizations read-only with that reason; otherwise the choice saved from that page (`GET` and `PUT /api/settings/orgs`, the global settings key `org_scope`); otherwise every owner the token sees. `serve` keeps the saved choice in `org-scope.json` of its state directory; a team server keeps it in the settings database with `platform.settings: database`, or in memory without it.

## Settings page and `/api/settings`

The Settings page edits `repos`, `polling`, `thresholds` and `disable` of the file in use, the Alerting page its `rules` and `sinks`, and both apply them to the running server. Without a file, `serve` creates `$XDG_CONFIG_HOME/mitoshi/mitoshi.yaml` (mode 0600) on the first save. Keys the page does not manage, comments and ordering are kept, and the write is atomic and re-validated.

- `GET /api/settings`: `{mode, writable, read_only_reason, file, file_exists, general{repos, can_follow, polling{fast_s,slow_s,max_s}, history_runs{value,default,min,max}}, detectors[{id,name,enabled,thresholds[{key,default,min,max,min_open,integer,value,custom}]}], data{store{kind,path}, retention|null, caches[{name,entries,ttl_s}]}, tokens{github{source,configured,scopes,scopes_known,reads[{right,worked}],rate_remaining,rate_limit,rate_reset_at,no_limit,error}, ingest{configured,path,can_rotate}}, config{file,digest,loaded_at,changed,restart[{key,why}],flags[{key,flag}],errors[{line,message}],failed_at}}`. Token values are never returned. `scopes_known` is false for a token whose rights GitHub does not tell, such as a fine-grained one; `reads` then says, by the right that each needs, whether the last read worked. `config` is the last reading of the file: `digest` is the one in force, `changed` the keys that reading brought, `restart` the keys that wait for one, `flags` the keys a flag overrides, and `errors` with `failed_at` why a newer file is not in force.
- `PATCH /api/settings` (JSON): `{general:{repos:{add,remove}, polling:{fast_s,slow_s}, history_runs}, detectors:{ID:{enabled, thresholds:{key:number|null}}}, rules:{ID:rule|null}, sinks:{name:sink|null}}`; `null` resets a threshold and removes a rule or a sink ([the form of both](CONTRACT.md#alerting)). Only what changed is written, and the comments around the other rules and sinks stay. A new repository is checked against GitHub access first. Errors are `422` problem+json with `errors[{field,message}]`; `409` when the file is read only or managed by the file, or when the file has an error that must be fixed first. A save reads the file before it writes, so a change made in an editor a moment ago is kept.
- `POST /api/settings/ingest-token/rotate`, `POST /api/settings/cache/clear`: JSON content type required.
- `POST /api/settings/sinks/{name}/test`, `GET /api/alerting/recent`: a test message, and what the destinations sent lately.
- `GET` and `POST /api/alerting/effect`: what each detector says about the last 30 runs, and what a rule or a threshold would say before you save it.
- `GET /api/extensions`, `PATCH /api/extensions/{name}` and `POST /api/extensions/reload`: the [extensions](#extensions) of this server, the switch of one, and a look at the folder now. See [CONTRACT.md](CONTRACT.md#extensions).
- Team `server` mode: needs the `admin_settings` action (role `admin`), every change is audited, repository edits are refused and detector edits need an `actions_config` file.
- `GET /api/integrations`: MCP status, connected clients, setup snippets, GitHub App and webhook status, destinations. `POST /api/mcp/report` takes session reports from `mitoshi mcp` with the ingest bearer token (`--no-report` or an unreachable server turns it off).

## ai (server config only)

The assistant is off at two layers. The operator block `ai` of the server config (never `mitoshi.yaml`, whose decoder refuses the key) sets the providers and the ceiling; each organization (the repository owner) opts in below it through `GET` and `PUT /api/admin/ai`. Unknown fields are refused, and provider keys are environment variable names, never values.

```json
"ai": {
  "enabled": true,
  "providers": [
    {"id": "anthropic", "kind": "anthropic", "locality": "external", "api_key_env": "ANTHROPIC_API_KEY", "models": ["claude-opus-5-5", "claude-haiku-5-5"]},
    {"id": "vllm", "kind": "openai_compat", "locality": "private", "base_url": "http://vllm.ai.svc:8000/v1", "models": ["llama"]}
  ],
  "default": {"provider": "anthropic", "model": "claude-opus-5-5", "fast_model": "claude-haiku-5-5", "effort": "medium"},
  "limits": {"max_tool_calls": 8, "turn_seconds": 120, "max_turn_tokens": 16000, "requests_per_minute": 20, "active_turns": 2},
  "budgets": {"user_day_micro_usd": 5000000, "tenant_day_micro_usd": 50000000},
  "prices": {"claude-opus-5-5": {"input_micro_usd": 5000000, "output_micro_usd": 25000000, "cache_read_micro_usd": 500000}},
  "egress": {"allowed_hosts": ["api.anthropic.com"]}
}
```

| Key | Meaning |
| --- | --- |
| `ai.enabled` | Turns the assistant on. With `false` the provider entries are still validated but never built, and the policy keys below are not required |
| `ai.providers[].id` | Lowercase name used by `ai.default.provider` and by the tenant setting |
| `ai.providers[].kind` | `anthropic` or `openai_compat`. An unknown kind stops start-up and lists the known ones; `fake` exists for tests and is refused |
| `ai.providers[].locality` | `external` (prompts leave your network: needs `api_key_env`, a price for every model, https, and a `base_url` host listed in `ai.egress.allowed_hosts`) or `private` (cluster internal, http allowed, every data class may be sent) |
| `ai.providers[].base_url` | `openai_compat`: the API root including `/v1` (`/chat/completions` and `/embeddings` are appended). `anthropic`: optional, default `https://api.anthropic.com`. Operator-only: a tenant never sets a URL |
| `ai.providers[].api_key_env` | Name of the environment variable that holds the key. Required for `external`, optional otherwise. The key is read once, never logged, and masked in provider errors |
| `ai.providers[].models` | Model ids the provider may be asked for. Anthropic ids are exact: `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5` |
| `ai.providers[].fallbacks` | `anthropic` only: `default` asks the API to retry a refused request on a fallback model (beta `server-side-fallback-2026-07-01`) |
| `ai.providers[].api_version` | `anthropic` only: the `anthropic-version` header, default `2026-10-21` |
| `ai.providers[].dimensions` | `openai_compat`: vector size when the endpoint is known to return a fixed one; otherwise learned from the first call |
| `ai.default.provider`, `model`, `fast_model` | The provider and models a turn uses; `fast_model` serves titles and cheap classification. Both must be listed in the provider's `models` |
| `ai.default.effort` | `low`, `medium` (default), `high`, `xhigh` or `max`. Sent on every Anthropic request as `output_config.effort` |
| `ai.limits` | Per turn and per person caps a tenant can never raise; defaults as shown |
| `ai.budgets` | `user_day_micro_usd` and `tenant_day_micro_usd`, required and positive while `enabled` is true; a tenant can only lower them |
| `ai.prices` | Micro-USD per million tokens by model (`input`, `output`, `cache_read`) |
| `ai.egress.allowed_hosts` | Hosts the server may reach for the assistant |
| `ai.retrieval.embeddings.enabled` | Adds vector search to `search_logs` next to the full-text search. Off by default; needs `ai.enabled`, a `postgres://` store with the `pgvector` extension (see [DEPLOY](DEPLOY.md#pgvector-for-embeddings)) and `platform.queue.enabled` |
| `ai.retrieval.embeddings.provider` | Id of an `ai.providers` entry of kind `openai_compat` (the only kind that embeds; Anthropic has no embeddings endpoint). An `external` provider is also bound by `ai.egress` and by the tenant's `log_excerpts` class |
| `ai.retrieval.embeddings.model` | A model listed in that provider's `models` |
| `ai.retrieval.embeddings.dimensions` | The vector size the model returns, 1 to 2000; it must equal the provider's `dimensions` when that is set. A vector of any other size is refused, never stored |

### Retrieval

`search_logs` in the assistant ranks the lines of the job log index (`log_chunks`, see [Blob store and job logs](#blob-store-and-job-logs)) with `websearch_to_tsquery` and `ts_rank_cd`. The tenant is the conversation's, and only repositories the caller can read with `read_runs` and `export` are searched: both are SQL predicates applied before ranking and `LIMIT`. A query that uses `field:value` or `-term` syntax, or has no text, still goes through the structured search of `GET /api/logs`. With embeddings on, the vector list (cosine distance over `chunk_embeddings`, HNSW with iterative scans) is merged with the lexical list by reciprocal rank fusion (`k = 60`); if embedding the query fails, the answer is the lexical list and `coverage.source` reads `retrieval:lexical_fallback` (`retrieval:lexical` or `retrieval:hybrid` otherwise). At most 100 lines come back.

```json
"ai": {
  "retrieval": {"embeddings": {"enabled": true, "provider": "vllm", "model": "bge-m3", "dimensions": 1024}}
}
```

Embedding is a background queue job per tenant (`retrieval.embed`), started when a job log is stored and once at start-up (`retrieval.fanout`) so a changed `model` or `dimensions` re-embeds every line. A tenant is embedded only when its `ai` setting is enabled and, for an `external` provider, ticks `log_excerpts`. The text sent is redacted first. Rows carry their model and dimension and a search reads only the configured pair, so models never mix; rows of an older pair are deleted once the new one is complete.

Anthropic requests never send `thinking`, `budget_tokens`, `temperature` or a forced `tool_choice`; tools use `strict` schemas and `eager_input_streaming`, and every tool input is validated against its schema before it is returned as a call.

- Tenant setting: `enabled`, `provider`, `model` (from the allowlist), `classes` (`run_metadata`, `findings`, `diagnostics`, `log_excerpts`, `samples`; an external provider sees only the ticked ones), `budgets` (only lower than the operator's; `0` inherits), `retention_days` (default 30, at most 365) and `audit_content` (`digest` by default, or `full`).
- `PUT` takes `{"version": n, "setting": {...}}`: a stale version is `409`, an invalid setting `422` with `errors[{field,message}]`, and a write whose audit row cannot be written answers `500` and changes nothing.
- Settings live in a process-local store until the versioned settings store of the platform replaces it.

## dashboard and features

`GET /api/config` returns `features` (`prs`, `logs`, `diagnosis`, `graph`, `cards`; all true unless the file turns one off) and `dashboard.panels`.

`features.cards` is the [card of a link](guide/03-the-portal.md#the-card-of-a-link): the words and the picture that a chat shows for a link to this server. With `false` the pages stay as they are for robots too, and every address under `/card/` is a `404`. A change needs no restart.

### dashboard.panels

The board of the Dashboard tab of Home for everybody who has none of their own. **Lay it out in the browser**: arrange a dashboard on Home, open the list behind its name in the tab, and choose **Copy as configuration**.

```yaml
dashboard:
  panels:
    - { id: failure-rate, type: failure-rate, span: 6 }
    - { id: cost, type: cost, span: 6 }
    - { id: attention, type: attention, span: 8 }
    - span: 4
      stack:
        - { id: slowest, type: slowest, height: 60 }
        - { id: open-prs, type: open-prs, repo: acme/app, height: 40 }
```

| Key | Meaning |
| --- | --- |
| `id` | The name of the place: lowercase letters, digits, `-` and `_`, at most 40, and unique |
| `type` | What stands there: a panel of the table below, or `extension:panel` for one that an [extension](guide/31-extensions.md) adds |
| `repo` | `owner/name`, to hold the panel to one repository. Whoever may not see that repository gets the panel without its name and without data |
| `span` | The width in twelfths of its row, 1 to 12, default 12 |
| `height` | What its row takes of the board, or of the stack it stands in, in percent, 1 to 100. The largest one of a row counts. A row of figures without one is as high as its figures need, and the other rows without one share what is left |
| `stack` | Rows of panels in the place of one. It has a `span` and a `height`, and no `id`, `type` or `repo` |

The panels fill rows of 12 columns from left to right, and a row that is not full is stretched to the edge. The rows fill the window, whatever its height, so the page never scrolls. At most 50 panels, of which the board shows the first 24, and at most 6 rows and stacks inside each other.

| Group | `type` |
| --- | --- |
| Results | `failure-rate` (Failure rate), `run-count` (Workflow runs), `branch-health` (Default branch success), `time-to-green` (Time to green), `failed-today` (Failed, 24 h), `success-week` (Success rate, 7 d), `trends-runs` (Finished runs), `trends-success` (Success rate), `runs-trend` (Runs by result), `failure-trend` (Failure rate over time), `trends-results` (Finished runs by result), `trends-success-rate` (Success rate over time), `attention` (Needs attention), `by-workflow` (Runs by workflow), `recent-runs` (Recent runs) |
| Failures | `failures-count` (Failed runs), `failures-red` (Red now), `failures-flaky` (Flaky failures), `failures-over-time` (Failed runs over time), `failures-most` (What fails most), `failures-causes` (Causes of failures) |
| Speed | `duration` (Usual duration), `trends-p50` (Usual duration, compared), `trends-p95` (Slowest 5%), `duration-trend` (Run duration), `trends-duration` (Duration over time), `duration-spread` (Run duration distribution), `slow-repos` (Slow and fragile), `slowest` (Slowest workflows), `trends-changes` (Slower or faster since), `trends-compared` (Against the period before) |
| Waiting | `wait` (Usual waiting time), `in-flight` (In flight now), `wait-trend` (Waiting time), `busy-hours` (When runs start), `queue-hours` (When jobs wait), `queue-load` (Running and waiting), `queue-labels` (Wait by runner), `queue-repos` (Wait by repository) |
| Cost | `cost` (Estimated cost), `cost-month` (Cost this month), `cost-total` (Cost in the range), `cost-per-pull` (Cost per pull request), `cost-lost` (Money lost), `cost-days` (Cost by day), `cost-forecast` (Cost forecast), `cost-budgets` (Budgets), `cost-repositories` (Cost by repository), `cost-workflows` (Cost by workflow), `cost-runners` (Cost by runner), `cost-why-lost` (Where money is lost), `cost-jobs` (Costliest jobs) |
| Delivery | `delivery-frequency` (Deploys), `delivery-lead` (Lead time for changes), `delivery-failure` (Change failure rate), `delivery-restore` (Time to restore), `delivery-deploys` (Deploys by day), `delivery-lead-time` (Lead time over time), `delivery-repositories` (Delivery by repository), `delivery-list` (Deploys, changes and failures) |
| Tests | `results-runs` (Test runs by result), `results-tests` (Tests by result), `results-time` (Duration of a test run), `results-rates` (Failing and flaky test runs), `results-size` (Tests in a run), `interface-trend` (Interface over time), `flaky` (Flaky tests), `flaky-quarantined` (Quarantined tests), `profile-slowest` (Slowest tests, 30 runs), `profile-variable` (Most variable tests), `profile-regressions` (Tests that got slower), `profile-failing` (Failing tests, 30 runs), `profile-packages` (Test time by package), `results-failing` (Failing tests), `results-flaky` (Flaky tests by run), `results-slowest` (Slowest tests), `results-suites` (Suites that fail most), `results-errors` (Most common errors), `interface-newest` (Interface in the newest runs), `interface-views` (Least covered views), `interface-rules` (Recurring accessibility problems) |
| Insights | `insights-time` (Time to win back), `insights-money` (Money to win back), `insights-count` (Insights), `insights-repos` (Repositories with insights), `insights-by-detector` (Savings by detector), `insights-by-repository` (Savings by repository), `tuning-time` (Where the time goes), `insights` (Insights by impact), `tuning-next` (What to change next), `tuning-waste` (Machine time that bought nothing), `tuning-runners` (The runner of each job), `tuning-usage` (Cache storage by repository) |
| Repositories | `pr-count` (Pull requests open now), `repo-health` (Health by repository), `repos` (Repositories), `open-prs` (Open pull requests) |

The names of the first version keep working: `runs` is `recent-runs`, `trend` is `duration-trend`, `prs` is `open-prs`, `findings` is `insights`, `stat` is `success-week`, and `repos` is itself.

On a server with accounts, `GET /api/config` also says `shared_dashboards: true`: whoever has the action [`share_dashboards`](AUTHZ.md) shares dashboards with everybody from the portal. They are kept in the store, not in this file, and stand beside the one of `dashboard.panels`.

## Server platform keys

`platform.postgres`, `platform.blobs` and `platform.logs` belong to the team server config (`mitoshi server --config`, JSON, or YAML in the same subset as this file when the name ends in `.yaml` or `.yml`). A `mitoshi.yaml` found by name in a repository never carries it: the key is rejected as unknown there. A JSON Schema for the server file is [deploy/config/server.schema.json](../deploy/config/server.schema.json), next to `server.example.json`.

```yaml
store: "postgres://mitoshi_owner@pg:5432/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app"
platform:
  postgres:
    direct_dsn: ""        # session-mode endpoint for LISTEN, advisory locks and migrate; empty uses `store`
    migrate: auto         # auto | verify | off
    pool: { max_conns: 20, min_conns: 2, max_conn_lifetime_s: 1800 }
    partitions: { ahead_days: 7 }
  queue:                  # job queue; off by default
    enabled: false
    workers: 4            # concurrent handlers per pod, 0 to 256
    lease_s: 60           # a worker that stops heartbeating loses its job after this, 5 to 3600
    poll_s: 5             # fallback poll and lease-reaper period, 1 to 300
    max_attempts: 5       # runs before a job goes to the dead letters, 1 to 50
  leader:                 # leader election by advisory lock; off by default
    enabled: false
    retry_s: 5            # pause between attempts to take a role, 1 to 300
  bus:                    # LISTEN/NOTIFY bus; off by default
    enabled: false
```

| Key | Meaning |
| --- | --- |
| `migrate` | `auto` (default) applies pending migrations at start-up. `verify` applies nothing and fails start-up, so the pod never turns ready, until every migration the binary carries is applied. `off` neither applies nor checks |
| `direct_dsn` | A `postgres://` URL without a password (use `PGPASSWORD`). `mitoshi migrate` and the dedicated session connection use it; the pool uses `store` |
| `pool` | `max_conns`, `min_conns`, `max_conn_lifetime_s`; zero keeps the driver default |
| `partitions.ahead_days` | Daily `samples` partitions kept ahead of today, 0 to 366; zero selects 7 |
| `queue` | Durable job queue (`internal/platform/queue`). With a `postgres://` store it is the `jobs` table with `FOR UPDATE SKIP LOCKED` dequeue, leases, exponential backoff and dead letters; with `memory` or `file:` it is an in-process goroutine pool whose jobs do not survive a restart. It carries the storage of job logs, the sealing of samples, the sweep of the blob store and the embeddings; with none of those on, its workers are idle |
| `leader` | Leader election (`internal/platform/leader`) with one session advisory lock per role. Two roles are in use: `poller` reads the runs from GitHub and `audit-stream` sends the audit log. Without Postgres the process leads every role. With `platform.mode: ha` the `poller` role gates GitHub polling to one pod (see [CONTRACT.md](CONTRACT.md#shared-runs-platformmode-ha)); `ha` turns the elector on without `leader.enabled` |
| `bus` | `LISTEN/NOTIFY` bus (`internal/platform/bus`) carrying ids only as a wake-up hint. `platform.mode: ha` needs it. With Postgres it also wakes idle queue workers on every pod when a job is enqueued; without it the bus is in-process |

### Mode and settings

```yaml
platform:
  mode: ha                         # single (default) | ha
  settings: database               # file (default in single) | database (implied by ha)
  session_key_previous_env: MITOSHI_SESSION_KEY_PREVIOUS
```

| Key | Meaning |
| --- | --- |
| `mode` | `single` keeps sessions, links, MCP sessions, device flows and webhook de-duplication in memory. `ha` stores them in Postgres so replicas share them and a restart keeps them. `ha` needs a `postgres://` store and `platform.bus.enabled: true`, implies `settings: database` and refuses `auth.bindings_file` and `settings: file` at start |
| `settings` | `database` keeps bindings and the `detectors`, `polling` and `dashboard` sections in `settings_versions` with a version check, history and audit; sections the file already sets stay read only. See [GOVERNANCE.md](GOVERNANCE.md#versioned-settings) |
| `session_key_previous_env` | Optional name of an environment variable holding the previous session key (32 bytes at least); cookies signed and tokens sealed under it still work while the key rotates. With `session_key_file` the old key is a second line of the file instead |

Keys are checked strictly: an unknown key, a `direct_dsn` with a password, or any `platform.postgres` key with a non-Postgres `store` fails start-up. `queue`, `leader` and `bus` work with every store, and all three are off unless `enabled: true`.

### Blob store and job logs

`platform.blobs` picks where large objects (stored job logs) live. It defaults to `kind: none`, which keeps the server exactly as before: no object is written and no log is stored. A blob store needs a `postgres://` store, because every object is tracked by a row in `blob_refs` (the orphan sweeper and the retention expiry read it).

```yaml
platform:
  blobs:
    kind: s3              # none | file | s3
    file: { dir: /var/lib/mitoshi/blobs }
    s3:
      bucket: mitoshi-prod
      prefix: team        # optional key prefix inside the bucket
      region: eu-west-1
      endpoint: ""        # S3-compatible service; empty uses AWS
      path_style: false   # true for MinIO and most emulators
      credentials: chain  # chain | static
      access_key_id_env: ""        # static only: names of environment variables
      secret_access_key_env: ""    # static only
      sse: kms            # none | s3 | kms
      kms_key_id: ""      # empty with sse: kms uses the bucket default key
      presign_ttl_s: 120  # 0 to 300
      proxy_max_bytes: 8388608
  logs:
    index: failed         # off | failed | all
```

| Key | Meaning |
| --- | --- |
| `blobs.kind` | `none` (default), `file` (a directory, for one host) or `s3` |
| `blobs.file.dir` | Required for `file`. Created `0700`; objects are `0600` and written by temp file and rename |
| `s3.bucket`, `prefix`, `region` | Bucket, optional key prefix and region. The bucket is required |
| `s3.endpoint`, `path_style` | An S3-compatible endpoint (MinIO, Ceph) and path-style addressing |
| `s3.credentials` | `chain` (default) tries, in order, `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` (with `AWS_SESSION_TOKEN`), IRSA (`AWS_WEB_IDENTITY_TOKEN_FILE` with `AWS_ROLE_ARN`, through STS) and instance metadata (IMDSv2); temporary credentials refresh before they expire. `static` reads the two variables named by `access_key_id_env` and `secret_access_key_env`; the config holds the names, never the values |
| `s3.sse` | `kms` sends `aws:kms` (with `kms_key_id` when set), `s3` sends `AES256`, `none` sends no header. Pair `kms` with the bucket policy in [DEPLOY.md](DEPLOY.md#blob-store) |
| `s3.presign_ttl_s` | Lifetime of a presigned download URL; default 120, at most 300 |
| `s3.proxy_max_bytes` | Downloads up to this size are streamed by the server; larger ones may be redirected to a presigned URL. Default 8 MiB |
| `logs.index` | Which finished jobs have their log stored and indexed: `failed` (default when blobs are on) stores the log of failed jobs, `all` every completed job, `off` none. Anything but `off` needs `platform.blobs` and a `postgres://` store |

An unknown key, a `file` or `s3` block that does not match `kind`, an `s3.kms_key_id` without `sse: kms`, a static credential without both variable names, a variable name that is not a valid identifier, and a `presign_ttl_s` above 300 fail start-up.

### API tokens

```yaml
tokens:
  default_days: 90    # lifetime of a token that asks for none; 0 keeps 90
  max_days: 365       # longest lifetime a token can ask for; 0 keeps 365, at most 3650
```

`tokens.default_days` cannot exceed `tokens.max_days`. The tokens themselves are created in the portal or through the API, never in the config ([AUTH.md](AUTH.md#api-tokens)).

### Identity keys (server config only)

| Key | Meaning |
| --- | --- |
| `auth.providers` | The sign-in methods: `id`, `kind`, `tenant` or `issuer`, `client_id`, `client_secret_env` or `client_secret_file`, `scopes`, `groups_claim`, `display_name`, `require` (`acr`, `amr`, `max_age_minutes`) and `logout`. See [AUTH.md](AUTH.md#providers) and, for the fields of each provider, [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) |
| `auth.bindings`, `auth.bindings_file` | Who gets which role. See [AUTH.md](AUTH.md#bindings) |
| `auth.scim` | `provider`, `token_env` or `token_file` (at least 32 bytes, one token on each line) and `group_roles`: opens `/scim/v2` for the people of one provider. See [AUTHZ.md](AUTHZ.md#scim-provisioning-optional) |
| `identity.*` | The short form for one provider: the same fields, with `scim_token_env`, `scim_token_file` and `scim_group_roles` for the provisioning. It cannot be combined with `auth.providers` |
| `audit.streams` | Sends the audit log to other systems as it is written: `id`, `kind` (`syslog`, `https` or `otlp`), `address`, `token_env` or `token_file`, `scheme`, `ca_file`, `cert_file` and `key_file`, `from`. See [GOVERNANCE.md](GOVERNANCE.md#audit-stream) |
| `session_key_env` or `session_key_file` | The key that signs sessions, 32 bytes at least. The file holds one key on each line, the first signs, and it is read again when it changes. See [AUTH.md](AUTH.md#keys-that-rotate) |

## Extending in Go

`detect.Register(d)` adds a detector to the catalog next to the built-in ones (it returns an error on an empty or taken id; check it at startup). `detect.Build` returns the catalog plus extra detectors minus the disabled ones; `config.Config.Configure` applies a file to an `engine.Engine`.
