# Concepts

The words Mitoshi uses, in the order a run produces them: first in plain words, then the name a specialist would look for. A word stands for the same thing in the portal, the JSON, the terminal and the MCP tools. For one word at a time, open Help in the portal and choose **Glossary**.

## Run, job and step

| Word | What it is |
|---|---|
| **Run** | One start of a workflow on GitHub Actions. Starting it again makes a new **attempt** of the same run, with the same number and the same code. A run carries its workflow, event, branch, commit and title, and who started it |
| **Job** | A part of a run, on a machine (a runner) of its own. Jobs work side by side, except when one `needs` another. A job carries its status, its result, the label of the machine it asks for, its time limit if it has one, and its steps |
| **Step** | One thing a job does, such as fetching the code or running the tests. Steps come one after the other. A step carries its number, name, status, result, start and end |
| **Group** | Jobs that are one job started several times with other values (a matrix). When they share one piece of work, such as the tests, each of them does a part of it (a shard) |

**Status** is where a run is: queued, in progress or completed. **Conclusion** is how it ended: success, failure, cancelled and so on. A run that is still going has no conclusion yet.

From these Mitoshi works out how long each job and step took, which share of its job a step had, how far the step under way has come, and whether it was slower than [usual](#usual-time-and-slowest-runs). Open a run in the [portal](03-the-portal.md#a-run) to see them.

## Duration, waiting time and machine time

A run has three times. They have these names everywhere: in the portal, the reports, the CLI and the MCP tools.

| Figure | What it is | Field |
|---|---|---|
| **Duration** | How long somebody waits for the run: from its first job being queued to its last job ending. Also called wall time | `wall_s` |
| **Waiting time** | How long the jobs waited for a free machine before they started. Also called queue time. The column of a table says **Waited** | `queue_s` |
| **Machine time** | The time of all machines added up, which is what a bill counts. Also called runner time | `runner_s` |

Three jobs of 4 minutes, side by side, take 4 minutes of duration and 12 minutes of machine time. When only two machines are free, the third job waits 4 minutes, so the duration is 8 minutes and the machine time is still 12.

So each time has its own remedy. More machines shorten the waiting time. A shorter [longest path](#longest-path-and-uneven-split) shortens the duration. Less work, or the same work done once, lowers the machine time.

## Longest path and uneven split

The **longest path** (also called the critical path) is the jobs that ran one after the other until the run ended. Only they decide when it ends. A build takes 3 minutes, then the tests take 8, and a lint of 2 minutes runs beside them: the run takes 11 minutes, and a faster lint changes nothing. Mitoshi reads the path from the clock, from the end back: the job that ended last, then the last one that ended before it started, and so on. Make the longest job of the path faster first.

An **uneven split** (shard imbalance) is when several machines share one piece of work and one of them gets much more of it. Three machines take 2, 2 and 6 minutes: the run waits for the 6, although an even split would end after 3m 20s. Split the work by how long it takes, not by the number of files.

## Usual time and slowest runs

The **usual time** (the median, `p50`) is the middle one when you put the times in order. Of 4, 5, 5, 6 and 20 minutes it is 5. One very slow run does not move it; an average would say 8. A run is compared with the last 10 good runs of the same workflow and branch, and with fewer than 5 there is nothing to compare with. On a page with a time range, it is the middle one of the runs in that range that passed or failed at their first attempt.

The **slowest 5%** (the 95th percentile, `p95`) begin at the time that 95 of 100 runs stayed within. When it says 14 minutes and the usual time is 5, most people wait about 5 minutes and one in twenty waits 14 or more.

## Samples

A **sample** is one reading of the machine while a job runs. The [sampler](04-sampler-action.md), a small program you add to the job, takes one every 2 seconds: how busy the processor, the memory, the disk and the network are, how long work had to wait for them (pressure), the heaviest processes and, for the test tools it knows, how far the tests have come. What a system cannot tell is noted as not available, not as zero.

Without samples Mitoshi knows how long everything took. With them it can also say why: the processor was at its limit, the memory was nearly full, or the step waited for the disk. A detector that needs samples and finds none is listed under `coverage.skipped`, so that a run nobody measured does not look healthy.

## Findings and insights

A **finding** is something that one detector noticed in one run, for example a job that came close to its time limit. The portal also calls it an **insight**. It says:

- what is wrong (`title`), what happened (`happened`) and where (`target`: a job, a step or the run), with the figures behind it (`evidence`) and what they were compared with (`vs`);
- how bad it is (`severity`: critical, high, medium, low or info) and how sure Mitoshi is (`confidence`: high, medium or low);
- how much time you could win back (`savings`), which is an estimate and no promise, and what to do first (`action`). Mitoshi never does it for you.

The Insights tab of a run lists its findings, the worst first; the Insights page has those of every run in one list. While a run is still going a finding can be `provisional`: it may change until the run ends. Names, titles and lines of logs that come from your CI stand apart in a finding, under `untrusted`. Every detector with its id, such as `PAR001`, is in [detectors and diagnosis](09-detectors-and-diagnosis.md).

## Failures

A **failure** is not a finding. It is the piece of the log of a failed job that says what broke: its kind (test, lint, build, timeout, infra, dependency, permission, gate or unknown), a title, the file and line when the log names them, the lines themselves and a hint. A job of the kind `gate` broke nothing: it only reports the result of other jobs. The Failures tab shows them, and the `FAIL` findings are made from them. See [diagnosis](09-detectors-and-diagnosis.md#diagnosis).

## Default branch, pull requests and branch type

Every run has a **branch type** (`ref_class`):

| Type | Which runs |
|---|---|
| **Default branch** | Runs of the repository's default branch, and scheduled runs |
| **Pull request** | Runs started by `pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment` or `merge_group` events, whatever their branch |
| **Other** | Everything else: feature branches pushed without a pull request, release branches, tags |

The event decides first. A pull request into the default branch counts as a pull request, and the push that merges it counts as the default branch. The default branch is the one GitHub reports for the repository; when it is not known, `main`, `master` and `trunk` stand in. The type is a filter in the portal (**Branch type**) and a label on the exported metrics (`ref_class`).

The two answer different questions. A red **default branch** stops everybody, because all work starts from it. A red **pull request** is often what it is for: it found a mistake before the merge. Counted together they hide each other. That is why the health of the default branch and the time to green leave pull requests out, and why the filter lets you do the same on the other pages.

## Failure rate

The **failure rate** is the share of runs that failed, or ran into their time limit, among those that passed or failed. Of 39 such runs 26 failed: 66.7%. Cancelled and skipped runs do not count, because they say nothing about the code. Home, Repositories, Failures and the page of a repository all count it this way.

## Time to green

**Time to green** is how long the default branch stays red: from the end of the run that failed, or ran into its time limit, to the end of the next run of the same workflow that passed. Red at 10:00 and green at 10:40 is 40 minutes. Each workflow is counted alone, so one that is broken does not hide behind another that passes. As long as nothing has passed yet, the workflow is red now, and that time is not counted. Cancelled and skipped runs change nothing.

The portal shows the usual one of the times that ended in the range (their median) and how many there were. It needs at least two, because one repair says little about the next.

## Flake rate and rerun minutes

A run is **flaky** here when it passed only after somebody started it again (attempt 2 or later). These figures stand on the pages about it:

| Figure | What it is |
|---|---|
| **Flaky runs** (flake rate) | The share of flaky runs among the finished ones. Cancelled and skipped runs are not finished |
| **Pull requests hit** | On how many branches of pull requests a run was flaky |
| **Time in reruns** (rerun minutes) | How long every attempt after the first took, whether it passed or not: time spent on the same work again |
| **Cancelled runs** | How many were cancelled, and how long they had run |
| **Skipped runs** | How many. They cost nothing |

These are durations of runs. The exported counter `mitoshi_ci_wasted_runner_seconds_total` adds the machine time of the jobs instead, so it is larger when jobs run side by side.

The figures come from the runs Mitoshi holds, which are the newest of each repository, so every panel says how many it counted. With only a few runs, read the share with care: that none was flaky then proves little.

## Test ranking from JUnit reports

Mitoshi lists the slowest tests, the ones that fail most and the flaky ones. It reads them from the report your tests already write: JUnit XML, .NET TRX, Jest and Vitest JSON, TAP and cargo libtest JSON lines ([the command for each stack](04-sampler-action.md#native-command-per-stack)).

Keep the report as an artifact with `actions/upload-artifact`, under a name that contains `junit`, `test-results`, `playwright`, `blob-report` or `cypress`, for example `name: junit-results`. Other names work when you list them in `tests.artifact_globs` ([CONFIG.md](../CONFIG.md#tests)). The format is told from the content of a `.json`, `.jsonl`, `.tap`, `.trx` or `.xml` file; other files are skipped. Only artifacts with such a name are read, up to 128 MiB each, and each one once: what was read is kept.

The slowest tests are ranked by the time that 95 of 100 of their results stayed within ([slowest 5%](#usual-time-and-slowest-runs)). A test is **flaky** when its report says that a second try passed (`flakyFailure`, `flakyError`), when it failed and then passed in one report, or when it failed in one run and passed in another run, or in a later attempt, of the same commit and workflow. Each list says how many runs had a report; the others are counted, not guessed. Reports uploaded by `mitoshi run` are not read yet.

## Flaky tests and quarantine

**Tests**, Flaky lists the tests that failed and passed on the **same commit**: nothing was repaired in between, so chance decided. It reads the same reports as the ranking above.

| Column | What it says |
|---|---|
| **How often** | The share of the commits of a test that it both failed and passed (flip rate). A test that fails every time is broken, not flaky, and is not in the list |
| **Commits** | On how many commits that happened (flips), of how many it ran on |
| **Last time** | When a commit last both failed and passed it |

A commit counts when the test failed in one run of a workflow and passed in another, when a later attempt changed its result, or when its report says that a second try passed. Machines of one run are never compared with each other, also not when they share the tests (shards): a report is compared with that of an earlier attempt by the name of its artifact, with or without the number of the attempt in it (`junit-1`, then `junit-2`). Runs without a commit do not count. Open a row for the history of the test: every run, its commit and its result.

**Quarantine** sets a flaky test aside, with a reason and a day on which that ends. An admin can do it for a test of any stack: on the page of a failed or flaky test of a run, on the history of a test and in this list. From then on its failures are shown apart, and

- they raise no finding, so they send no alert;
- they do not turn a badge or a commit status red;
- the diagnosis has them under "Quarantined tests", the comparison of a pull request in a list of their own, and the lists of tests last or apart.

The numbers of the past still count them. Quarantine buys time, it repairs nothing: end it when the test is repaired. When its day comes the test counts again, and its row says that the quarantine ended.

[`mitoshi tests quarantine list`](10-cli-tui-mcp.md#tests) prints the list in the form a test tool needs to skip the tests. Setting a test aside and ending it are in the audit log (`flaky.quarantine`, `flaky.unquarantine`) and need `admin_settings` on the repository; on your own machine you can do both. The list is kept per repository in the store you configured (memory, file or Postgres).

## Repository scope and fleet scope

Every page follows the repositories chosen in the bar at the top of the [portal](03-the-portal.md). With one repository you see its runs, pull requests and findings (repository scope). With several, or all, you see the same pages across them (fleet scope), and the Repositories page puts the one in the worst state first.

The fleet is every repository that one Mitoshi follows. On your own machine these are the ones your token can see, or the ones you name: see [which repositories appear](33-which-repositories-appear.md). On a [team server](06-team-server.md#repository-discovery) each person sees the repositories they can read on GitHub, as far as its configuration and its access policy allow ([authorization model](../AUTHZ.md)).

## Local and team

| | Local | Team |
|---|---|---|
| Command | `serve`, `watch`, `tui`, `run` | `server` |
| Who sees it | You, on `127.0.0.1` | People who sign in and have access to a repository |
| GitHub token | Yours, kept inside the process | A GitHub App, read-only |
| Storage | A directory (default `file:$XDG_STATE_HOME/mitoshi/store`), memory or Postgres | Memory, a directory or Postgres |
| History | Of this machine, while the store lasts | Shared, in storage you run |
| Audit log | A team server feature | Append-only, with a hash chain |

Local mode needs nothing in your workflows and sends nothing to a Mitoshi server. A team server is yours to host: it is the same program with a configuration file. Start with the [quick start](02-quick-start-local.md), and move to the [team server](06-team-server.md) when you want people to sign in, one history for all, and events sent by GitHub. The table does not cover what your own workflow sends, nor the destinations you connect.

## Data sources: polling and webhooks

Mitoshi learns about a run in one of two ways, and the pages look the same with both.

- **It asks GitHub** (polling). A local `serve` asks about the page you look at, and about nothing in the background unless you start it with `--sync=background`. `watch` and `tui` ask again and again while they are open: every 3 seconds for a run that is going (`--fast`), from every 15 seconds for a quiet repository (`--slow`), and less often as long as nothing changes. `analyze` and `mcp` ask once per call. Nothing changes in your workflows.
- **GitHub tells it** (webhooks). GitHub sends a message to `/api/webhook` the moment something happens: `workflow_run`, `workflow_job` and `check_run` for a run, `pull_request`, `pull_request_review` and `push` for the page of a pull request. An open page then goes on at once. Each message is checked by its signature (HMAC). This is how a team server works; a local `serve` takes the same messages when `MITOSHI_WEBHOOK_SECRET` is set.

The readings of the sampler arrive on a way of their own: through a check run, or sent to a server with the OIDC token of the job.

What each repository uses right now, and how to switch the events on, is in [data sources](22-data-sources.md). A message can get lost. The detector `OPS001` says when one failed or never came; without a GitHub App it can only conclude that from the times, and then marks it `inferred`.
