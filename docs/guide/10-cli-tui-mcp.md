# CLI, TUI and MCP

`mitoshi` alone prints where to start and every command:

```text
Mitoshi shows the runs of GitHub Actions live, and finds what is slow, broken or flaky.

Start here:
  mitoshi serve --open     the dashboard of your repositories, in the browser
  mitoshi analyze          why the newest run of the branch you are on failed

On this machine:
  serve           the dashboard of your repositories
  watch           the dashboard, opened on one run
  tui             the same runs in the terminal
  analyze         why a run failed, as text, data or a prompt
  tests           the tests that fail, are flaky or slow, and the ones set aside
  mcp             the same answers for an AI agent
  run             run commands or a workflow job here, recorded
  extension       write, check and list extensions
  config          the mistakes of a configuration, by their line
  doctor          why something does not work, and what helps
  token           the token to send data to a server
  app             a GitHub App for serve, instead of your token
  completion      let the TAB key finish commands in your shell

In a job of GitHub Actions:
  sample          record CPU, memory, disk and tests while it runs

For a team:
  server          the server of a team
  login           sign in to it
  logout          sign out of it
  auth            test the sign-in providers of a configuration
  access          who can read a repository, and which GitHub account is whose
  migrate         apply the pending migrations of its database
  backup          write a backup
  restore         restore one into an empty database
  support-bundle  one file to send when you ask for help

Something does not work? mitoshi doctor says why.
mitoshi <command> --help shows its flags. mitoshi version prints the version.
```

`mitoshi <command> --help` (or `-h`, or `mitoshi help <command>`) shows examples to copy and the flags of one command, and exits 0. A wrong command, flag or argument prints one line that says what to type instead, and exits 2. Flags stand before or after the other words, as `--flag value` or `--flag=value`.

Commands that read GitHub take the token from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`. The `gh` CLI keeps a token for each GitHub, and a command asks it only for the one of the GitHub that it reads: github.com, the one of `--api-url`, or in a job the one that GitHub Actions names in `GITHUB_API_URL`. The token goes into the requests to that GitHub and nowhere else.

## serve

`mitoshi serve [flags]` starts the dashboard on this machine and says where it is, which repositories it follows and as whom it reads GitHub:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

| Flag | Default | Meaning |
|---|---|---|
| `--open` | `false` | Open the dashboard in your browser |
| `--repo` | | Follow this repository, as `owner/name`; repeatable |
| `--discover` | `true` | Follow every repository that your token can see. `--discover=false` follows only those of `--repo` |
| `--org` | | Of those, follow only the ones of this organization or user; repeatable |
| `--max-repos` | `100` | Of those, follow at most this many, the most recently pushed first. The ones of `--repo` do not count |
| `--addr` | `127.0.0.1:7788` | Listen on this address; port 0 takes a free one. An address that other machines can reach needs `--allow-remote` |
| `--allow-remote` | `false` | Let `--addr` be such an address; the dashboard then asks for an access token, and `serve` prints the link that signs a browser in |
| `--sync` | `on-demand` | `on-demand` reads GitHub only when you open a page, press refresh or choose an interval; `background` also reads it on a timer |
| `--fast` | `3s` | With `--sync=background`, time between two readings of a repository while one of its runs goes |
| `--slow` | `15s` | With `--sync=background`, time between two readings of any other repository |
| `--github-budget` | `20` | Percent of your hourly GitHub limit that Mitoshi may use; the rest is yours |
| `--api-budget` | `3000` | Requests an hour that the repositories of `--discover` may cost; reading slows down to stay under it |
| `--api-url` | `$GITHUB_API_URL`, else `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |
| `--store` | `file:$XDG_STATE_HOME/mitoshi/store` | Keep what was read in `memory`, `file:<folder>` or a `postgres://` address (also `MITOSHI_DATABASE_URL`) |
| `--config` | | `mitoshi.yaml` or `.json` ([configuration](08-configuration.md)); without it, the one in this folder |
| `--verbose` | `false` | Also print every request to the dashboard. Without it only warnings are printed |

