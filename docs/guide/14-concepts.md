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

From these Mitoshi derives, per job and step: the duration, the percent of the job a step took, a progress estimate for the step under way, a trend against earlier runs of the same workflow, and the longest path (also called the critical path) through the `needs` graph. Open a run in the [portal](03-the-portal.md#a-run) to see them.

## Samples

A **sample** is one reading of the runner, taken by the [sampler](04-sampler-action.md) inside a job every 2 s by default: CPU, memory, disk, network, pressure stall, the heaviest processes and, for supported test runners, test progress. A value the platform cannot give is recorded as not available, not as zero.

Samples are what let Mitoshi say what a step used. Without them it still shows durations, shares, shard balance and trends from the GitHub API. A detector that needs samples and finds none lists itself under `coverage.skipped` instead of reporting the run as healthy.

## Findings and insights

A **finding** is the output of one deterministic detector on one run. It has an id such as `PAR001`, a target (a job, a step or the run), a severity, a confidence, the evidence, a `vs` line that says what it was compared with, an estimated saving and an action. Detectors are listed in [detectors and diagnosis](09-detectors-and-diagnosis.md).

**Insights** is the portal's name for findings: the Insights tab of a run groups them as Fix first, Worth a look and Good to know, and the Insights page shows them across runs. A finding marked `provisional` may change while the run is still going.

A finding compares **now** with **ideal**: the slowest shard against an even split, a step against the median of earlier runs. The saving is an estimate of what you would recover if the finding were fixed, not a promise. Text copied from CI into a finding (names, titles, log lines) sits under its `untrusted` map.

## Failures

A **failure** is not a finding. It is a piece cut from the log of a failed job: a kind (test, lint, build, timeout, infra, dependency, permission, gate or unknown), a title, the file and line when known, an excerpt and a hint. Failures are read on the Failures tab and feed the `FAIL` findings. See [diagnosis](09-detectors-and-diagnosis.md#diagnosis).

## Default branch, pull requests and branch type

Every run has a **branch type** (`ref_class`):

| Type | Which runs |
|---|---|
| **Default branch** | Runs of the repository's default branch, and scheduled runs |
| **Pull request** | Runs started by `pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment` or `merge_group` events, whatever their branch |
| **Other** | Everything else: feature branches pushed without a pull request, release branches, tags |

Pull request events are classified first, so a pull request into the default branch counts as a pull request, while the push that merges it counts as the default branch. The default branch is the one GitHub reports for the repository; when it is not known, `main`, `master` and `trunk` stand in. The type is a filter in the portal (**Branch type**) and a label on the exported metrics (`ref_class`).

The two matter for different questions. The **default branch** answers whether the code everyone builds on is healthy: a red default branch blocks the team. **Pull requests** answer how the review loop behaves, where a failure is often the change under review. Mixing them hides both, which is why default-branch health and time to green count default-branch runs only, and why the **Branch type** filter lets you do the same for the other pages.

## Time to green

**Time to green** is how long the default branch stays red. A red spell starts at the first failed (or timed out) default-branch run of a workflow and ends at that workflow's next successful run; the time between them, measured from the end of the failed run to the end of the successful one, is the time to green. Spells are counted per workflow, so one broken workflow does not hide in the green of another. A spell with no success after it yet is **open**: the workflow is red now and the spell is not part of the median.

The portal shows the **median** of the spells that closed in the range and how many closed. It needs at least two closed spells before it states a median and says "not enough episodes" below that, because one repair is an anecdote, not a typical time. Cancelled and skipped runs neither start nor end a spell.

## Flake rate and rerun minutes

A run is **flaky** here when it is a rerun (attempt above 1) that ended in success: it passed only after trying again. The **flake rate** is flaky runs over finished runs (cancelled and skipped runs are not finished). **Pull requests hit** counts the distinct head branches of the pull-request runs that were flaky. **Rerun minutes** is the run time of every attempt above 1, passed or not: time spent repeating work. **Cancelled minutes** is the run time of runs that ended cancelled; **skipped** runs are counted but bill nothing. These are run durations taken from the runs list. The exported counter `mitoshi_ci_wasted_runner_seconds_total` sums the runner seconds of jobs instead, so for a workflow with parallel jobs it is larger than the portal figure.

These figures read the runs the server holds, which are the newest runs of each repository, so each panel states how many runs it counted. A low count is a reason to read the rate cautiously, not evidence that nothing is flaky.

## Test ranking from JUnit reports

The Tests section of Insights ranks single tests. Mitoshi reads them from the report your tests already write: JUnit XML, .NET TRX, Jest and Vitest JSON, TAP and cargo libtest JSON lines ([the command for each stack](04-sampler-action.md#native-command-per-stack)). The format is told from the content, so a `.json`, `.jsonl`, `.tap`, `.trx` or `.xml` file inside the artifact needs no setting; other file extensions are skipped. Upload the report with `actions/upload-artifact` under a name that contains `junit`, `test-results`, `playwright`, `blob-report` or `cypress` (for example `name: junit-results`), or set your own patterns with `tests.artifact_globs` ([CONFIG.md](../CONFIG.md#tests)). For each scanned run it lists the run's artifacts, reads only the matching ones (over 20 MiB by byte ranges, up to 128 MiB) and keeps the parsed cases in the cache by artifact ID, so a report is downloaded once.

The tables show the slowest tests by the 95th percentile of their duration, the tests that failed in most runs, and the flaky ones. A test is **flaky** when its report records a retry that passed (`flakyFailure`, `flakyError`), when the same case appears failed and then passed in one report, or when it failed in one run and passed in another run, or in a rerun, of the same commit and workflow. Each table says how many runs had a report; runs without one are counted, not guessed. Reports uploaded by `mitoshi run` are not read yet.

## Flaky tests and quarantine

The Flaky view of **Tests** (and the Flaky section of a repository's Insights) ranks the tests that failed and passed on the **same commit**. It uses the same JUnit reports as the Tests section, so it needs the same artifacts. For each test it counts the commits it ran on and the **flips**: commits of one workflow where it failed in one run and passed in another, where a rerun changed its result, or whose report records a retry that passed. Two shards or machines of one run are never compared with each other: the reports of a rerun are matched to the earlier ones by the name of the artifact, with or without the number of the attempt in it (`junit-1`, then `junit-2`). The **flip rate** is flips over commits, so a test that fails every time is not flaky and never shows. **Last seen** is the newest report that held the test. Open a row to see its history: every run, the commit and the outcome, with the flipped commits marked. Runs without a commit are never counted as flips.

An **admin** can quarantine a test of any stack, with a reason and a day on which it ends: on the page of a failed or flaky test of a run, on the history of a test, and on the Flaky view of Tests. Its failures are then reported apart: the diagnosis lists them under "Quarantined tests" and does not count them, the failure detectors raise no finding for them (so no alert), the comparison of a pull request has them in a list of their own, a badge and a commit status do not turn red because of them, and the lists of Tests have them last or apart. The numbers of the past keep counting them. Quarantine hides a failure from alerts, it does not fix the test: lift it when the test is fixed. When its day comes the test counts again, and its row and the list say that the quarantine is over. [`mitoshi tests quarantine list`](10-cli-tui-mcp.md#tests) prints the list in the form a test runner needs to skip the tests. Quarantining and lifting are audited actions (`flaky.quarantine`, `flaky.unquarantine`) that need `admin_settings` on the repository; in local mode the person at the machine can do both. The list is kept per repository in the store you configured (memory, file or Postgres).

## Repository scope and fleet scope

Every page follows the repositories chosen in the top bar of the [portal](03-the-portal.md). Choosing one repository is **repository scope**: runs, pull requests and findings of that repository. Choosing several, or all, is **fleet scope**: the same pages across every followed repository, with the Repositories page ranking them by health.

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

- **Polling.** `serve`, `watch` and `tui` poll the GitHub API; `analyze` and `mcp` read it once per call. The poller reads running runs every 3 s by default (`--fast`) and quiet repositories from 15 s (`--slow`), backing off while nothing changes, uses ETags and handles rate limits. A repository with no recent push sleeps (**Idle**) and one with no workflows is not polled (**No Actions**); see [data sources](22-data-sources.md). Nothing changes in your workflows.
- **Webhooks.** The team server accepts `workflow_run`, `workflow_job` and `check_run` deliveries at `/api/webhook`, checks each by HMAC and refreshes the run it names, so it hears about a run without waiting for a poll. A local `serve` accepts the same deliveries when `MITOSHI_WEBHOOK_SECRET` is set ([data sources](22-data-sources.md)).
- **Samples** arrive separately, from the sampler: through a check run, or pushed to a server with the job's OIDC token.

Webhook delivery can fail. The `OPS001` detector reports a missing or failed delivery; without a GitHub App it is inferred from timing and marked `inferred`.
