# Which repositories appear

This page is about `mitoshi serve` on your own machine: which repositories it shows, when it asks GitHub, how much of your GitHub limit it uses and what it keeps. A [team server](06-team-server.md#repository-discovery) finds the repositories of each person who signs in.

## Choose the repositories

You see every repository that your token can see: your own, those you work on with others and those of your organizations. Archived and disabled ones are left out. Mitoshi takes the 100 with the newest push. A repository you lose access to leaves the list within about five minutes.

| You want | Start `serve` with |
|---|---|
| A few repositories and no other | `--discover=false --repo owner/name`, with `--repo` as often as you need it |
| The repositories of one organization | `--org acme`, as often as you need it |
| More of them, up to 200 | `--max-repos 200`. When the limit leaves some out, the log says so |
| One more, whatever the list says | `--repo owner/name`. It does not count for the limit and is never left out |

You can also choose in the browser, while it runs:

- **Settings, General, Repositories**: type `owner/name` and press Follow. A server that follows nothing yet shows the same form in place of its pages.
- **Settings, Connections, Organizations**: choose **Only some** and tick the organizations to show. The others leave the pages at once and are no longer read. When your token sees several and you have not chosen yet, Home points you there once.

What you follow by name, with `--repo` or in Settings, always stays. `--org` wins over the choice in the browser, and the page then says so.

A repository without GitHub Actions is in the list too and shows no runs, because GitHub does not say there whether Actions is on. When GitHub refuses a repository, for example because its name is mistyped, the top of the page names it and gives the reason.

## When GitHub is asked

Mitoshi asks GitHub about the page you look at. Nothing is read in the background, except a run that you follow.

- **A page you had open before** is there at once, also after a restart, because it is kept on your machine. Then Mitoshi asks GitHub if something changed. No change costs nothing (GitHub answers `304`, which does not count for your limit), and only what changed is read and put in its place.
- **A page you open for the first time** waits for GitHub. The bar at the top counts along, for example "Reading 3 of 12": first the runs, then the jobs behind the waits and the costs.
- **A run that is still going** is read again every 15 seconds while you have it on screen. To close the page and still be told how the run ended, [follow it](03-the-portal.md#follow-a-run).
- **What has ended** is never read again, because it cannot change: the jobs, the steps and the logs of a finished attempt.

The refresh button in the bar at the top asks GitHub about what is on screen. Press it twice within a few seconds and the second answer comes from your machine. Beside it you can choose to refresh every so often; that is off at the start. The bar also says how old the data is, for example "Synced 12m ago". The list of your repositories is read at the start and when you refresh it.

### Read in the background instead

With `--sync=background`, or `polling.sync: background` in the configuration file, Mitoshi reads all your repositories again and again, also when nobody looks.

A budget keeps that in bounds: the repositories it found may cost at most `--api-budget` requests an hour, 3000 at the start. The more repositories, the longer each one waits for its turn. For 100 repositories that is:

| The repository | Is read again after |
|---|---|
| has a run that is going | about 12 seconds |
| has none | about 2 minutes |

For `n` repositories the wait is `n x 3600 / budget` seconds, a tenth of it while a run goes, and never shorter than `--fast` and `--slow`. What you named with `--repo` keeps those two times and does not count for the budget. A repository whose events GitHub sends to Mitoshi by itself (a webhook) hardly needs to be read at all: see [data sources](22-data-sources.md).

## How much of your GitHub limit it uses

GitHub lets every person ask a certain number of times an hour. Mitoshi uses at most 20% of that and leaves the rest to your other tools. To change the share, start with `--github-budget 30` or set `github.budget_percent` in the configuration file.

Only what Mitoshi itself asked counts. When its share runs low, it reads less often in the background, then stops until the hour is over, and shows the runs it has. A page you open is always read: only the limit of GitHub itself can stop that.

### Give it a limit of its own

```sh
mitoshi app create
```

This makes a GitHub App for you that may only read, and an App has a limit of its own. You run it once: GitHub opens, you approve, and the key is kept on this machine (mode 0600, never printed). Then install the App in your organizations. What it does not cover is still read with your own token. More in [Deploying mitoshi](../DEPLOY.md#own-github-app-for-a-local-serve).

## What is kept

What Mitoshi read stays in a folder on your machine: `~/.local/state/mitoshi/store`, or `$XDG_STATE_HOME/mitoshi/store` when you set that variable. To use another folder, or to keep nothing:

```sh
./mitoshi serve --store file:$HOME/.local/share/mitoshi
./mitoshi serve --store memory
```

With `memory` everything is gone when Mitoshi stops. Only one Mitoshi at a time can use a folder.

Beside the history, up to 256 MB of the answers of GitHub are kept. What nobody used for the longest time goes first, and is asked for again when you open its page.
