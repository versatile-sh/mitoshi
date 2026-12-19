# What is Mitoshi

Mitoshi shows a GitHub Actions run while it executes and after it ends: every job and step with its share of the job, the CPU, memory and disk each step used, where the runner saturated, how well matrix shards are balanced, and whether a step got better or worse against earlier runs. Detectors turn that into findings, each with its evidence, its baseline and a suggested fix.

It does not run anything for you, change your workflows or write to GitHub unless you opt in to a feature that does.

## What you see

- A live dashboard of runs, jobs and steps, with a progress estimate for the step under way.
- Per-step resource use, when the [sampler](04-sampler-action.md) runs in the job.
- Findings that compare **now** with **ideal** (for example the slowest shard against an even split).
- Failures cut out of the job log, with a hint for each.
- The same data as JSON, Markdown, a step summary, a pull request comment or [MCP tools](10-cli-tui-mcp.md).

![Run page with the Summary tab](../assets/screenshots/run-summary.png)

![Job graph timeline](../assets/screenshots/pipeline-timeline.png)

Screenshots are placeholders until they are captured into `docs/assets/screenshots/`.

## Modes

| Mode | Command | Needs |
|---|---|---|
| Low-profile polling | `serve`, `watch`, `tui` | A GitHub token. Nothing in your workflows. Runs, jobs, steps, shares, trends, shard balance |
| Expert, in-job sampler | `sample` (started by the [action](04-sampler-action.md)) | A step in your workflow. Adds CPU, memory, disk, pressure per step and live test progress |
| Local runs | `run` | Nothing. Records commands you run on your machine as runs ([guide](05-local-runs.md)) |
| Team server | `server` | A config file, storage and optionally a GitHub App ([guide](06-team-server.md)) |

## Where to go next

| You want to | Read |
|---|---|
| See a run in five minutes | [02 Quick start](02-quick-start-local.md) |
| Understand every page | [03 The portal](03-the-portal.md) |
| Run it for a team | [06 Team server](06-team-server.md) |
| Tune or extend findings | [08 Configuration](08-configuration.md), [09 Detectors](09-detectors-and-diagnosis.md) |
