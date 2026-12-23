# The sampler action

The sampler is a small program that runs beside the steps of a job and measures the machine: CPU, memory, disk, network, the processes that use the most, and the tests that are running. Without it, Mitoshi shows how long everything took. With it, you also see what the machine was doing.

It measures every 2 s, and it measures itself too: its own CPU time and memory stand in the summary of the job, so you can read what it cost. When the sampler has an error, it still ends with exit code 0, so your step does not fail because of it.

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

Start it first in the job and stop it last, with `if: always()`, so that it also stops when a step fails. Write the full commit SHA of the action in your workflow, not a branch.

## What it measures

It reads the counters of the system (`/proc` on Linux, the same kind of data on macOS and Windows): CPU, memory, disk, network, how long processes had to wait for them, and the names of the processes with their memory. It never records the arguments of a process or its environment variables. What the sampler itself used is the row `Sampler overhead` in the summary of the job.

## Inputs

| Input | Default | Meaning |
|---|---|---|
| `command` | `start` | `start` at the top of the job, `stop` at the end, `mark` before a step to name it |
| `step` | | with `command: mark`, the exact name of the step that comes next |
| `relay` | `none` | how the measurements leave the job: `checkrun`, `otlp` or `none` ([relays](#relays)) |
| `endpoint` | | address of your Mitoshi server, for `otlp` |
| `interval` | `2s` | time between two measurements |
| `progress-file` | | file that your test tool writes its output to |
| `progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` or `auto` |
| `summary` | `true` | on `stop`, add the table of what was used to the summary of the job |
| `vtc-records` | `true` | on `stop`, add the [vtc](26-vtc.md) run records written during the job to the artifact under `vtc/`; `false` turns it off |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | end of the artifact name, which must be different for every job. A matrix (one job started several times with different values) must set it from its values |
| `audience` | `mitoshi` | for `otlp`, whom the token of the job is meant for; the same as `oidc.audience` of the server |
| `setup-go` | `false` | install Go first, only when `version` is empty; a Go your job sets up later still follows its own `go.mod` |
| `version` | | release (`X.Y.Z`) whose ready-made sampler is downloaded; empty builds it from the source |

With `version` set, the action downloads the program of that release, compares its SHA-256 with `checksums.txt`, runs `gh attestation verify` when `gh` is installed, and caches it. Only when that fails does it build from the source. There is no published release yet, so leave `version` empty for now.

## Permissions

| Permission | Needed for |
|---|---|
| `actions: read` | finding the number of the job where the runner does not say it: GitHub Enterprise Server and older self-hosted runners |
| `checks: write` | relay `checkrun` only. Without it the sampler warns once and keeps the artifact |
| `id-token: write` | relay `otlp` only, for the token with which the job proves who it is (OIDC) |

## Relays

A relay is the way the measurements leave the job. Choose one with the input `relay`:

| Relay | How Mitoshi gets the measurements |
|---|---|
| `none` | After the job. On `stop` the job uploads the artifact `mitoshi-samples-<suffix>`, which GitHub keeps for 7 days, and Mitoshi reads it |
| `checkrun` | While the job runs, without a server. The check run `mitoshi sampler · <job>` on GitHub is updated every 30 s with a shorter version of the data |
| `otlp` | While the job runs, straight to your [team server](06-team-server.md). Every 5 s a batch goes to `<endpoint>/api/ingest`, with the OIDC token of the job |

## Test progress

The sampler can also tell which tests are running and which are done. Write the output of your test tool to a file, and give the action its name:

```yaml
- uses: versatile-sh/mitoshi/action@<commit-sha>
  with:
    progress-file: test.json
    progress-format: gojson
- run: go test -json ./... | tee test.json
```

### Native command per stack

Mitoshi reads what these tools write by themselves, without a plugin, except where the table says so. Let `progress-file` point at the file. `auto` tells the format by the content, never by the name of the file. The same files are read from [report artifacts](14-concepts.md#test-ranking-from-junit-reports) after the run, and fill its [Tests tab](27-end-to-end-tests.md#every-other-stack).

| Stack | Command | Format |
|---|---|---|
| Go | `go test -json ./... \| tee test.json` | `gojson` |
| .NET / C# | `dotnet test --logger "trx;LogFileName=test.trx" --results-directory .` | `trx` |
| Java (Maven, Gradle) | Surefire and Gradle write JUnit XML on their own (`target/surefire-reports/*.xml`, `build/test-results/test/*.xml`) | `junit` |
| Kotlin | the same JUnit XML of Gradle or Maven | `junit` |
| Python | `pytest --junitxml=test.xml` | `junit` |
| JS and TS, Jest | `jest --json --outputFile=test.json` | `jest` |
| JS and TS, Vitest | `vitest run --reporter=json --outputFile=test.json` (or `--reporter=junit`) | `jest` (or `junit`) |
| JS and TS, Node | `node --test --test-reporter=tap \| tee test.tap` | `tap` |
| Rust, cargo-nextest | `cargo nextest run --profile ci` with a JUnit report in `.config/nextest.toml` | `junit` |
| Rust, libtest | `cargo test -- -Z unstable-options --format json \| tee test.jsonl` (nightly, or `RUSTC_BOOTSTRAP=1`) | `libtest` |
| PHP | `phpunit --log-junit test.xml` | `junit` |
| Ruby | RSpec writes no JUnit by itself: add the gem `rspec_junit_formatter` and run `rspec --format RspecJunitFormatter --out test.xml` | `junit` |
| Swift | `swift test --xunit-output test.xml` | `junit` |
| Elixir | ExUnit writes no JUnit by itself: add the package `junit_formatter` | `junit` |
| Dart | `dart test --reporter json` is not read; turn it into JUnit with a tool such as `junitreport` | `junit` |
| Shell (bats), Perl (prove), Deno | `bats --tap`, `prove -v`, `deno test --reporter=tap` | `tap` |
| Browser suites: Playwright, Cypress, vtc | a progress file with a line per spec: [browser tests](27-end-to-end-tests.md#while-the-suite-runs) | `specs` |

What each format shows:

| Format | When it is read | Tests that run now | Finished tests and the text of a failure |
|---|---|---|---|
| `gojson`, `vtc` | line by line, while the tests run | yes | yes |
| `libtest` | line by line, while the tests run | yes | yes; the text is what the test printed |
| `tap` | line by line, while the tests run | no, TAP does not say when a test starts | yes; the text is the YAML block of the test, which is reported once that block is read |
| `junit`, `trx`, `jest` | once, when the file is complete, and again when it changes | no | yes; the text of a failure comes from `trx` and `jest` only |
| `specs` | line by line, while the tests run | the spec files | the tests of a spec when it ends; the text of a failure comes with the report |

A test is known by its class or file and its name: the `className` of a TRX test method, the `classname` of JUnit, the file of Jest and Vitest, the names of the TAP subtests (`parent/child` as the suite), the module path of libtest (`mod::sub` as the suite). A TAP line that only groups other tests is no test of its own: it counts for the progress, and is reported only when it fails and none of its children does. `# SKIP` and `# TODO` of TAP and `NotExecuted` and `Inconclusive` of TRX count as skipped, `Timeout` and `Aborted` as errors.

### Per-test data

With these formats the sampler also sends which tests are running now and which are done. It does so every 2 s when something changed, and every 10 s otherwise, as one JSON batch to `<endpoint>/api/ingest/tests`, with the same token as the measurements.

| Sent | Detail |
|---|---|
| Running now | package, test (with its subtest, `TestX/case`) and the seconds it has run. A test that waits because of `t.Parallel()` shows `paused`, and its time stands still |
| Done since the last batch | package, test, `pass`, `fail` or `skip`, and how long it took. A line about a whole package has no test name |
| Failures | the last 40 lines that the failed test printed (or the package, after a panic or a build error), at most 400 bytes each |

A batch holds at most 200 running tests, 500 results and 64 KiB of output, and a job at most 20,000 results. When something does not fit, the oldest tests that passed go first and the failures last, and the page says how many are missing. Before the output of a failure leaves the machine, tokens, passwords and keys in it are blacked out, as in the logs. The names of the tests and all other output reach the server as they are, so do not print a secret in a test.

A browser suite counts spec files, not tests. Each of its batches also has the totals so far and the newest 100 failed and flaky tests, so nothing is lost when a batch does not arrive, and the Tests tab of the run shows them. An older server does not know `/api/ingest/tests` and answers 404: after five such answers the sampler stops sending tests and goes on with the measurements. A self-hosted runner or a local run that cannot look up its job on GitHub can set `MITOSHI_JOB_ID`.

## Without the action

The command is `mitoshi sample`, with `--background` at the start and `--stop --summary` at the end. Its flags are in [CLI, TUI and MCP](10-cli-tui-mcp.md#sample).

This is also the way for runners [without internet access](../DEPLOY.md#without-internet-access): put the program into their image, and nothing has to be downloaded.

```yaml
permissions:
  contents: read
  actions: read
  id-token: write

jobs:
  test:
    runs-on: [self-hosted]
    steps:
      - run: mitoshi sample --background --relay otlp --endpoint https://actions.example.org
        env:
          GITHUB_TOKEN: ${{ github.token }}
          MITOSHI_JOB_ID: ${{ job.check_run_id }}
      - run: make test
      - run: mitoshi sample --stop --summary
        if: always()
```
