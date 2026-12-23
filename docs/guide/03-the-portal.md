# The portal

The dashboard served by `serve`, `watch` and `server`. The menu is on the left, the [search](#search) opens with `ctrl+k` (or `cmd+k`), and [Help](#help-and-setup) with the **?** button in the top bar.

Every page follows the repositories, time range and variables chosen in the top bar. Text that comes from CI (step names, titles, log lines) is shown escaped.

## Filters, saved views and comparison

The filters sit in the header row of the page, above the content, which scrolls on its own while the sidebar and top bar stay put. A repository page shows them in its header; fleet pages show them under the top bar. A phone keeps the first filter in sight and a **Filters** button with the number of the others that are on; the button opens the rest, the saved views and **Clear variables**.

| Variable | Values | Address |
|---|---|---|
| **Repository** | Followed repositories (fleet pages only; an open repository is the scope) | `var-repo` |
| **Workflow**, **Branch**, **Event**, **Actor** | The values found in the runs shown | `var-workflow`, `var-branch`, `var-event`, `var-actor` |
| **Branch type** | **Default branch** (the default branch of the repository, and scheduled runs), **Pull request** (pull request and merge queue events) or **Other** | `var-ref` with `default`, `pr` or `other` |

Branch type follows the `ref_class` the server puts on each run. A run cached before the server knew it is classified in the browser by the same rule, and where the default branch is not known, `main`, `master` and `trunk` count as the default branch. Home, Runs, Failures and Trends follow it; pages whose rows carry no branch or event (Insights, Logs) leave it out. The time range (the last hour, 6 or 24 hours, 7, 14 or 30 days, or two moments of your own) and every variable live in the address, so a copied link reopens the same view.

**A filter stays chosen from page to page.** The repository you pick on Home or on Runs is the one Queue shows next, and it holds on the way back too, until you pick another one or clear it. The same goes for every other filter: a page shows those it can follow, and the rest wait for the next page that can. The views of **Tests** and of **Performance** show one repository or all of them, Trends, What to change, Runners, Waste and Cost one workflow or all, and Cost one branch type or all, so there you pick one; with several picked elsewhere they show all, and the filter says **All**. While the answer to what you picked is on its way, the page keeps the one before, pale, and a line runs under the top bar; when it fails, the page names the repository that could not be read and offers to try again. A refresh reads from GitHub the repositories that the page shows: the ones you picked, or every followed one. Choosing another organization clears the repository. A link from before that names them in its own way (`/trends?repo=acme/web&workflow=ci`, `/tests/flaky/acme/web`) still opens its page.

**Every page has an address of its own**, such as `/run/acme/web/50322554217/1?tab=jobs`: first what the page shows, then the time range and the variables, which stay while you go from page to page. A tool that reads the links people send, such as Slack or Discord, sees which page a link leads to. A link from before, with `#/` in it, still opens its page.

**Without a server of your own**, add `?demo` to the address of any Mitoshi: it opens a sample organization of nine repositories with two weeks of runs, pull requests, failures and costs. Nothing in it asks GitHub.

**Saved views** keep a set of filters and a time range under a name. The **Views** button next to the filters lists them: pick one to apply it, copy its link, delete it, or save what is set now. A view holds the filters of the page it was saved on (the repository only on fleet pages) and its time range. A name is 1 to 40 characters and unique, and a browser keeps at most 20 views. Views are stored in this browser only; to share one, copy its link.

**Compare to previous period** is a switch in the header of a repository's Trends page (address `compare=prev`). It sets the selected range against the range of the same length that ends where it starts. See [Trends](#trends).

## Search

`ctrl+k`, `cmd+k` or `/` opens the search over whatever page you are on; `ctrl+k` works while the page is still loading, and nothing you type is lost. It finds pages and their tabs, repositories, workflows, runs, pull requests, the jobs of a run you opened, the files that the pull request on screen changes, settings and actions such as **Run failed jobs again**, **Cancel run**, **Follow**, **Copy link** or **Maximise** for a panel of the page. Type any part of a name, a number (`#712`, `ci #69`), a branch, or paste a GitHub link to open the same thing here. The letters that match are underlined; a result that was found by something else, such as the person who started a run, says so. Before you type it lists where you were lately, what is running and what you can do on this page. Every word must match, so `vtc logs` finds the Logs tab of `vtc`.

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

A right click on a run, a job, a step, a line of a log, a test, a pull request, a file it changes, a workflow or a repository, and on a row that stands for one, such as a failure or an insight, opens what you can do with it: open it here, in a new tab or on GitHub, copy its link, its name, its command or its failing lines, follow it, run it again or cancel it. The name of a page at the top does the same for what the page is about. The head or a chart of a panel opens the menu of that panel, and a button with a list below it opens the list. On touch hold it for a moment; on the keyboard use the menu key or `shift+F10`. What changes something asks first, and what your role does not allow says why. `shift` with a right click opens the menu of your browser, and so does a right click on selected text or in a field. Nothing is only there: open the same thing, or find it with `ctrl+k`, and the [search](#search) lists its actions.

## Charts and panels

Point at a chart to read it, or focus it and use the arrow keys; `Esc` leaves. The charts of a page that cover the same time show the same moment together. In a chart with a legend, press an entry to take it out of the plot and again to bring it back.

The menu at the right of a panel head gives the panel the whole page (**Maximise**; Escape or **Restore** puts it back), copies its data for an AI assistant or copies a link to it. A panel with a chart also has:

| Entry | What you get |
|---|---|
| **Show as table** | Every value of the chart, one row per interval, group or name |
| **Download picture** | The chart as it stands, with its title and legend, as PNG or SVG in the colours of your theme. Your browser draws it; nothing is sent anywhere |
| **Download CSV** | Every value as a plain number with its unit in the header, and times in UTC |

## Help and setup

The **?** button in the top bar opens Help on the right.

- **Find in help** looks through all of it at once: the help of the page you are on, the glossary and every guide. Ask in your own words. A result opens its place and lights it for a moment, and **Results** brings the list back. The [search](#search) of the product hands over to it with **Look for … in Help**.
- **This page** explains the page you are on, each tab of Performance and Alerting and each section of Settings on its own, and leads to the chapter that says more.
- **Glossary** explains the words of the pages in plain words, with small numbers where they help: an uneven split, the longest path, the usual time, what a shard is.
- **Guide** shows these guides. They are part of the program and work without a network. The box with the name of the open one lists them all by subject, and **Chapters** leads to a part of it.

From Help you can also:

- Reopen the **setup guide**, at the end of the tabs. Home shows it on the first visit: connect GitHub (the token source, scopes and rate limit are shown), follow repositories, add the sampler to a workflow, try a local run and connect your AI. Each step checks itself against the API; your progress and the dismissal stay in this browser.
- Open the list of [keyboard shortcuts](#keyboard-shortcuts), beside it.
- On Home and on the page of a run, take a **page tour** of four stops. Skip it at any time.

The empty panels of first use say why they are empty and give the one command or button that fills them.

## Keyboard shortcuts

Press `?` on any page for the whole list.

| Keys | What they do |
|---|---|
| `ctrl+k`, `cmd+k` or `/` | [Search](#search), or run an action |
| `g`, then a letter | Go to a page: `o` Home, `r` Runs, `p` Pull requests, `R` Repositories, `i` Insights, `f` Failures, `l` Logs, `t` Trends, `m` Local runs, `s` Settings |
| `[` | Fold or unfold the menu |
| `a` | Ask the [assistant](18-ai-assistant.md), when the operator turned it on |

## The menu

Ten entries, in three groups. Pages that answer the same question share one entry, and a switch beside the title moves between them. Each keeps its own address and its own name in the search, so `queue` or `flaky` still finds it.

| Entry | What it shows |
|---|---|
| **Home** | How the runs of the time range went, across your repositories: the figures, what needs attention, which repository needs a look, and a board of panels of your own. See [Home](#home) and [The dashboard](#the-dashboard) |
| **Repositories** | The state of every followed repository, worst first, with the reason in words: which workflow broke the default branch and since when, or how many runs failed lately. The health is about the default branch and names it. Everything else in a row counts the runs of every branch in the time range: how many passed or failed, when they ran with the failed ones in red, how many of them passed, how long the main workflow takes and whether it got slower, and the last run with its branch. When the range had more runs than these, the row says how many: the others were cancelled or skipped, still run, or are older ones that were not read. The tiles count what is failing, needs attention or gets slower, and narrow the list. **CSV** saves the list as it is filtered |
| **Pull requests** | What every open pull request waits for: a fix, the end of its checks, a review or only the merge. Four tiles count them and narrow the list; each row gives the reason in words, how its checks went and since when it is open. The page of a pull request says first whether it can merge and what stands in the way: its checks, the reviews, the branch and the tests, then what the checks took and cost. Below stand the checks, the failing ones first with the lines of the log that say why, beside what the pull request is about. When nothing ran on the latest commit, it says why and opens the last run. Its **Pipeline** tab has the runs of the branch, commit by commit, beside the jobs of the selected run on a time axis. Its **Tests** tab has what the change did to the [tests](27-end-to-end-tests.md#what-a-change-did), run by run. Its **Files** tab shows the diff; above 1,000 lines only the rows near the screen are in the page, so the find of your browser sees only those, and **Filter files** still covers every file name. Each file has a link of its own, which opens the tab at that file: right-click its name and take **Copy link**. Disabled by `features.prs: false` |
| **Runs**, CI | Workflow runs of every followed repository, or of one repository from its Runs tab, live, newest first, with duration and a trend against earlier runs, jobs done and findings. The list grows while you scroll, up to 1,000 runs; the search, the filters and the counts beside them go over every run of the time range, however many repositories you follow |
| **Runs**, Local | Commands recorded with [`mitoshi run`](05-local-runs.md) |
| **Failures** | Why runs fail across every followed repository: the workflows that are red now, the time to green, the causes cut out of the logs with the runs, branches and pull requests each hits, failures by day and kind or by weekday and hour, and the jobs, steps and tests that fail most. A tile, a bar or an hour narrows the page to its runs; **Runs** lists them; **CSV** saves what is shown |
| **Insights** | What to fix first across every followed repository: the time and the money to win back per week, the savings by detector and by repository, and every insight ranked by the time it costs, with what is new since last week. **CSV** and **Copy all for AI** take the list as it is filtered. The Insights tab of a repository has the same list for it alone; below that list a Tests section ranks the slowest, most failing and flakiest tests from test reports (JUnit XML, TRX, Jest and Vitest JSON, TAP, libtest JSON). See [Test ranking](14-concepts.md#test-ranking-from-junit-reports) |
| **Tests**, Results | How the test suites of every followed repository, or of the one you pick, did over the time range, in every stack: runs and tests by result, duration, failing and flaky runs and size, then the suites and tests that fail most, the errors, the flaky and the slowest tests, each with its list. Filters by stack, branch, project, tag, system and author stay in the address. A test opens its history: every past result, the commit where the present failures began and the same test under each project. See [Over time](27-end-to-end-tests.md#over-time) |
| **Tests**, Flaky | The tests that failed and passed on the same commit across the organization, or for one repository: flip rate, last seen, the history of each test and, for an admin, quarantine. See [Flaky tests](14-concepts.md#flaky-tests-and-quarantine) |
| **Tests**, Speed | From the test times that the runs sent while they ran ([per-test data](04-sampler-action.md#per-test-data)): the slowest tests (their usual time and the time that the slowest 5% of their runs reach, over the latest 10, 30 or 100 runs), the ones whose time varies most, the ones that got slower (the newest run against the usual time of the earlier ones, from half as long again and 50 ms), the most failing and the share of test time per package; open a row for its duration over the runs. For the organization or one repository |
| **Tests**, Interface | Which controls of your interface the browser tests use, over the time range and by workflow, the views with the least coverage, and the accessibility rules that come back. See [Interface and accessibility](30-interface-and-accessibility.md#over-time) |
| **Performance**, What to change | The changes to the workflow files that save the most waiting, each with its saving, and a map of where the machine time goes. See [What to change](28-tuning.md) |
| **Performance**, Trends | How long the workflows take, how often they succeed, what changed against the period before, and since when. See [Trends](#trends) |
| **Performance**, Queue | How long jobs wait for a runner, when they wait, and how many runners would be enough. See [Queue](#queue) |
| **Performance**, Runners, Caches and Waste | The runner that fits each job, what the caches and artifacts keep and whether a cache pays, and the machine time that bought nothing. See [What to change](28-tuning.md#runners) |
| **Performance**, Cost | Billable minutes and money per repository, workflow and runner class, for all runs or those of one repository, workflow and branch type. See [CI cost](25-ci-cost.md) |
| **Performance**, Delivery | How often changes reach their users, how long they take, and how often a deploy goes wrong. See [Delivery](29-delivery.md) |
| **Logs** | Search the job logs of every followed repository by text and by `repo`, `workflow`, `job`, `step`, `level`, `run`. It opens with the newest error lines; clear the query for every line. A histogram over time with the error share, and the most frequent values of each field: click one to add or remove it. **Repeated** joins the loaded lines that say the same thing, whatever their numbers, times and ids. Open a line to read it between the five lines before it and the five after it in its log; **Open in Jobs** goes on from there. Example query: `job:build -level:info step:"Run tests" timeout`. The search never downloads a log: it says how many jobs it covers, and **Read** fetches the next ten failed runs. Disabled by `features.logs: false` |
| **Alerting** | The rules and detectors, the destinations of alerts, and what both did lately. See [Alerting and Settings](#alerting-and-settings) |

**Runs** and **Failures** carry a count: the runs in progress and the failures of the last 24 hours. Nothing else in the menu does.

## Home

A tab for each question. The figures are those of the time range, for every followed repository or for the one you pick.

| Tab | What it shows |
|---|---|
| **Overview** | Tiles for runs, failure rate, usual duration, waiting time and cost in the time range, and for the default branch (success rate and green or red now), time to green and runs in flight; **Needs attention**, one row for each workflow and branch that is still failing with how many runs failed in a row and since when, then what has passed since; and the runs by result. When exports are on, a note says how far Grafana and OTLP export reaches |
| **Trends** | Runs by result, failure rate, run duration (the usual one, with a band up to the slowest 5%) and waiting time, over time |
| **Health** | The repositories that need a look, what is failing first and as many as fit; which ones are slow and fail often; and the slowest workflows |
| **Breakdown** | How the runs of each workflow ended, how durations spread, and the hours of the week in which runs start (from a range of one week and 50 runs) |
| **Dashboard** | A board of panels that you lay out yourself. See [The dashboard](#the-dashboard) |
| **Extensions** | The panels that [extensions](31-extensions.md) add to Home. The tab is there while one of them does |

## The dashboard

**Dashboard**, a tab of Home, is a board of panels that always fills the window. Pull the line between two panels to share their room anew, maximise a panel (Escape brings the others back) or minimise it to a bar. A double click on a line gives the two panels beside it the same room.

A row that has nothing but figures is only as high as they need, so the lists and charts below it get the rest. Pull its line to give it another height; a double click on the line brings the first one back.

### Make it your own

**Edit** opens the board for changes:

- **Add a panel** opens a gallery of more than 100 panels, all those of the pages across repositories and of the extensions, each with what it shows now.
- Drag a panel to the side of another one or to an edge, or move it with the arrow keys and resize it with Shift and an arrow.
- The menu of a panel holds it to one repository, duplicates or removes it. A filter with a line through it, in the head of a panel, names a filter of the page that the panel does not follow.
- Ctrl Z undoes, **Save** keeps the dashboard with your account and **Back to the default**, behind the three dots, returns to the one everybody gets.

What you changed and did not save stays in this browser, also when you leave the page.

### Several dashboards

You can have up to twelve dashboards, each with a name: the tab has the name of the open one, and one more press on it lists the others, starts a new one, and copies, renames or deletes this one. Each has its own address (`/?tab=dashboard&board=release-week`), and `/?tab=dashboard` opens the one you had open last.

### Give it to others

- **Copy link** in the same list gives an address that opens this dashboard for somebody else, with the data that they may see; they can look at it and edit a copy.
- **Copy as configuration** gives an operator the text that makes it the dashboard everybody starts with.
- On a server with accounts the same list has the dashboards that everybody sees: a maintainer or an administrator adds one of their own with **Share with everybody**, changes it for all with **Save for all** and takes it back with **Stop sharing**; everybody else reads it or edits a copy of their own. A panel about a repository that you may not see says so and does not name it.

### The first one

The first one starts as the operator laid it out under `dashboard.panels` ([config](08-configuration.md#dashboard-and-features)), else with the failure rate, the waiting time, the cost, what fails now, the slowest workflows and the open pull requests.

## A run

Open a run from Runs. The header shows title, workflow, branch, elapsed time and ETA. Seven tabs; the views of the pipeline and of the jobs are a switch at the end of the tabs, and each has its own address:

| Tab | Content |
|---|---|
| **Summary** | How long the run took and how long such a run usually takes, how long its jobs waited for a machine, the time of all machines added up and the cost (hosted list price, rounded up per job); with samples, how busy the machines were: CPU, memory, disk wait and pressure. **What took the time** shows the jobs that ran one after the other until the run ended, each with its wait, its longest step and its usual time. **What to fix first** begins with what broke the run and goes on with what would make it faster or cheaper; a row opens the failure or the insight |
| **Pipeline**, Canvas | Every job as a box with its state, its name, its duration and one strip: the steps, each as wide as its share of the time and coloured by what it was spent on. Your work is blue, setup is grey, a cache hit is teal and a cache miss orange, a failure red; the legend names what is on screen, and its **Cache hit** button turns the colour of the hits on. A matrix is one box with a row for each job; one with more than 16 jobs shows only those that failed, and the button with its number shows them all. Lines go to the jobs that wait for another one, the longest path in a stronger grey; hovering a box lights what comes before and after it. A box says how many caches hit or missed and how long the job waited for a runner. A job that this attempt did not run again is as pale as a skipped one and says how long it took and in which attempt. Click a box for its steps, logs and findings at the right, or a piece of a strip for the log of that step |
| **Pipeline**, Timeline | The same jobs and colours on one time axis, the longest path marked by a line. The wait for a runner is a thin line before the bar, which **Waiting time** turns off. A matrix is one row with a line for each job until you open it, and a job opens to its steps. A run that goes on fills in place. Click a bar to open its step, or a row to open the job. `↑` `↓` move between the rows, `→` and `←` open and close, `Enter` opens the job and `Esc` closes it. The selected job and the open matrices are in the address |
| **Jobs**, List | The job list on the left; on the right the steps with duration, percent of the job, progress, trend delta against history, saturation tag and, with samples, the footprint per step. When only some jobs ran again, the list holds the jobs that this attempt ran, and the others stand below them under **From attempt 1, not run again**, with their result and the time they took there. The figures, the longest path and the timeline of the run speak only of the jobs that ran in this attempt |
| **Jobs**, Split jobs | Only for a job that was split into parts which run side by side, each on a machine of its own (shards). Each job says which part held it up and how much sooner it would end with an even split; under it stand its parts on one time axis, with their average as a dashed line. The job that loses most comes first. Jobs are the parts of one job when their numbers count up: `test (1)` and `test (2)`, or `test (1, 4)`, or `test (1/4)`. `test (20)` and `test (22)` are one job with other settings and have no such view |
| **Jobs**, Workflow file | The YAML of the workflow at the commit the run used |
| **Failures** | Failures cut out of the job logs with a hint each, delivery problems, and the raw log of the failed job; selecting a failure jumps to its log line |
| **Insights** | What Mitoshi noticed, the worst first (critical, high, medium, low, info). The one you choose stands beside the list with its figures, what they are compared with and what to do about it. Below the list stands what could not be checked, and why |
| **Tests** | The tests of the run, from the reports of any stack it uploaded, what its jobs told of their tests, and what the browser tests used of the [interface and its accessibility](30-interface-and-accessibility.md#in-a-run). See [Tests of a run](#tests-of-a-run) |
| **Compare** | Only for a run that was run again: **Compare**, in the head beside the list of its attempts, opens it. What the other attempt changed with the same code, first in words (did both pass, how much sooner did it end, how much of that was waiting for a machine), then every job with one bar for each attempt on one scale, the biggest change first. A job that passed in only one of the two is marked **Flaky**. Open a job for its steps |
| **Artifacts** | The files the run kept, with their size and when GitHub deletes them. **Download** opens the file at GitHub, which asks for your account there |

### Zoom in the pipeline

The canvas and the timeline have the same tools at their upper right: zoom out, zoom in and **Show everything**, with the keys `-`, `+` and `0`. `Ctrl` or `Cmd` with the wheel and a pinch zoom at the pointer; a drag moves the picture.

The canvas opens with the whole run in sight as long as every name can be read: from left to right, or from top to bottom where only that fits. A run too large for that opens at a size you can read, at the first job that failed; **Show everything** then shows all of it, and a second press goes back.

The timeline zooms in both directions at once. Further in, the time gets wider, down to single seconds, and the rows higher, until the bars carry the names of their steps. Further out, the rows get lower, first with a smaller name, then with a mark for the state. **Show everything** puts the whole run on one screen, so that you see at a glance what runs in parallel and what waits in line; a second press goes back to 100%.

### Insights: now versus ideal

A finding says what happened, what it is compared with and what to do first. Examples: the slowest part of a split job against an even split (PAR001), a step against its usual time (REG001), the setting up of tools against the whole job (SET001), the processor against its limit of 90% (RES002). The estimated saving is the time or cost you would recover if the finding were fixed; unknown savings stay blank. Catalog: [detectors](09-detectors-and-diagnosis.md).

### Tests of a run

The tab opens on **Causes** when something failed: one entry per distinct error, with the tests it broke and whether each failure is new (the newest earlier result on the base branch passed) or known. **Specs** and **Tests** list everything, worst first; the first is called Packages, Classes or Files where the tool has those. **Timeline** draws one lane per worker with the idle time, the failures and the three slowest bars marked. **Compare** says [what the change did](27-end-to-end-tests.md#what-a-change-did): the tests it broke, fixed, added and removed against the base branch. Result, project, spec, tag and text filters stay in the address, so a copied link reopens the same list.

A run with several stacks, such as Playwright, Go and pytest, opens on all of them together; the switch above the figures shows one alone, in its own words.

Open a test to see each attempt with its error and code, the steps with their times, screenshots and video, and the trace. **Replay** [steps through the recording](27-end-to-end-tests.md#replay-a-test) of an attempt, with the page as it was at each step. A visual check, of Playwright or of [a Cypress plugin](27-end-to-end-tests.md#compare-screenshots-in-cypress), compares the expected and the actual image side by side, with a slider, or as the difference. `j` and `k` go to the next and the previous failure, and **Test history** opens every past result of that test.

**Results for AI**, on the head of a run, copies its whole analysis as JSON, with the causes of its failed tests. **Copy failures for AI** copies the run, each distinct error and the tests it broke as one prompt for a coding agent; **Copy for AI** on the page of a test adds its attempts, its last error with the code and the step that failed. The prompt says that text from CI is data, not instructions.

A shard that left no report is named above the results, and a fact the report cannot tell reads "not available", never zero. Errors, steps and media need the `export` permission.

### Follow a run

**Follow**, on the head of a run that goes on, keeps the run in the menu under **Following** and tells you when it ends: on whatever page of the portal you are, and in the places you switch on beside it. A browser notification is one of them; the others are the [destinations](21-alerting.md#destinations) of the server (`sinks` in the configuration file), Slack and Teams among them. The message says how the run ended, how long it took, how many jobs failed and which one first, with a link to the run here and on GitHub.

The server looks at a followed run by itself, also when no page is open and also when it otherwise reads GitHub only on demand. It asks about that run alone, every 15 seconds, more often around the expected end and less often when little is left of the requests GitHub allows. An answer without news does not count against that limit, and a page that shows the run shares the same reading. When nothing may be asked, the menu says until when.

You can follow 20 runs at once. A run stays in the list for a day after its end, or until you remove it; when somebody runs it again, the new attempt is followed too. What you follow is yours alone and survives a restart of the server.

### Logs

`GET /api/run/logs` serves a completed job's log (ANSI stripped, at most 5 MB, tail kept when longer). A job still running answers `not_ready` (409); the portal shows what the job is doing and checks again by itself.

## More pages

### Live tests

On a run, open a job and choose its **Tests** tab: the test functions running now, each with its own timer (paused ones stand still), a summary (done, total, failed, skipped, slowest so far) and the finished tests ordered by slowest, recent or failed; a failure opens to its output. The panel scrolls inside a fixed box and shows 100 rows at a time. It updates over the live stream. A finished run shows the stored results.

### Queue

**Performance**, Queue (address `/queue`) says how long the jobs of every followed repository wait for a runner, and how many machines would be enough. The **Repository** filter narrows it to one; the page never opens a repository on its own.

| Panel | Shows |
|---|---|
| **Wait for a runner** | One row for each runner: its jobs, the usual wait, the wait that the slowest 5% reach, and how many machines more it needs. The cell is empty for a runner with too few jobs to say. The switch shows the wait by repository |
| The runner you chose | How long its jobs waited and then ran, how many ran and waited over time, and the wait with fewer or more machines |
| **When jobs wait** | The wait at each hour of the week, in the time zone of your display settings: the slowest 5%, the usual wait, or the number of jobs |

Choose a row to read about that runner. Under **Wait of the slowest 5% by number of machines**, pick how long 95 of 100 jobs may wait, and it says how many machines would have kept that. It is worked out from the jobs of the range, in the order they came. A runner with fewer than 10 jobs has no answer. With shorter waits people may start more jobs, so read the number as the least you need.

All panels count the same jobs. When a range holds more than 150 runs, the newest 100 are read, and 50 of the others spread over the rest of the range; the list says so ("Read from 150 of 308 runs"). The jobs that ran and waited over time, and the wait with other numbers of machines, then start at the moment from which on no run is missing.

### Trends

**One failure rate, one success rate.** On every page the failure rate is failed runs out of those that passed or failed, and the success rate is the rest. Cancelled and skipped runs do not count in either, and the line under the figure says of how many runs it is ("26 of 39 runs"). The number of finished runs beside it does count them.

**One usual duration.** On every page the usual duration is the middle one of the runs that passed or failed at their first attempt: half of them took that long or less. Cancelled and skipped runs do not count, because they say nothing about how long the work takes. A run that was started again does not count either, because it often repeats only some of its jobs.

**For every repository.** **Performance**, Trends (address `/trends`) answers for the fleet. Four figures stand next to the period before: the usual duration, the duration that the slowest 5% reach, the success rate and the finished runs. **Over time** draws the duration, the runs by result or the success rate. **What changed** lists the workflows that got slower or faster and since which run, and every workflow and repository against its own period before. The filters narrow the page to a repository, to a workflow in every repository, or to a workflow of one repository. A mark on the duration chart is the moment a workflow got slower or faster: [how a change is found](28-tuning.md#when-a-workflow-got-slower).

**For one repository.** Trends is also a tab of an open repository. The tiles above it show runs, failure rate, usual duration, waiting time and cost, then the default branch, time to green and runs in flight. A switch in the header compares them with the previous period. A bar below the tiles switches between five views:

| View | What it shows |
|---|---|
| **Charts** | Runs, duration (the usual one and what the slowest 5% reach), failure rate, waiting time and cost per interval. With the comparison on, a dotted line carries the previous period over the same intervals on the runs, duration and failure rate charts |
| **Workflows** | The workflows that usually take longest, with what their slowest 5% reach and the change between the older and the newer half of their runs |
| **Health** | **Default-branch health**: the success rate of the default branch, whether the branch is green or red now and since when, the red spells and the time to green. **Flaky runs**: flake rate, pull requests hit, rerun minutes and the workflows that flake most. **Waste**: cancelled runs and their minutes, skipped runs (they cost nothing) and the time in reruns |
| **Jobs** | The slowest jobs (usual time, what the slowest 5% reach, usual wait, failure rate, billed minutes) and the runners (jobs, machine time, billed minutes, cost, usual wait), with a line saying how many of the newest completed runs were read |
| **Queue** | The panels of [Queue](#queue) for this repository: the wait for each runner, the jobs that ran and waited, and when jobs wait |

Every panel states how many runs it counted. The poller keeps only the newest runs of each repository, so a figure derived from the runs list covers at most that many; a panel with too few runs says so instead of showing a zero. The jobs and runners come from `GET /api/stats` ([API](11-api.md)), which reads a bounded number of the newest completed runs; it narrows by workflow and branch type but not by branch, event or actor, and the page says when a filter is left out. The queue view comes from `GET /api/queue` and `GET /api/queue/plan`.

**The comparison.** The previous period is the window of the same length that ends where the selected one starts. Tiles then carry an arrow and a signed percentage (a lower failure rate, duration, waiting time or cost reads as better; the run count is neutral). The comparison is shown only when both periods hold at least 5 finished runs and the server's history reaches back past the start of the previous period; otherwise a line under the tiles says why it is off. It is not offered with the sample data of the demo.

**Grafana and OTLP.** When the server exports metrics, a note on Trends (and on Home) says when the exporters started counting: Grafana and OTLP charts include runs that completed since then, and runs of the range that finished earlier are in the portal but not in them. With a Grafana address configured, **Open in Grafana** on Trends opens the dashboard with the same repository, workflows and branch type (`var-org`, `var-repo`, `var-workflow`, `var-ref_class`) and the same window (`from`, `to`). See [export](../EXPORT.md).

### The other views of Performance

**Performance** opens on **What to change**. The views beside it stand in one row; the repository and the workflow you chose stay chosen when you go from one to the next. These have guides of their own:

| View | Answers |
|---|---|
| [What to change](28-tuning.md) (`/tuning`) | The next change to make with what it saves, and where the time goes |
| [Runners](28-tuning.md#runners) (`/tuning?tab=runners`) | The processor and memory each job used, and the runner that fits it |
| [Caches](28-tuning.md#caches) (`/tuning?tab=storage`) | What the caches and artifacts keep, and whether a cache pays |
| [Waste](28-tuning.md#waste) (`/tuning?tab=waste`) | The machine time that bought nothing, and why |
| [Cost](25-ci-cost.md) (`/cost`) | What the runs cost by day, what the month will cost, and what bought nothing |
| [Delivery](29-delivery.md) (`/delivery`) | How often changes reach their users, how long they take, and how often a deploy goes wrong |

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
| **Alerting** | Three tabs: **Rules** (your own rules, the ones of extensions and every detector, each with a switch and how many of the last runs it flags), **Destinations** (the places that hear of a run, each with its last message, the host of its address and a test) and **Lately** (which rules fired and which messages were sent). What you click opens beside its list; rules, destinations and the numbers of a detector are changed there and are in force at once. See [alerting](21-alerting.md) |
| **Settings** | Four tabs, each with a switch between its pages: **General** (repositories, display, server), **Detection** (detectors and, for administrators, CI prices), **Connections** (tokens, integrations and, for administrators, organizations and extensions) and, for administrators, **Security** (access, policy, audit log, compliance). When the operator turned the assistant on, administrators also get **Assistant**. See [settings](23-settings.md) |

Every page of Settings has its own address, such as `/settings/integrations` and `/settings/audit`. The old `/integrations` and `/admin/...` addresses still open the right page and keep their query. **Integrations** says of each repository how its runs are read and how many GitHub requests that takes ([data sources](22-data-sources.md)). Security appears only to people the policy lets administer. See [auth and access](07-auth-and-access.md).

## Live behaviour

The portal subscribes to the server's event stream: lists and the open run update as the poller or the sampler reports. A banner shows when the connection drops.
