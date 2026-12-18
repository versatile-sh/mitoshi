# versatile-actions sampler

Samples the runner for the whole job (CPU, memory, disk, network, pressure, test progress) every 2 s, costs under 1% of one core and under 20 MB, and never fails the job.

```yaml
permissions:
  contents: read
  actions: read

steps:
  - uses: versatile-sh/versatile-actions/action@main
    with:
      setup-go: "true"
  - run: go test -json ./... | tee test.json
  - uses: versatile-sh/versatile-actions/action@main
    if: always()
    with:
      command: stop
```

The action builds the sampler with Go. The job needs Go on the path, or set `setup-go: "true"`. With a prebuilt `versatile-actions` on `PATH` it builds nothing.

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `command` | `start` | `start` at the top of the job, `stop` at the bottom |
| `relay` | `none` | `checkrun`, `otlp` or `none` |
| `endpoint` | | ingest server URL, for `otlp` |
| `interval` | `2s` | time between samples |
| `progress-file` | | file the test runner tees its output into |
| `progress-format` | `auto` | `gojson`, `vtc`, `junit` or `auto` |
| `summary` | `true` | append the footprint table to the job summary on `stop` |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | unique suffix of the artifact name; matrix jobs must set it from their matrix values |
| `setup-go` | `false` | install Go first |

`stop` also uploads the samples as the artifact `va-samples-<suffix>` (7 days), which the dashboard reads when no live relay ran.

## Permissions

| Permission | Needed for |
| --- | --- |
| `actions: read` | resolving the numeric job id; always |
| `checks: write` | relay `checkrun` only; without it the sampler warns once and keeps the artifact |
| `id-token: write` | relay `otlp` only, for the OIDC token |

## Relays

- `none`: the NDJSON file and the artifact only.
- `checkrun`: one check run per job named `versatile-actions sampler · <job>`, updated every 30 s with the downsampled series (peaks kept).
- `otlp`: NDJSON batches every 5 s to `<endpoint>/api/ingest`, authenticated with the job's OIDC token (audience `versatile-actions`).

The sampler reads counters, the name of each process and its memory. It never records process arguments or environment.
