<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../docs/assets/brand/lockup-dark.svg">
    <img src="../docs/assets/brand/lockup-light.svg" alt="Mitoshi" width="240">
  </picture>
</p>

# Mitoshi sampler

Samples the runner for the whole job (CPU, memory, disk, network, pressure, test progress) every 2 s and records its own CPU time and peak memory. By design it exits 0 on its own errors, so a sampler fault does not fail the step.

```yaml
permissions:
  contents: read
  actions: read

steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      setup-go: "true"
  - run: go test -json ./... | tee test.json
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
```

With `version` set the action downloads `mitoshi_<version>_<os>_<arch>` from the release, checks its SHA-256 against `checksums.txt`, runs `gh attestation verify` when `gh` is installed, and caches the binary in the tool cache keyed by version and platform. It builds from source only when the download or a check fails. Without `version` the action builds the sampler with Go. The job needs Go on the path, or set `setup-go: "true"`. With `version` empty and a prebuilt `mitoshi` on `PATH` it builds nothing; with `version` set, the requested release always wins over `PATH`. Pin the action to a full commit SHA (or a release tag once one exists), never to a branch: the action runs with your job token and `id-token: write`. When `gh` is not installed the download is checked against `checksums.txt` only (integrity, not authenticity).

On a GitHub Enterprise Server the upload of the artifact does not work: this action has version 7 of `actions/upload-artifact`, and such a server takes at most `v3.2.2`. The step then fails and the job goes on. Use `relay: otlp` or `relay: checkrun`, with which the measurements reach Mitoshi while the job runs ([what your workflows need there](../docs/DEPLOY.md#what-your-workflows-need-there)).

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `command` | `start` | `start` at the top of the job, `stop` at the bottom, `mark` before a step to name it |
| `step` | empty | with `command: mark`, the exact name of the step that runs next; its samples carry the name and the footprint per step uses it instead of GitHub timestamps |
| `relay` | `none` | `checkrun`, `otlp` or `none` |
| `endpoint` | | ingest server URL, for `otlp` |
| `audience` | `mitoshi` | OIDC audience of the token, for `otlp`; must equal `oidc.audience` of the server |
| `interval` | `2s` | time between samples |
| `progress-file` | | file the test runner tees its output into |
| `progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` (a browser suite, see [end-to-end tests](../docs/guide/27-end-to-end-tests.md#while-the-suite-runs)) or `auto` |
| `summary` | `true` | append the footprint table to the job summary on `stop` |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | unique suffix of the artifact name; matrix jobs must set it from their matrix values |
| `vtc-records` | `true` | on `stop`, add the vtc run records written during the job (`.vtc/runs/*/run.json`, at most 16 and 32 MiB) to the artifact under `vtc/`; `false` turns it off |
| `setup-go` | `false` | install Go first, only when `version` is empty; a Go your job sets up later still follows its own `go.mod` |
| `version` | | release (`X.Y.Z`) whose prebuilt sampler is downloaded; empty builds from source |

`stop` also uploads the samples as the artifact `mitoshi-samples-<suffix>` (7 days), which the dashboard reads when no live relay ran. When the job ran [vtc](../docs/guide/26-vtc.md), the artifact also holds its run records under `vtc/<run id>/run.json`: only the fields of the record (outcomes, times, CPU, memory, cache, flaky labels, hints), never a command or an environment value.

## Permissions

| Permission | Needed for |
| --- | --- |
| `actions: read` | resolving the numeric job id; always |
| `checks: write` | relay `checkrun` only; without it the sampler warns once and keeps the artifact |
| `id-token: write` | relay `otlp` only, for the OIDC token |

## Relays

- `none`: the NDJSON file and the artifact only.
- `checkrun`: one check run per job named `mitoshi sampler · <job>`, updated every 30 s with the downsampled series (peaks kept).
- `otlp`: NDJSON batches every 5 s to `<endpoint>/api/ingest`, authenticated with the job's OIDC token. Its audience is the `audience` input (default `mitoshi`) and must equal `oidc.audience` of the server, or every batch gets a 401.

The sampler reads counters, the name of each process and its memory. It never records process arguments or environment.

## Cost

The sampler makes a job no longer, except for the one-time download (a few MB) or build at its start; with the cache hit it adds nothing. While it runs it reads `/proc` every interval. No overhead figure is published yet: the benchmark of `docs/E2E.md` (`e2e-overhead`) has not produced a measured result. Each sample records `overhead` (its own CPU-seconds and peak RSS), and the job summary shows it as the `Sampler overhead` row so the cost is measured on your runners, not assumed.
