# Alerting

Alerting answers two questions: what turns a run into a finding, and where findings are sent. Open it from the sidebar (`#/alerting`). The page is read only; you change it in `mitoshi.yaml` or, for detector toggles and thresholds, in [Settings](23-settings.md).

It has three tabs.

## Rules

Every detector that runs, grouped by what it looks at: Duration, Sharding, Cache, Resources, Failures and Operations. A filter switch narrows the list to one group or to **Yours**. Each row shows the detector id, what it checks, its current parameters and whether it is active, disabled or waiting for input (resource detectors need the [sampler](04-sampler-action.md)).

A row carries the YAML to tune or disable it. **Your rules** lists the rules you wrote under `rules:`, and external detectors you added under `detectors:` appear beside them. The built-in detectors are described in [detectors and diagnosis](09-detectors-and-diagnosis.md).

## Sinks

The notification sinks of the file, grouped by kind: **Webhook** (signed JSON), **Slack** and **Generic JSON** (unsigned). Each shows the events it sends and the host it posts to; the full URL is never shown. A sink whose URL variable is not set says so, because nothing is delivered in that case.

```yaml
sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }
```

`on` takes `failure`, `regression` and `finding:<severity>`. The URL must be `https` and is read from the variable named by `url_env`. `repos` limits a sink to some repositories (`owner/name` or `owner/*`); without it the sink takes the runs of every repository the server follows. Each event is sent once per sink and run attempt, when the run completes and whether or not somebody has it open; a local `mitoshi serve` reads on demand by default and reports the runs you open, unless it runs with `--sync background`. Incident tools (`incident_io`, `pagerduty`, `opsgenie`), Prometheus metrics and OTLP are set up as in [export](../EXPORT.md). The body format and retries are in [CONFIG.md](../CONFIG.md#sinks).

A run that ended while the server was off raises none of these events, and neither does one that ended more than 6 hours before a server that was asleep saw it.

`mitoshi analyze` never sends notifications.

## Thresholds

For every detector with numbers, a table of each parameter with its current value, its default, a **yours** badge when you changed it and what it does.

```yaml
thresholds:
  PAR001: { ratio: 1.5, gap_s: 45 }
disable: [PAR004]
```

Omitted keys keep their defaults. To alert on queue wait, tune `QUE001`: it judges, inside one run, the p95 wait of the jobs of each runner label and raises a finding when it reaches `p95_s` over at least `min_jobs` started jobs. It looks at one run at a time, so a pool that is slow only across many small runs shows in the Queue view of Trends, not as a finding. The keys and defaults are listed in [configuration](08-configuration.md#thresholds).

## Where the file is read

`serve` and `watch` read `mitoshi.yaml` from the working directory or from `--config`. A team server reads the file named by `actions_config`. When no file exists the tabs say so and show the YAML to add. A file with an unknown key stops start-up and lists every problem.
