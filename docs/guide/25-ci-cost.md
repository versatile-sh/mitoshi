# CI cost

**CI cost** (`#/cost`, the Cost view of **Performance**) turns the completed runs of the selected time range into billable minutes and money, rolled up per repository, workflow and runner class. It reports what the runs spent. It makes no claim about what could be saved: for that, read the findings in [Insights](09-detectors-and-diagnosis.md).

The page follows the time range and the organization of the top bar. It never opens a repository on its own: it covers every repository you may read, and the repository, workflow and branch-type variables narrow it when each names one value.

## What is counted

For each started job of a completed run:

| Number | How it is made |
|---|---|
| **Minutes** | The job duration rounded up to a whole minute, at least one. A skipped job and a job that never started count nothing |
| **Billable minutes** | Minutes times the multiplier of the job's runner class in the price table |
| **Cost** | Minutes times the rate of the class, in dollars per minute |

The runner class is the one named in [CONTRACT.md](../CONTRACT.md#http-api): the OS family (`linux`, `windows`, `macos`), with `-arm`, `-large`, `-xl` or `-N-cores` for the other hosted runners, and `self-hosted`.

**Self-hosted minutes are counted apart.** They never enter the hosted minutes or the hosted cost. They have their own column, and their cost is the self-hosted rate of the price table, 0 by default.

Money is an integer count of micro-dollars, summed exactly; it is rounded only when a figure is drawn on screen. The page, the CSV and the API agree to the last micro-dollar.

## The panels

| Panel | Shows |
|---|---|
| Tiles | Hosted cost, billable minutes, self-hosted minutes and cost, and the total |
| By repository, by workflow, by runner class | Jobs, minutes, billable minutes, cost, self-hosted minutes and cost, and the share of the total, costliest first. Each panel shows the 15 costliest and scrolls inside its frame |
| Top cost drivers | The ten jobs that spend the most, with matrix and shard expansions counted as one job |
| Daily trend | A bar per UTC day and the days as rows, newest first |

**CSV** downloads the totals and the three roll-ups and the days of the range. Cells that start with `=`, `+`, `-` or `@` are prefixed with an apostrophe so a spreadsheet does not run them as a formula. The CSV needs the `export` action as well as `read_runs`.

## How much is counted

Like the Trends tab, cost is read from the newest completed runs of the range: up to 25 per repository and 150 overall. A note under the panels says how many runs were analysed and whether the scan was cut. A cut report understates a long range; narrow the range or the variables to cover it.

## The price table

Administrators edit the table in **Settings, CI prices**. Each runner class has a **multiplier** and a rate in **dollars per minute**, and the self-hosted rate is a separate field.

The defaults are the GitHub hosted list prices, taken on 2026-12-18 from <https://docs.github.com/en/billing/reference/actions-runner-pricing> with public repository discounts not applied:

| Class | Multiplier | Dollars per minute |
|---|---|---|
| `linux` (2 cores) | 1 | 0.006 |
| `windows` (2 cores) | 2 | 0.010 |
| `macos` | 10 | 0.062 |
| `linux-arm` | 1 | 0.005 |
| Larger runners (`linux-8-cores`, `windows-16-cores`, `macos-large`, `macos-xl`, and so on) | 1 | Their own list price, as in [CONFIG.md](../CONFIG.md#list-prices) |

Larger runners are billed per minute at the rate of their size and do not draw on included minutes, so their multiplier starts at 1. Edit any number to match your own plan. The page shows the date the list prices were taken, and **Use the list prices** loads them into the form.

A save is **versioned**: it names the version the editor saw, and two editors cannot overwrite each other (the second gets a conflict and reloads). Every save is written to the audit log with the digests of the table before and after. With `platform.settings: database` the versions are kept in Postgres and every replica reads the same table; without it the table is held in memory and returns to the list prices when the server restarts, and the page says so.

The `cost.prices` of `mitoshi.yaml` is separate: it prices the run list, the overview and the detectors' estimates, and is read at start. The price table of this page prices only the CI cost report, its CSV and its MCP tool.

## API and MCP

`GET /api/cost` and `GET /api/settings/cost` are in [CONTRACT.md](../CONTRACT.md#http-api). Agents read the same report with `get_cost`: see [Agents](15-agents.md).
