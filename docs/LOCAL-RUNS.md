# Local runs

`mitoshi run` executes commands on your machine and records them as runs of the provider `local`, so the same dashboard that shows GitHub runs shows them, with the same step timings, runner samples and better/worse against previous runs. Nothing leaves 127.0.0.1.

## Run a command

```sh
mitoshi run -- go test ./...
mitoshi run --name unit -- make test
```

The command runs without a shell, its output goes to your terminal untouched and the exit code is the command's. The run is recorded as repository `local/<git toplevel name>` (or the directory name outside git) with one job and one step.

## Several steps

```sh
mitoshi run --name ci \
  --step "build=go build ./..." \
  --step "test=go test ./..." \
  --step "lint=golangci-lint run"
```

Steps run in order through the shell (`sh -c`, `cmd /C` on Windows). The first failure stops the run: its exit code is returned and later steps are recorded as skipped.

## A job of a workflow file

```sh
mitoshi run --workflow .github/workflows/ci.yml --job test
```

Only `run:` steps are executed. `uses:` steps are shown as skipped, and so is a step whose `if:` is anything but empty, `success()`, `always()` or `true`. `env` (workflow, job and step), `working-directory`, `defaults.run` and `shell: bash|sh` are honoured. Matrices are not expanded. Expressions `${{ env.X }}` are expanded; every other expression, `secrets` included, becomes empty and a warning is printed. Without `--job`, the file must have exactly one job.

## act

[act](https://github.com/nektos/act) (MIT) runs a workflow in containers. Feed its JSON log in and the jobs, steps and timings become a local run:

```sh
act --json | tee /tmp/act.jsonl
mitoshi run --from-act /tmp/act.jsonl
act --json | mitoshi run --from-act -
```

Runner samples are not recorded for act runs: the work happened in containers, not on the sampled host.

## Job logs

The combined stdout and stderr of every step is also kept as the job log, in the GitHub log format (`##[group]Run <step>`, the command, `##[endgroup]`, then timestamped output lines), so the run page shows it under Logs. The log is written after each step, so a running job shows the steps finished so far. Each job keeps at most 8 MiB: past that the head is dropped and a `Log truncated` warning leads the log. The values of environment variables whose names contain token, secret, passw, key, credential or auth are replaced by `***` in the stored log; your terminal still receives the output untouched. Because the step output is also captured, a step no longer writes to the terminal directly, so tools that detect a terminal may drop colours. `--from-act` runs keep no log. Postgres stores keep no local logs; the file and memory stores do.

## Where runs go

| Flag | Default | Meaning |
| --- | --- | --- |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` (`~/.local/state/mitoshi`) | Where runs and samples are kept |
| `--server` | `http://127.0.0.1:7788` | Local server that receives live samples; only loopback addresses are accepted |
| `--ingest-token` | `$MITOSHI_INGEST_TOKEN`, then `$XDG_RUNTIME_DIR/mitoshi/ingest-token` (`ingest-token-<port>` when `--server` is not on port 7788) | Per-process token of the local server |
| `--interval` | `2s` | Time between runner samples |

Runner samples (CPU, memory, disk, network, pressure, top processes) are taken every 2 s with the same collectors as `sample` and attributed to the job. They are written to the store and, when a local server accepts the token, pushed to `POST /api/ingest` so the open dashboard moves while the command runs. A missing server or token is silent unless `--server` was given.

## Showing local runs in `serve`

`local.NewSource(store)` is the `model.Source` of provider `local`; `local.NewSourceFromDSN(dsn)` reopens the store on every call, which `serve` needs because the file store caches its index per process and `run` is another process. `local.NewSampleSourceFromDSN(dsn)` is the matching `model.SampleSource`. `History` of a run is the earlier successful local runs of the same repository that contain the same job names.
