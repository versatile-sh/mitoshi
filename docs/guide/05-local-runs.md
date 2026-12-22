# Local runs

`mitoshi run` executes commands on your machine and records them as runs of the provider `local`. The dashboard shows them like any other run: step timings, runner samples and better or worse against earlier local runs. Nothing leaves `127.0.0.1`.

## One command

```sh
mitoshi run -- go test ./...
mitoshi run --name unit -- make test
```

No shell is used, output reaches your terminal untouched and the exit code is the command's. The run is recorded as repository `local/<git toplevel name>` (or the directory name outside git), with one job and one step.

## Several steps

```sh
mitoshi run --name ci \
  --step "build=go build ./..." \
  --step "test=go test ./..." \
  --step "lint=golangci-lint run"
```

Steps run in order through the shell (`sh -c`, `cmd /C` on Windows). The first failure stops the run and later steps are recorded as skipped.

## A job of a workflow file

```sh
mitoshi run --workflow .github/workflows/ci.yml --job test
```

Only `run:` steps execute. `uses:` steps and steps whose `if:` is not empty, `success()`, `always()` or `true` are skipped. `env`, `working-directory`, `defaults.run` and `shell: bash|sh` are honoured. Matrices are not expanded. `${{ env.X }}` is expanded; other expressions, `secrets` included, become empty with a warning. Without `--job` the file must hold exactly one job.

## From act

[act](https://github.com/nektos/act) runs workflows in containers:

```sh
act --json | mitoshi run --from-act -
```

Runner samples are not recorded for act runs.

## See them

```sh
mitoshi serve --open
```

Open **Runs**, Local (`g` then `m`). `serve` follows the local repositories it finds in the store on its own; no `--repo` is needed. While `run` works, samples are pushed live to the open dashboard.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--name` | | job name shown in the dashboard |
| `--step` | | `name=command`, repeatable |
| `--workflow`, `--job` | | workflow file and job id |
| `--from-act` | | file, or `-`, with the output of `act --json` |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` (`~/.local/state/mitoshi`) | where runs and samples are kept |
| `--server` | `http://127.0.0.1:7788` | local server that receives live samples; loopback only |
| `--ingest-token` | `$MITOSHI_INGEST_TOKEN`, then the file that the server on the port of `--server` left | token of the local server |
| `--interval` | `2s` | time between runner samples |
