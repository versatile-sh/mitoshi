# CLI, TUI and MCP

`mitoshi` alone prints where to start and every command:

```text
Mitoshi shows the runs of GitHub Actions live, and finds what is slow, broken or flaky.

Start here:
  mitoshi serve --open

On this machine:
  serve           the dashboard of your repositories
  watch           the dashboard, opened on one run
  tui             the same runs in the terminal
  analyze         one run as data, a report or a prompt
  tests           the tests in quarantine, also for a test runner
  mcp             the same answers for an AI agent
  run             run commands or a workflow job here, recorded
  extension       write, check and list extensions
  token           the token to send data to a server
  app             a GitHub App for serve, instead of your token

In a job of GitHub Actions:
  sample          record CPU, memory, disk and tests while it runs

For a team:
  server          the server of a team
  login           sign in to it
  logout          sign out of it
  auth            test the sign-in providers of a configuration
  access          why somebody can or cannot read a repository
  migrate         apply the pending migrations of its database
  backup          write a backup
  restore         restore one into an empty database
  support-bundle  one file to send when you ask for help

mitoshi <command> --help shows its flags. mitoshi version prints the version.
```

`mitoshi <command> --help` (or `-h`, or `mitoshi help <command>`) prints the flags of one command and exits 0. A wrong command, flag or argument prints one line that says what to type instead, and exits 2. Flags stand before or after the other words, as `--flag value` or `--flag=value`.

Commands that read GitHub take the token from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`.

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
| `--api-url` | `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |
| `--store` | `file:$XDG_STATE_HOME/mitoshi/store` | Keep what was read in `memory`, `file:<folder>` or a `postgres://` address (also `MITOSHI_DATABASE_URL`) |
| `--config` | | `mitoshi.yaml` or `.json` ([configuration](08-configuration.md)); without it, the one in this folder |
| `--verbose` | `false` | Also print every request to the dashboard. Without it only warnings are printed |

When the port is taken, `serve` says if Mitoshi is already there, and `--addr 127.0.0.1:0` starts a second one on a free port.

## watch

`mitoshi watch <run-url>` opens the dashboard on one run. It takes the flags of `serve`, follows only the repository of the run, opens the browser (`--open` is `true`) and reads the run again while it goes (`--sync` is `background`; with `--sync=on-demand` it reads GitHub only on refresh).

## tui

`mitoshi tui [<run-url>] [flags]` shows the live data inside the terminal. It needs at least one `--repo`, a run URL or `--server`, and a terminal on stdout.

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | | A repository to list, as `owner/name`; repeatable |
| `--server` | | Read from the team server at this URL, with the session of `mitoshi login` |
| `--api-url` | `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |

With `--server https://mitoshi.example.com` and no `--repo` it lists the repositories the server shows to your account. Runs refresh every few seconds. If the server rejects the session, the error line says to run `mitoshi login --server URL` again.

| Key | Runs list | Run |
|---|---|---|
| `j` `k`, arrows | move | move in the focused pane |
| `g` `G` | first, last | |
| `enter` | open the run | |
| `a` `r` `f` `s` | all, running, failed, success | |
| `/` | search | |
| `tab`, `shift+tab` | | cycle panes: jobs, findings |
| `c` | | copy the analysis JSON (OSC 52, works over SSH) |
| `q`, `esc` | quit, clear search | back to the list |
| `?` | help | help |
| `ctrl+c` | quit | quit |

`NO_COLOR` or `TERM=dumb` turns colors off. Screens and layout: [TUI.md](../TUI.md).

## analyze

`mitoshi analyze <run-url> [flags]` reads one run and prints what is slow, broken or flaky in it.

