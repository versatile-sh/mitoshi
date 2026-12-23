# End-to-end kit

How to prove every feature of Mitoshi against real GitHub Actions runs with light workloads. A synthetic workflow produces each case on purpose; `e2e/verify` queries a running Mitoshi and prints a PASS/FAIL table. Nothing here runs by itself: every workflow is `workflow_dispatch` only, and you dispatch each one.

This page replaces the acceptance matrix of [VALIDATION.md](VALIDATION.md) for everything it lists as "Dispatch". Rows 8 (webhook replay) and 11 (MCP smoke) of that page stay valid; the webhook secret variable is now `MITOSHI_WEBHOOK_SECRET`.

## What is in the kit

| Piece | What it is |
| --- | --- |
| `.github/workflows/e2e-synthetic.yml` | The matrix. 18 jobs: 17 on `ubuntu-latest`, one on `macos-latest`. Inputs: `slow`, `failures`, `relay` |
| `.github/workflows/e2e-cancel.yml` | One 90 s job under `cancel-in-progress`; dispatched twice it produces a run cancelled by concurrency |
| `.github/workflows/e2e-offline.yml` | One job that asks for a runner nobody has, so it stays queued |
| `.github/workflows/e2e-overhead.yml` | Sampler overhead benchmark: job `bare`, job `sampled`, job `report` |
| `.github/workflows/e2e-interface.yml` | The interface collectors of the guide in Playwright and in Cypress: two machines each, job `check`, job `cost` ([below](#the-interface-collectors)) |
| `.github/workflows/e2e-replay.yml` | The recorder of browser tests in Cypress, Selenium, WebdriverIO and Puppeteer: jobs `cypress`, `other`, `check` and `cost` ([below](#the-recorder-of-browser-tests)) |
| `e2e/verify` | Go program, standard library only. Queries the API and checks every expectation below |
| `e2e/sink-receiver` | Loopback endpoint for the three destinations; checks webhook signatures and lists what arrived |
| `e2e/config/mitoshi.e2e.yaml` | Config with thresholds, a rule, an external detector and three destinations (`sinks`) |
| `e2e/webhook-replay`, `e2e/oidccheck` | Existing helpers: signed webhook deliveries, OIDC token validation |
| `e2e/overhead-workload`, `e2e/overhead-report` | The fixed workload and the report of the overhead benchmark |
| `e2e/interface` | A sample page, the same tests for Playwright and for Cypress, and the Go test that compares what the two collectors wrote |
| `e2e/replay` | The project that `e2e-replay` runs, and the Go test that opens every recording it wrote |

## The matrix

Each job of `e2e-synthetic` exists to produce one observable case. `needs` form the graph: `prepare` feeds every job, and `ci-ok` waits for all of them.

| Job | What it does | Feature it proves | Check |
| --- | --- | --- | --- |
| `prepare` | `sleep 3` | root of the pipeline graph | G01 |
| `shards (1..4)` | `sleep` 20, 25, 30, 70 s with the sampler | an uneven split and the ideal, PAR001, per-step percentage | R02, R03, R04 |
| `burn` step `CPU burn` | one `yes` per core for 25 s | CPU, saturation `cpu`, RES002, `yes` in the top processes | S01, S05, R05 |
| `burn` step `Memory alloc` | holds memory up to 92% used for 20 s | RAM, saturation `memory`, RES003 | S02, R05 |
| `burn` step `Disk write` | writes 1 GiB with `dd conv=fsync` | disk write per step | S03 |
| `burn` step `Idle` | `sleep 15` | a quiet step stays quiet | S04 |
| `profile` | `go test -json` of three packages, 6 s CPU each, with `progress-file` | per-step profile (processes and tasks), live percentage | S06, S07, L02 |
| `go-test-fail` | masks a value, then a real failing Go test | go test failure, FAIL001, logs explorer, masked log, AI fix prompt | D01, D09, X01, X02, X03 |
| `lint-fail` | prints golangci-lint style lines, exit 1 | lint failure, FAIL002 | D02, D09 |
| `tsc-fail` | prints a `tsc` error, exit 2 | TypeScript error, FAIL003 | D03, D09 |
| `missing-tool` | runs a command that does not exist | exit 127 "Command not found", FAIL005 | D04, D09 |
| `oom-kill` | `sh -c 'kill -9 $$'` | exit 137 as an out-of-memory kill (simulated, no memory is used), FAIL004 | D05, D09 |
| `flaky` | fails on attempt 1, passes on attempt 2 | flaky retry, FAIL007 | D08 |
| `failfast (boom, slow)` | `boom` fails after 6 s, `slow` is cancelled by `fail-fast` | cancelled by matrix fail-fast | D06 |
| `oidc-self-test` | validates the OIDC token | OIDC claims | see VALIDATION.md row 9 |
| `darwin` | `sleep 10` with the sampler on `macos-latest` | sampler on darwin | see VALIDATION.md row 10 |
| `ci-ok` | step `All checks succeeded` fails when any job it needs failed | gate failure that points upstream | D07 |

The run always ends `failure`, on purpose. Dispatch with `failures=false` for a green baseline: the failing jobs are skipped and `ci-ok` passes.

The simulated cases print real tool output (`go test` is the real tool; lint, `tsc` and the kill are printed or sent by `printf` and `kill`) so the diagnosis parsers see what a real failure would give, without installing a linter or Node.

## Before you start

1. The workflows of the kit merged to the default branch: GitHub only dispatches a workflow it already knows from there. Step 5 then dispatches the same file from another ref.
2. `gh auth login` with read access to Actions, or `MITOSHI_TOKEN` set. `serve` reads the token in the order `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`. It stays in the process.
3. `openssl` and Go as in `go.mod`.
4. Free ports `7788` (dashboard), `9099` (sink receiver), `8080` (scratch team server, only for the webhook row).

Set the repository once:

```sh
export REPO=versatile-sh/mitoshi
```

## Steps

### 1. Start the receiver and Mitoshi, before any run

Destinations hear only of runs that complete after the process started, so start them first. The three URLs are secrets for Mitoshi and are read from the environment, never from the file.

```sh
export MITOSHI_E2E_HOOK=http://127.0.0.1:9099/hook
export MITOSHI_E2E_HOOK_SECRET="$(openssl rand -hex 24)"
export MITOSHI_E2E_SLACK=http://127.0.0.1:9099/slack
export MITOSHI_E2E_GENERIC=http://127.0.0.1:9099/generic

go run ./e2e/sink-receiver &
go build -o /tmp/mitoshi ./cmd/mitoshi
/tmp/mitoshi serve --repo "$REPO" --config e2e/config/mitoshi.e2e.yaml --store file:/tmp/mitoshi-e2e-store --open=false &
```

`--config` must be passed explicitly: external detectors never run from a file found by name.

### 2. The main run, watched live

```sh
gh workflow run e2e-synthetic -R "$REPO"
sleep 10
export RUN=$(gh run list -R "$REPO" --workflow e2e-synthetic -L 1 --json databaseId -q '.[0].databaseId')
go run ./e2e/verify -repo "$REPO" -run "$RUN" -live -config -sink http://127.0.0.1:9099
```

`-live` polls the run every 2 s while it executes and records what it sees, then verifies the finished run. It takes about 4 to 8 minutes. The live checks `L01` to `L05` need `verify` to start before the run ends; if the run finished first they fail with a message saying so, and a new dispatch repeats them.

Open `http://127.0.0.1:7788/run/$REPO/$RUN/1` in a browser while it runs and look at: the runs list row, per-step percentages moving, the CPU, RAM and disk charts of `burn`, the profile of `profile`, the card of the uneven split, the graph with its stages, and a provisional finding turning final.

### 3. The flaky retry

When the main run has completed:

```sh
gh run rerun "$RUN" -R "$REPO" --failed
```

Wait until the new attempt completes (the other failing jobs fail again; that is expected). Then verify attempt 1, which is where the flaky failure lives:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -attempt 1 -rerun -config
```

Without `-rerun` the check `D08` is reported as SKIP, never as PASS.

### 4. The regression

Wait until nothing of `e2e-synthetic` runs, then:

```sh
gh workflow run e2e-synthetic -R "$REPO" -f slow=true
sleep 10
export SLOW=$(gh run list -R "$REPO" --workflow e2e-synthetic -L 1 --json databaseId -q '.[0].databaseId')
```

When it completes, `R06` compares `Run shard 1` of the two runs (about 20 s to 40 s) and expects the verdict `worse`. The verdict needs history, so the baseline run must be complete first.

### 5. The pull request with checks counts

```sh
git switch -c e2e/checks
git commit --allow-empty -m "test: e2e checks counts"
git push -u origin e2e/checks
gh pr create -R "$REPO" --draft --title "e2e: checks counts" --body "Scratch pull request for the e2e kit; close without merging."
gh workflow run e2e-synthetic -R "$REPO" --ref e2e/checks
export PR=$(gh pr list -R "$REPO" --head e2e/checks --json number -q '.[0].number')
```

Its group is per ref, so it does not cancel the run of step 2. When it completes, `P01` expects the checks rollup of the pull request to have state `failure`, at least one success and one failure, and the list row to agree with the detail. Close the pull request and delete the branch afterwards.

### 6. Cancelled by concurrency

```sh
gh workflow run e2e-cancel -R "$REPO"
sleep 20
gh workflow run e2e-cancel -R "$REPO"
sleep 15
export CANCEL=$(gh run list -R "$REPO" --workflow e2e-cancel -L 2 --json databaseId,conclusion -q '.[] | select(.conclusion=="cancelled") | .databaseId')
```

The second dispatch must come inside 90 s of the first cancel. `D10` expects a `cancelled` failure whose message names the concurrency group.

### 7. A runner that never comes

```sh
gh workflow run e2e-offline -R "$REPO"
sleep 700
export OFFLINE=$(gh run list -R "$REPO" --workflow e2e-offline -L 1 --json databaseId -q '.[0].databaseId')
```

After 10 minutes `D11` expects the inferred issue `runner_offline` (the job asks for a self-hosted runner) and an `OPS002` finding. Then cancel it: `gh run cancel "$OFFLINE" -R "$REPO"`. A queued job costs nothing.

### 8. Webhooks and the team server

Follow "Row 8" of [VALIDATION.md](VALIDATION.md) with these changes: the secret variable is `MITOSHI_WEBHOOK_SECRET`, the repository list holds `versatile-sh/mitoshi`, and the server config may add `"actions_config": "e2e/config/mitoshi.e2e.yaml"`. After `go run ./e2e/webhook-replay` prints its four `ok` lines, `W01` checks the counters:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -server http://127.0.0.1:8080
```

It reads `/metrics`, which a team server refuses without a token: put an API token with the scope `metrics` in `MITOSHI_E2E_TOKEN`. A scratch server without a real login has none to give, and there the four `ok` lines are the proof.

#### Replay the real-shaped fixtures with curl

`e2e/webhook-replay/testdata/github/` holds one delivery per handled action, captured from real deliveries of `versatile-sh/mitoshi` on 2026-12-20 ([list](../e2e/webhook-replay/testdata/github/README.md)). `go test ./internal/server` replays each of them with a valid and a bad signature. By hand, against a server started with `MITOSHI_WEBHOOK_SECRET`:

```sh
F=e2e/webhook-replay/testdata/github/workflow_run.completed.json
SIG="sha256=$(openssl dgst -sha256 -hmac "$MITOSHI_WEBHOOK_SECRET" -r < "$F" | cut -d' ' -f1)"
curl -si http://127.0.0.1:8080/api/webhook -H "X-GitHub-Event: workflow_run" -H "X-GitHub-Delivery: $(uuidgen)" -H "X-Hub-Signature-256: $SIG" --data-binary @"$F"
```

A valid signature answers `202`; change one character of `SIG` and it answers `401`. The repository of each fixture (`octo-org/octo-repo`, `Codertocat/Hello-World`) must be in the server's `repos` list to be applied.

Live check done on 2026-12-20: `gh webhook forward` into a local `mitoshi serve` delivered 44 real events from `versatile-sh/mitoshi`, all answered `202`. A `curl` replay with a valid `X-Hub-Signature-256` answered `202` and a bad signature answered `401`.

`W01` is SKIP while the counters have not moved. Delivery failures from a GitHub App (`webhook_failed`, OPS001) need a real App and are not part of this kit; the inferred cases (`runner_offline`, `queued_too_long`) of step 7 are.

### 9. The sampler overhead benchmark

```sh
gh workflow run e2e-overhead -R "$REPO"
```

Two jobs run the same fixed workload (SHA-256 on every core), five times each, one with the sampler and one without. The `report` job writes a table to its step summary:

- median, mean and standard deviation of the duration per mode;
- the wall delta of the medians, in milliseconds and percent;
- the sampler self CPU (seconds and percent of the sampled duration) and its peak RSS, taken from the `overhead` field of the last sample;
- a warning when the two jobs ran on different CPU models, because then the delta carries hardware noise. Rerun until they match.

Input `budget-pct` makes the report fail above a percentage; `0` only reports. Check `S05` of `verify` applies a separate budget (default 5% of the job wall in sampler CPU, flag `-overhead-budget-pct`) to the main run. Neither number is a measured result: set the budgets after the first real run.

### 10. The full table

With every id collected:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -attempt 1 -config -rerun \
  -slow-run "$SLOW" -pr "$PR" -cancel-run "$CANCEL" -offline-run "$OFFLINE" \
  -sink http://127.0.0.1:9099 -server http://127.0.0.1:8080
```

Add `-base`, `-bearer-env` (a variable holding a bearer token) when Mitoshi is not the local `serve`.

## The interface collectors

The collector of the [interface guide](guide/30-interface-and-accessibility.md) is one file for two tools. `e2e/interface` holds a small page (a table, a dialog, a shadow root, a frame) and the same four tests for Playwright and for Cypress. `node extract.js` takes the files out of the guide, so the workflow runs exactly what a reader copies.

```sh
gh workflow run e2e-interface -R "$REPO"
```

- `cypress` and `playwright` run one test file on each of two machines and upload `interface-<tool>-<shard>`.
- `check` reads the four artifacts with the reader of Mitoshi. Both tools must have written the same controls, the same uses by the same tests, places at most 12 px apart, and one view that no test opened. Without the files of the second machine, that machine must be reported as missing.
- `cost` runs one short Cypress test 40 times, three times without and three times with the collector, and writes the medians to its step summary.

The run is also a run to look at: open it in Mitoshi and choose Tests, then Interface.

The Playwright half also runs on a workstation, from `e2e/interface`: `npm install`, `node extract.js`, `npx playwright test --shard=1/2` and `2/2`. Move the files of each shard to `<folder>/interface-playwright-<shard>/` and run `MITOSHI_INTERFACE_PROOF=<folder> go test -v ./e2e/interface -run /playwright`.

The sample has no accessibility check, because the licences of axe and pa11y do not fit this repository.

## Reading the result

```text
ID   STATUS  CHECK                                   DETAIL
R01  PASS    run completed with every expected job   18 jobs, conclusion failure
...
41 PASS, 0 FAIL, 0 SKIP
```

Exit code `0` only when every check passed. `1` when any check failed. `3` when nothing failed but something was skipped: a skipped check is not a pass, it says which flag or step is missing.

| Check | Needs | Expects |
| --- | --- | --- |
| R01 | `-run` | run completed, the 18 job names present |
| R02 | | step percentages of `shards (4)` add up to about 100, `Run shard 4` at least 30% |
| R03 | | group `shards`: 4 jobs, not balanced, ratio at least 1.5, ideal below max |
| R04 | | PAR001 final, with savings above 0 against the ideal |
| R05 | | RES002 only on `CPU burn`, RES003 only on `Memory alloc` |
| R06 | `-slow-run` | `Run shard 1` about 20 s slower, trend verdict `worse` |
| S01 to S04 | | CPU at least 60% and saturation `cpu`; memory peak at least 85% and saturation `memory`; at least 400 MB written; idle step quiet |
| S05 | | at least 10 samples, increasing `seq`, `yes` among the top processes, `overhead` present and under budget |
| S06, S07 | | process profile with at least 1 CPU-second; tasks including `TestBurn` |
| D01 to D06 | | one diagnosed failure per case with the expected kind, tool and text |
| D07 | | `ci-ok` fails with kind `gate` and at least 3 upstream failures |
| D08 | `-rerun` | the `flaky` failure is marked flaky, FAIL007 raised |
| D09 | | FAIL001 to FAIL005 present |
| D10 | `-cancel-run` | cancelled failure that names the concurrency group |
| D11 | `-offline-run` | `runner_offline` or `queued_too_long`, OPS002 |
| G01 | | graph edges `prepare` to the jobs, jobs to `ci-ok`, at least 3 stages |
| X01 | | job log, step log and a `Range` request (206) |
| X02 | | the masked value is `***`, no secret and no token-shaped string |
| X03 | | AI fix prompt holds the failing test and job, within the size cap, no secret; Markdown export holds PAR001 |
| A01 to A03 | | runs list row, trend steps, overview card |
| P01 | `-pr` | checks rollup and list agree, state `failure` |
| W01 | `-server` | webhook counters accepted, bad_signature and duplicate moved |
| K01 | `-sink` | signed webhook, Slack and generic deliveries each arrived once |
| C01 | | all features on; with `-config`, three destinations showing the host `127.0.0.1` only |
| C02 | `-config` | ORG001 (rule), `EXT:e2e` (external), REL003 on a shard job (lowered threshold) |
| L01 to L05 | `-live` | run seen in progress, step percentage moving, samples while running, ETA and a provisional finding, at least 3 stream events |

## The recorder of browser tests

`e2e/replay` is a small shop with a Cypress test that fails three times, one that passes when it is tried again and one that passes. `node extract.js` takes the configuration, the support file and the helper out of [Test results](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test) and of [REPLAY.md](REPLAY.md), so the run proves what a person copies.

```sh
gh workflow run e2e-replay -R "$REPO"
```

- `cypress` runs the three tests in Electron, Chrome and Firefox and uploads `replay-cypress-<browser>`. Cypress ends with 1, one failed test, and that is what the step expects.
- `other` records the same page with Selenium, WebdriverIO and Puppeteer and uploads `replay-other`.
- `check` opens every recording with the reader of Mitoshi. The failed test must have a recording of each attempt, the second one two and the third none; the steps, the page of the failure, the console, the requests and the source must be there, and the security code that the test types must not.
- `cost` runs one short test 40 times, three times without and three times with the recorder, and writes the medians to its step summary.

The run is also a run to look at: open it in Mitoshi, choose Tests, the failed test, then Replay.

The job `other` also runs on a workstation with Chrome, from `e2e/replay`: `CYPRESS_INSTALL_BINARY=0 npm install`, `node extract.js`, `node server.js &`, `node other.mjs selenium webdriverio puppeteer`. Move `results` to `<folder>/replay-other` and run `MITOSHI_REPLAY_PROOF=<folder> go test -v ./e2e/replay -run Other`.

## Clean up

```sh
kill %1 %2
rm -rf /tmp/mitoshi-e2e-store /tmp/mitoshi
gh pr close "$PR" -R "$REPO" --delete-branch
```

Cancel anything still queued (`gh run list -R "$REPO" --status queued`). The artifacts expire after 7 days.

## What this does not prove

- The values are plausible, not exact: the burn steps prove detection and saturation, not accuracy against an external profiler.
- The out-of-memory case is a kill by signal, so it proves the classification, not the memory sampler under real pressure (`Memory alloc` does that).
- `lint-fail` and `tsc-fail` prove the parsers on real output formats, not the tools themselves.
- Windows runners, GitHub Enterprise Server and GitHub App delivery failures are out of scope.
- The comparison pictures of the [Cypress plugins](guide/27-end-to-end-tests.md#compare-screenshots-in-cypress) are proven with the folders and names from the documentation of each plugin (`internal/e2ereport/visual_test.go`), not yet with a run on GitHub. Such a run needs one visual test that fails for each plugin, with its folder uploaded beside `cypress/results`; every test must then open with its own three pictures.
- Only `e2e-synthetic` has run on GitHub so far, once, on 2026-12-22: its Linux jobs were done after three minutes, and `darwin` was cancelled after 15 minutes of waiting for a macOS runner, so the sampler on macOS is still to be proven there. The other workflows have not run, and the checks and thresholds of `verify` are written against the code and the docs: the first full pass decides which expectations need adjusting.
