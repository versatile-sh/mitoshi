# CI cost

**Cost** (`/cost`, a view of **Performance**) turns the finished runs of the selected time range into billed minutes and money: by day, by repository, workflow and runner class, for the month against its budget, and per merged pull request. It also says what part of the money bought nothing. For the change to make first, open [What to change](28-tuning.md).

The page follows the time range and the organization of the top bar. It covers every repository you may read and never opens one on its own. The filters **Repository**, **Workflow** and **Branch type** narrow all of it, the month and the CSV included, to one value each. They are the filters of every page, so what you picked on Runs is still picked here.

## What is counted

For each started job of a finished run:

| Number | How it is made |
|---|---|
| **Minutes** | The job duration rounded up to a whole minute, at least one. A skipped job and a job that never started count nothing |
| **Billed minutes** | Minutes times the multiplier of the job's runner class in the price table. Self-hosted minutes have no multiplier |
| **Cost** | Minutes times the rate of the class, in dollars per minute |

The runner class is the one named in [CONTRACT.md](../CONTRACT.md#http-api): the OS family (`linux`, `windows`, `macos`), with `-arm`, `-large`, `-xl` or `-N-cores` for the other hosted runners, and `self-hosted`.

**Self-hosted runners** cost the self-hosted rate of the price table, 0 by default. They are the class `self-hosted` under **Runners**, so their minutes stay visible when they cost nothing. `GET /api/cost` and `get_cost` keep them apart from the hosted ones.

Money is an integer count of micro-dollars, summed exactly; it is rounded only when a figure is drawn on screen. The page, the CSV and the API agree to the last micro-dollar.

## The panels

| Panel | Shows |
|---|---|
| **This month** | What the runs of the calendar month cost so far, and the part of the budget that is used |
| **Cost in the range** | The runs, the billed minutes and the money of the selected range |
| **Per merged pull request** | The cost in the range divided by the pull requests merged in it. Runs of every branch count, unless a branch type is picked |
| **Money lost** | What bought nothing, as an amount and as a share |
| **Over time**, By day | A bar for each UTC day, stacked by what the table below lists. Past five names the smallest are drawn together; the table has them all |
| **Over time**, This month | The running total, what is expected to the end of the month, and the budget as a line |
| **Where money is lost** | Rounding, jobs that ran again and cancelled runs |
| **Where the money goes** | One list at a time, costliest first: **Repositories**, **Workflows**, **Runners** with their billed minutes and share, **Jobs**, where a job that runs on several machines counts as one, and **Budgets** with what is spent, what is expected and whether the month stays inside. A job opens [What to change](28-tuning.md) for its workflow. A list that has nothing to compare under the filters is not offered: one repository starts with its workflows |

**Money lost** has three parts, and a job counts in one of them only:

- **Jobs that ran again**: the jobs that a later attempt of a run did again.
- **Cancelled runs**: the jobs that had started when their run was cancelled.
- **Rounding up**: GitHub bills every job up to a full minute. This is the part of the last minute that a hosted job did not use, so fewer and longer jobs lose less.

**CSV** downloads the totals, the three tables and the days of the range. Cells that start with `=`, `+`, `-` or `@` are prefixed with an apostrophe so a spreadsheet does not run them as a formula. The CSV needs the `export` action as well as `read_runs`.

## How much is counted

Every finished run of the range counts: GitHub lists up to 1000 runs per question, for up to 100 repositories. A run that was started again counts with all its attempts: a job that ran twice counts twice, because GitHub bills it each time, and a job that did not run again counts once. The jobs of a run need one request each, so they are read for the newest 20 runs of each workflow, 150 in all. A run whose jobs were not read counts as an average run of its workflow. A line under the table says how many were read and whether something is missing.

## The budget of a month

A budget is an amount of dollars for a calendar month in UTC: one for everything together, and one for any repository that needs its own. An administrator sets it under **Where the money goes**, **Budgets**, or in the [configuration](../CONFIG.md#monthly-budget):

```yaml
cost:
  budget:
    monthly_usd: 400
    repos:
      acme/shop: 120
```

What is saved on the page wins over the file. Nothing stops when a budget is reached: it is a figure to look at. A budget is for all runs together, so while a workflow or a branch type is picked the page shows the forecast without one.

**The forecast** adds what is still expected to what was spent. It learns from the whole days before today, up to 28 of them, with working days and weekends apart, and it needs at least 5 days. It is a range: four months in five end inside it if the days ahead are like the days before. The page states its confidence:

| Confidence | The range is |
|---|---|
| High | At most 10% up or down |
| Medium | At most 25% up or down |
| Low | Wider than that |

| State | Meaning |
|---|---|
| **Within budget** | The whole range is under the budget |
| **May go over** | The budget is inside the range |
| **Going over** | The whole range is above the budget. The page names the day the budget is spent |
| **Over budget** | It is spent already |

## The price table

Administrators edit the table in **Settings, CI prices**. Each runner class has a **multiplier** and a rate in **dollars per minute**, and the self-hosted rate is a separate field.

The defaults are the GitHub hosted list prices, taken on 2026-12-18 from <https://docs.github.com/en/billing/reference/actions-runner-pricing> as if every run were billed: GitHub charges nothing for the standard runners of a public repository or of Dependabot, and the page does not take that off:

| Class | Multiplier | Dollars per minute |
|---|---|---|
| `linux` (2 cores) | 1 | 0.006 |
| `windows` (2 cores) | 2 | 0.010 |
| `macos` | 10 | 0.062 |
| `linux-arm` | 1 | 0.005 |
| Larger runners (`linux-8-cores`, `windows-16-cores`, `macos-large`, `macos-xl`, and so on) | 1 | Their own list price, as in [CONFIG.md](../CONFIG.md#list-prices) |

Larger runners are billed per minute at the rate of their size and do not draw on included minutes, so their multiplier starts at 1. Edit any number to match your own plan. The page shows the date the list prices were taken, and **Use the list prices** loads them into the form.

A save is **versioned**: it names the version the editor saw, and two editors cannot overwrite each other (the second gets a conflict and reloads). Every save is written to the audit log with the digests of the table before and after. With `platform.settings: database` the versions are kept in Postgres and every replica reads the same table; without it the table is held in memory and returns to the list prices when the server restarts, and the page says so.

The `cost.prices` of `mitoshi.yaml` is separate: it prices the run list, the overview and the detectors' estimates, and is read at start. New prices also apply to the runs that are in the list already. The price table of this page prices the CI cost page, [What to change](28-tuning.md), their CSV files and their MCP tools.

## API and MCP

`GET /api/cost/window` answers for the range, `GET /api/cost/month` for the month with its forecast and budget, and `GET /api/settings/cost` holds the price table: see [CONTRACT.md](../CONTRACT.md#http-api). `GET /api/cost` is the shorter report of the newest runs, up to 25 per repository and 150 in all, which Home shows and agents read with `get_cost`: see [Agents](15-agents.md). It reads fewer runs than the page, so its totals can be lower.
