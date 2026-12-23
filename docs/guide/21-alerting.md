# Alerting

Alerting answers two questions: what turns a run into a finding, and where findings are sent. Open it from the sidebar (`#/alerting`). Rules and sinks are written, changed and removed on the page, by the people who may change the settings of the server; everybody else reads them. A change is saved in `mitoshi.yaml` (in the settings database of a team server that uses one) and is in force at once, also for the runs that are already there. You can also edit the file: it is followed while the server runs.

It has three tabs.

## Rules

Your own rules come first, with **New rule**, then the ones of [extensions](31-extensions.md) and external programs, then every built-in detector by what it looks at: Duration, Sharding, Cache, Resources, Failures and Operations. Each has a switch, and says how many of the last 30 finished runs it flags. A built-in detector that waits for data says so (resource detectors need the [sampler](04-sampler-action.md)).

A rule flags a job, or a step, by any of these together: a part of its name, how it ended, how long it took, its share of the job, how long it waited, and its CPU and memory. While you write one, the form shows which of the last runs it would flag, before you save it. The same rule in the file:

```yaml
rules:
  - id: SLOW-LINT
    title: "Lint step is slow"
    when: { step_name: "lint", pct_of_job: ">40" }
    severity: medium
    action: "Run lint only on changed files"
```

The numbers of the built-in detectors are in [Settings](23-settings.md), Detection, with the same preview. To alert on queue wait, tune **Queue wait** there (`QUE001`): it judges, inside one run, the p95 wait of the jobs of each runner label. It looks at one run at a time, so a pool that is slow only across many small runs shows in the Queue view of Trends, not as a finding. The detectors are described in [detectors and diagnosis](09-detectors-and-diagnosis.md).

## Sinks

The places that hear of a run, grouped by kind: **Slack**, **Microsoft Teams**, **Webhook** (signed JSON), **Generic JSON** (unsigned), the incident tools, and the ones of extensions. Each shows the events it sends, the host it posts to and its last message; the full address is never shown. **Send a test message** sends one now and says what came back.

**New sink** asks for the kind, the events and the address. On a local server you may paste the address: it is kept in a file of its own that only you can read, beside the configuration, and never written in `mitoshi.yaml`. On a team server you name a variable that starts with `MITOSHI_SINK_`, which the operator sets. In the file:

```yaml
sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }
```

`on` takes `failure`, `regression`, `finding:<severity>`, `broken_test` and `flaky_rate:<0-99>`. The URL must be `https` and is read from the variable named by `url_env`. `repos` limits a sink to some repositories (`owner/name` or `owner/*`); without it the sink takes the runs of every repository the server follows. Each event is sent once per sink and run attempt, when the run completes and whether or not somebody has it open; a local `mitoshi serve` reads on demand by default and reports the runs you open, unless it runs with `--sync background`. To hear about one run only, in either mode, [follow it](03-the-portal.md#follow-a-run) and choose the sink there. Incident tools (`incident_io`, `pagerduty`, `opsgenie`), Prometheus metrics and OTLP are set up as in [export](../EXPORT.md). The body format and retries are in [CONFIG.md](../CONFIG.md#sinks).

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

## Lately

**What fired** lists the rules and detectors that flagged one of the last 30 finished runs, with the newest one. **What was sent** lists the last messages, with the answer of the endpoint, or why one failed or was dropped. Each process keeps its last 200 since its start.

## Where the file is read

`serve` and `watch` read `mitoshi.yaml` from the working directory or from `--config`. A team server reads the file named by `actions_config`. Without a file, the first save makes one. A file with an unknown key stops start-up and lists every problem. While the server runs, a saved change of the file is in force about two seconds later; a file with a mistake changes nothing, and Settings names the line.
