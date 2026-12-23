# Quick start (local)

Three steps: build it, sign in to GitHub, start it. You need Go 1.27, pnpm and a GitHub account that can read the repository.

## 1. Build it

There is no published release yet, so you build from the source:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go build ./cmd/mitoshi
```

The third line makes the pages that you see in the browser. The installer, `curl -fsSL mitoshi.versatile.sh/install | sh`, leaves them out until the first release ([Releases](16-releases.md)).

## 2. Sign in to GitHub

With the GitHub CLI, one command is enough:

```sh
gh auth login
```

Without it, give Mitoshi a token that can read Actions and pull requests:

```sh
export GH_TOKEN=...
```

The token stays inside the program and never reaches the browser.

## 3. Start it

```sh
./mitoshi serve --open
```

Your browser opens, and the terminal says what you will see there:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

Only this machine can open the page. For one repository and no other, start with `./mitoshi serve --open --discover=false --repo owner/name`. How to choose repositories and organizations, and how much of your GitHub limit Mitoshi uses, is a page of its own: [which repositories appear, and how GitHub is read](33-which-repositories-appear.md).

## 4. Take a look

**Home** starts with what failed and still fails. **Runs**, in the menu at the left, lists the runs of all your repositories. Open one:

- **Pipeline** shows its jobs on one clock: what ran, what waited, and what took the longest.
- **Failures** shows the lines of the log that say why a job failed.
- **Insights** says what costs the most time, with the numbers behind it.

Press `?` for the keyboard shortcuts. [The portal](03-the-portal.md) explains every page.

## What next

| You want to | Do this |
|---|---|
| See the CPU and memory of every step | Add the [sampler](04-sampler-action.md), a small program that measures them inside the job |
| Open one run from its address | `./mitoshi watch <run-url>` |
| Stay in the terminal | `./mitoshi tui --repo owner/name` |
| Get a run as text | `./mitoshi analyze <run-url> --format md` |
| Use GitHub Enterprise Server | `./mitoshi serve --api-url https://ghes.example.org/api/v3` |
| Keep the history in another place, or not at all | [What is kept](33-which-repositories-appear.md#what-is-kept) |
| Set it up for a team | [Quick start (team)](20-quick-start-team.md) |

Something does not work? See [troubleshooting](13-troubleshooting.md).
