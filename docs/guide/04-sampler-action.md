# The sampler action

Polling shows durations. The sampler adds what the runner did: CPU, memory, disk, network, pressure, the heaviest processes per step and, for supported test runners, live test progress. It samples every 2 s. Its own CPU time and peak memory are recorded with each sample, so you can read what it cost on your runners. By design, the sampler command exits 0 on its own errors, so a sampler fault does not fail the step.

## Add it to a workflow

```yaml
permissions:
  contents: read
  actions: read

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: versatile-sh/mitoshi/action@<commit-sha>
        with:
          setup-go: "true"
      - run: go test -json ./... | tee test.json
      - uses: versatile-sh/mitoshi/action@<commit-sha>
        if: always()
        with:
          command: stop
```

Start it first in the job and stop it last with `if: always()`. Pin the action to a commit SHA in your own workflows.

## What it measures

Counters read from `/proc` (or the platform equivalent on macOS and Windows) per interval: CPU, memory, disk, network, pressure stall, process names and their memory. It never records process arguments or environment. Each sample also records its own CPU-seconds and peak memory; the job summary shows it as the `Sampler overhead` row, so the cost is measured on your runners.

## Inputs

| Input | Default | Meaning |
|---|---|---|
| `command` | `start` | `start` at the top of the job, `stop` at the bottom |
| `relay` | `none` | `checkrun`, `otlp` or `none` |
| `endpoint` | | ingest server URL, for `otlp` |
| `interval` | `2s` | time between samples |
| `progress-file` | | file the test runner tees its output into |
| `progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` or `auto` |
| `summary` | `true` | append the footprint table to the job summary on `stop` |
| `vtc-records` | `true` | on `stop`, add the [vtc](26-vtc.md) run records written during the job to the artifact under `vtc/`; `false` turns it off |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | unique artifact suffix; matrix jobs must set it from their matrix values |
| `audience` | `mitoshi` | OIDC audience for `otlp`; equal to `oidc.audience` of the server |
| `setup-go` | `false` | install Go first, only when `version` is empty; a Go your job sets up later still follows its own `go.mod` |
| `version` | | release (`X.Y.Z`) whose prebuilt sampler is downloaded; empty builds from source |

With `version` set, the action downloads the release binary, checks its SHA-256 against `checksums.txt`, runs `gh attestation verify` when `gh` is installed, and caches it. It builds from source only when that fails. There is no published release yet, so leave `version` empty for now.

## Permissions

| Permission | Needed for |
|---|---|
| `actions: read` | looking up the numeric job id where the runner does not say it: GitHub Enterprise Server and older self-hosted runners |
| `checks: write` | relay `checkrun` only; without it the sampler warns once and keeps the artifact |
| `id-token: write` | relay `otlp` only, for the OIDC token (audience from the `audience` input, default `mitoshi`; it must equal `oidc.audience` of the server) |

## Relays

| Relay | How the dashboard gets the samples |
|---|---|
| `none` | The job uploads the artifact `mitoshi-samples-<suffix>` (7 days) at `stop`; Mitoshi reads it after the job |
| `checkrun` | A check run `mitoshi sampler · <job>` is updated every 30 s with the downsampled series, so the data is live and survives without a server |
| `otlp` | NDJSON batches every 5 s to `<endpoint>/api/ingest`, authenticated with the job's OIDC token; for a [team server](06-team-server.md) |

## Test progress

Tee the test runner output to a file and name it:

```yaml
- uses: versatile-sh/mitoshi/action@<commit-sha>
  with:
    progress-file: test.json
    progress-format: gojson
- run: go test -json ./... | tee test.json
```

### Native command per stack