When the port is taken, `serve` says if Mitoshi is already there, and `--addr 127.0.0.1:0` starts a second one on a free port.

## watch

`mitoshi watch [<run>]` opens the dashboard on [one run](#say-which-run). It takes the flags of `serve`, follows only the repository of the run, opens the browser (`--open` is `true`) and reads the run again while it goes (`--sync` is `background`; with `--sync=on-demand` it reads GitHub only on refresh).

## tui

`mitoshi tui [<run> | owner/name] [flags]` shows the live data inside the terminal. Inside a clone it needs nothing more: it lists the runs of that repository. `owner/name` lists another one, and [a run or a pull request](#say-which-run) opens that run. When a repository cannot be read, the list says why.

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | | A repository to list, as `owner/name`; repeatable |
| `--server` | | Read from the team server at this URL, with the session of `mitoshi login` |
| `--api-url` | `$GITHUB_API_URL`, else `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |

With `--server https://mitoshi.example.com` and no `--repo` it lists the repositories the server shows to your account. Runs refresh every few seconds. If the server rejects the session, the error line says to run `mitoshi login --server URL` again.

A failed run opens on the pane "why it failed": the cause, the file and line, and the lines of the log around it. The red job is selected, and its steps are shown around the one that failed.

| Key | Runs list | Run |
|---|---|---|
| `j` `k`, arrows | move | move in the focused pane |
| `g` `G` | first, last | |
| `enter` | open the run | on a red job: why it failed |
| `p` | the open pull requests with their checks | |
| `a` `r` `f` `s` | all, running, failed, success | |
| `/` | search | |
| `tab`, `shift+tab` | | cycle panes: jobs, findings, why it failed |
| `c` | | copy the analysis JSON (OSC 52, works over SSH) |
| `q`, `esc` | quit, clear search | back to the list |
| `?` | help | help |
| `ctrl+c` | quit | quit |

`NO_COLOR` or `TERM=dumb` turns colors off. Screens and layout: [TUI.md](../TUI.md).

## analyze

`mitoshi analyze [<run>] [flags]` says why a run failed, where its time went and what to change. In a terminal it prints text for a person. Into a file or a pipe it writes JSON.

```sh
mitoshi analyze
mitoshi analyze owner/name#12 --format prompt | claude -p
mitoshi analyze https://github.com/owner/name/actions/runs/123 | jq -r '.failures[] | "\(.job): \(.title)"'
```

### Say which run

`analyze`, `watch` and `tui` take what you have at hand:

| You give | You get |
|---|---|
| Nothing, inside a clone | The newest run of the branch you are on. `tui` lists the runs of the repository |
| `https://github.com/owner/name/actions/runs/123` | That run. The address of one of its jobs or attempts, or of its page in Mitoshi, does the same |
| `123`, inside a clone | The run with that number, the one at the end of its address |
| `owner/name#12`, `#12` inside a clone, or the address of a pull request | The newest run of the pull request |
| `owner/name` | The newest run of the repository. `tui` lists its runs |
| The address of a branch, of a commit or of a workflow on the Actions page | The newest run of it |

One commit often starts several workflows. Then the run that failed is taken, else one that is still running, else the newest. A line on stderr says which run it is and how the others ended, so stdout holds nothing but the answer.

The repository of a clone is the one that `gh repo set-default` chose, else the remote that the branch follows, else `origin`.

### Flags of analyze

| Flag | Default | Meaning |
|---|---|---|
| `--format` | `text` in a terminal, else `json` | `text` for a person, `json` for a program, `md` for a report in Markdown, or `prompt`, which asks an AI agent for the fix |
| `--fail-on` | | Exit 3 when a finding at or above `critical`, `high`, `medium`, `low` or `info` exists |
| `--summary` | `false` | Append the Markdown to `$GITHUB_STEP_SUMMARY` |
| `--comment` | `false` | Keep one pull request comment up to date (needs `pull-requests: write`) |
| `--status` | `false` | Post the tests of the run as a commit status that a branch rule can require (needs `statuses: write`) |
| `--notify` | on in a job of GitHub Actions, else off | Send this run to the [destinations](21-alerting.md) (`sinks`) of the configuration. `--notify=false` stops it in a job. A person who types the command tells nobody, and a line on stderr says so when a destination is set up for the run. Not with `--server`, which tells its own destinations |
| `--status-name` | `mitoshi / tests` | Name of that status, at most 100 characters; give each workflow its own |
| `--quarantine` | | A file with the tests in quarantine, or `-` for the standard input: what [`mitoshi tests quarantine list --format json`](#tests) prints. Their failures are shown and count for nothing. Not with `--server`, which has its own list |
| `--min-interface-coverage` | | Exit 3 when the browser tests used less than this percentage of the controls of the [interface](30-interface-and-accessibility.md#limits), or when the run does not tell |
| `--max-new-a11y` | | Exit 3 when the run has more [new accessibility problems](30-interface-and-accessibility.md#limits) than this number, or when it does not tell |
| `--server` | | Read the run from the team server at this URL, with the session of `mitoshi login`. `--comment`, `--status` and the two limits of the interface need GitHub and cannot be combined with it |
| `--api-url` | `$GITHUB_API_URL`, else `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |
| `--config` | | Configuration file |

```sh
mitoshi analyze https://github.com/owner/name/actions/runs/123 --fail-on high --format md
```

Exit status: `0` success (also `--help`), `1` runtime failure (no token, an API error, a comment or a status that could not be sent), `2` usage error, `3` a finding reached the `--fail-on` severity, or a limit of the interface is not met; the reason is on stderr. Failed tests do not change it: the status carries them.

With `--format md`, `--summary` or `--comment` the text also has what the run changed on the [interface and its accessibility](30-interface-and-accessibility.md#in-the-pull-request), when its tests leave such files.

The command also reads the test reports of the run, [of any stack](27-end-to-end-tests.md#every-other-stack), and of the run it is [compared with](27-end-to-end-tests.md#what-a-change-did), from their artifacts:

- `md`, the summary and the comment start with what the change did to the tests, and then say why the run failed.
- `json` has `status`, `conclusion` and `failures` first: one entry for each cause, with `job`, `step`, `job_url`, `kind`, `title`, `file`, `line`, `excerpt` (lines of the log) and `hint`.
- `json` has what the change did to the tests under `tests`: `runs`, one comparison per tool, as in [`GET /api/run/e2e/compare`](../CONTRACT.md#a-test-suite-and-its-base), and `causes`, why the tests failed. When the reports could not be read, `tests.error` says so.
- `prompt` has the failed tests under their causes, each with the text of one failure.
- The colour of the status follows [`tests.limits`](../CONFIG.md#tests).

### In the last job of a workflow

One job after all others keeps the comment and the status of a pull request up to date:

```yaml
  test-report:
    if: ${{ always() }}
    needs: [unit, e2e]
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
      pull-requests: write
      statuses: write
```

`needs` names every other job of the workflow. The steps, the rules of the status and a second workflow for pull requests from forks are in [Test results](27-end-to-end-tests.md#in-the-pull-request).

### Tell the team when a run ends

A workflow of its own can tell your [destinations](21-alerting.md). It starts when the other one is over. A job of the run itself comes too early: the run has no result yet, and a line on stderr says that the destinations were not told how it ended.

```yaml
name: tell the team
on:
  workflow_run:
    workflows: [ci]
    types: [completed]
permissions: {}
jobs:
  tell:
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$RUN_URL" --config mitoshi.yaml --format md --summary
        env:
          RUN_URL: ${{ github.event.workflow_run.html_url }}
          GH_TOKEN: ${{ github.token }}
          TEAM_CHAT_URL: ${{ secrets.TEAM_CHAT_URL }}
```

`workflows` holds the `name` of the workflow to follow, and `TEAM_CHAT_URL` is the variable that a destination of your `mitoshi.yaml` names in `url_env`. A file with an incident tool in it counts only when `--config` names it.

An incident tool (`pagerduty`, `opsgenie` or `incident_io`) gets an alert for a run that failed. A run that passed sends the message that closes the alert of its workflow, each time: `analyze` ends after one run, so it cannot know whether an alert is open. PagerDuty [drops](https://docs.pagerduty.com/developer/send-alert-event) such a message when none is. `analyze` never closes the alert of a finding. These messages were tried against a receiver of our own, not against the three services.

## tests

`mitoshi tests [<owner/name>] [flags]` prints the tests of a repository that fail most, that pass and fail on the same commit (flaky) and that are slowest, in the runs of the last 7 days. It asks the server on this machine, so [`mitoshi serve`](#serve) has to run. Without a repository it takes that of the folder you are in.

```text
$ mitoshi tests acme/shop
acme/shop, the last 7 days
4120 results of tests in 31 runs

Fail most
  TestRefund/twice
    failed 6 of 31 times, acme.com/shop/cart

Pass and fail on the same commit (flaky)
  TestSession
    3 of 31 times, acme.com/shop/login

Slowest
  TestImport
    usually 41s, sometimes 1m 12s, acme.com/shop/stock
```

`mitoshi tests quarantine list [flags]` prints the tests that are [set aside](14-concepts.md#flaky-tests-and-quarantine): which, who, why and until when.

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | `$GITHUB_REPOSITORY`, else that of this folder | The repository, as `owner/name` |
| `--since` | `7d` | How far back to look: `24h`, `30d` or a time. The list of the tests set aside is always whole |
| `--format` | `table` | `table` or `json`. The tests set aside also come as `csv` and in the form of a test runner: `go`, `playwright`, `jest`, `vitest`, `pytest`, `cargo`, `nextest`, `dotnet`, `maven` |
| `--server` | `http://127.0.0.1:7788` | The server to ask. A team server takes the session of `mitoshi login`. The tests set aside come from the store when no server is given |
| `--store` | the one of `mitoshi serve` | Read the tests set aside from the store at this place |

The forms of the runners have only the tests of that runner whose quarantine is not over, so the runner skips them and the job stays green:

```sh
go test -skip "$(mitoshi tests quarantine list --format go)" ./...
npx playwright test --grep-invert "$(mitoshi tests quarantine list --format playwright)"
npx jest -t "$(mitoshi tests quarantine list --format jest)"
npx vitest run -t "$(mitoshi tests quarantine list --format vitest)"
dotnet test --filter "$(mitoshi tests quarantine list --format dotnet)"
cargo nextest run -E "$(mitoshi tests quarantine list --format nextest)"
mvn test -Dtest="$(mitoshi tests quarantine list --format maven)"

mapfile -t skip < <(mitoshi tests quarantine list --format pytest)
pytest "${skip[@]}"

mapfile -t skip < <(mitoshi tests quarantine list --format cargo)
cargo test -- "${skip[@]}"
```

A list of quarantined tests that is empty skips nothing. Go, Jest, Vitest and `cargo test` know a test by its name alone, so a test with the same name in another package or file is skipped too. Cypress has no option for this. Exit status: `0` success, `1` when the list cannot be read, `2` usage error.

## mcp

`mitoshi mcp [flags]` is a read-only MCP server on stdio. Your agent starts it.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `$MITOSHI_SERVER`, else `http://127.0.0.1:7788` | The server on this machine that lists this connection |
| `--no-report` | `false` | Do not tell that server about this connection |
| `--api-url` | `$GITHUB_API_URL`, else `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |

Register it in your agent, for example:

```json
{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }
```

That is the `mcpServers` form of Claude Desktop (`claude_desktop_config.json`), Cursor (`.cursor/mcp.json` or `~/.cursor/mcp.json`) and Claude Code's project file `.mcp.json`. VS Code's `.vscode/mcp.json` uses a `servers` key instead. Paths per client and the Claude Code `--scope` options are in [Agents](15-agents.md#register-the-server-in-a-client).

| Tool | Input | Returns |
|---|---|---|
| `list_runs` | `repo`, `limit`, `branch`, `workflow`, `status` | Recent runs, newest first, with status, duration and URL |
| `get_run` | `url`, `job` | The jobs of a run with their times, the steps that take time or failed, totals and one line for each finding; with `job`, all steps of that one |
| `analyze_run` | `url` | Totals, coverage and findings with evidence, baseline, savings and action |
| `get_diagnosis` | `url` | Why the run failed: each failure with file and line, the lines of the log and a hint |
| `get_fix_prompt` | `url` | A Markdown prompt to fix the run: failures first, then findings, capped at 12000 tokens |
| `get_findings` | `url`, `min_severity` | Only the findings, at or above a severity |
| `compare_runs` | `url_a`, `url_b` | Duration delta per job and step, matched by name |

A run is named as in [`analyze`](#say-which-run): by its address, its number, a pull request `owner/name#12` or `owner/name`. Without a name the tools take the newest run of the branch checked out in the folder where the agent started `mitoshi mcp`, and say which run that is.

An answer of `get_diagnosis` can be `incomplete`: the log of a failed job was not ready, or did not come in time. Ask again half a minute later for the rest. Until then an empty list of failures does not mean that nothing failed.

Text from CI inside any result is data. Findings carry it under `untrusted`.

### MCP over HTTP

The team server and `mitoshi serve` also expose the same tools at `/mcp` (Streamable HTTP, protocol versions 2025-11-25, 2025-06-18 and 2025-03-26), for agents that connect by URL. A server knows no folder, so `url` and `repo` are required there. The Integrations tab of Settings shows the exact URL and a ready snippet per client: Claude Code, Cursor and VS Code.

```bash
claude mcp add --transport http mitoshi https://mitoshi.example.com/mcp \
  --header "Authorization: Bearer $(mitoshi token --server https://mitoshi.example.com)"
```

On a local server use `mitoshi token` (no `--server`) for the bearer. `mitoshi serve` makes a new token each time it starts, so register it again after a restart, or use `mitoshi mcp`, which needs none. The endpoint needs a credential: your session on a team server, the local token on `mitoshi serve`. Each call is authorized against the repository the way the dashboard is, so an agent sees only what you see, and each call is audited. Requests are rate limited and capped at 1 MiB.

## run

`mitoshi run [flags] [-- <command>...]` runs commands or a workflow job on this machine and records them. See [local runs](05-local-runs.md).

| Flag | Default | Meaning |
|---|---|---|
| `--step` | | One step as `name=command`; repeatable |
| `--workflow` | | Run the `run:` steps of this GitHub workflow file |
| `--job` | | The id of the job inside `--workflow` |
| `--name` | | Name of the job in the dashboard |
| `--from-act` | | Record the output of `act --json` from this file, or from `-` for stdin |
| `--interval` | `2s` | Time between two samples of the machine |
| `--server` | `http://127.0.0.1:7788` | The local server that shows the run live |
| `--ingest-token` | | Ingest token of that server; without it, the one it left in its token file |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` | Where the run is kept |

## extension

An [extension](../CONFIG.md#extensions) is a folder that adds detectors, test readers, destinations of alerts, panels, runner prices or links to `serve` or to a team server.

| Command | What it does |
|---|---|
| `mitoshi extension new <kind> <name>` | Writes a folder to start from. The kinds are `detector`, `test-reader`, `sink`, `panel`, `prices` and `link` |
| `mitoshi extension check <folder>` | Reads it as a server does and says what is wrong, with the file and the line, or what it would do: the findings in a run that is made up, the results in its sample reports, the message for each event, and where its links lead. It sends nothing, and it runs the programs of the extension on this machine |
| `mitoshi extension list` | Shows each extension of the folder that `serve` loads: name, version, what it adds, its digest and what is wrong. The digest is the value for [`extensions.pins`](../CONFIG.md#extensions) |

| Flag | Default | Meaning |
|---|---|---|
| `--program` | `false` | With `new`: write a program instead of data, for a `detector` or a `test-reader` |
| `--dir` | | With `new`: the folder to write it in, else the one you are in. With `list`: the folder to read, else the one of `serve` |
| `--sample` | | With `check`: a report for its test readers, else the files in its folder `samples` |
| `--config` | | With `list`: the configuration that says where the extensions are |
| `--format` | `text` | With `check` and `list`: `text` or `json` |

```sh
mitoshi extension new sink our-chat
mitoshi extension check our-chat
mv our-chat ~/.config/mitoshi/extensions/
```

Exit status: `0` when nothing is wrong, `1` when `check` found something or the command could not do its work, `2` for a usage error. `check` in the workflow of the repository that holds your extensions keeps a broken one from reaching the server.

## config

`mitoshi config check [<file>]` reads a [configuration](08-configuration.md) and names every mistake by its file and line. Without a file it takes the one that the other commands use in this folder, and says when they take it only with `--config`. It needs no token, starts nothing and sends nothing, so it fits in a hook or in the checks of a pull request.

```sh
mitoshi config check
mitoshi config check deploy/mitoshi.yaml
```

It also takes the file of a [team server](06-team-server.md), and there it stops at the first mistake. When the file is right, the command lists what it names and this machine does not have: the variable of a destination, the program of a detector. That is no mistake, because a secret often lives only where the server runs.

Exit status: `0` when the file has no mistake or there is none, `1` when it has one, `2` for a usage error.

## doctor

`mitoshi doctor [<owner/name>]` tries on this machine what `serve` and `analyze` need, and says what helps where something does not work. It changes nothing and never prints the token.

```text
$ mitoshi doctor
Mitoshi v1.0.0 on linux/amd64

  ok       configuration  none, and none is needed
  ok       token          the one in MITOSHI_TOKEN
  fail     GitHub         GitHub refused the token from MITOSHI_TOKEN (Bad
                          credentials). Set a valid one there, or take
                          MITOSHI_TOKEN away and sign in with gh auth login.
  skipped  repository     octocat/hello needs GitHub
  ok       store          /home/octocat/.local/state/mitoshi/store
  ok       address        127.0.0.1:7788 is free for mitoshi serve

1 of 6 to repair.
```

| It tries | What it finds out |
|---|---|
| The configuration | Whether the file of this folder, or the one of `--config`, has a mistake or names a secret that is not set here |
| The token | Where it comes from |
| GitHub | Whether it takes the token, whose it is, and how many requests are left in this hour |
| The repository | Whether the token can read its runs. Inside a clone it is that one, else give its name |
| The store | Whether the folder can be written |
| The address | Whether `serve` can have it, is already there, or meets another program. `--addr` tries another one |

Exit status: `0` when nothing is wrong, `1` when something is, `2` for a usage error. `--api-url` asks a GitHub Enterprise Server. Without it the address in `GITHUB_API_URL` counts, else github.com.

## token

`mitoshi token [flags]` prints the token that lets a sampler, a script or an agent talk to a server.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `http://127.0.0.1:7788` | The server: one on this machine, or a team server, which gives the session that `mitoshi login` saved |

Every `serve` leaves its token in a file that only you can read, one for each port. The token changes at each start.

## app

`mitoshi app create [flags]` creates a GitHub App that `serve` uses instead of your `gh` token. See [own GitHub App for a local `serve`](../DEPLOY.md#own-github-app-for-a-local-serve).

| Flag | Default | Meaning |
|---|---|---|
| `--name` | `mitoshi-<random>` | Name of the app, which nobody else on GitHub may have |
| `--org` | | Create it in this organization instead of your account |
| `--force` | `false` | Replace the app that is stored on this machine |
| `--no-open` | `false` | Print the address instead of opening the browser |
| `--api-url` | | API URL of GitHub Enterprise Server |
| `--web-url` | `https://github.com` | Web URL of GitHub Enterprise Server |

## completion

`mitoshi completion bash|zsh|fish` prints a script that lets the TAB key finish the commands, the flags and the values of a flag. zsh and fish also show what each one does.

```sh
source <(mitoshi completion bash)
```

Put that line into `~/.bashrc` to have it in every terminal. For zsh it is `source <(mitoshi completion zsh)` in `~/.zshrc`, after the line with `compinit`. For fish, write it once: `mitoshi completion fish > ~/.config/fish/completions/mitoshi.fish`. The script asks the program at each TAB, so it needs no change after an update. It reads nothing from GitHub. The scripts for zsh and fish were not tried in those shells yet; the one for bash was.

## sample

`mitoshi sample [flags]` runs inside a job. Most people use the [action](04-sampler-action.md).

| Flag | Default | Meaning |
|---|---|---|
| `--background` | `false` | Detach and return at once |
| `--stop` | `false` | Stop the background sampler and flush |
| `--relay` | `none` | `checkrun`, `otlp` or `none` |
| `--out` | `mitoshi-samples.ndjson` in the temp directory | NDJSON output file |
| `--endpoint` | | Ingest server URL for `otlp` |
| `--audience` | `mitoshi` | OIDC audience of the ingest token, the same as `oidc.audience` of the server |
| `--interval` | `2s` | Time between samples |
| `--mark` | | Name of the workflow step that starts now; the samples after it carry it |
| `--summary` | `false` | With `--stop`, append the footprint to the step summary |
| `--vtc-records` | `true` | With `--stop`, copy the run records that vtc wrote during the job into the folder of the artifact |
| `--progress-file` | | File the test runner tees its output into |
| `--progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` or `auto` |
| `--progress-plan` | | vtc `plan.json`, for the total of a shard |
| `--progress-total` | `0` | Expected number of tests, 0 when unknown |
| `--progress-shard` | `0` | vtc shard index |

It never fails a job: a wrong flag is an annotation and the exit status is still 0.

## server

`mitoshi server [flags]` is the server of a team. See [team server](06-team-server.md) and [simple mode](20-quick-start-team.md#the-short-way-simple-mode).

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file, YAML or JSON |
| `--setup` | `false` | Create the GitHub App from a manifest. It also starts by itself when no GitHub App or OAuth client is configured |

## login

`mitoshi login [flags]` signs you in to a team server with GitHub: it shows a code that you type on github.com, and keeps the session for `tui`, `analyze`, `token` and your agent.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `$MITOSHI_SERVER` | URL of the team server |

## logout

`mitoshi logout [flags]` asks the server to end the session and deletes the saved file.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `$MITOSHI_SERVER` | URL of the team server |

## auth

`mitoshi auth check [flags]` tests every sign-in provider of a configuration: the secret, discovery, the keys, the client, the redirect address, the claims, the level and the sign-out. Without `--provider` it also tests who signs the tokens of jobs. It signs nobody in, prints no secret, and says what to fix and which addresses to register. It exits 0 when all is ready and 1 when something is to fix. The fields of each provider are in [AUTH-PROVIDERS.md](../AUTH-PROVIDERS.md).

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the team server |
| `--provider` | | The `id` of one provider; without it every provider is tested |
| `--json` | `false` | Print the result as JSON |

## access

`mitoshi access release [flags]` lists the links between the people of a sign-in provider and their GitHub accounts, and with `--apply` takes them away. See [release a GitHub account](../AUTH.md#release-a-github-account).

`mitoshi access explain [flags]` prints allow or deny and the rule behind every step. On a configuration that has no GitHub App or OAuth client yet it tells you to run `mitoshi server --config <file> --setup` first.

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the team server |
| `--user` | | GitHub login of the person |
| `--repo` | | `explain`: the repository, as `owner/name` |
| `--provider` | | `release`: every link of a sign-in provider, by its id in the configuration or by the address of its issuer |
| `--apply` | `false` | `release`: do it; without this flag the links are only listed |

## migrate

`mitoshi migrate [flags]` applies the pending Postgres migrations with the credential of the schema owner, so the servers can keep a login role that never changes the schema. See [DEPLOY.md](../DEPLOY.md#migration-modes-and-the-migrate-command).

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the server |
| `--store` | `$MITOSHI_STORE` | `postgres://` DSN of the schema owner |

## backup

`mitoshi backup [flags]` writes a dump of Postgres, the files of the blob folder and a manifest into a new folder. See [backup and restore](../DEPLOY.md#backup-and-restore).

| Flag | Default | Meaning |
|---|---|---|
| `--out` | | New folder for the backup |
| `--config` | | Configuration file of the server |
| `--store` | `$MITOSHI_STORE` | `postgres://` DSN of a role with `BYPASSRLS` |
| `--blobs` | `platform.blobs.file.dir` of the configuration | Blob folder to copy |

## restore

`mitoshi restore [flags]` brings a backup back into an empty database and makes it ready for a server: it applies the pending migrations, ends the sessions, notes the restore in the audit log and checks its chains. It says first what it will do. See [what comes back with a backup](../DEPLOY.md#what-comes-back-with-a-backup).

| Flag | Default | Meaning |
|---|---|---|
| `--from` | | Folder that `mitoshi backup` wrote, or one dump of `pg_dump` in its custom format |
| `--in-place` | `false` | The database holds the old state already, from your provider's own backup; only make it ready |
| `--config` | | Configuration file of the server; its store is the DSN of the schema owner |
| `--store` | `$MITOSHI_STORE` | `postgres://` DSN of the schema owner |
| `--admin-store` | `$MITOSHI_RESTORE_ADMIN_STORE`, else the DSN of the owner | `postgres://` DSN of a role with `BYPASSRLS` and `CREATEROLE` that runs `pg_restore` |
| `--blobs` | `platform.blobs.file.dir` of the configuration | Folder for the blobs |
| `--clean` | `false` | Delete what is in the database first, instead of refusing one that is not empty |
| `--keep-sessions` | `false` | Do not sign everybody out; only for a move that was planned, with the server stopped before the backup |
| `--revoke-tokens` | `false` | Revoke every API token too, because the ones that were revoked after the backup work again |

## support-bundle

`mitoshi support-bundle [flags]` writes one ZIP file to send to a maintainer when you ask for help with a team server. Run it on the machine or in the container of the server, with the same variables.

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the team server |
| `--out` | | New file for the bundle; `-` writes it to the standard output |
| `--log` | | File with the log of the server; `-` reads the standard input |
| `--address` | The listen address of the configuration | URL of the running server |

What it holds: the version and the modules, the settings as switches, numbers and choices, what the server answers to its health checks, its figures (with an API token of the scope `metrics` in `MITOSHI_METRICS_TOKEN`), the version, size and migrations of the database, and the last 5,000 lines of the log. What it leaves out: every secret, every name (repositories, organizations, people, groups), every address and path, and the text of your runs. An error keeps its known words and loses the rest: `dial tcp … connect: connection refused`. Before the file is written, the value of each secret that the settings name, and of each variable that looks like one, is searched in it; if one is found, nothing is written.

In Kubernetes:

```sh
kubectl logs deploy/mitoshi-mitoshi --tail=5000 |
  kubectl exec -i deploy/mitoshi-mitoshi -- /mitoshi support-bundle --config /etc/mitoshi/config.json --log - --out - > bundle.zip
```

Open the file and read it before you send it. Send it in private, for example in a [private report](https://github.com/versatile-sh/mitoshi/security/advisories/new) when the problem is one of security, never in a public issue.
