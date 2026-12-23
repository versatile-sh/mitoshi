# What to change

**What to change** (`/tuning`) is the first view of **Performance**. It answers two questions about a pipeline: what to change first, and where its time goes. It covers every followed repository until you choose one, and it follows the time range of the top bar. It reads and calculates; it never edits a workflow. Every suggestion ends in YAML for you to paste. The views beside it go into one part of the answer:

| View | Use it to |
|---|---|
| **What to change** | See the changes worth making with what each one saves, and where the machine time goes |
| **What if**, opened from a change or with **Try a change of your own** | Change a workflow on paper and compare the new duration, longest path and cost with those of today |
| **Runners** | Compare the CPU and memory a job used with the runner it has |
| **Caches** | See what each repository keeps on GitHub, what nobody reads, and whether a cache pays |
| **Waste** | List the machine time that bought nothing |

The repository, the workflow, the view and the changes you try are part of the address, so a copied link shows the same page. The repository and the workflow are the filters of every page, so they stay chosen when you go to another one.

## Where the time goes

The map draws the machine time of the range: a box per workflow, split by kind of step. Select a workflow to see its jobs and their steps. The colour is the kind of step, the same everywhere: tests, builds, installs, lint and checks, checkout, tool setup, cache, uploads and other steps. The kind is read from the words of the name of a step; a large step whose name says none stands under its own name, in grey. **Table** shows the same numbers as rows.

Machine time is the time of all runners added up. A job of ten minutes on four machines is forty minutes here and ten minutes of waiting. To shorten the wait, look at the longest path in **What if**; to spend less, look at this map.

GitHub lists every run of the range, but the jobs of a run need one request each, so they are read for a sample: the newest 20 runs of each workflow, 150 in all. Each workflow is then scaled to the number of its runs. The line under the map says how many were read.

## The changes

Each row is one change to one workflow, with what it saves on a run and in 30 days at the pace of the range. The changes that take most waiting away in 30 days come first, then those that save most money. Open a row for the YAML, what to check before you change it, how the number was made, and **Try it in What if**.

| Change | Offered when | Confidence |
|---|---|---|
| Run the tests on another number of machines | The job is on the longest path and its longest step runs tests | Medium with 5 runs and a worked-out run within 5% of the usual one, else low |
| Start a job without waiting for another | Both are on the longest path and no step of either hands over files | Low: only the workflow file can say whether the job needs the other |
| Make the cache hit every time | The installs of a job are much faster in the fastest quarter of its runs | Low |
| Move the longest step to a job of its own | One step is more than half of the work of a job on the longest path | Low |
| Run two short jobs as one | Two jobs under a minute each are billed a minute each | Medium with 5 runs and a worked-out run within 5% of the usual one, else low |
| Use a smaller runner | The samples show that a smaller one is enough | High with 3 sampled runs, else medium |
| Use a larger runner | The CPU was full for half of the time | Low: the time shown is the best case |
| Cancel runs that a newer commit overtook | They happened in the range | High when 3 runs or more were overtaken, else low |
| Skip the workflow for documentation | Pull requests that changed only documentation ran it whole | Medium with 3 such runs or more, else low |
| Do a repeated step once | The same build or install step ran in many jobs of one run ([PAR005](09-detectors-and-diagnosis.md)) | Medium when it was found in 3 runs or more, else low |

A change to a job is listed when it saves at least 10 seconds and 5% of the run, or 5% of its cost; the last three rows are listed when they take at least 1% of the machine time of the workflow. Every change is measured alone against today: two of them together can save less than their sum, so the page shows no total. Try them together in **What if**.

## What if

Open it from a change, or with **Try a change of your own**, which lists the workflows with the most waiting first. From its jobs, what each one waits for and the usual time of each step, Mitoshi works out a run and draws it as a timeline, with the longest path in its own colour. Then switch an idea on, or choose a job and change it:

- the number of machines of a job that runs tests;
- the runner it uses;
- a cache that always hits;
- a dependency it no longer waits for;
- a step taken out, or moved to a job of its own.

The four figures show the new duration, cost, machine time and machines at once beside those of today. **What this assumes** lists what the forecast takes for granted, such as the tests being spread as unevenly as they are today.

**How exact this is.** The way a run is worked out is checked against history before the page says anything. Each measured run is worked out from its jobs, and the result is compared with the duration that run had; the planned run is compared with the usual one. The page shows the larger of the two differences. Above 10% the workflow cannot be tried, and the page says so.

A workflow can be tried when at least 3 runs of the range passed at the first attempt with the same jobs; the newest 40 are used. The dependencies come from the workflow file. When the file cannot be read they are worked out from the times of the runs, and the page marks them.

**What if** reads more runs of its one workflow than the list of changes can afford for all of them. The same change can therefore differ by a few seconds between the two.

## Runners

A size needs measurements: add the [sampler](04-sampler-action.md) to a job and run it once. Without samples the page says so and judges nothing.

