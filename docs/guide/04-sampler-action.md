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
| `progress-format` | `auto` | `gojson`, `vtc`, `junit` or `auto` |
| `summary` | `true` | append the footprint table to the job summary on `stop` |
| `vtc-records` | `true` | on `stop`, add the [vtc](26-vtc.md) run records written during the job to the artifact under `vtc/`; `false` turns it off |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | unique artifact suffix; matrix jobs must set it from their matrix values |
| `audience` | `mitoshi` | OIDC audience for `otlp`; equal to `oidc.audience` of the server |
| `setup-go` | `false` | install Go first, only when `version` is empty |
| `version` | | release (`X.Y.Z`) whose prebuilt sampler is downloaded; empty builds from source |

With `version` set, the action downloads the release binary, checks its SHA-256 against `checksums.txt`, runs `gh attestation verify` when `gh` is installed, and caches it. It builds from source only when that fails. There is no published release yet, so leave `version` empty for now.

## Permissions

| Permission | Needed for |
|---|---|
| `actions: read` | resolving the numeric job id; always |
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

### Per-test data

With `go test -json` (also vtc output and JUnit XML) the sampler sends, besides the counters, which test functions are running now and which finished. Every 2 s, only when something changed (a heartbeat every 10 s otherwise), it POSTs one JSON batch to `<endpoint>/api/ingest/tests` with the same token as the samples.

| Sent | Detail |
|---|---|
| Running now | package, test (subtests included, `TestX/case`), seconds running; a test paused by `t.Parallel()` shows `paused` and its time stands still |
| Finished since the last batch | package, test, `pass`, `fail` or `skip`, duration; a package row has no test name |
| Failures | the last 40 output lines of the failed test (or of the package, for a panic or a build failure), 400 bytes per line at most |

Caps: 200 running tests, 500 results and 64 KiB of output per batch, 20,000 results per job. When a cap bites, the oldest passing results go first and failures last; the count of left-out results is shown in the panel. Failure output goes through the same redaction as logs (tokens, passwords, keys, bearer values) before it leaves the runner. Test names and output otherwise reach the server in clear, so do not print secrets in a test. A server that predates `/api/ingest/tests` answers 404: after five answers the sampler stops sending per-test data and keeps sending samples. Self-hosted and local runs without GitHub job lookup can set `MITOSHI_JOB_ID`.

## Without the action

The command is `mitoshi sample`; its flags are in [CLI, TUI and MCP](10-cli-tui-mcp.md#sample). Use `--background` at the start and `--stop --summary` at the end.
