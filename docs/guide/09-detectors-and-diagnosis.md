# Detectors and diagnosis

A detector is a check with a fixed rule over a run, the measurements of its machines when there are any, and the earlier runs of the same workflow. Each finding says in plain words what is wrong (`title`), what happened, with the figures (`happened`), and what to do first (`action`, a text and a kind). With them come an `id`, a `severity` (`critical`, `high`, `medium`, `low`, `info`), a `confidence`, the `evidence`, a `vs` line that says what it was compared with, and an estimate in `savings`. Mitoshi never runs the action.

The detector writes these sentences once, and every place shows them as they are: the pages, Slack and Teams, the comment on a pull request, `mitoshi analyze`, the terminal and an AI assistant. The names of your jobs, steps and files stand beside a sentence, never in it. An analysis that was stored before these sentences existed has no `happened` and shows its title alone.

List what a run produced:

```sh
mitoshi analyze <run-url> --format json
```

## Catalog

| ID | Name | Finds | Now against the ideal | What to do |
|---|---|---|---|---|
| PAR001 | Uneven split | One part of a split job runs much longer than the others (shard imbalance) | The slowest job of the group against the average of all (from 25% longer and 30 s on) and against an even split | Split the work by how long it takes |
| PAR002 | Jobs that decide the end | The jobs that ran one after the other up to the end of the run (the longest path) | Their time against the duration of the run | Make the longest one faster first; a job outside this chain does not end the run sooner |
| PAR004 | One long step | A step that takes most of its job (dominant step) | The share of the step in its job (over 50% and at least 2 min) | Split the step or make it faster; outside the longest path that saves machine time only |
| PAR005 | Repeated work | The same build or install step in several jobs of one run | The machine time of all copies against running it once (3 jobs or more, 2 min or more) | Run it once and hand the result on as an artifact or through a cache |
| PAR006 | Waiting for a machine | Jobs that waited before a machine took them | The wait of one job (1 min or more) | Add machines, or start fewer jobs at once |
| QUE001 | Long waits | Long waits for one kind of machine in one run | The slowest 5% of the jobs for it waited 2 min or longer (p95), over 3 or more jobs that started | Add machines of this kind, or start fewer of these jobs at once |
| SET001 | Getting ready | A job that spends much of its time on setting up tools (setup overhead) | The share of the setup steps in the job (over 25%) | Keep the tools in a cache or in a prepared image |
| CAC001 | Cache cost | A cache that takes long to fetch or to save | The time of the cache steps (30 s for one, 1 min for all of one name) | Look whether the cache is found, and how big it is |
| RES001 | Idle machine | A large machine that had little to do (underused runner) | The processor busy less than 25% of the time, on 4 cores or more | Take a smaller machine, or let the job do more at the same time |
| RES002 | Processor at its limit | Steps that kept the processor full (CPU saturation; needs measurements) | The processor at least 90% busy, or work that waits for it, in 2 measurements in a row. One finding for the run names the jobs, the worst first | Take a machine with more cores, or split the step over several jobs |
| RES003 | Memory nearly full | A step that came close to using up the memory, or a process the system stopped (OOM; needs measurements) | The memory at least 90% full, or work that waits for it, in 2 measurements in a row; or a stopped process | Let the step use less memory, or take a machine with more |
| RES004 | Waiting for the disk | A step that waited for the disk (I/O bound; needs measurements) | A wait for the disk of 20% or more, in 2 measurements in a row | Write less, or take a machine with a faster disk |
| REL003 | Close to the time limit | A job that used most of its time limit, or ran into it (timeout) | The duration against the limit (85%) | Make the job shorter; raise the limit only if the work is meant to take this long |
| REG001 | Slower than usual | A job or step that took longer than usual (regression) | This run against the usual time: the middle one of earlier runs that can be compared (15% and 20 s). The time lost sets the severity (5 min high, 2 min medium) | Look at what changed since the last run of usual length |
| CST001 | Cost | What the run cost at the list price | The cost so far against `budget_usd` (off at 0) | Start with the longest jobs and the machines that cost most per minute |
| FAIL001 | Test failure | A test that failed | From the log of the job | Run the test alone, then correct the code or the test |
| FAIL002 | Lint failure | What a check of the code found | From the log of the job | Run the same check on your own machine |
| FAIL003 | Build failure | Code that could not be built | From the log of the job | Correct the first error; the later ones often follow from it |
| FAIL004 | Machine failure | A machine that stopped or lost its connection, a full disk, a process stopped for lack of memory | From the log of the job or its annotations | Run the job again; if it repeats, look at the memory and the disk |
| FAIL005 | Download or network failure | Something that could not be downloaded, or versions that do not fit together | From the log of the job | Run it again after a network error; correct the version or the lock file otherwise |
| FAIL006 | Permission or secret failure | Something the job was not allowed to do | From the log of the job | Give the job the missing permission or secret |
| FAIL007 | Flaky failure | A failure that passed when the same commit ran again | The later run of the same commit | Repeat the test until it fails, correct the timing or the order it depends on, follow it in quarantine |
| OPS001 | Event delivery | An event of GitHub that did not arrive, or started no run | The delivery between GitHub and Mitoshi | Send it again, look at the trigger of the workflow and at the webhook |
| OPS002 | Machines available | A job that no machine took for a long time, or a machine of your own that is offline | A wait of more than 10 min, or no machine that fits | Start the machine again, or correct `runs-on` |
| VTC001 | Hint of vtc | What vtc found while it ran the tests | A hint in the [record of the vtc run](26-vtc.md) in the artifact of the job (one for each kind and subject, at most 10 in a run), with what vtc counted as the saving | Follow the hint: it names the package or the test and what to change |