Every stack below writes a format Mitoshi reads with no plugin, except where the table says so. Point `progress-file` at the file (or tee the output into it); `auto` detects the format from the content, never from the file name. The same files are read from [report artifacts](14-concepts.md#test-ranking-from-junit-reports) after the run, and give it the [Tests tab](27-end-to-end-tests.md#every-other-stack).

| Stack | Command | Format |
|---|---|---|
| Go | `go test -json ./... \| tee test.json` | `gojson` |
| .NET / C# | `dotnet test --logger "trx;LogFileName=test.trx"` | `trx` |
| Java (Maven, Gradle) | Surefire and Gradle write JUnit XML on their own (`target/surefire-reports/*.xml`, `build/test-results/test/*.xml`) | `junit` |
| Kotlin | the same Gradle or Maven JUnit XML | `junit` |
| Python | `pytest --junitxml=test.xml` | `junit` |
| JS and TS, Jest | `jest --json --outputFile=test.json` | `jest` |
| JS and TS, Vitest | `vitest run --reporter=json --outputFile=test.json` (or `--reporter=junit`) | `jest` (or `junit`) |
| JS and TS, Node | `node --test --test-reporter=tap \| tee test.tap` | `tap` |
| Rust, cargo-nextest | `cargo nextest run --profile ci` with a JUnit report in `.config/nextest.toml` | `junit` |
| Rust, libtest | `cargo test -- -Z unstable-options --format json \| tee test.jsonl` (nightly, or `RUSTC_BOOTSTRAP=1`) | `libtest` |
| PHP | `phpunit --log-junit test.xml` | `junit` |
| Ruby | RSpec has no JUnit output of its own: add the `rspec_junit_formatter` gem and run `rspec --format RspecJunitFormatter --out test.xml` | `junit` |
| Swift | `swift test --xunit-output test.xml` | `junit` |
| Elixir | ExUnit has no JUnit output of its own: add the `junit_formatter` package | `junit` |
| Dart | `dart test --reporter json` is not read; convert with a JUnit converter such as `junitreport` | `junit` |
| Shell (bats), Perl (prove), Deno | `bats --tap`, `prove -v`, `deno test --reporter=tap` | `tap` |
| Browser suites: Playwright, Cypress, vtc | a progress file with a line per spec: [browser tests](27-end-to-end-tests.md#while-the-suite-runs) | `specs` |

What each format gives the panel:

| Format | Read | Running now | Finished tests and failure text |
|---|---|---|---|
| `gojson`, `vtc` | line by line while it runs | yes | yes |
| `libtest` | line by line while it runs | yes | yes, failure text is the captured stdout |
| `tap` | line by line while it runs | no, TAP has no start event | yes, failure text is the YAML block of the point; a test is reported once its diagnostics are read |
| `junit`, `trx`, `jest` | once, when the file is complete and again when it changes | no | yes; the failure text comes from `trx` and `jest` only |
| `specs` | line by line while it runs | the spec files | yes, the tests of a spec when it ends; no failure text, which comes with the report |

Test identity is the class or file plus the test name: the `className` of a TRX test method, the `classname` of JUnit, the file of Jest and Vitest, the subtest names of TAP (`parent/child` as suite), the module path of libtest (`mod::sub` as suite). A TAP point that only groups subtests is not a test of its own; it is counted in the progress and reported only when it fails with no failing child. TAP `# SKIP` and `# TODO` are skipped; TRX `NotExecuted` and `Inconclusive` are skipped, `Timeout` and `Aborted` count as errors.

### Per-test data

With the formats above (`go test -json`, vtc output, JUnit XML, TRX, Jest and Vitest JSON, TAP and libtest JSON lines) the sampler sends, besides the counters, which test functions are running now and which finished. Every 2 s, only when something changed (a heartbeat every 10 s otherwise), it POSTs one JSON batch to `<endpoint>/api/ingest/tests` with the same token as the samples.

| Sent | Detail |
|---|---|
| Running now | package, test (subtests included, `TestX/case`), seconds running; a test paused by `t.Parallel()` shows `paused` and its time stands still |
| Finished since the last batch | package, test, `pass`, `fail` or `skip`, duration; a package row has no test name |
| Failures | the last 40 output lines of the failed test (or of the package, for a panic or a build failure), 400 bytes per line at most |

Caps: 200 running tests, 500 results and 64 KiB of output per batch, 20,000 results per job. When a cap bites, the oldest passing results go first and failures last; the count of left-out results is shown in the panel. Failure output goes through the same redaction as logs (tokens, passwords, keys, bearer values) before it leaves the runner. Test names and output otherwise reach the server in clear, so do not print secrets in a test. The progress of a browser suite counts spec files, not tests. Each of its batches also has the totals so far and the newest 100 failed and flaky tests, so what a lost batch held comes with the next one, and the Tests tab of the run shows them. A server that predates `/api/ingest/tests` answers 404: after five answers the sampler stops sending per-test data and keeps sending samples. Self-hosted and local runs without GitHub job lookup can set `MITOSHI_JOB_ID`.

## Without the action

The command is `mitoshi sample`; its flags are in [CLI, TUI and MCP](10-cli-tui-mcp.md#sample). Use `--background` at the start and `--stop --summary` at the end.
