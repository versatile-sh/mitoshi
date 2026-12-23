# Quick start (local)

Three steps: install it, sign in to GitHub, start it. A few minutes later you read why your last run failed.

## 1. Install it

```sh
curl -fsSL https://mitoshi.versatile.sh/install | sh
```

There is no published release yet, so the installer gets the newest code and builds it on your machine. That takes a few minutes and needs [Go 1.21](https://go.dev/dl) or later and [Node 22.18](https://nodejs.org) or later. When something is missing, it names it before it begins. It is for Linux and macOS and needs no sudo. For Windows, or without Go and Node, take one of the [other ways to install it](#other-ways-to-install-it).

You get one file, `~/.local/bin/mitoshi`. When your shell does not look into that folder, the installer prints the line that changes it. To update later, run the same command again.

## 2. Sign in to GitHub

With the GitHub CLI, one command is enough. Who works with `gh` already is signed in:

```sh
gh auth login
```

Without it, make a token. [This page of GitHub](https://github.com/settings/personal-access-tokens/new?name=Mitoshi&actions=read&contents=read&pull_requests=read) fills in what Mitoshi reads: Actions, Contents and pull requests. Choose **All repositories** on it, then:

```sh
export MITOSHI_TOKEN=...
```

Contents is for one file, the workflow file: without it a pipeline has no lines between its jobs. Such a token reads the repositories of one owner, you or one organization. To see more than one, sign in with `gh`. The token stays inside the program and never reaches the browser.

## 3. Start it

```sh
mitoshi serve --open
```

Your browser opens, and the terminal says what you will see there:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

Only this machine can open the page. What it read is kept, so the next start shows it at once.

For one repository and no other, start with `mitoshi serve --open --discover=false --repo owner/name`. How to choose repositories and organizations, and how much of your GitHub limit Mitoshi uses, is a page of its own: [which repositories appear, and how GitHub is read](33-which-repositories-appear.md).

## 4. See why a run failed

**Home** starts with what failed and still fails. Click one of them: **Why it failed** shows the lines of the log that say it, and what to do about it.

Nothing there? The name at the top left says whose repositories you look at: switch to your organization. Then choose a longer time at the top right.

An open run has more to say:

- **Pipeline** shows its jobs on one clock: what ran, what waited, and what took the longest.
- **Insights** says what costs the most time, with the numbers behind it.

**Runs**, in the menu at the left, lists the runs of all your repositories. Press `?` for the keyboard shortcuts. [The portal](03-the-portal.md) explains every page.

## What next

| You want to | Do this |
|---|---|
| See the CPU and memory of every step | Add the [sampler](04-sampler-action.md), a small program that measures them inside the job |
| Open one run from its address | `mitoshi watch <run-url>` |
| Stay in the terminal | `mitoshi tui --repo owner/name` |
| Get a run as text | `mitoshi analyze <run-url> --format md` |
| Use GitHub Enterprise Server | `mitoshi serve --api-url https://ghes.example.org/api/v3` |
| Keep the history in another place, or not at all | [What is kept](33-which-repositories-appear.md#what-is-kept) |
| Set it up for a team | [Quick start (team)](20-quick-start-team.md) |

Something does not work? See [troubleshooting](13-troubleshooting.md).

## Other ways to install it

**By hand**, also on Windows, with Go, Node and pnpm:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go install ./cmd/mitoshi
```

The third line makes the pages that you see in the browser. The last one puts the program into `~/go/bin`; your shell has to look there.

**In a container**, with nothing but Docker:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
docker build -f deploy/Dockerfile --target source -t mitoshi:local .
docker run --rm -p 127.0.0.1:7788:7788 -e MITOSHI_TOKEN mitoshi:local serve --addr 0.0.0.0:7788 --allow-remote
```

It needs the token of step 2 in `MITOSHI_TOKEN`; with `gh` that is `export MITOSHI_TOKEN=$(gh auth token)`. Open the address after `sign in` that it prints. What it read is gone when the container stops.

## Remove it

```sh
rm ~/.local/bin/mitoshi
rm -rf ~/.local/state/mitoshi ~/.config/mitoshi
```

The first line removes the program, the second what it read and what you set in it. It leaves no service behind and nothing in your repositories. What you made for it elsewhere you remove there: a token or an App at GitHub, under Settings, Developer settings, and its entry in your coding agent, for example with `claude mcp remove mitoshi`.
