# Delivery

**Delivery** (`/delivery`, a view of **Performance**) answers four questions: how often you deploy, how long a change takes to reach its users, how often a deploy goes wrong, and how long it takes to recover. It covers every followed repository until you choose one, and it follows the time range of the top bar.

Every figure opens the list it was counted from, and the page says what it counts as a deploy. A figure without a source reads "n/a", never 0.

| Figure | How it is counted |
|---|---|
| **Deploys** | The deploys that ended well, as a pace: a day, a week or a month. One that was rolled back or reverted later was still a deploy |
| **Lead time for changes** | From the first commit of a pull request to the end of the first good deploy that carried it. The usual one |
| **Change failure rate** | The deploys that failed, out of all that ended |
| **Time to restore** | From the end of a failed deploy to the end of the next good one. The usual one; "not yet" while no good one followed |

## What counts as a deploy

A deploy is one of three things:

| Definition | A deploy is |
|---|---|
| A GitHub environment | A deployment to that environment that ended |
| A workflow | A run of that workflow that succeeded or failed. Runs for a pull request are left out |
| A branch | A push to that branch: its runs together, failed when one of them failed |

A repository with GitHub deployments needs nothing from you: the page takes the environment used most, one that looks like production before the others. A repository without them has no figures until somebody says what a deploy is there. Choose the repository, then choose from the list: workflows with a name such as "deploy", "release" or "publish" come first.

Your choice is kept in your browser and is part of the address, so a copied link shows the same figures to somebody else. To make it the definition of everybody, copy the YAML of the page into the [configuration](../CONFIG.md#delivery), which the server follows without a restart:

```yaml
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
  acme/docs: "branch:main"
```

The order is: the address, then your own choice, then the configuration, then the environment used most.

## What counts as failed

| Result | Meaning |
|---|---|
| **Succeeded** | It ended well and nothing it carried was undone |
| **Failed** | The deploy itself ended with an error |
| **Rolled back** | It ended well, and then an older commit was deployed again |
| **Reverted** | It ended well, and then a pull request it carried was reverted: a merged pull request with the title GitHub writes, `Revert "…"` |

A problem that was fixed with a new commit, without a revert, leaves no trace on GitHub and is not counted. Read the rate as "at least".

## What a change is

A change is a pull request that was merged into the default branch. The clock starts at its first commit, or when it was opened if that was earlier. It stops at the end of the first good deploy of that commit, or of any later one. A commit pushed without a pull request has no lead time, and a change that waits for its deploy is not listed yet.

## The panels

- **Deploys by day** shows good and failed deploys. A range above 45 days is shown by week.
- **Lead time by day** is the usual one of the changes deployed each day, the one in the middle. A day without one has no bar.
- **Counted from** is the list behind the figures. **Repositories** puts them side by side and says what a deploy is for each of them; choose another definition there. **Deploys**, **Changes** and **Failures** are the newest 200 of each, and a row opens the run or the pull request.
- **What counts as a deploy** stands in their place while nothing is measured: choose the workflow, the environment or the branch that ships each repository. Your browser keeps the choice; **Only you see this** has the lines of the configuration that make it the choice of everybody.

The small text under a figure compares with the period of the same length before, when that period was read whole.

## What is read from GitHub

The deployments with their states, the merged pull requests of the range and of the period before, and the list of runs. They are read when you open the page and kept for 10 minutes, through the request budget of the server. The page answers after two seconds with what it has and fills in by itself.

The token needs read access to deployments and pull requests. When it may not read the deployments of a repository, the page says so, and a workflow or a branch can still be named.

## CSV, API and agents

**CSV** downloads the figures of every repository, or the deploys or the changes of the one you chose; it needs the `export` action. `GET /api/delivery` gives the same answer, with `deploy=kind:NAME` for the definition: see [CONTRACT.md](../CONTRACT.md#http-api). Agents read it with `get_delivery`: see [Agents](15-agents.md).

Titles, branches and names are text of your repositories and are shown as such.
