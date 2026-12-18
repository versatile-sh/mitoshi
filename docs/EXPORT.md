# Export to Grafana, OTLP and incident tools

Mitoshi can push the CI data of every repository it follows into the observability stack you already run. Everything here is opt-in and off by default, configured in the same file as the notification sinks (`mitoshi.yaml`, or the file named by `actions_config` for `server`), and every secret is read from an environment variable that the file only names.

| You want | Turn on | Lands in |
| --- | --- | --- |
| Fleet charts and alerts on Prometheus | `exports.prometheus` | `GET /metrics` |
| Each run as a trace, plus the same metrics | `exports.otlp` | any OTLP/HTTP collector |
| Pages and incidents that resolve themselves | a `sinks` entry of type `incident_io`, `pagerduty` or `opsgenie` | the incident tool |
| A ready dashboard | import `deploy/grafana/mitoshi-ci-fleet.json` | Grafana 11 or later |

The `exports` block is read by `serve` and `server` only. Mitoshi exports a run once, when the poller has settled it as completed (after the final refetch of its jobs), and only if it completed after the process started, so a restart never replays history. Settings are read at start; restart to change them.

A config file found by name in the working directory cannot turn on `exports` or an incident sink: such a file is refused with a message to pass it with `--config`, the same rule that protects external detectors. A file given with `--config`, the user file and the `server` `actions_config` are trusted.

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

## Prometheus

`exports.prometheus.enabled: true` appends the CI series to `/metrics`. The operational series stay as they are. `/metrics` keeps its access rule (ingest token or admin session in team mode).

```yaml
scrape_configs:
  - job_name: mitoshi
    authorization: { credentials_file: /etc/prometheus/mitoshi-ingest-token }
    static_configs: [{ targets: ["mitoshi.internal:8080"] }]
```

| Series | Type | Labels |
| --- | --- | --- |
| `mitoshi_ci_runs_total` | counter | `org`, `repo`, `workflow`, `conclusion` |
| `mitoshi_ci_run_duration_seconds` | histogram | `org`, `repo`, `workflow` |
| `mitoshi_ci_run_queue_seconds` | histogram | `org`, `repo`, `workflow` |
| `mitoshi_ci_flaky_reruns_total` | counter | `org`, `repo`, `workflow` |
| `mitoshi_ci_cost_minor_units_total` | counter | `org`, `repo`, `workflow`, `currency` |
| `mitoshi_ci_findings_total` | counter | `org`, `repo`, `rule`, `severity` |
| `mitoshi_ci_rate_limit_remaining` | gauge | `identity` |
| `mitoshi_ci_series_dropped_total` | counter | none |

- Duration runs from run creation to completion. Queue time is the wait before the first job started.
- A flaky rerun is a run attempt above 1 that ended in success.
- Cost is in minor units (cents of USD) from the price table of the config (`cost.prices`); unpriced runs add nothing.
- `identity` is the GitHub identity in use followed by `@` and the owner it serves (for example `acme-app (7) @acme`), for at most 20 owners.
- Failure rate is derived, not stored: `sum(rate(mitoshi_ci_runs_total{conclusion=~"failure|timed_out"}[1h])) / sum(rate(mitoshi_ci_runs_total[1h]))`.
- Labels are bounded by design: no run, job, branch, actor or commit labels. Conclusions outside the GitHub set fold into `other`. The series total is capped at 10000; past it new series are refused and counted in `mitoshi_ci_series_dropped_total`, so alert on that being above 0.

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

- **Traces.** One trace per run attempt: a run span (workflow name, conclusion, repository, branch, event, queue seconds, cost, finding count), one child span per job (runner name, group, OS, labels, queue seconds, billed minutes, conclusion) and one grandchild per started step (number, kind, conclusion). Sampler data is summarized as attributes on job and step spans (`mitoshi.runner.cpu.avg_pct`, `.cpu.p95_pct`, `.memory.peak_pct`, `.memory.peak_bytes`, `.iowait.avg_pct`), not as raw samples. Each finding is a `finding` event on the run span. Trace and span ids derive from repository, run id and attempt, so a retried request carries the same ids.
- **Metrics.** The series of the table above, same names and labels, as cumulative sums, histograms and one gauge, sent at each flush when something changed.
- **Delivery.** Ingest never waits: a run goes to a bounded queue and is dropped, with a warning, when the queue is full. Up to 4 attempts with backoff 1 s, 2 s, 4 s (`Retry-After` honoured, capped at 30 s) on network errors, 408, 425, 429 and 5xx; other 4xx are final. Redirects are not followed. On shutdown one last attempt flushes what is buffered. Logs never contain the endpoint or the headers.

Tested shapes: the payloads are pinned by golden files in `internal/export/testdata`. Not verified against each vendor: Grafana Alloy and the OpenTelemetry Collector accept this JSON on their OTLP/HTTP receiver; check the receiver of your vendor (Datadog, Honeycomb, Tempo, Mimir) accepts `application/json` before relying on it.

## Alert sinks

Sinks sit next to `webhook`, `slack` and `generic`, with the same `on` events and the same delivery rules (bounded queue, 4 attempts, no redirects, never log the URL or a secret).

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

- The dedup key is `mitoshi:<repo>:<workflow>:<rule>`, where `<rule>` is `failure` for a failed run or the detector id (`PAR001`) for a finding. Repeated failures of one workflow update one incident instead of opening many. A key longer than 255 characters is replaced by a SHA-256 of it.
- A run that concludes `success` resolves every incident Mitoshi opened for the same repository and workflow whose rule did not fire again in that run.
- Severities map to the tool: `critical` to PagerDuty `critical` and Opsgenie P1, `high` and a failed run to `error` and P2, `medium` to `warning` and P3, lower to `info` and P4 or P5.
- Open incidents are remembered in memory (at most 4096 per sink). After a restart Mitoshi does not know what it opened, so an incident left open at restart is closed from the tool, not by the next green run.
- The key does not include the branch. A green run of one branch resolves an incident opened by another branch of the same workflow; point alerting sinks at workflows that run on your default branch.

## Grafana dashboard

`deploy/grafana/mitoshi-ci-fleet.json` has `schemaVersion` 39 (Grafana 11.0) and loads in Grafana 11 and 12, which migrate it forward. It uses a `datasource` variable (type Prometheus) and `org`, `repo` and `workflow` filters. Panels: failure rate, runs, cost, flaky reruns, failure rate by repository, runs by conclusion, findings by rule and severity, run duration and queue time p50 and p95, top slow workflows by p95, cost by repository and GitHub quota per identity.

When the series arrive through OTLP into Mimir or Grafana Cloud, names and labels are the same as in the Prometheus table, so the same dashboard works.
