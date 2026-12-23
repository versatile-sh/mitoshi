# What is Mitoshi

Mitoshi shows every job and every step of a GitHub Actions run, while the run goes and after it ends: how long each one took, which one held the others up, and which lines of the log say what broke.

It runs nothing for you, does not change your workflows and writes nothing to GitHub, unless you turn on a feature that does.

![One run of an online shop: ten jobs on one clock, and the browser tests take most of the time](../site/public/shots/timeline-dark-1242.webp)

## What you see

- **Where the time went.** Every job and step with its share of the time: what ran, what waited for a machine, what came from the cache.
- **Why a run failed.** The lines of the log that say it, cut out of the rest, with a hint for each failure.
- **Findings.** A finding is a notice that says what costs time and how much there is to gain, with the numbers behind it. For example: one step takes 82% of its job.
- **Better or worse than before.** Each step is compared with earlier runs.
- **Tests that run on several machines.** A long test suite is often split over several machines, and the part of each machine is called a shard. The run waits for the slowest shard, so Mitoshi shows it beside an even split.
- **CPU, memory and disk of each step.** The [sampler](04-sampler-action.md) measures them. It is a small program that runs inside the job.

You also get all of it as JSON, as Markdown, in the summary of a job, in a comment on the pull request, and in a coding agent through [MCP tools](10-cli-tui-mcp.md).

## Modes

| You want to | Command | It needs |
|---|---|---|
| Look at runs from your own machine | `serve`, `watch`, `tui` | A GitHub token, and nothing in your workflows |
| See what each step used, too | `sample`, which the [action](04-sampler-action.md) starts for you | Two steps in your workflow. They add CPU, memory, disk and the progress of the tests while they run |
| Record what you run yourself | `run` | Nothing. The commands you run on your machine are kept as runs ([Local runs](05-local-runs.md)) |
| Have one Mitoshi for a team | `server` | A configuration file, a place to keep the data and, if you like, a GitHub App ([Team server](06-team-server.md)) |

## Where to go next

| You want to | Read |
|---|---|
| See your own runs in a few minutes | [Quick start (local)](02-quick-start-local.md) |
| Set it up for a team | [Quick start (team)](20-quick-start-team.md) |
| Understand every page | [The portal](03-the-portal.md) |
| Look up a word | [Concepts](14-concepts.md) |
| Tune or extend the findings | [Configuration](08-configuration.md), [Detectors and diagnosis](09-detectors-and-diagnosis.md) |
