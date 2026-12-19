# The portal

The dashboard served by `serve`, `watch` and `server`. Navigation is on the left; press `?` for shortcuts and `ctrl+k` (or `cmd+k`) for the command palette. Chords: `g` then `o` Home, `r` Pipelines, `p` PRs, `R` Repositories, `i` Insights, `f` Failures, `l` Logs, `t` Trends, `m` Local runs, `s` Settings; `/` search, `[` sidebar.

Every page follows the repositories, time range and variables chosen in the top bar. Text that comes from CI (step names, titles, log lines) is shown escaped.

## Help and setup

The **?** button in the top bar opens Help on the right. It explains the page you are on and how to read it, defines the terms (shard imbalance, critical path, saturation, queue time, gate failure, flaky) and shows these guides, which are bundled into the binary and work offline.

From Help you can:

- Reopen the **setup guide**. Home shows it on the first visit: connect GitHub (the token source, scopes and rate limit are shown), follow repositories, add the sampler to a workflow, try a local run and connect your AI. Each step checks itself against the API; your progress and the dismissal stay in this browser.
- Start a four-stop **page tour** of Home or of a run. Skip it at any time.

The empty panels of first use say why they are empty and give the one command or button that fills them.

## Observe

| Page | What it shows |
|---|---|
| **Home** | Tiles for runs, failure rate, median duration, queue time and cost in the time range; an attention list; panels you configure under `dashboard.panels` ([config](08-configuration.md#dashboard-and-features)) |
| **Pipelines** | Workflow runs of one repository, live, newest first, with duration and a trend against earlier runs, jobs done and findings |
| **Pull requests** | Pull requests with the state of their checks, wall time and resources. A pull request page lists its workflows, top findings and failing checks. Disabled by `features.prs: false` |
| **Repositories** | Followed repositories, worst health first: success rate over 7 days, median duration and how it moved against the week before |
| **Local runs** | Commands recorded with [`mitoshi run`](05-local-runs.md) |

## A run

Open a run from Pipelines. The header shows title, workflow, branch, elapsed time and ETA. Tabs:

| Tab | Content |
|---|---|
| **Summary** | Stat panels: wall time, queue, runner time and billed minutes (hosted list price, rounded up per job); with samples, CPU average and p95, memory peak, disk I/O wait and pressure; the job list; the top insights, worst first, each with now, ideal and the action. A button copies the analysis as JSON for an AI assistant |
| **Pipeline** | The **canvas** by default, or a timeline of jobs scaled to time (queue optional): jobs as nodes joined by `needs:` edges, flowing left to right or top to bottom, with the critical path marked. Each node shows status, duration, queue, share of the run, CPU and memory when samples exist, saturation and findings; open a job to see its steps with time bars. `Open canvas` in the run header, and the canvas icon on every run row, land here. Drag or hold `space` and drag to pan, scroll or pinch to zoom, `+` `-` zoom, `0` fits, `1` is 100%, arrows move between nodes, `f` toggles full screen and `esc` leaves it. The selected job and step are in the address |
| **Jobs** | The job list on the left; on the right the steps with duration, percent of the job, progress, trend delta against history, saturation tag and, with samples, the footprint per step |
| **Insights** | Findings grouped as Fix first (critical, high), Worth a look (medium) and Good to know (low, info) |
| **Failures** | Failures cut out of the job logs with a hint each, delivery problems, and the raw log of the failed job; selecting a failure jumps to its log line |
| **Shards** | Shown only for matrix groups: each group's slowest shard against the even split; unbalanced groups first |

### Insights: now versus ideal

A finding states what happened and what it is compared with. Examples: the slowest shard against the even split (PAR001), a step against the median of earlier runs (REG001), setup steps against the whole job (SET001), CPU against the 90% saturation line (RES002). The estimated saving is the time or cost you would recover if the finding were fixed; unknown savings stay blank. Catalog: [detectors](09-detectors-and-diagnosis.md).

### Logs

`GET /api/run/logs` serves a completed job's log (ANSI stripped, at most 5 MB, tail kept when longer). A job still running answers `not_ready` (409); the portal shows what the job is doing and checks again by itself.

## Analyze

| Page | What it shows |
|---|---|
| **Insights** | Findings of every detector across runs, grouped, with the time they could save |
| **Failures** | Failed runs and what went wrong, ready to diagnose |
| **Logs explorer** | Search log lines by text and by `repo`, `workflow`, `job`, `step`, `level`, `run`; a histogram over time with the error share, and facets of the most frequent values. Example query: `job:build -level:info step:"Run tests" timeout`. Click a facet value to add or remove it. Disabled by `features.logs: false` |
| **Trends** | Median duration by workflow, failure rate by day, and duration of a repository over the time range |

## Alerting and Settings

| Page | What it shows |
|---|---|
| **Rules** | The detector rules and thresholds in effect (read only; edit `mitoshi.yaml`) |
| **Notification sinks** | Configured sinks with the host of each URL only (read only) |
| **Settings** | One tab per concern: General, Detectors, Display, Data, Tokens and connection, and Integrations (the MCP server and its clients, the GitHub App and webhook, notification sinks). Administrators of a team server also get Access, Audit log, Policy and Compliance as tabs |

Settings tabs have their own addresses, such as `#/settings/integrations` and `#/settings/audit`. The old `#/integrations` and `#/admin/...` addresses still open the right tab and keep their query. The Access, Audit log, Policy and Compliance tabs appear only to people the policy lets administer. See [auth and access](07-auth-and-access.md).

## Live behaviour

The portal subscribes to the server's event stream: lists and the open run update as the poller or the sampler reports. A banner shows when the connection drops.
