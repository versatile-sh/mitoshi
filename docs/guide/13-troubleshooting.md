# Troubleshooting

Begin with `mitoshi doctor`. It [tries](10-cli-tui-mcp.md#doctor) the configuration, the token, GitHub, the repository, the store and the address, and says what helps where something is wrong. If it finds nothing, look here for the message that you see, or for what is missing.

## Mitoshi does not start

| You see | What to do |
|---|---|
| The installer says `there is no published release yet` and what it needs | Until the first release it builds Mitoshi on your machine. Install what it names and run it again, or take a [container](02-quick-start-local.md#other-ways-to-install-it) |
| `mitoshi: command not found` | The program is in `~/.local/bin` and your shell does not look there. The installer prints the line that changes it; open a new terminal after it |
| `not signed in`, or `no GitHub token found` | Run `gh auth login`. A `serve` that is running notices it and goes on by itself. Mitoshi also takes a token from `MITOSHI_TOKEN`, `GH_TOKEN` or `GITHUB_TOKEN`: set one of them, then start Mitoshi again |
| `GitHub refuses the token` | It has expired, was revoked or was not copied whole. The message names the token and says how to get another one |
| `GitHub cannot be reached from this machine` | Look at your network. Behind a proxy set `HTTPS_PROXY`, and for GitHub Enterprise Server give `--api-url`. You see what was read before. When the network is back, an open page goes on by itself |
| `it is already running on http://127.0.0.1:7788` | Open that address. To start a second one, `mitoshi serve --addr 127.0.0.1:0` takes a free port |
| `another program uses 127.0.0.1:7788` | Choose another port with `--addr`; port 0 takes a free one |
| `can be reached from other machines. Add --allow-remote` | Only this machine can reach `serve` and `watch` at first. To let others in, add `--allow-remote` and use the one-time address that it prints, or set up a [team server](06-team-server.md) |
| `serve` runs in a container and the browser gets no answer | It listens inside the container only. Start it with `--addr 0.0.0.0:7788 --allow-remote`, as in the [quick start](02-quick-start-local.md#other-ways-to-install-it) |
| The folder of the store is in use | Only one Mitoshi at a time can use a folder. Stop the other one, or choose another folder with `--store` |
| Lines such as `file:line: message` | Each of them names a mistake in the configuration file. Correct them all; the [schema](../config.schema.json) says what may stand there |
| `declares external detectors; pass it with --config` | A configuration file that Mitoshi finds by its name never starts other programs. If you want that, name the file with `--config` |
| `mitoshi tui: this is not a terminal` | `tui` draws in a terminal. For a file or a pipe use `mitoshi analyze` |
| `this folder is no git repository; say what to show` from `mitoshi tui` | Only inside a clone it knows the repository. Give `owner/name`, or a run |
| `names no run` | [What may stand for a run](10-cli-tui-mcp.md#say-which-run): its address or number, a pull request such as `owner/name#12`, or `owner/name` |
| `GitHub knows no such run or repository, or this token may not see it` | The address is mistyped, or the token cannot read that repository. `gh auth status` shows the account; a private repository needs a token that may read it and its Actions |

## A page is empty or shows an error

| You see | What to do |
|---|---|
| "GitHub did not find `owner/name`" at the top of the page | The name is mistyped, or your token cannot read the repository. Correct it in Settings, General. The other repositories go on |
| "The token is not allowed to read the Actions runs of" a repository | A token that you made needs the right to read Actions, for that repository. The button beside the sentence leads to your tokens at GitHub: open the token, give it that right, then press **Try again** |
| "The single sign-on (SSO) of" an organization "has not let the token in yet" | Press **Allow the token on GitHub**, sign in there, then press **Try again**. See [the single sign-on of an organization](#the-single-sign-on-of-an-organization) |
| "GitHub does not let the token read the Actions runs of" a repository | The words after it are those of GitHub, and they say what the organization asks for: another kind of token, or a network that it knows |
| The runs of your organization are missing | The name at the top left says whose repositories you look at: switch to the organization. When it is not in that list, it may use [single sign-on](#the-single-sign-on-of-an-organization), or it is beyond [the 100 with the newest push](33-which-repositories-appear.md) |
| "No runs in this range" | Choose a longer time at the top right. A repository without a workflow has no runs at all; Settings, Integrations says so |
| 404 for a repository that you can open on GitHub | The token of Mitoshi cannot read it. On a team server, `repos` may not name it, or the rules of the server refuse it |
| "This took too long", or `504` with the code `timed_out` | GitHub answers slowly, or a large repository is read for the first time. What was read is kept and the page asks again by itself, so you can wait. When it stays, look at the state of GitHub and at the network between the server and GitHub |
| "No answer from GitHub" in place of a page, or "GitHub did not answer in time" in a panel | Mitoshi waits 30 seconds for each answer of GitHub and keeps trying. Look at the state of GitHub, then from the server whether it reaches the address of its API: a firewall or a proxy that drops the connection looks the same as a slow GitHub |
| `429` with the code `rate_limited` | The requests that GitHub allows in an hour are used up. Wait as many seconds as `retry_after_s` says. To need fewer, follow fewer repositories, raise `--slow`, or use a GitHub App on the team server |
| The log of a job answers `409 not_ready` | GitHub gives out the log of a job only when the job has ended. Wait, then load it again |
| A request in the page fails and the terminal says nothing | Start with `--verbose`: it prints every request with its status |
| "Nothing happens there" or "Has no workflow" in Settings, Integrations | Neither is an error. In the first case nothing runs and nobody pushed for 30 minutes, so Mitoshi waits for the next push. In the second there is no workflow to read. See [data sources](22-data-sources.md) |
| Settings cannot be saved | The page says why: the file or the server decides that part. Change the file, or see [settings](23-settings.md) |
| A local run is missing | `mitoshi run` and `serve` must use the same `--store` (`~/.local/state/mitoshi` when you change nothing) |

### The single sign-on of an organization

An organization with single sign-on (SSO, also called SAML) lets a token in only after you allowed it once. Until then its repositories are missing, and both the terminal and the page **Repositories** say how many organizations that are. When you name a repository of it, the page has a button that leads to the place where you allow the token. You can also do it yourself:

| Your token | What to do |
|---|---|
| Comes from `gh` | Open `https://github.com/orgs/<organization>/sso` in your browser and sign in, then run `gh auth login` again |
| Is one that you made, and begins with `ghp_` | Open [your tokens](https://github.com/settings/tokens), choose **Configure SSO** beside it, then **Authorize** beside the organization |
| Is one that you made, and begins with `github_pat_` | Such a token belongs to one owner. Make another one and choose the organization as its **Resource owner** |

Then press refresh at the top of the page. After a new sign-in with `gh`, or with another token, start Mitoshi again.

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
| `cannot read the keys that GitHub signs the tokens of jobs with`, in the log or as the `503` that a job gets | The server checks with these keys who sends measurements, and it cannot open the address that the log names. Run `mitoshi auth check` in the place where the server runs: it says whether the name, the network or the certificate is wrong. See what the server has to reach [without internet access](../DEPLOY.md#without-internet-access) |
| `certificate signed by unknown authority` | Your company signs the certificate of that address itself. Give the server [that authority](../DEPLOY.md#certificates-of-your-own-authority) |
| GitHub is still asked about a repository, although you set up a webhook | Only an event in the last 15 minutes counts. Check the deliveries of the App, the secret and the address `<public_url>/api/webhook` |

Short answers to other questions are in the [FAQ](24-faq.md). Still stuck? Open an issue with the command, what it printed (without the token) and `mitoshi version`. For a team server, `mitoshi support-bundle` writes one file with what a maintainer asks for, without your secrets and names ([support-bundle](10-cli-tui-mcp.md#support-bundle)). Send that one in private, not in the issue.
