# Troubleshooting

Look for the message that you see, or for what is missing.

## Mitoshi does not start

| You see | What to do |
|---|---|
| `no GitHub token found` | Run `gh auth login`. A `serve` that is running notices it and starts anew. Mitoshi also takes a token from `MITOSHI_TOKEN`, `GH_TOKEN` or `GITHUB_TOKEN`: set one of them, then start Mitoshi again. Without a token and without `--repo`, `serve` shows only the runs of this machine |
| `it is already running on http://127.0.0.1:7788` | Open that address. To start a second one, `mitoshi serve --addr 127.0.0.1:0` takes a free port |
| `another program uses 127.0.0.1:7788` | Choose another port with `--addr`; port 0 takes a free one |
| `a non-loopback --addr needs --allow-remote` | Only this machine can reach `serve` and `watch` at first. To let others in, add `--allow-remote` and use the one-time address that it prints, or set up a [team server](06-team-server.md) |
| The folder of the store is in use | Only one Mitoshi at a time can use a folder. Stop the other one, or choose another folder with `--store` |
| Lines such as `file:line: message` | Each of them names a mistake in the configuration file. Correct them all; the [schema](../config.schema.json) says what may stand there |
| `declares external detectors; pass it with --config` | A configuration file that Mitoshi finds by its name never starts other programs. If you want that, name the file with `--config` |
| `mitoshi tui: stdout is not a terminal` | `tui` draws in a terminal. Run it in one, not in a pipe |
| `say what to show` from `mitoshi tui` | Give at least one `--repo`, or the address of a run |
| `that is not the address of a run` | It has to look like `https://github.com/<owner>/<repo>/actions/runs/<id>` |

## A page is empty or shows an error

| You see | What to do |
|---|---|
| "GitHub did not find `owner/name`" at the top of the page | The name is mistyped, or your token cannot read the repository. Correct it in Settings, General. The other repositories go on |
| 404 for a repository that you can open on GitHub | The token of Mitoshi cannot read it. On a team server, `repos` may not name it, or the rules of the server refuse it |
| `429` with the code `rate_limited` | The requests that GitHub allows in an hour are used up. Wait as many seconds as `retry_after_s` says. To need fewer, follow fewer repositories, raise `--slow`, or use a GitHub App on the team server |
| The log of a job answers `409 not_ready` | GitHub gives out the log of a job only when the job has ended. Wait, then load it again |
| A request in the page fails and the terminal says nothing | Start with `--verbose`: it prints every request with its status |
| "Nothing happens there" or "Has no workflow" in Settings, Integrations | Neither is an error. In the first case nothing runs and nobody pushed for 30 minutes, so Mitoshi waits for the next push. In the second there is no workflow to read. See [data sources](22-data-sources.md) |
| Settings cannot be saved | The page says why: the file or the server decides that part. Change the file, or see [settings](23-settings.md) |
| A local run is missing | `mitoshi run` and `serve` must use the same `--store` (`~/.local/state/mitoshi` when you change nothing) |

## CPU and memory are missing

The sampler measures them. It is a small program that runs inside the job, and you [add it to the workflow](04-sampler-action.md).

| You see | What to do |
|---|---|
| No CPU, memory or disk for a step | The sampler did not run in that job, or it was not stopped: the last step has to be the action with `command: stop` and `if: always()`. The checks that need the measurements (RES002 to RES004) are listed as skipped until then |
| The sampler warns about `checks: write` | Its relay, which is the way the measurements leave the job, is `checkrun`: it writes them into a check run on GitHub. Give the job that permission, or use the relay `none`, and Mitoshi reads them after the job |
| Jobs of a matrix overwrite the measurements of each other | A matrix starts the same job several times with different values. Set `artifact-suffix` from those values, so that each job has a name of its own |

## Team server

| You see | What to do |
|---|---|
| `401` on every call | You are not signed in, or no longer. Sign in at `/auth/login` |
| `403 account link required` | You signed in through your company, and the server does not know your GitHub account yet. Connect it once at `/auth/link` ([auth](07-auth-and-access.md)) |
| `too many requests from you` | You met one of the [limits of the server](../SECURITY-MODEL.md#limits-of-a-request). When it happens to everybody at once, the proxy in front of the server is missing in `trusted_proxies`, and all people count as one address |
| `/healthz` fails | Check the address of Postgres in the configuration, and that the role in `mitoshi_role` exists. The log of the server says what went wrong with the database |
| No event of GitHub arrives | GitHub tells the server about each run with a message, a webhook. Look at the recent deliveries of the App on GitHub, and check `public_url`, the secret of the webhook, and that `repos` names the repository |
| GitHub is still asked about a repository, although you set up a webhook | Only an event in the last 15 minutes counts. Check the deliveries of the App, the secret and the address `<public_url>/api/webhook` |

Short answers to other questions are in the [FAQ](24-faq.md). Still stuck? Open an issue with the command, what it printed (without the token) and `mitoshi version`. For a team server, `mitoshi support-bundle` writes one file with what a maintainer asks for, without your secrets and names ([support-bundle](10-cli-tui-mcp.md#support-bundle)). Send that one in private, not in the issue.
