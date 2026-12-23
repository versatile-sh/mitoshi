# Local runs

`mitoshi run` runs a command on your machine and keeps it as a run. You see it on the same pages as the runs of GitHub Actions: how long each step took, how much CPU and memory it used, and whether it got better or worse than before. Nothing leaves `127.0.0.1`.

## One command

```sh
mitoshi run -- go test ./...
mitoshi run --name unit -- make test
```

The command runs without a shell. Its output reaches your terminal unchanged, and `mitoshi run` ends with the exit code of the command. The run is kept as the repository `local/<name>`, where the name is that of your git repository or, outside of git, of the folder. It has one job with one step.

## Several steps

```sh
mitoshi run --name ci \
  --step "build=go build ./..." \
  --step "test=go test ./..." \
  --step "lint=golangci-lint run"
```

The steps run one after another in a shell (`sh -c`, or `cmd /C` on Windows). The first one that fails stops the run, and the steps after it are kept as skipped.

## A job of a workflow file

```sh
mitoshi run --workflow .github/workflows/ci.yml --job test
```

- The steps with `run:` are carried out. The steps with `uses:` are skipped, and so is a step whose `if:` says anything but `success()`, `always()` or `true`.
- `env`, `working-directory`, `defaults.run` and `shell: bash|sh` work as on GitHub.
- A matrix, which starts the same job several times with different values, is not spread out.
- `${{ env.X }}` is filled in. Every other expression becomes empty, `secrets` too, and a warning says so.
- Without `--job`, the file must hold exactly one job.
- A mistake in the file is named by its line. Anchors and aliases of YAML (`&name`, `*name`) are not read.

## From act

[act](https://github.com/nektos/act) runs workflows in containers on your machine. Mitoshi can read what it prints:

```sh
act --json | mitoshi run --from-act -
```

CPU and memory are not measured for these runs.

## See them

```sh
mitoshi serve --open
```

Open **Runs**, Local (`g` then `m`). `serve` finds the local runs by itself, so you need no `--repo`. While `run` works, the open page shows how it goes. When `serve` is running, `mitoshi run` ends with the address of the run.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--name` | | Name of the job on the pages |
| `--step` | | `name=command`, as often as you need it |
| `--workflow`, `--job` | | Workflow file and id of the job |
| `--from-act` | | A file with the output of `act --json`, or `-` to read it from the pipe |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` (`~/.local/state/mitoshi`) | Where the runs and their measurements are kept |
| `--server` | `http://127.0.0.1:7788` | The local server that shows the measurements while the command runs. It must be on this machine |
| `--ingest-token` | `$MITOSHI_INGEST_TOKEN`, then the file that the server on the port of `--server` left | Token of the local server |
| `--interval` | `2s` | Time between two measurements |
