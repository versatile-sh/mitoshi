# Configuration

Mitoshi works with no configuration. Add `mitoshi.yaml` (or `.yml`, `.json`) to the repository root, or pass any file with `--config`, to tune detectors, add your own rules, plug in external detectors, send notifications and lay out the dashboard. The full reference is [CONFIG.md](../CONFIG.md); the JSON Schema for editor completion is [config.schema.json](../config.schema.json).

## Where the file is read

| Command | How |
|---|---|
| `serve`, `watch`, `analyze` | `--config <file>`, else `mitoshi.yaml`, `.yml` or `.json` in the working directory |
| `server` | The `actions_config` key of the server's JSON config |

Decoding is strict. An unknown key, a wrong type or an invalid value stops start-up and lists every problem as `file:line: message`. The YAML dialect is a subset: block and flow mappings and sequences, plain and quoted scalars, comments; no anchors, tags, block scalars or tabs.

## A change needs no restart

`serve` and `server` follow the file: a saved change is in force about two seconds later, and `kill -HUP <pid>` reads it now. A file with a mistake changes nothing. The last good one stays in force, and the log and **Settings, General** name the line that is wrong. Three keys wait for a restart (`github.actions.write`, `github.actions.approve` and `polling.sync`) and say so in the same places. What follows at once, and what a flag overrides, is in the [reference](../CONFIG.md#a-change-takes-effect-at-once).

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
  - { type: slack, url_env: MITOSHI_SLACK_URL, on: [failure, "finding:high"] }

dashboard:
  panels:
    - { id: runs, type: runs, span: 8 }
    - { id: trend, type: trend, repo: acme/app, span: 4 }

features: { prs: true, logs: true, diagnosis: true, graph: true, cards: true }
```

Check it before you save it anywhere:

```sh
mitoshi config check
```

[It](10-cli-tui-mcp.md#config) names every mistake by its line and exits with 1, and it lists the variables that the file names and this machine does not have.

## Thresholds

`thresholds.<DETECTOR>.<key>` overrides one number; keys you omit keep their defaults.

| Detector | Keys | Default |
|---|---|---|
| PAR001 uneven split | `ratio`, `gap_s` | 1.25, 30 |
| PAR004 one long step | `ratio`, `min_s` | 0.5, 120 |
| PAR006 waiting for a machine | `min_s` | 60 |
| QUE001 long waits, of the slowest 5% of the jobs | `p95_s`, `min_jobs` | 120, 3 |
| REL003 close to the time limit | `ratio` | 0.85 |
| REG001 slower than usual | `pct`, `min_s`, `history_runs` | 15, 20, 10 |
| REG001, severity high | `high_s`, `high_pct`, `high_pct_s` | 300, 100, 60 |
| REG001, severity medium | `medium_s`, `medium_pct`, `medium_pct_s` | 120, 50, 20 |
| CST001 cost | `budget_usd` (0 is off) | 0 |
| CAC001 cache cost | `step_min_s`, `total_min_s` | 30, 60 |
| RES001 idle machine | `min_job_s`, `cpu_avg_pct`, `min_cores` | 120, 25, 4 |
| SET001 getting ready | `share`, `min_job_s` | 0.25, 60 |
| any detector | `min_saving_s`: drop findings that save fewer seconds | off |

A job or step that is slower than usual gets its severity from the time it lost, now minus usual, and the percentage only helps:

- `high` when it lost `high_s` seconds or more, or when it took at least `high_pct` percent longer than usual and lost `high_pct_s` seconds or more.
- `medium` by the same two ways, with `medium_s`, or `medium_pct` and `medium_pct_s`.
- `low` for the rest of what passes `pct` and `min_s`.

So a step that went from 2 s to 47 s is `medium`, and a job that lost ten minutes at 40% is `high`.

`disable` takes detector ids, including your own rules and external detectors.

## Rules

A rule compiles to a detector; no code runs. `when` fields: `step_name`, `job_name` (RE2 regular expression), `conclusion`, `duration_s`, `pct_of_job`, `cpu_p95`, `mem_peak_pct`, `queue_s`. Numeric fields take a quoted comparison such as `">120"` or `"<=5"`. All fields of one `when` must hold. `id` starts with a capital letter and must not collide with a built-in detector. `severity` is `critical`, `high`, `medium`, `low` or `info`. Findings carry `"source": "rule"`.

## External detectors

```yaml
detectors:
  - exec: ./tools/my-detector
    args: ["--strict"]
    id: EXT:mine
```

The program receives one JSON line on stdin (`mitoshi/external/1`) and prints one finding JSON object per line. Limits: 5 s, 1 MiB of output, 500 findings, no shell, a minimal environment with no token. They run only from a file passed with `--config`, so cloning a repository never runs its programs.

## Extensions

A folder in the directory of [extensions](31-extensions.md) adds rules, detector programs, test readers, destinations of alerts (`sinks`), panels, prices or links, and is in force without a restart. The section `extensions` of the file says where that directory is and what an extension may do.

## Destinations

The places that hear of a run are the list `sinks`.

```yaml
sinks:
  - { type: webhook, url_env: MITOSHI_HOOK_URL, secret_env: MITOSHI_HOOK_SECRET, on: [failure, regression] }
```

`type` is `webhook` (signed JSON), `slack`, `teams`, `generic`, or an incident tool (`incident_io`, `pagerduty`, `opsgenie`) that opens an alert on failure and resolves it when the workflow goes green; set up the incident tools, Prometheus CI metrics and OTLP export as in [EXPORT.md](../EXPORT.md). The URL is a secret, so it is read from the environment variable named by `url_env` and must be `https`. `on` takes `failure`, `regression`, `finding:<severity>`, `broken_test` and `flaky_rate:<0-99>`. Each event is sent once per destination and run attempt, with retries and a signature header; details and the body format are in [CONFIG.md](../CONFIG.md#sinks). [`analyze`](10-cli-tui-mcp.md#tell-the-team-when-a-run-ends) tells the destinations too, from a job of GitHub Actions or with `--notify`.

### Check that a message is from Mitoshi

`secret_env` names the variable with a secret that only Mitoshi and your program know. A `webhook` message is signed with it: the header `X-Versatile-Signature` is made from the secret, the time in `X-Versatile-Timestamp` and the body. In Node.js:

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

export const fromMitoshi = (secret, headers, body) => {
  const time = headers['x-versatile-timestamp']
  const want = Buffer.from('sha256=' + createHmac('sha256', secret).update(`${time}.`).update(body).digest('hex'))
  const got = Buffer.from(headers['x-versatile-signature'] ?? '')
  return got.length === want.length && timingSafeEqual(got, want) && Math.abs(Date.now() / 1000 - time) < 300
}
```

`headers` are those of the request and `body` is what arrived, before anything reads it as JSON. A message older than five minutes is refused, so nobody can send an old one again. When Mitoshi tries again, the message has the same `X-Versatile-Delivery`, so your program can leave the second one out.

To get a message now, while `mitoshi serve` runs, send a test from the **Alerting** page or with a call:

```sh
curl -X POST -H 'Content-Type: application/json' http://127.0.0.1:7788/api/settings/sinks/webhook-1/test
```

`webhook-1` is the `name` of the destination or, without one, its kind and its place in the list. The answer has what your program answered.

## Issues and badges

`issues` names a Jira project where a [new issue about a failed test](27-end-to-end-tests.md#open-an-issue) can open, and `badges` lists the repositories whose [badge](27-end-to-end-tests.md#a-badge-for-a-readme) anybody can see without a login. Both are off until you add them, and both are refused in a file found by name in the working directory: pass the file with `--config`. The keys are in [CONFIG.md](../CONFIG.md#issues).

## Budget and deploys

```yaml
cost:
  budget: { monthly_usd: 400, repos: { acme/shop: 120 } }
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
```

`cost.budget` is what a calendar month may cost; [CI cost](25-ci-cost.md) holds the spend and its forecast against it, and stops nothing. `delivery` says what counts as a deploy of a repository for [Delivery](29-delivery.md): a GitHub environment, a workflow or a branch. The keys are in [CONFIG.md](../CONFIG.md#monthly-budget).

## Dashboard and features

`dashboard.panels` lays out the **Dashboard** tab of Home for everybody. **Arrange a dashboard in the browser, open the list behind its name in the tab and choose Copy as configuration**: that is this part of the file, ready to paste. The panels fill rows of 12 columns from left to right and share the height of the window, so the page never scrolls; without any, the tab shows a layout of its own. A panel has a lowercase unique `id`, a `type` ([one of about 100 panels](../CONFIG.md#dashboardpanels)), an optional `repo` (`owner/name`), a `span` of 1 to 12 (default 12) and an optional `height` in percent; a `stack` puts rows of panels in the place of one. On a team server, maintainers and administrators can share [more dashboards](03-the-portal.md) with everybody from the portal, without this file. `features` turns parts off: the pages `prs`, `logs`, `diagnosis` and `graph`, and `cards`, the [picture that a link shows in a chat](03-the-portal.md#the-card-of-a-link). All are true by default.
