# Alerting

Alerting answers two questions: what turns a run into a finding, and where findings are sent. Open it from the sidebar (`#/alerting`). The page is read only; you change it in `mitoshi.yaml` or, for detector toggles and thresholds, in [Settings](23-settings.md).

It has three tabs.

## Rules

Every detector that runs, grouped by what it looks at: Duration, Sharding, Cache, Resources, Failures and Operations. A filter switch narrows the list to one group or to **Yours**. Each row shows the detector id, what it checks, its current parameters and whether it is active, disabled or waiting for input (resource detectors need the [sampler](04-sampler-action.md)).

A row carries the YAML to tune or disable it. **Your rules** lists the rules you wrote under `rules:`, and external detectors you added under `detectors:` appear beside them. The built-in detectors are described in [detectors and diagnosis](09-detectors-and-diagnosis.md).

## Sinks

The notification sinks of the file, grouped by kind: **Webhook** (signed JSON), **Slack**, **Microsoft Teams**, **Generic JSON** (unsigned) and the incident tools. Each shows the events it sends and the host it posts to; the full URL is never shown. A sink whose URL variable is not set says so, because nothing is delivered in that case.

```yaml
sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }
```

`on` takes `failure`, `regression`, `finding:<severity>`, `broken_test` and `flaky_rate:<0-99>`. The URL must be `https` and is read from the variable named by `url_env`. `repos` limits a sink to some repositories (`owner/name` or `owner/*`); without it the sink takes the runs of every repository the server follows. Each event is sent once per sink and run attempt, when the run completes and whether or not somebody has it open; a local `mitoshi serve` reads on demand by default and reports the runs you open, unless it runs with `--sync background`. Incident tools (`incident_io`, `pagerduty`, `opsgenie`), Prometheus metrics and OTLP are set up as in [export](../EXPORT.md). The body format and retries are in [CONFIG.md](../CONFIG.md#sinks).

A run that ended while the server was off raises no `failure`, `regression` or `finding`. Its browser tests are still read when it ended in the last 6 hours, so it can raise the two events below. A run that ended earlier raises nothing.

`mitoshi analyze` never sends notifications.

### Browser tests that broke

Two events look at the [browser tests](27-end-to-end-tests.md) of the default branch, for all its workflows together:

- `broken_test`: a test broke, which is the word **Broken** of the test pages: its last two runs failed, after one that passed. You get one message when it becomes true and none for the runs that fail after that.
- `flaky_rate:20`: more than 20% of the newest 50 runs had a flaky test. Take any number from 0 to 99.

```yaml
sinks:
  - { type: teams, url_env: MITOSHI_TEAMS_URL, on: [broken_test, "flaky_rate:20"] }
```

A run sends one message per event, with up to ten tests and a link to each when the server has a public address. The message waits for the results of the run, and a restart does not send it again. A test in [quarantine](14-concepts.md#flaky-tests-and-quarantine) is left out. The exact rules are in [CONFIG.md](../CONFIG.md#browser-tests), and so are the steps to make a [webhook in Microsoft Teams](../CONFIG.md#microsoft-teams).

## Thresholds

For every detector with numbers, a table of each parameter with its current value, its default, a **yours** badge when you changed it and what it does.

```yaml
thresholds:
  PAR001: { ratio: 1.5, gap_s: 45 }
disable: [PAR004]
```

Omitted keys keep their defaults. To alert on queue wait, tune `QUE001`: it judges, inside one run, the p95 wait of the jobs of each runner label and raises a finding when it reaches `p95_s` over at least `min_jobs` started jobs. It looks at one run at a time, so a pool that is slow only across many small runs shows in the Queue view of Trends, not as a finding. The keys and defaults are listed in [configuration](08-configuration.md#thresholds).

## Where the file is read

`serve` and `watch` read `mitoshi.yaml` from the working directory or from `--config`. A team server reads the file named by `actions_config`. When no file exists the tabs say so and show the YAML to add. A file with an unknown key stops start-up and lists every problem. While the server runs, a saved change of the file is in force about two seconds later; a file with a mistake changes nothing, and Settings names the line.