| Column | Meaning |
|---|---|
| **Runner** | The runner of the job and, after an arrow, the one that fits it better |
| **CPU** | How busy the processor was, in all but the busiest 5% of the time |
| **Memory** | The most in use at any moment |
| **Fit** | Whether the runner has the right size, too little memory, a full CPU, or more than the job needs |
| **Time** and **After** | What one machine usually takes today, and what it would take on the runner after the arrow |
| **30 days** | What the move does to the bill, at the pace of the range. **After** and **30 days** stay empty for a job whose runner is right |

A runner fits when it has a quarter more memory than the job ever used and makes it at most a tenth slower. The rules:

- **Memory first.** A job that used 90% of the memory is told to move up, whatever it costs.
- **Smaller** only when it is at least 10% cheaper. Moments that used more cores than the smaller runner has take longer in proportion.
- **Larger** only when the CPU was full for half of the time. The time shown is the best case, because the work may not use every core.

At least 10 samples are needed. The newest 3 runs that passed are used, for the 12 workflows that run most. Sizes and labels are those of the GitHub documentation on the date the page shows. A self-hosted runner has no size list, so only what the job needs is shown.

## Caches

The first table shows how much each repository keeps in caches. GitHub gives a repository 10 GB unless the owner raised it, removes the caches used longest ago when it is full, and removes any cache unused for 7 days.

Choose a repository for the rest:

| Panel | Shows |
|---|---|
| **What is kept**, Caches | The caches grouped by the part of the key that does not change, and those never restored: older than a day and not used after they were saved |
| **What is kept**, Artifacts | What each artifact takes, how long it is kept, and the size it settles at if the pace stays |
| **What to change** | A shorter retention, or caches saved on the default branch only |
| **Does the cache pay** | The time to restore and save against the time that installs take less with a hit. A job is judged only when its runs show both a hit and a miss |

**Did a run hit its cache?** The log of each job says it: `GET /api/run/cache` gives, for each step, a hit with the key asked for, a partial hit from a restore key, a miss or a save, with the size and the time. A local `mitoshi serve` reads the logs of a finished run once, in one request, and keeps what they said: an older run still shows it when GitHub has deleted its logs.

A cache that a pull request saves can be read by that pull request alone. Many of them push out the caches everybody uses.

These figures are read from GitHub when you open the view, and kept for 10 minutes. The token needs read access to the Actions of the repository (`actions: read`); when it has none, the page says which repositories it could not read.

## Waste

| Why | What is counted |
|---|---|
| **Overtaken by a newer commit** | The time a run kept going after a newer commit of the same branch started its own. The default branch is left out |
| **Run again** | The jobs that a later attempt of a run did again |
| **Documentation only** | Whole runs for pull requests that changed nothing but documentation |
| **Repeated in many jobs** | The same step in several jobs of a run: every copy but one |
| **Getting ready** | Checkout, tool setup, caches and installs, when they take at least a quarter of the machine time |

The kinds overlap: a repeated install is also time spent getting ready. The page gives no total.

## When a workflow got slower

The fleet view of [Trends](03-the-portal.md#trends) marks the moment a workflow changed speed, with the first run after it. The method is fixed and gives the same answer for the same runs:

1. It compares only what can be compared: runs that passed at the first attempt, of one workflow, one event and one kind of branch, the newest 120 of them.
2. It tries every point between two runs with at least 5 on each side, and keeps the one that separates them best by rank. A single slow run cannot move a rank test.
3. It asks for more proof the more it searched: the test is corrected for every point, every workflow, and for runs that resemble the ones before them.
4. It asks for a step that matters: at least 15% and 20 seconds, the limits of [REG001](09-detectors-and-diagnosis.md), with 85% of the pairs of a run before and a run after in the same order. A step that came and went within a day is left out.

In 4000 simulated histories of each kind without any change it reported at most 3 when the runs were independent, 35 when each run resembled the one before, and 94 when it strongly did. A step of 30% in one of 20 workflows was found after six runs in 186 of 200 fleets, and after eight or more in at least 198. A slow drift has no moment to mark; read the line of the usual duration for that.

## What is read from GitHub

| What | How much | Kept for |
|---|---|---|
| The list of runs | Every run of the range, up to 1000 per question, for up to 100 repositories | 5 minutes |
| Jobs of a run | 20 runs per workflow, 150 in all; up to 40 of one workflow for What if | As every run |
| Workflow files | One for each of the 24 workflows with most runs | 30 minutes |
| Samples | 3 runs of each of the 12 busiest workflows | 30 minutes |
| Pull requests and deployments | Those of the range | 10 minutes |
| Caches and artifacts | On demand | 10 minutes |
| Job logs, for the caches of one run | On demand: one for each finished job with a step that can hold a cache | A day, and then from the store of the server |

Every read goes through the request budget of the server. A page answers with what it has after two seconds, says how much is still being read, and fills in by itself.

## CSV, API and agents

**CSV** downloads the changes, the runner sizes, the caches, the artifacts or the waste; it needs the `export` action. The addresses are in [CONTRACT.md](../CONTRACT.md#http-api): `GET /api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners` and `/api/tuning/storage`. Agents read the same answers with `get_tuning`: see [Agents](15-agents.md).

Mitoshi applies nothing. Names of jobs, steps and keys are text of your repositories and are shown as such.
