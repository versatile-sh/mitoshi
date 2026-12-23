# Logs and diagnosis

How a failed job becomes a list of failures with a hint. The pure part is `internal/diag`; GitHub access is `internal/github` (`DiagSource`); the HTTP surface is `internal/server/api/api_diag.go`; the findings are `internal/detect/fail.go`.

## Endpoints

| Endpoint | Needs | Returns |
| --- | --- | --- |
| `GET /api/run/logs?repo=&id=&attempt=&job=[&step=]` | `read_runs` and `export` | `text/plain`, ANSI stripped, secrets already masked by GitHub, at most 5 MB, `Range` supported |
| `GET /api/run/diagnosis?repo=&id=&attempt=` | `read_runs` | `{failures, annotations, delivery}` |

Errors are `application/problem+json` with `code`: `bad_request`, `not_found`, `not_ready` (409, the job still runs), `rate_limited` (429 with `retry_after_s`), `upstream_unavailable`. The server never logs log lines; it logs the repository, the job id and the error text of the call.

## Logs

GitHub serves `GET /repos/{o}/{r}/actions/jobs/{id}/logs` only after the job completes, through a redirect. The client follows it and never sends the token to the redirect host. The log of a completed job is cached by repository and job id (64 MB in total). When a page needs the logs of many jobs of a finished run, they come from the archive of the run in one request ([GitHub client](CONTRACT.md#github-client)). When a log is longer than 5 MB the tail is kept, because failures are at the end; `skipped_lines` is the count of lines dropped from the head, and every `log_line` already includes it.

A job log is cut into steps by its markers: the first lines are step 1 (`Set up job`), and each `##[group]Run ` line outside another group, `Post job cleanup.` and `Cleaning up orphan processes` start the next step that produced output. Steps that were skipped or never started produce no log and are left out of the count. If a user group is named `Run ...` the split may drift by one step; extra markers beyond the number of steps are ignored.

## Failures

Every parser runs over each failed step and their failures are merged. If none matches, the last `##[error]` line becomes an `unknown` failure for that step. A cancelled step is not a failure by itself; a cancelled job with no cause becomes one `cancelled` failure.

| Parser | Tool | Kind | Recognizes |
| --- | --- | --- | --- |
| `gotest.go` | `go test` | test, timeout | `--- FAIL: TestX` with subtests (parents dropped), a panic merged into its test, `test timed out`, `WARNING: DATA RACE`, `FAIL pkg`, `-json` events |
| `gobuild.go` | `go build`, `go vet`, `go` | build, dependency | `file.go:line:col: msg`, `[build failed]`, missing `go.sum` entry |
| `jest.go` | `jest`, `vitest` | test, build | `FAIL path`, `● Suite › test`, `Test suite failed to run`, `FAIL path > test` |
| `playwright.go` | `playwright` | test | the numbered block of each failed test, as the `list`, `line`, `dot` and `github` reporters print it: the test, its place, what was expected and what came. A test that passed on a retry is not a failure |
| `cypress.go` | `cypress`, `mocha` | test, build | the numbered list under `N failing` of each spec: the test or the hook, the line of the spec, what was expected and what came. A spec that Cypress could not load is one failure of kind build |
| `pytest.go` | `pytest` | test, dependency, build | the short summary (`FAILED path::test - msg`, `ERROR`) and the matching section |
| `junit.go` | `junit` | test | JUnit XML artifacts passed in `Input.JUnit` |
| `lint.go` | `golangci-lint`, `eslint`, `oxlint` | lint | `file:line:col: msg (linter)`, ESLint stylish and unix, oxlint graphical |
| `tsc.go` | `tsc` | build | `file(line,col): error TSxxxx` and the pretty form |
| `npm.go` | `npm`, `pnpm`, `yarn` | dependency | `ERESOLVE`, `ETIMEDOUT`, `E404`, `ERR_PNPM_*`; `ELIFECYCLE` only when nothing better exists |
| `docker.go` | `docker` | build | `failed to solve`, the failing instruction and the Dockerfile line |
| `rules.go` | `runner`, `github`, `git`, `registry`, `network`, `actions` | infra, dependency, permission, timeout | runner shutdown, lost communication, no space left, exit 137 or out of memory, rate limits, `Resource not accessible by integration`, bad credentials, 403, publickey, registry denied |

When no parser matches, the exit code of the last `##[error]` line classifies the step: 127 is `dependency` "Command not found: <cmd>" (the command comes from `<name>: command not found`, `: not found`, `exec: "<name>": executable file not found` or `No such file or directory` lines), 126 is `permission` "Command not executable", 143 is `cancelled` "Process terminated (SIGTERM)", 124 is `timeout` "Command timed out"; 137 stays with the out-of-memory rule.

A step that finds no parser match gets a generic failure. Its message and excerpt come from the tail of the step: the last `##[error]` line anchors the excerpt, and when that line is only `Process completed with exit code N` the first failure line before it (within 29 lines) becomes the message. Failure lines are `✘`, `✖`, `×`, `FAIL`, `Error:`, `Assertion failed`, `AssertionError` at the start of a line, or any `##[error]` line. Without a `##[error]` line the last failure line anchors it. The `##[group]` header is never chosen as the excerpt unless the step logged nothing else.

`Split` gives each step its lines. A GitHub log does not name its steps, so a step starts at the line where the runner shows what it runs: `##[group]Run <command>`, `Post job cleanup.` for the end of an action, `##[group]Checking docker version` for `Initialize containers`, `Print service container logs:` or `Stop and remove container:` for `Stop containers`, and `Evaluate and set job outputs` or `Cleaning up orphan processes` for `Complete job`. The clock decides: such a line starts a step only when that step ran in that second, so a script that prints `##[group]Run` does not move the steps after it. A step named after an action starts only at a line with that action, which the runner cuts at 35 characters. Lines between `##[start-action` and `##[end-action` are the inner steps of a composite action and stay in its step. A log that lost its head begins with the step that ran at its first line. A step that failed before its command was shown, such as an action that cannot be loaded, gets the lines from its first `##[error]` on. The step log of the web app (`web/src/features/joblog/stepLines.ts`) follows the same rules, and both are tested with the cases of `internal/diag/testdata/steps.json`.

A failed step that has no line in the log is named by a failure without an excerpt; the steps that passed are never blamed for it.

`diag.Refine` runs over the failures of a whole run: it collapses identical failures (same step number, kind, tool, test or location and title) of sibling jobs into one with `job_ids` and `count`; turns the generic failure of a gate job (step or job name such as "...succeeded", "gate", "ci-ok", "all checks"; restricted to the failed jobs it `needs`, seen through the jobs that were skipped between, when they are known) into kind `gate` "Red only because <jobs> failed" with `upstream` failure ids; and explains a cancelled job when the history shows a newer run of the same workflow and branch created within 90 seconds of the cancel (concurrency cancel-in-progress) or a failed sibling of the same matrix that finished just before it (fail-fast). The API does not say who cancelled a run by hand, so that case keeps the generic text.

`diag.Order` ranks the failures of a run, the best place to start first, and every reader keeps that order: the Failures tab, the run as JSON for an assistant, the prompt and MCP. A failure of a job comes after those of the failed jobs that job needs, a failure of a later step after the step that broke first, and gates come last. Among the rest, what broke by itself leads flaky failures and cancelled jobs, and a known cause leads an unknown one. The needs come from the workflow file of the run (`Job.Needs`, the names of jobs or matrix groups of the run); without them a job that GitHub created after a failed job had ended comes after it. `upstream` names the failures that came before: those a gate reports, those of an earlier step of the job, or those of the failed jobs it needs. It is empty for a failure that stands by itself, and for one that is only placed by time.

A failure carries `id` (stable for the same job, step, kind, tool, test or location, and title), `kind`, `tool`, `rule` (the check of a linter that found it, when its line names one), `title`, `test`, `file`, `line`, `message`, an `excerpt` of at most 30 lines of at most 400 bytes, `log_line` (1-based in the whole job log), and a `hint`. Lint, TypeScript and golangci-lint output is capped at 25 failures per tool with one summary failure for the rest.

Annotations of failed jobs add failures that have no log, such as `The runner ... lost communication with the server` and `exceeded the maximum execution time` (kind `timeout`, at the step that was cut, also for a job that GitHub calls cancelled); they are not repeated when the log already produced the same failure.

Everything that comes from CI (titles, tests, files, messages, excerpts) is untrusted text, bounded and stripped of control characters. `Failure.Hint` names the test, package or file in its commands for the reader; the findings never copy it: `Finding.Happened` and `Finding.Action.Text` are fixed text per kind and the failure text is in `Finding.Untrusted`.

## Quarantine

`diag.MarkQuarantined` sets `quarantined` on a failure whose `test` is, or is a subtest of, a quarantined test of the repository (the name alone, or the suite with `.`, `/`, `::` or a space before it) whose quarantine is not over. The engine and `GET /api/run/diagnosis` apply it on every read, so lifting a quarantine takes effect at once. FAIL001 to FAIL007 skip quarantined failures.

## Flaky

`diag.MarkFlaky` sets `flaky` when the same job (by name) passed in a later attempt of the same run, or passed on the same commit and workflow in the history. A later attempt that failed counts as a pass only when its own diagnosed failures are given and do not contain this failure. The server reads later attempts with `GetRun` (at most four) and the history with `History`. Cancelled failures are never flaky. `first_seen_run` names the oldest run of the workflow that already had this failure. The server looks through the ten runs before this one, at those whose diagnosis is still in its cache (`FlakyInput.KnownRuns`), so the failure can be older than the run it names.

## Delivery

With a GitHub App configured, `AppTokens.Deliveries` lists `GET /app/hook/deliveries` with the App JWT (at most five pages, newest first) and failed deliveries of events that drive runs become `webhook_failed` issues with the delivery GUID. The list is cached for a minute.

Without an App, `diag.Inferred` marks what timing shows, with `inferred: true`: a run or job queued for more than 10 minutes is `queued_too_long`, or `runner_offline` when the job asks for a self-hosted runner; a `github-actions` check suite with no runs after 10 minutes is `webhook_missing`; an exhausted API budget is `rate_limited`.

## Findings

`detect.All()` includes the FAIL and OPS detectors. They read `model.Input.Diagnosis`, so the engine must fill it before `detect.Analyze` for the findings to appear.

| Detector | From |
| --- | --- |
| FAIL001 to FAIL006 | failures of kind test, lint, build, infra, dependency, permission that are not flaky and not quarantined |
| FAIL007 | failures with `flaky` that are not quarantined and not of kind `gate` |
| OPS001 | `webhook_failed` and `webhook_missing` |
| OPS002 | `queued_too_long` and `runner_offline` |

At most 25 findings per detector; confidence is `medium` for an inferred issue.

## Wiring

The server finds the log calls by asserting the source it already has: a `github.NewDiagSource(source, client, app)` in place of `github.NewSource(client)` turns the feature on (through the local source mux too). A source without those methods answers `not_found` on logs and returns only inferred issues on diagnosis.