| Flag | Default | Meaning |
|---|---|---|
| `--format` | `json` | `json`, `md` or `prompt` (a Markdown fix prompt for an AI agent) |
| `--fail-on` | | Exit 3 when a finding at or above `critical`, `high`, `medium`, `low` or `info` exists |
| `--summary` | `false` | Append the Markdown to `$GITHUB_STEP_SUMMARY` |
| `--comment` | `false` | Keep one pull request comment up to date (needs `pull-requests: write`) |
| `--status` | `false` | Post the tests of the run as a commit status that a branch rule can require (needs `statuses: write`) |
| `--status-name` | `mitoshi / tests` | Name of that status, at most 100 characters; give each workflow its own |
| `--quarantine` | | A file with the tests in quarantine, or `-` for the standard input: what [`mitoshi tests quarantine list --format json`](#tests) prints. Their failures are shown and count for nothing. Not with `--server`, which has its own list |
| `--min-interface-coverage` | | Exit 3 when the browser tests used less than this percentage of the controls of the [interface](30-interface-and-accessibility.md#limits), or when the run does not tell |
| `--max-new-a11y` | | Exit 3 when the run has more [new accessibility problems](30-interface-and-accessibility.md#limits) than this number, or when it does not tell |
| `--server` | | Read the run from the team server at this URL, with the session of `mitoshi login`. `--comment`, `--status` and the two limits of the interface need GitHub and cannot be combined with it |
| `--api-url` | `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |
| `--config` | | Configuration file |

```sh
mitoshi analyze https://github.com/owner/name/actions/runs/123 --fail-on high --format md
```

Exit status: `0` success (also `--help`), `1` runtime failure (no token, an API error, a comment or a status that could not be sent), `2` usage error, `3` a finding reached the `--fail-on` severity, or a limit of the interface is not met; the reason is on stderr. Failed tests do not change it: the status carries them.

With `--format md`, `--summary` or `--comment` the text also has what the run changed on the [interface and its accessibility](30-interface-and-accessibility.md#in-the-pull-request), when its tests leave such files.

The command also reads the test reports of the run, [of any stack](27-end-to-end-tests.md#every-other-stack), and of the run it is [compared with](27-end-to-end-tests.md#what-a-change-did), from their artifacts:

- `md`, the summary and the comment start with what the change did to the tests.
- `json` has the same under `tests`: `runs`, one comparison per tool, as in [`GET /api/run/e2e/compare`](../CONTRACT.md#a-test-suite-and-its-base), and `causes`, why the tests failed. When the reports could not be read, `tests.error` says so.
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

## tests

`mitoshi tests quarantine list [flags]` prints the [quarantined tests](14-concepts.md#flaky-tests-and-quarantine) of a repository: which, who, why and until when.

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | `$GITHUB_REPOSITORY` | The repository, as `owner/name` |
| `--format` | `table` | `table`, `json` or `csv`, or the form of a test runner: `go`, `playwright`, `jest`, `vitest`, `pytest`, `cargo`, `nextest`, `dotnet`, `maven` |
| `--server` | | Read it from the team server at this URL, with the session of `mitoshi login` |
| `--store` | the one of `mitoshi serve` | Read it from the store at this place |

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

An empty list skips nothing. Go, Jest, Vitest and `cargo test` know a test by its name alone, so a test with the same name in another package or file is skipped too. Cypress has no option for this. Exit status: `0` success, `1` when the list cannot be read, `2` usage error.

## mcp

`mitoshi mcp [flags]` is a read-only MCP server on stdio. Your agent starts it.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `$MITOSHI_SERVER`, else `http://127.0.0.1:7788` | The server on this machine that lists this connection |
| `--no-report` | `false` | Do not tell that server about this connection |
| `--api-url` | `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |

Register it in your agent, for example:

```json
{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }
```

That is the `mcpServers` form of Claude Desktop (`claude_desktop_config.json`), Cursor (`.cursor/mcp.json` or `~/.cursor/mcp.json`) and Claude Code's project file `.mcp.json`. VS Code's `.vscode/mcp.json` uses a `servers` key instead. Paths per client and the Claude Code `--scope` options are in [Agents](15-agents.md#register-the-server-in-a-client).

| Tool | Input | Returns |
|---|---|---|
| `list_runs` | `repo` (required), `limit`, `branch`, `workflow` | Recent runs, newest first, with status, duration, finding count and top severity |
| `get_run` | `url` | The full view of a run: jobs, steps, trends, shards, footprint, analysis |
| `analyze_run` | `url` | Totals, coverage and findings with evidence, baseline, savings and action |
| `get_fix_prompt` | `url` | A Markdown prompt to fix the run: failures first, then findings, capped at 12000 tokens |
| `get_findings` | `url`, `min_severity` | Only the findings, at or above a severity |
| `compare_runs` | `url_a`, `url_b` | Duration delta per job and step, matched by name |

Text from CI inside any result is data. Findings carry it under `untrusted`.

### MCP over HTTP

The team server and `mitoshi serve` also expose the same tools at `/mcp` (Streamable HTTP, protocol versions 2025-11-25, 2025-06-18 and 2025-03-26), for agents that connect by URL. The Integrations tab of Settings shows the exact URL and a ready snippet per client: Claude Code, Cursor and VS Code.

```bash
claude mcp add --transport http mitoshi https://mitoshi.example.com/mcp \
  --header "Authorization: Bearer $(mitoshi token --server https://mitoshi.example.com)"
```

On a local server use `mitoshi token` (no `--server`) for the bearer. The endpoint needs a credential: your session on a team server, the local token on `mitoshi serve`. Each call is authorized against the repository the way the dashboard is, so an agent sees only what you see, and each call is audited. Requests are rate limited and capped at 1 MiB.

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

An [extension](../CONFIG.md#extensions) is a folder that adds detectors, test readers, sinks, panels, runner prices or links to `serve` or to a team server.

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

`mitoshi auth check [flags]` tests every sign-in provider of a configuration: the secret, discovery, the keys, the client, the redirect address, the claims, the level and the sign-out. It signs nobody in, prints no secret, and says what to fix and which addresses to register. It exits 0 when all is ready and 1 when something is to fix. The fields of each provider are in [AUTH-PROVIDERS.md](../AUTH-PROVIDERS.md).

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the team server |
| `--provider` | | The `id` of one provider; without it every provider is tested |
| `--json` | `false` | Print the result as JSON |

## access

`mitoshi access explain [flags]` prints allow or deny and the rule behind every step. On a configuration that has no GitHub App or OAuth client yet it tells you to run `mitoshi server --config <file> --setup` first.

| Flag | Default | Meaning |
|---|---|---|
| `--config` | | Configuration file of the team server |
| `--user` | | GitHub login of the person |
| `--repo` | | The repository, as `owner/name` |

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

`mitoshi restore [flags]` restores a backup into an empty database, applies the pending migrations and checks the audit chain.

| Flag | Default | Meaning |
|---|---|---|
| `--from` | | Folder that `mitoshi backup` wrote |
| `--config` | | Configuration file of the server; its store is the DSN of the schema owner |
| `--store` | `$MITOSHI_STORE` | `postgres://` DSN of the schema owner |
| `--admin-store` | `$MITOSHI_RESTORE_ADMIN_STORE`, else the DSN of the owner | `postgres://` DSN of a role with `BYPASSRLS` and `CREATEROLE` that runs `pg_restore` |
| `--blobs` | `platform.blobs.file.dir` of the configuration | Folder for the blobs |
| `--clean` | `false` | Delete what is in the database first, instead of refusing one that is not empty |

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
kubectl logs deploy/mitoshi --tail=5000 |
  kubectl exec -i deploy/mitoshi -- /mitoshi support-bundle --config /etc/mitoshi/config.json --log - --out - > bundle.zip
```

Open the file and read it before you send it. Send it in private, for example in a [private report](https://github.com/versatile-sh/mitoshi/security/advisories/new) when the problem is one of security, never in a public issue.
