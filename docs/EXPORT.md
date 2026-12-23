# Export to Grafana, OTLP and incident tools

Mitoshi can push the CI data of every repository it follows into the observability stack you already run. Everything here is opt-in and off by default, configured in the same file as the destinations of alerts (`mitoshi.yaml`, or the file named by `actions_config` for `server`), and every secret is read from an environment variable that the file only names.

| You want | Turn on | Lands in |
| --- | --- | --- |
| Fleet charts and alerts on Prometheus | `exports.prometheus` | `GET /metrics` |
| Each run as a trace, plus the same metrics | `exports.otlp` | any OTLP/HTTP collector |
| Pages and incidents that resolve themselves | a `sinks` entry of type `incident_io`, `pagerduty` or `opsgenie` | the incident tool |
| A ready dashboard | import `deploy/grafana/mitoshi-ci-fleet.json` | Grafana 11 or later |
| Starter alert rules | import `deploy/grafana/mitoshi-ci-alert-rules.json` | Grafana alerting 11 or later |

The `exports` block is read by `serve` and `server` only. Mitoshi exports a run once, when it has completed and its jobs are read, whether or not somebody opened it, and only if it completed after the process started, so a restart never replays history: a run that ended while the server was off is never exported, nor is one that ended more than 6 hours before a server that was asleep saw it. An export reads every completed run in full, for its findings; the cost is in [CONFIG.md](CONFIG.md#a-completed-run). While the GitHub budget is low a run is exported without them: its span has no `mitoshi.findings.count`. A local `serve` that reads on demand exports only the runs somebody opens. Settings are read at start; restart to change them.

A config file found by name in the working directory cannot turn on `exports`, an incident tool, [`issues`](CONFIG.md#issues) or [`badges`](CONFIG.md#badges): such a file is refused with a message to pass it with `--config`, the same rule that protects external detectors. A file given with `--config`, the user file and the `server` `actions_config` are trusted.

## Set up in 3 steps

1. **Declare it.** Add the blocks you need to the config file:

   ```yaml
   exports:
     prometheus: { enabled: true }
     otlp:
       endpoint_env: MITOSHI_OTLP_ENDPOINT
       headers_env: MITOSHI_OTLP_HEADERS

   sinks:
     - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }
   ```

2. **Provide the values** in the environment of the process, never in the file:

   ```sh
   export MITOSHI_OTLP_ENDPOINT=https://otlp-gateway-prod-us-central-0.grafana.net/otlp
   export MITOSHI_OTLP_HEADERS='Authorization=Basic%20<base64 of instance:token>'
   export MITOSHI_PD_ROUTING_KEY=<events v2 integration key>
   ```

   Start-up fails with a message that names the variable (never its value) when one is empty, malformed or not `https` (`http` is accepted only for loopback).

3. **See it.** Scrape `/metrics`, import the dashboard (Dashboards, New, Import, upload `deploy/grafana/mitoshi-ci-fleet.json`, pick your Prometheus data source), and break a build to see the alert open and then resolve.

Mitoshi is the stage before Grafana, not a replacement for it: the portal answers "what just happened in this run", the export keeps the history and the alerts in the tool you already run. Set `exports.grafana_url` to the address of the imported dashboard and the portal shows an `Open in Grafana` link on a repository's Trends page. It passes `var-org`, `var-repo`, `var-workflow` and `var-ref_class` (the variables of the dashboard) and the time window as `from` and `to` in epoch milliseconds ([CONFIG.md](CONFIG.md#exports)).

## Prometheus

`exports.prometheus.enabled: true` appends the CI series to `/metrics`. The operational series stay as they are. `/metrics` keeps its access rule: in team mode an API token with the scope `metrics`, or an admin session ([Scraping /metrics](DEPLOY.md#scraping-metrics)).

```yaml
scrape_configs:
  - job_name: mitoshi
    authorization: { credentials_file: /etc/prometheus/mitoshi-metrics-token }
    static_configs: [{ targets: ["mitoshi.internal:8080"] }]
```

`ref_class` splits every run by where it ran: `default` (the default branch, plus `schedule` runs), `pr` (`pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment` and `merge_group` runs) and `other` (any other branch or tag). The default branch is the one GitHub reports for the repository, read at start and every 10 minutes; until Mitoshi has read it, `main`, `master` and `trunk` count as the default. A series keeps the class it was counted under, so a default branch that changes name starts new series.

| Series | Type | Labels |
| --- | --- | --- |
| `mitoshi_ci_runs_total` | counter | `org`, `repo`, `workflow`, `ref_class`, `conclusion` |
| `mitoshi_ci_run_duration_seconds` | histogram | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_run_queue_seconds` | histogram | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_flaky_reruns_total` | counter | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_flaky_prs_total` | counter | `org`, `repo` |
| `mitoshi_ci_cost_minor_units_total` | counter | `org`, `repo`, `workflow`, `ref_class`, `currency` |
| `mitoshi_ci_findings_total` | counter | `org`, `repo`, `rule`, `severity` |
| `mitoshi_ci_job_runs_total` | counter | `org`, `repo`, `workflow`, `job`, `ref_class`, `conclusion` |
| `mitoshi_ci_job_duration_seconds` | histogram | `org`, `repo`, `workflow`, `job`, `ref_class` |
| `mitoshi_ci_time_to_green_seconds` | histogram | `org`, `repo`, `workflow` |
| `mitoshi_ci_default_branch_red` | gauge | `org`, `repo`, `workflow` |
| `mitoshi_ci_wasted_runner_seconds_total` | counter | `org`, `repo`, `workflow`, `reason` |
| `mitoshi_ci_runner_seconds_total` | counter | `org`, `repo`, `runner`, `os` |
| `mitoshi_ci_runner_billed_minutes_total` | counter | `org`, `repo`, `runner`, `os` |
| `mitoshi_ci_runner_cost_minor_units_total` | counter | `org`, `repo`, `runner`, `os`, `currency` |
| `mitoshi_ci_runs_in_flight` | gauge | `org`, `repo`, `state` |
| `mitoshi_ci_export_start_timestamp_seconds` | gauge | none |
| `mitoshi_ci_last_run_timestamp_seconds` | gauge | none |
| `mitoshi_ci_rate_limit_remaining` | gauge | `identity` |
| `mitoshi_ci_series_dropped_total` | counter | none |

- Run duration runs from run creation to completion. Waiting time is the wait before the first job started. Job duration is the time one job ran, from its start to its end.
- Buckets are fine enough to read a regression of a few tens of percent. Run and job duration use 15, 30, 45, 60, 90, 120, 180, 240, 300, 420, 600, 900, 1200, 1800, 2700, 3600, 5400, 7200 and 14400 seconds. Waiting time uses 1, 2, 5, 10, 20, 30, 45, 60, 90, 120, 180, 300, 600, 900 and 1800 seconds. Time to green uses 1 minute to 7 days.
- A flaky rerun is a run attempt above 1 that ended in success. `mitoshi_ci_flaky_prs_total` counts pull requests (one head branch each) that needed such a rerun, once per branch while Mitoshi remembers it (the last 4096).
- Cost is in minor units (cents of USD) from the price table of the config (`cost.prices`); unpriced runs add nothing. Self-hosted runners cost nothing in the table, so they show machine time and billed minutes but no cost.
- `identity` is the GitHub identity in use followed by `@` and the owner it serves (for example `acme-app (7) @acme`), for at most 20 owners.
- Failure rate is derived, not stored: `sum(rate(mitoshi_ci_runs_total{conclusion=~"failure|timed_out"}[1h])) / sum(rate(mitoshi_ci_runs_total{conclusion=~"success|failure|timed_out"}[1h]))`. Cancelled and skipped runs count in neither part, as on every page of the portal. Add `ref_class="default"` to read the health of the default branch alone.

### Jobs

`job` is the matrix group when the workflow sets one, otherwise the job name cut at the first ` (`, so `unit (ubuntu, 1)` and `unit (ubuntu, 2)` count as the `unit` job. Skipped jobs are not counted.

To keep the label bounded, the first 12 distinct job names of each workflow keep their own label and every later name is folded into `job="other"`. This is first seen, not a true top 12: a counter must never move between series, and a stream cannot know the top 12 ahead of time. A workflow with more than 12 jobs therefore groups its late jobs; the `/api/stats` answer and the Jobs table of the portal have no such limit inside their window.

### Time to green

`mitoshi_ci_time_to_green_seconds` records, per workflow, the seconds from the first failed (`failure` or `timed_out`) run on the default branch to the next green one. Cancelled, neutral and skipped runs change nothing, and a run that settled out of order (completed before the failure it would repair) is ignored. `mitoshi_ci_default_branch_red` is 1 from the first failure until that green run, so it also shows a branch that is red right now. Pull requests and other branches never move either series.

### Waste

`mitoshi_ci_wasted_runner_seconds_total` adds the runner seconds that produced nothing new, by `reason`: `rerun` is the machine time of the jobs that a run attempt above 1 ran itself, and `cancelled` is the machine time of jobs that ended cancelled. Waiting time is not waste and is not counted. Cancelled and skipped runs are also in `mitoshi_ci_runs_total` under their `conclusion`.

### Runners

`runner` names the class of machine and `os` is `linux`, `windows` or `macos`. The class is `self-hosted` when the job asked for it, otherwise the OS family plus `-arm`, `-large`, `-xl` or `-<N>-cores` when the label says so, with core counts snapped to 2, 4, 8, 16, 32, 64 and 96 (for example `linux`, `linux-arm`, `linux-8-cores`, `windows`, `macos-xl`). The vocabulary is small by design, so the label never carries a runner name or a custom label.

Offline runners and runner pools are not exported. GitHub lists them only through a separate runner API that Mitoshi does not call, and the run data Mitoshi reads does not say which runners exist but sat idle. What Mitoshi can say is the demand side: `mitoshi_ci_runs_in_flight` and the waiting-time histogram.

### Queue depth and freshness

`mitoshi_ci_runs_in_flight` counts the runs of each repository that are `queued` (queued, waiting or pending) or `running` (in progress), read from the live run list at each scrape, not accumulated. The window is the newest runs the poller holds per repository, so it is a depth gauge, not a history.

`mitoshi_ci_export_start_timestamp_seconds` is when the counters started (runs completed before it are never exported), and `mitoshi_ci_last_run_timestamp_seconds` is the completion time of the latest exported run (absent until one is exported). `time() - mitoshi_ci_last_run_timestamp_seconds` is the age of the data, so a stale export is an alert, not a guess. The portal shows the same two facts in its freshness banner, from `GET /api/config`.

### Labels and cardinality

Labels are bounded by design: there is no run, run number, job id, branch, actor or commit label. The labels that vary are `org`, `repo`, `workflow`, `ref_class` (3 values), `job` (at most 13 per workflow), `reason` (2), `runner` and `os` (a short fixed vocabulary), `state` (2) and `conclusion` (the GitHub set, with anything else folded into `other`). The series total is capped at 10000; past it new series are refused and counted in `mitoshi_ci_series_dropped_total`, so alert on that being above 0.

The CI series continue counting from the start of the process. A restart resets the counters to zero, which Prometheus reads as a normal counter reset; `rate()` and `increase()` handle it.

## OTLP

```yaml
exports:
  otlp:
    endpoint_env: MITOSHI_OTLP_ENDPOINT
    headers_env: MITOSHI_OTLP_HEADERS
    traces: true
    metrics: true
    batch: 64
    flush_s: 15
```

| Key | Meaning |
| --- | --- |
| `endpoint_env` | variable with the base URL; `/v1/traces` and `/v1/metrics` are appended |
| `headers_env` | variable with `name=value` pairs separated by commas, the `OTEL_EXPORTER_OTLP_HEADERS` format; values may be percent-encoded |
| `traces`, `metrics` | which signals to send, both default `true`, at least one |
| `batch` | runs per traces request, 1 to 1000, default 64 |
| `flush_s` | longest wait before a partial batch is sent, 1 to 3600, default 15 |

Payload is OTLP/HTTP with JSON encoding (`Content-Type: application/json`), resource `service.name=mitoshi`, scope `mitoshi`.

- **Traces.** One trace per run attempt: a run span (workflow name, conclusion, repository, branch, event, queue seconds, cost, finding count), one child span per job (runner name, group, OS, labels, queue seconds, billed minutes, conclusion) and one grandchild per started step (number, kind, conclusion). Sampler data is summarized as attributes on job and step spans (`mitoshi.runner.cpu.avg_pct`, `.cpu.p95_pct`, `.memory.peak_pct`, `.memory.peak_bytes`, `.iowait.avg_pct`), not as raw samples. Each finding is a `finding` event on the run span, with its rule, severity, title, target and what happened (`mitoshi.finding.*`). Trace and span ids derive from repository, run id and attempt, so a retried request carries the same ids.
- **Metrics.** The series of the table above, same names and labels, as cumulative sums, histograms and gauges, sent at each flush when something changed. The `mitoshi_ci_runs_in_flight` gauge is a reading of the moment, so it is sent at each flush.
- **Delivery.** Ingest never waits: a run goes to a bounded queue and is dropped, with a warning, when the queue is full. Up to 4 attempts with backoff 1 s, 2 s, 4 s (`Retry-After` honoured, capped at 30 s) on network errors, 408, 425, 429 and 5xx; other 4xx are final. Redirects are not followed. On shutdown one last attempt flushes what is buffered. Log lines contain neither the endpoint nor the headers.

Tested shapes: the payloads are pinned by golden files in `internal/export/testdata`. Not verified against each vendor: Grafana Alloy and the OpenTelemetry Collector accept this JSON on their OTLP/HTTP receiver; check the receiver of your vendor (Datadog, Honeycomb, Tempo, Mimir) accepts `application/json` before relying on it.

## Incident tools

An incident tool is one more type of [destination](CONFIG.md#sinks), next to `webhook`, `slack`, `teams` and `generic`, with the same `on` events and the same delivery rules (bounded queue, 4 attempts, no redirects, never log the URL or a secret).

| `type` | Keys | Opens | Resolves |
| --- | --- | --- | --- |
| `incident_io` | `url_env` (the alert source HTTP URL), `token_env` (bearer token) | POST with `status: firing` | POST with `status: resolved`, same `deduplication_key` |
| `pagerduty` | `routing_key_env`; optional `url_env` to override the Events v2 endpoint | `event_action: trigger` | `event_action: resolve`, same `dedup_key` |
| `opsgenie` | `token_env` (GenieKey); optional `url_env` for the EU or a proxy base URL | create alert with `alias` | `POST <base>/<alias>/close?identifierType=alias` |

```yaml
sinks:
  - { type: incident_io, url_env: MITOSHI_INCIDENT_URL, token_env: MITOSHI_INCIDENT_TOKEN, on: [failure, "finding:high"] }
  - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }
  - { type: opsgenie, token_env: MITOSHI_OPSGENIE_KEY, on: [failure] }
```

- The dedup key is `mitoshi:<repo>:<workflow>:<rule>`, where `<rule>` is `failure` for a failed run or the detector id (`PAR001`) for a finding. Repeated failures of one workflow update one incident instead of opening many. GitHub gives each try of an update of Dependabot a new name, so an update counts under what it updates, such as `Dependabot: npm in /web for vite`, and its next try that passes resolves the incident. A key longer than 255 characters is replaced by a SHA-256 of it.
- A run that concludes `success` resolves every incident Mitoshi opened for the same repository and workflow whose rule did not fire again in that run.
- The [browser test events](CONFIG.md#browser-tests) have one incident per repository: `mitoshi:<repo>:broken_test` closes when every test it was opened for passed again (or went into quarantine), `mitoshi:<repo>:flaky_rate` when the rate was at or below the number for 20 runs. They map to `high` and `medium`.
- Severities map to the tool: `critical` to PagerDuty `critical` and Opsgenie P1, `high` and a failed run to `error` and P2, `medium` to `warning` and P3, lower to `info` and P4 or P5.
- An incident follows the newest run. A green run resolves only what an earlier run opened, and a failed run that ended before the last green one opens nothing, whatever the order in which they are read. A green run whose findings were not read resolves `failure` only.
- Open incidents are remembered in memory (at most 4096 per destination). After a restart Mitoshi does not know what it opened, so an incident left open at restart is closed from the tool, not by the next green run.
- [`mitoshi analyze`](guide/10-cli-tui-mcp.md#tell-the-team-when-a-run-ends) reads one run and ends, so it does not know what is open. A failed run opens the incident of its workflow, and a green run always sends the message that resolves it, whether or not one is open. It never resolves the incident of a finding, and it takes the run you name for the newest one.
- The key does not include the branch. A green run of one branch resolves an incident opened by another branch of the same workflow; let an incident tool hear only of workflows that run on your default branch.

## Grafana dashboard

`deploy/grafana/mitoshi-ci-fleet.json` (version 2) has `schemaVersion` 39 (Grafana 11.0) and loads in Grafana 11 and 12, which migrate it forward. The dashboard keeps its `uid`, so importing it over version 1 replaces it in place.

Variables: `datasource` (type Prometheus), `org`, `repo`, `workflow`, `ref_class` (multi-select with All, to read the default branch, pull requests and the rest apart), `job`, `compare` and `mitoshi_url`. `compare` chooses the previous period (`1d` or `1w`, default `1w`) for the "now against before" panels, because PromQL needs a fixed `offset`. `mitoshi_url` is the base address of your Mitoshi (default `http://localhost:8080`); set it to the address people use, since the data links open the portal there.

Rows and panels:

| Row | Panels |
| --- | --- |
| Top | failure rate and the duration of the slowest 5% of the runs, each with the previous period and the change; runs, cost, flaky reruns; when the export started and the time since the last exported run |
| Default branch | failure rate, red or green now, the usual time to green and that of the slowest 10%, a red and green timeline per workflow, time to green by workflow |
| Reliability | failure rate by repository, runs by conclusion, failure rate and runs by branch type, findings by rule and severity |
| Speed | run duration heatmap, the usual duration and the slowest 5% over time, the slowest workflows |
| Jobs | the slowest jobs, job failure rate, the slowest 5% of a job over time |
| Flaky reruns | flake rate by repository, default branch against pull requests, pull requests hit by flakes, flaky reruns by repository |
| Waste | wasted machine time by reason and by workflow, cancelled and skipped runs |
| Runners | runner minutes, billed minutes and cost by runner class and OS |
| Queue and capacity | runs in flight by state, the usual waiting time and the slowest 5%, queued runs now |
| Cost and quota | cost by repository, GitHub quota per identity |

Annotations mark when REG001 (a job or a step was slower than usual) fired and when a default branch turned red. Data links on the series and tables open the matching Mitoshi page (fleet, runs, pull requests or trends of the repository) with the dashboard time range, `var-workflow` and `var-ref`, and never a run id: the series have none, and Mitoshi is where a single run is read.

When the series arrive through OTLP into Mimir or Grafana Cloud, names and labels are the same as in the Prometheus table, so the same dashboard works.

## Alert rules

`deploy/grafana/mitoshi-ci-alert-rules.json` is a starter set in the Grafana alerting provisioning format (`apiVersion: 1`), one group `mitoshi-ci` in the folder `Mitoshi`, evaluated every minute. Thresholds are examples to tune, not recommendations for your repositories.

| Rule | Fires when | For |
| --- | --- | --- |
| `mitoshi-default-branch-failure-rate` | failure rate on `ref_class="default"` per repository over 1 hour is above 0.3 | 15 min |
| `mitoshi-default-branch-red` | a workflow on the default branch is red | 1 hour |
| `mitoshi-run-duration-regression` | the slowest 5% of the runs of the last day take over 1.5 times as long as a week earlier (p95) | 30 min |
| `mitoshi-queue-p95` | the slowest 5% of the runs of 15 minutes wait over 300 seconds (p95) | 15 min |
| `mitoshi-series-dropped` | any series was refused by the cap | 5 min |
| `mitoshi-export-stale` | no run has been exported for 24 hours (a missing series also alerts) | 5 min |

Every query names the data source as the placeholder `${MITOSHI_PROMETHEUS_UID}`; replace it with the uid of your Prometheus data source before provisioning (alert queries cannot use dashboard variables). The other rules treat "no data" as healthy so a quiet repository does not page anyone.

Not verified against a live Grafana: importing the dashboard, rendering every panel and provisioning the rules. Check both in a test folder first.

## Portal and API

The portal reads the same facts from its own API, for the window the poller holds (the newest runs of each repository, about 30), so a figure there says how many runs it counted and shows "not enough runs" instead of a zero. `GET /api/runs` takes `ref=default|pr|other`, `GET /api/stats` returns the jobs and the runners of a window, and `GET /api/config` lists the exports with `since`, `observed` and `grafana_url`. Details are in [CONTRACT.md](CONTRACT.md).

The per-test ranking (`GET /api/tests`) has no exported series. A test name is a label of unbounded cardinality (thousands of names per repository, renamed by every refactor), which is the explosion the job label cap above exists to avoid, and a per-test counter would also need the report of every run, not the window the portal reads. Use the portal ranking, or load the JUnit files into a store built for test data.
