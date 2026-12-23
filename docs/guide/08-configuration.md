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

Check it without starting anything long:

```sh
mitoshi analyze <run-url> --config mitoshi.yaml
```

A bad file exits with status 2 and the list of problems.

## Thresholds

`thresholds.<DETECTOR>.<key>` overrides one number; keys you omit keep their defaults.

| Detector | Keys | Default |
|---|---|---|
| PAR001 shard imbalance | `ratio`, `gap_s` | 1.25, 30 |
| PAR004 dominant step | `ratio`, `min_s` | 0.5, 120 |
| PAR006 queue wait | `min_s` | 60 |
| QUE001 queue wait p95 | `p95_s`, `min_jobs` | 120, 3 |
| REL003 timeout proximity | `ratio` | 0.85 |
| REG001 slower than usual | `pct`, `min_s`, `history_runs` | 15, 20, 10 |
| CST001 cost | `budget_usd` (0 is off) | 0 |
| CAC001 cache cost | `step_min_s`, `total_min_s` | 30, 60 |
| RES001 idle runner | `min_job_s`, `cpu_avg_pct`, `min_cores` | 120, 25, 4 |
| SET001 setup overhead | `share`, `min_job_s` | 0.25, 60 |
| any detector | `min_saving_s`: drop findings that save fewer seconds | off |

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

A folder in the directory of [extensions](31-extensions.md) adds rules, detector programs, test readers, sinks, panels, prices or links, and is in force without a restart. The section `extensions` of the file says where that directory is and what an extension may do.

## Sinks

```yaml
sinks:
  - { type: webhook, url_env: MITOSHI_HOOK_URL, secret_env: MITOSHI_HOOK_SECRET, on: [failure, regression] }
```

`type` is `webhook` (signed JSON), `slack`, `teams`, `generic`, or an incident tool (`incident_io`, `pagerduty`, `opsgenie`) that opens an alert on failure and resolves it when the workflow goes green; set up the incident tools, Prometheus CI metrics and OTLP export as in [EXPORT.md](../EXPORT.md). The URL is a secret, so it is read from the environment variable named by `url_env` and must be `https`. `on` takes `failure`, `regression`, `finding:<severity>`, `broken_test` and `flaky_rate:<0-99>`. Each event is sent once per sink and run attempt, with retries and a signature header; details and the body format are in [CONFIG.md](../CONFIG.md#sinks). `analyze` never sends notifications.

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

`dashboard.panels` lays out the **Dashboard** tab of Home for everybody. The panels fill rows of 12 columns from left to right and share the height of the window, figures in low rows, so the page never scrolls; without any, the tab shows a layout of its own. A panel has a lowercase unique `id`, a `type` (`runs`, `trend`, `repos`, `prs`, `findings`, `stat`), an optional `repo` (`owner/name`) and a `span` of 1 to 12 (default 12); at most 50 panels. `features` turns parts off: the pages `prs`, `logs`, `diagnosis` and `graph`, and `cards`, the [picture that a link shows in a chat](03-the-portal.md#the-card-of-a-link). All are true by default.
