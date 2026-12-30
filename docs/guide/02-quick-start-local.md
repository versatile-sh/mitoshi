# Quick start (local)

Mitoshi is an open source dashboard for GitHub Actions. It shows why a pipeline is slow and why it failed.

Goal: see your repository's runs on `127.0.0.1:7788` in a few minutes.

Three steps: install it, sign in to GitHub, start it.

## 1. Install it

```sh
curl -fsSL https://mitoshi.versatile.sh/install | sh
```

There is no published release yet, so the installer gets the newest code and builds it on your machine. That takes a few minutes and needs [Go 1.21](https://go.dev/dl) or later and [Node 22.18](https://nodejs.org) or later. When something is missing, it names it before it begins. It is for Linux and macOS and needs no sudo. You get one file, `~/.local/bin/mitoshi`.

To build it by hand instead, also on Windows, with Go 1.27 and pnpm:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go build ./cmd/mitoshi
```

The `pnpm build` step generates the dashboard that `mitoshi serve` embeds. Without it the binary still runs `analyze`, `run`, `tui` and `mcp`, and `serve` answers its API, with one page that repeats these steps in place of the dashboard.

## 2. Give it a token

The token is read from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`, in that order. It stays inside the process and never reaches the browser.

```sh
gh auth login          # once, if you use the GitHub CLI
export GH_TOKEN=...    # or any of the variables above
```

A fine-grained or classic token that can read Actions and pull requests of the repository is enough.

To stop sharing the quota of your personal token, run `mitoshi app create` once: it opens GitHub, you approve a read-only App, and the key is stored on this machine with mode 0600 and never printed. Install the App on your organizations; `serve` then uses its own installation token for them and your `gh` token for the rest. The details are in [Deploying mitoshi](../DEPLOY.md#own-github-app-for-a-local-serve).

## 3. Serve

```sh
mitoshi serve --open
```

It opens the browser and says what it does:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

The server listens on this machine only. For a few repositories, name them: `mitoshi serve --open --discover=false --repo owner/name --repo owner/other`.

### Which repositories show up

With a GitHub token, `serve` follows every repository the token can see (owned, collaborator or organization member), besides the ones you pin with `--repo`. Archived and disabled repositories are skipped. A repository you lose access to leaves the list within about five minutes.

| Flag | Effect |
|---|---|
| `--discover=false` | Follow only `--repo` (and local runs) |
| `--org acme` | Discover only repositories owned by `acme`; repeatable. Fixes the organization scope: Settings, Organizations then shows it read-only |
| `--max-repos 100` | Cap on discovered repositories, most recently pushed first. `--repo` pins are never counted or dropped. A warning in the log says when the cap cuts the list |
| `--api-budget 3000` | REST requests per hour the discovered repositories may use |

Discovery lists `GET /user/repos?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100` (paged; the answer is cached for 5 minutes and re-checked every minute). GitHub does not say in that list whether Actions is enabled, so a repository without Actions simply shows no runs.

To pick the organizations from the app instead, open Settings, Organizations: it lists every owner your token sees with its repository count, and you tick the ones to show (or choose "Show all"). The choice is saved in the state directory (`org-scope.json`), applies at once to the sidebar, the fleet pages and the poller, and the unselected organizations stop being polled. Precedence: `--org` (or `discover.orgs` in a team config) wins and the section is read-only with that reason; otherwise the saved choice; otherwise every owner. With more than one owner and no choice yet, Home shows a one-time prompt that links to the section. Repositories you follow by hand with `--repo` or the Followed repositories list are never hidden by the scope.

**A local `serve` reads GitHub only when you ask.** It does not poll in the background. It reads GitHub when you open a view whose data is not stored yet, when you press the refresh button in the top bar, and when you pick an auto-refresh interval (it starts off). Everything else is served from the store, and the top bar says how old it is ("Synced 12m ago"). A refresh syncs only the repositories you are looking at, once, with the same ETag cache, so an unchanged repository costs a free `304`; pressing it again within a few seconds answers from the store. A run that is still running does not update by itself: the run page says "Running, refresh to update" until you refresh or pick an interval. Repository discovery (`--discover`) runs once at start and again when you refresh the repository list. To get the old timer-driven behaviour, start with `--sync=background` (or set `polling.sync: background` in the config file); the team server is unaffected and keeps webhooks plus a reconcile poll.

With `--sync=background`, polling cost stays bounded: Each discovered repository has its own poller with the usual fast (runs in progress) and slow (idle) intervals, ETag requests and webhook promotion to active. The budget stretches the intervals so that `n` discovered repositories poll at most `--api-budget` requests an hour: idle repositories wait `n x 3600 / budget` seconds (about 2 minutes for 100 repositories at 3000 an hour), running ones a tenth of that (about 12 seconds), never faster than `--fast` and `--slow`. Pinned repositories keep your own intervals and are not part of the budget. The team server has the same discovery, per signed-in person; see [the team server guide](06-team-server.md#repository-discovery).

Your GitHub quota stays yours: Mitoshi's own reads (and, with `--sync=background`, its polling) spend at most 20% of the token's hourly limit (`--github-budget`, or `github.budget_percent` in the config file), counting only the requests Mitoshi sent, not what your other tools used. It slows background polling as that share runs out and pauses it until the window resets, serving the stored runs meanwhile; pages you open always load live, and only GitHub's own limit stops them.

To open one run directly:

```sh
mitoshi watch https://github.com/owner/name/actions/runs/123
```

**The first opening fills in by itself.** The page says which repositories it is reading ("Reading 3 of 12" in the top bar), lists their runs first and reads the jobs behind waits and costs after that. A repository GitHub refuses, for example a mistyped name, is named at the top of the page with the reason.

**Follow another repository without a restart** in Settings, General: type `owner/name` and press Follow. A server that follows nothing shows the same form in place of its pages.

## 4. Look around

Open `http://127.0.0.1:7788`. Home lists the followed repositories; open **Runs** for a repository, then a run. Press `?` for the keyboard shortcuts. See [the portal](03-the-portal.md).

## Keep history

History is kept by default in the file store `file:$XDG_STATE_HOME/mitoshi/store` (`~/.local/state/mitoshi/store` when `XDG_STATE_HOME` is unset). To use another place, or to keep nothing, pass `--store`:

```sh
mitoshi serve --store file:$HOME/.local/share/mitoshi
mitoshi serve --store memory
```

`memory` is gone on exit. One process at a time may use a store directory.

## GitHub Enterprise Server

```sh
mitoshi serve --api-url https://ghes.example.org/api/v3
```

## Other ways to look

```sh
mitoshi tui --repo owner/name       # terminal dashboard
mitoshi analyze <run-url> --format md
```

Problems: [troubleshooting](13-troubleshooting.md).

## Works well with

- [vtc](https://vtc.versatile.sh) when the tests are the slowest step: it splits the suite into parts that end together, and Mitoshi reads its [run records](26-vtc.md) and gives the timings back.
- [shinsoku](https://shinsoku.versatile.sh) when a pipeline repeats checks whose files did not change: the pipeline of Mitoshi itself skips those checks with it.
- [vxc](https://vxc.versatile.sh) when the slow step is the lint of a Go project: its linter reads the golangci-lint config you already have.
