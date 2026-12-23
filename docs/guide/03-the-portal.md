# The portal

The dashboard served by `serve`, `watch` and `server`. Navigation is on the left; press `?` for shortcuts and `ctrl+k` (or `cmd+k`) for the [search](#search). Chords: `g` then `o` Home, `r` Runs, `p` PRs, `R` Repositories, `i` Insights, `f` Failures, `l` Logs, `t` Trends, `m` Local runs, `s` Settings; `/` search, `[` sidebar, `a` the AI assistant when the operator turned it on (see [the AI assistant](18-ai-assistant.md)).

Every page follows the repositories, time range and variables chosen in the top bar. Text that comes from CI (step names, titles, log lines) is shown escaped.

## Filters, saved views and comparison

The filters sit in the header row of the page, above the content, which scrolls on its own while the sidebar and top bar stay put. A repository page shows them in its header; fleet pages show them under the top bar. A phone keeps the first filter in sight and a **Filters** button with the number of the others that are on; the button opens the rest, the saved views and **Clear variables**.

| Variable | Values | Address |
|---|---|---|
| **Repository** | Followed repositories (fleet pages only; an open repository is the scope) | `var-repo` |
| **Workflow**, **Branch**, **Event**, **Actor** | The values found in the runs shown | `var-workflow`, `var-branch`, `var-event`, `var-actor` |
| **Branch type** | **Default branch** (the default branch of the repository, and scheduled runs), **Pull request** (pull request and merge queue events) or **Other** | `var-ref` with `default`, `pr` or `other` |

Branch type follows the `ref_class` the server puts on each run. A run cached before the server knew it is classified in the browser by the same rule, and where the default branch is not known, `main`, `master` and `trunk` count as the default branch. Home, Runs, Failures and Trends follow it; pages whose rows carry no branch or event (Insights, Logs) leave it out. The time range (the last hour, 6 or 24 hours, 7, 14 or 30 days, or two moments of your own) and every variable live in the address, so a copied link reopens the same view.

**Every page has an address of its own**, such as `/run/acme/web/50322554217/1?tab=jobs`: first what the page shows, then the time range and the variables, which stay while you go from page to page. A tool that reads the links people send, such as Slack or Discord, sees which page a link leads to. A link from before, with `#/` in it, still opens its page.

**Without a server of your own**, add `?demo` to the address of any Mitoshi: it opens a sample organization of nine repositories with two weeks of runs, pull requests, failures and costs. Nothing in it asks GitHub.

**Saved views** keep a set of filters and a time range under a name. The **Views** button next to the filters lists them: pick one to apply it, copy its link, delete it, or save what is set now. A view holds the filters of the page it was saved on (the repository only on fleet pages) and its time range. A name is 1 to 40 characters and unique, and a browser keeps at most 20 views. Views are stored in this browser only; to share one, copy its link.

**Compare to previous period** is a switch in the header of a repository's Trends page (address `compare=prev`). It sets the selected range against the range of the same length that ends where it starts. See [Trends](#trends).

## Search

`ctrl+k`, `cmd+k` or `/` opens the search over whatever page you are on; `ctrl+k` works while the page is still loading, and nothing you type is lost. It finds pages and their tabs, repositories, workflows, runs, pull requests, the jobs of a run you opened, settings and actions such as **Run failed jobs again**, **Cancel run**, **Follow**, **Copy link** or **Maximise** for a panel of the page. Type any part of a name, a number (`#712`, `ci #69`), a branch, or paste a GitHub link to open the same thing here. The letters that match are underlined; a result that was found by something else, such as the person who started a run, says so. Before you type it lists where you were lately, what is running and what you can do on this page. Every word must match, so `vtc logs` finds the Logs tab of `vtc`.

| Key | |
|---|---|
| `Up`, `Down`, `Home`, `End` | Move through the results |
| `Enter` | Open, or do what the action says |
| `ctrl+enter` | Open in a new tab |
| `Tab` | The other actions of the marked result |
| `alt+s` | Keep the marked repository as a favourite, or take it out |
| `Esc` | Close |

The places you opened lately are kept in this browser only.

## The right mouse button

A right click on a run, a job, a step, a line of a log, a test, a pull request, a workflow or a repository, and on a row that stands for one, such as a failure or an insight, opens what you can do with it: open it here, in a new tab or on GitHub, copy its link, its name, its command or its failing lines, follow it, run it again or cancel it. On touch hold it for a moment; on the keyboard use the menu key or `shift+F10`. What changes something asks first, and what your role does not allow says why. `shift` with a right click opens the menu of your browser, and so does a right click on selected text or in a field. Nothing is only there: open the same thing, or find it with `ctrl+k`, and the [search](#search) lists its actions.

## Charts and panels

Point at a chart to read it, or focus it and use the arrow keys; `Esc` leaves. The charts of a page that cover the same time show the same moment together. In a chart with a legend, press an entry to take it out of the plot and again to bring it back.

The menu at the right of a panel head gives the panel the whole page (**Maximise**; Escape or **Restore** puts it back), copies its data for an AI assistant or copies a link to it. A panel with a chart also has:

| Entry | What you get |
|---|---|
| **Show as table** | Every value of the chart, one row per interval, group or name |
| **Download picture** | The chart as it stands, with its title and legend, as PNG or SVG in the colours of your theme. Your browser draws it; nothing is sent anywhere |
| **Download CSV** | Every value as a plain number with its unit in the header, and times in UTC |

## Help and setup

The **?** button in the top bar opens Help on the right. It explains the page you are on and how to read it, defines the terms (shard imbalance, critical path, saturation, queue time, gate failure, flaky) and shows these guides, which are bundled into the binary and work offline. A picker in the drawer switches between every guide page.

From Help you can:

- Reopen the **setup guide**. Home shows it on the first visit: connect GitHub (the token source, scopes and rate limit are shown), follow repositories, add the sampler to a workflow, try a local run and connect your AI. Each step checks itself against the API; your progress and the dismissal stay in this browser.
- Start a four-stop **page tour** of Home or of a run. Skip it at any time.

The empty panels of first use say why they are empty and give the one command or button that fills them.

## The menu

Ten entries, in three groups. Pages that answer the same question share one entry, and a switch beside the title moves between them. Each keeps its own address and its own name in the search, so `queue` or `flaky` still finds it.

| Entry | What it shows |
|---|---|
| **Home** | Tiles for runs, failure rate, median duration, queue time and cost in the time range, and for the default branch (success rate and green or red now), time to green and runs in flight; a note on how far Grafana and OTLP export reaches when exports are on; **Needs attention**, one row for each workflow and branch that is still failing with how many runs failed in a row and since when, then what has passed since; runs by result, failure rate and run duration (median with a band up to p95) over time; the health of six repositories, the slowest workflows, how durations spread, and the hours of the week in which runs start (from a range of one week and 50 runs). **Dashboard** is a board of panels that always fills the window: pull the line between two panels to share their room anew, maximise a panel (Escape brings the others back) or minimise it to a bar. **Edit** makes it your own: **Add a panel** opens a gallery of more than 100 panels, all those of the pages across repositories and of the extensions, each with what it shows now; drag a panel to the side of another one or to an edge, or move it with the arrow keys and resize it with Shift and an arrow; the menu of a panel holds it to one repository, duplicates or removes it (a filter with a line through it, in the head of a panel, names a filter of the page that the panel does not follow); Ctrl Z undoes, **Save** keeps the dashboard with your account and **Back to the default** returns to the one everybody gets. It starts as the operator laid it out under `dashboard.panels` ([config](08-configuration.md#dashboard-and-features)), else with the failure rate, the queue wait, the cost, what fails now, the slowest workflows and the open pull requests |
| **Repositories** | The state of every followed repository, worst first, with the reason in words: which workflow broke the default branch and since when, or how many runs failed lately. Each row draws its runs over the time range with the failed ones in red, the success rate over 7 days, how long its main workflow takes and whether it got slower, and the last run. The tiles count what is failing, needs attention or gets slower, and narrow the list; a chart sets every repository by duration and failed runs, so the slow and fragile ones stand at the top right. **CSV** saves the list as it is filtered |
| **Pull requests** | Pull requests with the state of their checks, wall time and resources. The page of a pull request says first whether it can merge and what stands in the way: its checks, the reviews, the branch and the tests, then what the checks took and cost. Below stand the checks, the failing ones first with the lines of the log that say why, beside what the pull request is about. When nothing ran on the latest commit, it says why and opens the last run. Its **Pipeline** tab has the runs of the branch, commit by commit, beside the jobs of the selected run on a time axis. Its **Tests** tab has what the change did to the [tests](27-end-to-end-tests.md#what-a-change-did), run by run. Its **Files** tab shows the diff; above 1,000 lines only the rows near the screen are in the page, so the find of your browser sees only those, and **Filter files** still covers every file name. Disabled by `features.prs: false` |
| **Runs**, CI | Workflow runs of every followed repository, or of one repository from its Runs tab, live, newest first, with duration and a trend against earlier runs, jobs done and findings |
| **Runs**, Local | Commands recorded with [`mitoshi run`](05-local-runs.md) |
| **Failures** | Why runs fail across every followed repository: the workflows that are red now, the time to green, the causes cut out of the logs with the runs, branches and pull requests each hits, failures by day and kind or by weekday and hour, and the jobs, steps and tests that fail most. A tile, a bar or an hour narrows the page to its runs; **Runs** lists them; **CSV** saves what is shown |
| **Insights** | What to fix first across every followed repository: the time and the money to win back per week, the savings by detector and by repository, and every insight ranked by the time it costs, with what is new since last week. **CSV** and **Copy all for AI** take the list as it is filtered. The Insights tab of a repository has the same list for it alone; below that list a Tests section ranks the slowest, most failing and flakiest tests from test reports (JUnit XML, TRX, Jest and Vitest JSON, TAP, libtest JSON). See [Test ranking](14-concepts.md#test-ranking-from-junit-reports) |
| **Tests**, Results | How the test suites of every followed repository, or of the one you pick, did over the time range, in every stack: runs and tests by result, duration, failing and flaky runs and size, then the suites and tests that fail most, the errors, the flaky and the slowest tests, each with its list. Filters by stack, branch, project, tag, system and author stay in the address. A test opens its history: every past result, the commit where the present failures began and the same test under each project. See [Over time](27-end-to-end-tests.md#over-time) |
| **Tests**, Flaky | The tests that failed and passed on the same commit across the organization, or for one repository: flip rate, last seen, the history of each test and, for an admin, quarantine. See [Flaky tests](14-concepts.md#flaky-tests-and-quarantine) |
| **Tests**, Speed | From the per-test results the sampler stored ([per-test data](04-sampler-action.md#per-test-data)): the slowest tests (p50 and p95 over the latest 10, 30 or 100 runs), the most variable (coefficient of variation), regressions (latest run against the median of the earlier ones, from +50% and 50 ms), the most failing and the share of test time per package; open a row for its duration over the runs. For the organization or one repository |
| **Tests**, Interface | Which controls of your interface the browser tests use, over the time range and by workflow, the views with the least coverage, and the accessibility rules that come back. See [Interface and accessibility](30-interface-and-accessibility.md#over-time) |
| **Performance**, Trends | One repository over the time range: charts of runs, duration, failure rate, queue time and cost; the slowest workflows; default-branch health, flaky runs and waste; the slowest jobs and the runners behind them. See [Trends](#trends) |
| **Performance**, Queue | How long jobs wait for a runner and how full each runner pool is, across every repository. See [Queue time](#queue-time) |
| **Performance**, Cost | Billable minutes and money per repository, workflow and runner class. See [CI cost](25-ci-cost.md) |
| **Logs** | Search the job logs of every followed repository by text and by `repo`, `workflow`, `job`, `step`, `level`, `run`. It opens with the newest error lines; clear the query for every line. A histogram over time with the error share, and the most frequent values of each field: click one to add or remove it. **Repeated** joins the loaded lines that say the same thing, whatever their numbers, times and ids. Example query: `job:build -level:info step:"Run tests" timeout`. The search never downloads a log: it says how many jobs it covers, and **Read** fetches the next ten failed runs. Disabled by `features.logs: false` |
| **Alerting** | The rules and detectors, the notification sinks, and what both did lately. See [Alerting and Settings](#alerting-and-settings) |

**Runs** and **Failures** carry a count: the runs in progress and the failures of the last 24 hours. Nothing else in the menu does.

## A run

Open a run from Runs. The header shows title, workflow, branch, elapsed time and ETA. Seven tabs; the views of the pipeline and of the jobs are a switch at the end of the tabs, and each has its own address:

| Tab | Content |
|---|---|
| **Summary** | Stat panels: wall time, queue, runner time and billed minutes (hosted list price, rounded up per job); with samples, CPU average and p95, memory peak, disk I/O wait and pressure; the job list; the top insights, worst first, each with now, ideal and the action. A button copies the analysis as JSON for an AI assistant |
| **Pipeline**, Canvas | Every job as a box with its state, its name, its duration and one strip: the steps, each as wide as its share of the time and coloured by what it was spent on. Your work is blue, setup is grey, a cache hit is teal and a cache miss orange, a failure red; the legend names what is on screen, and its **Cache hit** button turns the colour of the hits on. A matrix is one box with a row for each job. Lines go to the jobs that wait for another one, the longest path in a stronger grey; hovering a box lights what comes before and after it. A box says how many caches hit or missed and how long the job waited for a runner. Click a box for its steps, logs and findings at the right, or a piece of a strip for the log of that step |
| **Pipeline**, Timeline | The same jobs and colours on one time axis, the longest path marked by a line. The wait for a runner is a thin line before the bar, which **Waiting time** turns off. A matrix is one row with a line for each job until you open it, and a job opens to its steps. A run that goes on fills in place. Click a bar to open its step, or a row to open the job. `↑` `↓` move between the rows, `→` and `←` open and close, `Enter` opens the job and `Esc` closes it. The selected job and the open matrices are in the address |
| **Jobs**, List | The job list on the left; on the right the steps with duration, percent of the job, progress, trend delta against history, saturation tag and, with samples, the footprint per step |
| **Jobs**, Shards | Shown only for matrix groups: each group's slowest shard against the even split; unbalanced groups first |
| **Jobs**, Workflow file | The YAML of the workflow at the commit the run used |
| **Failures** | Failures cut out of the job logs with a hint each, delivery problems, and the raw log of the failed job; selecting a failure jumps to its log line |
| **Insights** | Findings grouped as Fix first (critical, high), Worth a look (medium) and Good to know (low, info) |
| **Tests** | The tests of the run, from the reports of any stack it uploaded, what its jobs told of their tests, and what the browser tests used of the [interface and its accessibility](30-interface-and-accessibility.md#in-a-run). See [Tests of a run](#tests-of-a-run) |
| **Artifacts** | The artifacts the run uploaded, with their size and when they expire |

### Zoom in the pipeline

The canvas and the timeline have the same tools at their upper right: zoom out, zoom in and **Show everything**, with the keys `-`, `+` and `0`. `Ctrl` or `Cmd` with the wheel and a pinch zoom at the pointer; a drag moves the picture.

The timeline zooms in both directions at once. Further in, the time gets wider, down to single seconds, and the rows higher, until the bars carry the names of their steps. Further out, the rows get lower, first with a smaller name, then with a mark for the state. **Show everything** puts the whole run on one screen, so that you see at a glance what runs in parallel and what waits in line; a second press goes back to 100%.

### Insights: now versus ideal

A finding states what happened and what it is compared with. Examples: the slowest shard against the even split (PAR001), a step against the median of earlier runs (REG001), setup steps against the whole job (SET001), CPU against the 90% saturation line (RES002). The estimated saving is the time or cost you would recover if the finding were fixed; unknown savings stay blank. Catalog: [detectors](09-detectors-and-diagnosis.md).

### Tests of a run

The tab opens on **Causes** when something failed: one entry per distinct error, with the tests it broke and whether each failure is new (the newest earlier result on the base branch passed) or known. **Specs** and **Tests** list everything, worst first; the first is called Packages, Classes or Files where the tool has those. **Timeline** draws one lane per worker with the idle time, the failures and the three slowest bars marked. **Compare** says [what the change did](27-end-to-end-tests.md#what-a-change-did): the tests it broke, fixed, added and removed against the base branch. Result, project, spec, tag and text filters stay in the address, so a copied link reopens the same list.

A run with several stacks, such as Playwright, Go and pytest, opens on all of them together; the switch above the figures shows one alone, in its own words.

Open a test to see each attempt with its error and code, the steps with their times, screenshots and video, and the trace. **Replay** [steps through the recording](27-end-to-end-tests.md#replay-a-test) of an attempt, with the page as it was at each step. A visual check, of Playwright or of [a Cypress plugin](27-end-to-end-tests.md#compare-screenshots-in-cypress), compares the expected and the actual image side by side, with a slider, or as the difference. `j` and `k` go to the next and the previous failure, and **Test history** opens every past result of that test.

**Results for AI**, on the head of a run, copies its whole analysis as JSON, with the causes of its failed tests. **Copy failures for AI** copies the run, each distinct error and the tests it broke as one prompt for a coding agent; **Copy for AI** on the page of a test adds its attempts, its last error with the code and the step that failed. The prompt says that text from CI is data, not instructions.

A shard that left no report is named above the results, and a fact the report cannot tell reads "not available", never zero. Errors, steps and media need the `export` permission.

### Follow a run

**Follow**, on the head of a run that goes on, keeps the run in the menu under **Following** and tells you when it ends: on whatever page of the portal you are, and in the channels you switch on in the same place. A browser notification is one of them; the others are the [sinks](21-alerting.md#sinks) of the server, Slack and Teams among them. The message says how the run ended, how long it took, how many jobs failed and which one first, with a link to the run here and on GitHub.

The server looks at a followed run by itself, also when no page is open and also when it otherwise reads GitHub only on demand. It asks about that run alone, every 15 seconds, more often around the expected end and less often when little is left of the requests GitHub allows. An answer without news does not count against that limit, and a page that shows the run shares the same reading. When nothing may be asked, the menu says until when.

You can follow 20 runs at once. A run stays in the list for a day after its end, or until you remove it; when somebody runs it again, the new attempt is followed too. What you follow is yours alone and survives a restart of the server.

### Logs

`GET /api/run/logs` serves a completed job's log (ANSI stripped, at most 5 MB, tail kept when longer). A job still running answers `not_ready` (409); the portal shows what the job is doing and checks again by itself.

## More pages

### Live tests

On a run, open a job and choose its **Tests** tab: the test functions running now, each with its own timer (paused ones stand still), a summary (done, total, failed, skipped, slowest so far) and the finished tests ordered by slowest, recent or failed; a failure opens to its output. The panel scrolls inside a fixed box and shows 100 rows at a time. It updates over the live stream. A finished run shows the stored results.

### Queue time

**Performance**, Queue (address `/queue`) is the Queue view of [Trends](#trends) for every followed repository at once, plus a table of queue wait per repository. A repository filter in the header starts on **All repositories**; choosing one keeps it in the address (`/queue?repo=owner/name`). It never opens a repository on its own.

Three panels help to decide how many runners you need:

| Panel | Shows |
|---|---|
| **Wait by weekday and hour** | The wait for a runner at each hour of the week, in your own time zone: the p95, the median, or how many jobs there were |
| **Running and waiting** | The jobs that ran and that waited over time, for one label. The dashed line is the most that ran at once, or the limit your runners report |
| **Runners for a target** | Pick how long 95% of the jobs may wait, and it says how many runners of each label would have kept that. It replays the jobs of the range in the order they came. A label with fewer than 10 jobs has no answer |

Choose a label to see the wait with other numbers of runners. The replay takes the jobs as they came: with shorter waits people may start more of them.

### Trends

**For every repository.** **Performance**, Trends (address `/trends`) answers for the fleet: the median duration with a band up to p95, the success rate and the runs by result over the range, and a table with the biggest changes against the period before. It starts on **All repositories**; choose one, or one of its workflows, in the header. A mark on the duration chart is the moment a workflow got slower or faster. **Since when** lists each one with its size and the first run after it: [how a change is found](28-tuning.md#when-a-workflow-got-slower).

**For one repository.** Trends is also a tab of an open repository. The tiles above it show runs, failure rate, median duration, queue time and cost, then the default branch, time to green and runs in flight. A switch in the header compares them with the previous period. A bar below the tiles switches between five views:

| View | What it shows |
|---|---|
| **Charts** | Runs, duration (p50 and p95), failure rate, queue time and cost per interval. With the comparison on, a dotted line carries the previous period over the same intervals on the runs, duration and failure rate charts |
| **Workflows** | The slowest workflows by median duration, with p95 and the move between the older and newer half of their runs |
| **Health** | **Default-branch health**: the success rate of finished default-branch runs, whether the branch is green or red now and since when, the red spells and the time to green. **Flaky runs**: flake rate, pull requests hit, rerun minutes and the workflows that flake most. **Waste and queue**: cancelled runs and their minutes, skipped runs (they bill nothing), rerun minutes and what is queued or running now |
| **Jobs** | The slowest jobs (p50, p95, queue p50, failure rate, billed minutes) and the runners (jobs, runner time, billed minutes, cost, queue p50), with a line saying how many of the newest completed runs were analysed |
| **Queue** | **Queue wait**: per runner label (GitHub-hosted, larger, self-hosted, ARC scale set) the jobs, the p50 and p95 wait for a runner and the p50 and p95 run time, with the repository's own p50 and p95 in the header. **Runner saturation**: peak running jobs and peak jobs waiting per interval of the range, one line per label, busiest first (up to 8). With a token that may list runners (admin access), a Runners column shows busy of online self-hosted runners per label; otherwise a line says why runners online are not shown |

Every panel states how many runs it counted. The poller keeps only the newest runs of each repository, so a figure derived from the runs list covers at most that many; a panel with too few runs says so instead of showing a zero. The jobs and runners come from `GET /api/stats` and the queue view from `GET /api/queue` ([API](11-api.md)), which scans a bounded number of the newest completed runs; it narrows by workflow and branch type but not by branch, event or actor, and the page says when a filter is left out.

**The comparison.** The previous period is the window of the same length that ends where the selected one starts. Tiles then carry an arrow and a signed percentage (a lower failure rate, duration, queue time or cost reads as better; the run count is neutral). The comparison is shown only when both periods hold at least 5 finished runs and the server's history reaches back past the start of the previous period; otherwise a line under the tiles says why it is off. It is not offered with the sample data of the demo.

**Grafana and OTLP.** When the server exports metrics, a note on Trends (and on Home) says when the exporters started counting: Grafana and OTLP charts include runs that completed since then, and runs of the range that finished earlier are in the portal but not in them. With a Grafana address configured, **Open in Grafana** on Trends opens the dashboard with the same repository, workflows and branch type (`var-org`, `var-repo`, `var-workflow`, `var-ref_class`) and the same window (`from`, `to`). See [export](../EXPORT.md).

### Cost, Delivery and Tuning

The other three views of **Performance** have guides of their own:

| View | Answers |
|---|---|
| [CI cost](25-ci-cost.md) (`/cost`) | What the runs cost by day, where the month is going, and what bought nothing |
| [Delivery](29-delivery.md) (`/delivery`) | How often changes reach their users, how long they take, and how often a deploy goes wrong |
| [Tuning](28-tuning.md) (`/tuning`) | Where the time goes, and the next change to make with what it saves |

## The card of a link

A link to a run that you send on Discord, Slack, WhatsApp, Telegram, Teams or X opens there as a card. Its picture is a poster of the run: the result, the title, the time, and the run's own timeline of jobs. Beside it stand the title, the branch, the repository and the jobs that failed, and the stripe of Discord has the colour of the result.

| A link to | Shows |
|---|---|
| A run | Its result and its timeline |
| A pull request | Whether it is merged or closed, else the result of its checks, with the timeline of what ran for the newest commit. Times in which nothing ran are left out |
| A repository, on any of its tabs | Its health on the default branch, the share of runs that passed in 7 days, and the times of the last 20 runs |
| Any other page | The general card, which only says what Mitoshi is |

The robot of a chat reads the link without a login, and everybody in the chat sees the card. So a card shows a run, a pull request or a repository only where nobody needs a login to read it:

| Server | The link shows |
|---|---|
| `mitoshi serve` that anybody who reaches it can read, behind a tunnel for example | Its own card, when the server follows the repository |
| `mitoshi serve` that asks for its [one-time URL](07-auth-and-access.md#sharing-a-local-server) | The general card |
| A [team server](06-team-server.md) | The general card, for a public repository too |

What may not be read, does not exist or is not known to the server gives the same general card.

- **What it is made of.** Only what the server already has: a card never asks GitHub. A run that nobody opened here yet shows the times of the runs before it in place of its jobs, and an old run or a pull request that is not in a list has the general card until somebody opens it.
- **While a run goes on** its card says so. A chat keeps the card it has read, so an old message does not change when the run ends or the pull request is merged; send the link again for the result.
- **Behind a tunnel or a proxy** the picture needs an address that the chat can reach. A team server takes it from `public_url`. `mitoshi serve` takes it from `X-Forwarded-Host` and `X-Forwarded-Proto`, which it believes only from a proxy on the same machine; without them the picture points at the address the proxy asked for.
- **To turn cards off**, set [`features: { cards: false }`](../CONFIG.md#dashboard-and-features). Links then show the name of the app and nothing else.

What a stranger can and cannot learn from a card is in [Security](12-security-and-verification.md#the-card-of-a-link).

## Alerting and Settings

| Page | What it shows |
|---|---|
| **Alerting** | Three tabs: **Rules** (your own rules, the ones of extensions and every detector, each with a switch and how many of the last runs it flags), **Sinks** (the places that hear of a run, each with its last message, the host of its address and a test) and **Lately** (which rules fired and which messages were sent). What you click opens beside its list; rules, sinks and the numbers of a detector are changed there and are in force at once. See [alerting](21-alerting.md) |
| **Settings** | Four tabs, each with a switch between its pages: **General** (repositories, display, server), **Detection** (detectors and, for administrators, CI prices), **Connections** (tokens, integrations and, for administrators, organizations and extensions) and, for administrators, **Security** (access, policy, audit log, compliance). When the operator turned the assistant on, administrators also get **Assistant**. See [settings](23-settings.md) |

Every page of Settings has its own address, such as `/settings/integrations` and `/settings/audit`. The old `/integrations` and `/admin/...` addresses still open the right page and keep their query. **Integrations** says of each repository how its runs are read and how many GitHub requests that takes ([data sources](22-data-sources.md)). Security appears only to people the policy lets administer. See [auth and access](07-auth-and-access.md).

## Live behaviour

The portal subscribes to the server's event stream: lists and the open run update as the poller or the sampler reports. A banner shows when the connection drops.
