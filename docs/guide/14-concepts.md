# Concepts

The words Mitoshi uses, in the order a run produces them. Each one is a field of the data model, so the same word means the same thing in the portal, the JSON, the TUI and the MCP tools.

## Run, job and step

| Term | Meaning |
|---|---|
| **Run** | One execution of a workflow on GitHub Actions, identified by repository, run id and attempt. A re-run is a new attempt of the same run. It carries the workflow, event, branch, commit, title and actor |
| **Job** | One job of the run. It has a status, a conclusion, runner labels, the jobs it `needs`, an optional timeout and its steps |
| **Step** | One step of a job, with its number, name, status, conclusion and start and end times |
| **Group** | Jobs that come from one matrix share a group name; the group is what shard balance compares |

Status is where the run is (queued, in progress, completed). Conclusion is how it ended (success, failure, cancelled and so on). A run that is still going has no conclusion yet.

From these Mitoshi derives, per job and step: the duration, the percent of the job a step took, a progress estimate for the step under way, a trend against earlier runs of the same workflow, and the critical path through the `needs` graph. Open a run in the [portal](03-the-portal.md#a-run) to see them.

## Samples

A **sample** is one reading of the runner, taken by the [sampler](04-sampler-action.md) inside a job every 2 s by default: CPU, memory, disk, network, pressure stall, the heaviest processes and, for supported test runners, test progress. A value the platform cannot give is recorded as not available, not as zero.

Samples are what let Mitoshi say what a step used. Without them it still shows durations, shares, shard balance and trends from the GitHub API. A detector that needs samples and finds none lists itself under `coverage.skipped` instead of reporting the run as healthy.

## Findings and insights

A **finding** is the output of one deterministic detector on one run. It has an id such as `PAR001`, a target (a job, a step or the run), a severity, a confidence, the evidence, a `vs` line that says what it was compared with, an estimated saving and an action. Detectors are listed in [detectors and diagnosis](09-detectors-and-diagnosis.md).

**Insights** is the portal's name for findings: the Insights tab of a run groups them as Fix first, Worth a look and Good to know, and the Insights page shows them across runs. A finding marked `provisional` may change while the run is still going.

A finding compares **now** with **ideal**: the slowest shard against an even split, a step against the median of earlier runs. The saving is an estimate of what you would recover if the finding were fixed, not a promise. Text copied from CI into a finding (names, titles, log lines) sits under its `untrusted` map.

## Failures

A **failure** is not a finding. It is a piece cut from the log of a failed job: a kind (test, lint, build, timeout, infra, dependency, permission, gate or unknown), a title, the file and line when known, an excerpt and a hint. Failures are read on the Failures tab and feed the `FAIL` findings. See [diagnosis](09-detectors-and-diagnosis.md#diagnosis).

## Repository scope and fleet scope

Every page follows the repositories chosen in the top bar of the [portal](03-the-portal.md). Choosing one repository is **repository scope**: pipelines, pull requests and findings of that repository. Choosing several, or all, is **fleet scope**: the same pages across every followed repository, with the Repositories page ranking them by health.

The fleet is the set of repositories one Mitoshi follows. `serve` follows the `--repo` flags you pass and can add more while it runs, up to 200. The team server follows the repositories of its configuration, and its access policy decides which of them a person may see ([authorization model](../AUTHZ.md)).

## Local and team

| | Local | Team |
|---|---|---|
| Command | `serve`, `watch`, `tui`, `run` | `server` |
| Who sees it | You, on `127.0.0.1` | People who sign in and have access to a repository |
| GitHub token | Yours, kept inside the process | A GitHub App, read-only |
| Storage | A directory (default `file:$XDG_STATE_HOME/mitoshi/store`), memory or Postgres | Memory, a directory or Postgres |
| History | Of this machine, while the store lasts | Shared, in storage you run |
| Audit log | A team server feature | Append-only, with a hash chain |

Local mode needs nothing in your workflows and sends nothing to a Mitoshi server. A team server is yours to host: it is the same binary with a configuration file. Start with the [quick start](02-quick-start-local.md); move to the [team server](06-team-server.md) when you want sign-in, shared history and webhooks. Check the network calls of your own workflow and of any sink you enable, because those are outside this table.

## Data sources: polling and webhooks

Mitoshi reads a run from one of two sources, and the view is the same.

- **Polling.** `serve`, `watch` and `tui` poll the GitHub API; `analyze` and `mcp` read it once per call. The poller reads running runs every 3 s by default (`--fast`) and idle repositories every 15 s (`--slow`), uses ETags and handles rate limits. Nothing changes in your workflows.
- **Webhooks.** The team server accepts `workflow_run`, `workflow_job` and `check_run` deliveries at `/api/webhook`, checks each by HMAC and refreshes the run it names, so it hears about a run without waiting for a poll.
- **Samples** arrive separately, from the sampler: through a check run, or pushed to a server with the job's OIDC token.

Webhook delivery can fail. The `OPS001` detector reports a missing or failed delivery; without a GitHub App it is inferred from timing and marked `inferred`.
