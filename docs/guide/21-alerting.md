# Alerting

Alerting answers two questions: what turns a run into a finding, and where findings are sent. Open it from the sidebar (`/alerting`). Rules and destinations (`sinks` in the configuration file) are written, changed and removed on the page, by the people who may change the settings of the server; everybody else reads them. A change is saved in `mitoshi.yaml` (in the settings database of a team server that uses one) and is in force at once, also for the runs that are already there. You can also edit the file: it is followed while the server runs.

It has three tabs.

## Rules

The list holds everything that can raise a finding: your own rules first, then the ones of [extensions](31-extensions.md) and external programs, then every built-in detector by what it looks at: Duration, Split jobs, Cache, Resources, Failures and Operations. Each has a switch, and says how many of the last 30 finished runs it flags. A built-in detector that waits for data says so (resource detectors need the [sampler](04-sampler-action.md)). What you click opens beside the list and has an address of its own, such as `/alerting/rules?open=PAR001`.

**New rule** stands at the end of the tabs and opens an empty form. A rule flags a job, or a step, when all that you fill in holds: its name, how it ended, how long it took, its share of the job, how long it waited, and its CPU and memory. While you write, the form shows which of the last runs it would flag, before you save it. The same rule in the file:

```yaml
rules:
  - id: SLOW-LINT
    title: "Lint step is slow"
    when: { step_name: "lint", pct_of_job: ">40" }
    severity: medium
    action: "Run lint only on changed files"
```

The numbers of a built-in detector are changed in the same place, beside the list and with the same preview; [Settings](23-settings.md), Detection, shows the ones of all detectors together. To hear of long waits for a machine, tune the check `QUE001`. It looks at one run at a time, and in it at the jobs that waited longest for each kind of machine: the slowest 5% of them. Waits that add up only over many small runs show under [Performance, Queue](03-the-portal.md#queue), not as a finding. The detectors are described in [detectors and diagnosis](09-detectors-and-diagnosis.md).

## Destinations

The places that hear of a run: **Slack**, **Microsoft Teams**, **Webhook** (signed JSON), **Generic JSON** (unsigned), the incident tools, and the ones of extensions. The list says when each one sends and what became of its last message. A destination opens beside the list, with the host it posts to; the full address is never shown. **Send a test message** sends one to the saved address and says what came back.

**New destination** stands at the end of the tabs and asks for the kind, the address and the events. On a local server you may paste the address: it is kept in a file of its own that only you can read, beside the configuration, and never written in `mitoshi.yaml`. On a team server you name a variable that starts with `MITOSHI_SINK_`, which the operator sets.

### Connect Slack

1. In Slack, add an **incoming webhook** to the channel that should hear of your runs. Slack gives you an address for it.
2. In Mitoshi, open Alerting, Destinations and press **New destination**. Choose Slack and paste the address. On a team server, choose the variable that holds it.
3. Choose what to hear of, for example every run that fails, and save.
4. Press **Send a test message**. The page says what Slack answered, and the message stands in the channel.

Microsoft Teams works the same way, with the address of a [webhook of its own](../CONFIG.md#microsoft-teams).

### In the file

```yaml
sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }
```

`on` takes `failure`, `regression`, `finding:<severity>`, `broken_test` and `flaky_rate:<0-99>`. The URL must be `https` and is read from the variable named by `url_env`. `repos` limits a destination to some repositories (`owner/name` or `owner/*`); without it the destination takes the runs of every repository the server follows. Each event is sent once per destination and run attempt, when the run completes and whether or not somebody has it open; a local `mitoshi serve` reads on demand by default and reports the runs you open, unless it runs with `--sync background`. To hear about one run only, in either mode, [follow it](03-the-portal.md#follow-a-run) and choose the destination there. Incident tools (`incident_io`, `pagerduty`, `opsgenie`), Prometheus metrics and OTLP are set up as in [export](../EXPORT.md). The body format and retries are in [CONFIG.md](../CONFIG.md#sinks).

A run that ended while the server was off raises no `failure`, `regression` or `finding`. Its tests are still read when it ended in the last 6 hours, so it can raise the two events below. A run that ended earlier raises nothing.

`mitoshi analyze` tells the destinations when it runs in a job of GitHub Actions, unless you add `--notify=false`. Typed by hand it tells nobody, unless you add `--notify`.

### Tests that broke

Two events look at the [tests](27-end-to-end-tests.md) of the default branch, for all its workflows together:

- `broken_test`: a test broke, which is the word **Broken** of the test pages: its last two runs failed, after one that passed. You get one message when it becomes true and none for the runs that fail after that.
- `flaky_rate:20`: more than 20% of the newest 50 runs had a flaky test. Take any number from 0 to 99.

```yaml
sinks:
  - { type: teams, url_env: MITOSHI_TEAMS_URL, on: [broken_test, "flaky_rate:20"] }
```

A run sends one message per event, with up to ten tests and a link to each when the server has a public address. The message waits for the results of the run, and a restart does not send it again. A test in [quarantine](14-concepts.md#flaky-tests-and-quarantine) is left out. The exact rules are in [CONFIG.md](../CONFIG.md#browser-tests), and so are the steps to make a webhook in [Microsoft Teams](../CONFIG.md#microsoft-teams).

## Lately

**Rules that fired** lists the rules and detectors that flagged one of the last 30 finished runs, with one mark for each run and the newest at the right. **Messages sent** lists the last messages, with the answer of the endpoint, or why one failed or was dropped. Each process keeps its last 200 since its start.

## Where the file is read

`serve` and `watch` read `mitoshi.yaml` from the working directory or from `--config`. A team server reads the file named by `actions_config`. Without a file, the first save makes one. A file with an unknown key stops start-up and lists every problem. While the server runs, a saved change of the file is in force about two seconds later; a file with a mistake changes nothing, and Settings names the line.