The severities and limits shown are the ones at the start. Change them in the [configuration](08-configuration.md), add your own with rules or external detectors, and turn any off by its id. The word in brackets is the one a specialist would look for; the ids, the keys of the configuration and the names in `evidence` do not change with the words. The `FAIL` and `OPS` detectors need the diagnosis described below; without it they stay silent. Detectors that need measurements are listed under `coverage.skipped` in the analysis when the [sampler](04-sampler-action.md) did not run.

Text from CI (test names, files, messages) is never copied into a sentence; it is in the `untrusted` map of the finding.

## Reading an insight

The Insights tab merges the same finding across workflows and ranks the results by the time they cost per week, with the critical ones first. A week figure appears only after at least a day was observed, and it is a rate over the days of the runs that were read, not a forecast. Each one says what happened, what it costs and what to do, shows the numbers behind it, and offers a fix where there is one: a snippet to copy and adapt, built from the numbers of the finding and never run for you. The confidence badge names the rule and the thresholds in force that raised the finding. The savings of different insights can overlap, so they are never added into one total.

The **Insights** page of the menu does the same for every followed repository. Its tiles and its two charts count only the largest finding of each workflow, because findings of one workflow can point at the same minutes. An insight is **new** when it was seen in the last seven days of the range and in no run of the seven days before that was read; a workflow without such a run is not compared, so it raises no new ones. The filters stay in the address: `/insights?severity=high&detector=CAC001&new=1`.

A run nobody opened is listed but not read, because its jobs cost GitHub requests. The page says how many are missing, and **Read 10 more** reads the next ones, newest first.

## Diagnosis

Diagnosis turns a failed job into a list of failures. Mitoshi downloads the log of a completed job (the tail when over 5 MB), cuts it into steps and runs one parser per tool: `go test`, `go build`, jest and vitest, Playwright, Cypress, pytest, JUnit, golangci-lint, eslint, oxlint, tsc, npm, pnpm, yarn, docker and generic runner, GitHub, git and registry rules. If none matches, the exit code of the last `##[error]` line classifies the step.

Failure kinds: `test`, `lint`, `build`, `timeout`, `cancelled`, `infra`, `dependency`, `permission`, `gate`, `unknown`. A failure of a test an admin quarantined carries `quarantined`, is shown apart and raises no finding. Each failure carries a stable id, tool, title, file and line when known, an excerpt of at most 30 lines, its line in the job log, a hint with the command to reproduce, and `flaky`.

Refinements over a whole run: identical failures of sibling jobs collapse into one with a count; the generic failure of a gate job (such as `ci-ok`) becomes a `gate` failure that points to the jobs it needs; a cancelled job is explained when a newer run of the same workflow and branch started within 90 s (concurrency cancel) or a matrix sibling failed just before (fail-fast).

Delivery issues are kinds `webhook_failed`, `webhook_missing`, `runner_offline`, `queued_too_long` and `rate_limited`. With a GitHub App configured, failed webhook deliveries are read from GitHub. Without one, the issues are inferred from timing and marked `inferred`.

Read it from the API:

```sh
curl -s "http://127.0.0.1:7788/api/run/diagnosis?repo=owner/name&id=123&attempt=1"
```

The **Failures** page of the menu groups the same diagnosis over every followed repository. A cause is counted once per run; causes that belong to nobody's code (`infra`, `dependency`, `permission`, `timeout`) are one line across repositories, the others stay with theirs. A run is filed under the cause that broke most of its jobs, never under the gate job that repeats another failure, and under **flaky** when each of its causes also passed on the same commit. The page uses only the runs Mitoshi has read already and says how many of the failed ones that is; **Read** reads the next ten. The filters stay in the address: `/failures?view=runs&kind=test&red=1`.

The portal shows the diagnosis of one run on its **Failures** tab. Parser table, limits and error codes: [DIAGNOSIS.md](../DIAGNOSIS.md).
