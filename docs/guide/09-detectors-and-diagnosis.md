# Detectors and diagnosis

A detector is a deterministic check over a run, its optional runner samples and the history of the same workflow. Each finding has an `id`, a `severity` (`critical`, `high`, `medium`, `low`, `info`), a `confidence`, the `evidence`, a `vs` line that says what it was compared with, estimated `savings` and an `action` (text and kind). Mitoshi never runs the action.

List what a run produced:

```sh
mitoshi analyze <run-url> --format json
```

## Catalog

| ID | Finds | Now versus ideal | Suggested action |
|---|---|---|---|
| PAR001 | Shard imbalance in a matrix group | Slowest shard against the group mean or even split (default flag at 1.25x and 30 s) | Rebalance the work so siblings finish together |
| PAR002 | Longest path, also called critical path (info) | The jobs that set the run end, against wall clock | Shorten or parallelize the jobs on the chain |
| PAR004 | A step that dominates its job | Step share of the job (over 50% and at least 120 s) | Split or speed up that step; off the longest path that saves runner time only |
| PAR005 | The same step repeated in many jobs | Total runner time of all copies against running it once (3 or more jobs, 120 s or more) | Run it once and share the result by artifact or cache |
| PAR006 | Jobs waiting for a runner | Queue per job (60 s or more) | Add runner capacity or lower parallel starts |
| QUE001 | Runner label with a long p95 queue wait in one run | p95 wait of one label at 120 s or more over 3 or more started jobs | Add capacity for that label or lower parallel starts |
| SET001 | Setup steps eat the job | Setup share of the job (over 25%) | Cache the toolchain or use a prebuilt image |
| CAC001 | Slow cache restore or save | Cache step time (30 s per step, 60 s total) | Check the cache key and size |
| RES001 | Idle runner | Average CPU below 25% on 4 or more cores | Use a smaller runner or parallelize inside the job |
| RES002 | CPU saturated (needs samples) | CPU at or above 90% for 2 consecutive samples | More CPU or split the step |
| RES003 | Memory pressure or OOM (needs samples) | Memory at or above 90%, or an OOM kill | Lower memory need or use a larger runner |
| RES004 | I/O bound (needs samples) | I/O wait at or above 20% | Reduce disk traffic or use faster storage |
| REL003 | Job close to its timeout | Duration against the timeout (85%) | Shorten the job or raise the timeout |
| REG001 | A job or step slower than usual | This run against the usual time, the median of earlier comparable runs (15% and 20 s) | Compare with an earlier run to find the cause |
| CST001 | Billed cost | Cost so far against `budget_usd` (off at 0) | Review the longest jobs and costliest operating systems |
| FAIL001 | Failing test | From the job log | Reproduce the test alone and fix code or test |
| FAIL002 | Lint failure | From the job log | Run the linter locally |
| FAIL003 | Build error | From the job log | Fix the first error; later ones follow from it |
| FAIL004 | Infrastructure failure (runner lost, out of space, OOM exit) | From the job log or annotations | Rerun; if it repeats, check runner memory and disk |
| FAIL005 | Dependency failure (registry, network, resolution) | From the job log | Rerun for network errors; fix versions or lockfile for resolution |
| FAIL006 | Permission failure | From the job log | Grant the missing permission or credential |
| FAIL007 | Flaky failure | Passed on a re-run of the same commit | Repeat the test, fix the race, track a quarantine |
| OPS001 | Webhook failed or missing | Delivery between GitHub and Mitoshi | Redeliver, check the workflow trigger and webhook setup |
| OPS002 | Queued too long or runner offline | Queue longer than 10 min, or a self-hosted label with no runner | Bring a runner online or fix `runs-on` |
| VTC001 | A bottleneck vtc found in its own run | A hint in a [vtc run record](26-vtc.md) of the job artifact (one per kind and subject, at most 10 per run), with vtc's impact estimate as the saving | Follow the hint vtc printed: it names the package or test and what to change |

Severities and thresholds shown are defaults. Tune them with [configuration](08-configuration.md), add your own with rules or external detectors, and disable any by id. The `FAIL` and `OPS` detectors need the diagnosis described below; without it they stay silent. Detectors that need samples are listed under `coverage.skipped` in the analysis when the [sampler](04-sampler-action.md) did not run.

Text from CI (test names, files, messages) is never copied into the action text; it is in the `untrusted` map of the finding.

## Reading an insight

The Insights tab merges the same finding across workflows and ranks the results by the time they cost per week, with the critical ones first. A week figure appears only after at least a day was observed, and it is a rate over the days the analysed runs cover, not a forecast. Each card says what happened, shows the numbers behind it, says why it matters and offers a fix: a snippet to copy and adapt, built from the numbers of the finding and never run for you. The confidence badge names the rule and the thresholds in force that raised the finding. The savings of different insights can overlap, so they are never added into one total.

The **Insights** page of the menu does the same for every followed repository. Its tiles and its two charts count only the largest finding of each workflow, because findings of one workflow can point at the same minutes. An insight is **new** when it was seen in the last seven days of the range and in no analysed run of the seven days before; a workflow with nothing analysed in that week is not compared, so it raises no new ones. The filters stay in the address: `#/insights?severity=high&detector=CAC001&new=1`.

A run nobody opened is listed but not analysed, because reading its jobs costs GitHub requests. The page says how many are missing, and **Analyse 10 more** reads the next ones, newest first.

## Diagnosis

Diagnosis turns a failed job into a list of failures. Mitoshi downloads the log of a completed job (the tail when over 5 MB), cuts it into steps and runs one parser per tool: `go test`, `go build`, jest and vitest, Playwright, Cypress, pytest, JUnit, golangci-lint, eslint, oxlint, tsc, npm, pnpm, yarn, docker and generic runner, GitHub, git and registry rules. If none matches, the exit code of the last `##[error]` line classifies the step.

Failure kinds: `test`, `lint`, `build`, `timeout`, `cancelled`, `infra`, `dependency`, `permission`, `gate`, `unknown`. A failure of a test an admin quarantined carries `quarantined`, is shown apart and raises no finding. Each failure carries a stable id, tool, title, file and line when known, an excerpt of at most 30 lines, its line in the job log, a hint with the command to reproduce, and `flaky`.

Refinements over a whole run: identical failures of sibling jobs collapse into one with a count; the generic failure of a gate job (such as `ci-ok`) becomes a `gate` failure that points to the jobs it needs; a cancelled job is explained when a newer run of the same workflow and branch started within 90 s (concurrency cancel) or a matrix sibling failed just before (fail-fast).

Delivery issues are kinds `webhook_failed`, `webhook_missing`, `runner_offline`, `queued_too_long` and `rate_limited`. With a GitHub App configured, failed webhook deliveries are read from GitHub. Without one, the issues are inferred from timing and marked `inferred`.

Read it from the API:

```sh
curl -s "http://127.0.0.1:7788/api/run/diagnosis?repo=owner/name&id=123&attempt=1"
```

The **Failures** page of the menu groups the same diagnosis over every followed repository. A cause is counted once per run; causes that belong to nobody's code (`infra`, `dependency`, `permission`, `timeout`) are one line across repositories, the others stay with theirs. A run is filed under the cause that broke most of its jobs, never under the gate job that repeats another failure, and under **flaky** when each of its causes also passed on the same commit. The page uses only the runs Mitoshi has read already and says how many of the failed ones that is; **Read** reads the next ten. The filters stay in the address: `#/failures?view=runs&kind=test&red=1`.

The portal shows the diagnosis of one run on its **Failures** tab. Parser table, limits and error codes: [DIAGNOSIS.md](../DIAGNOSIS.md).
