# Data sources and integrations

A local `serve` reads GitHub for the page you open, for the refresh button and for an auto-refresh interval, and never on a timer, unless you start it with `--sync=background`. A page that was read before is shown from the store at once and checked behind. The team server is the opposite: webhooks first, plus a reconcile poll. The states below describe the two timer-driven paths, the team server and a local `--sync=background`. Which repositories a local `serve` shows, and how much of your GitHub limit it may use, is in [which repositories appear](33-which-repositories-appear.md).

Mitoshi reads a run either by polling the GitHub API or from a webhook delivery. The view is the same; the cost to your GitHub quota is not. **Settings, Integrations** (`/settings/integrations`) says under **How each repository is read** what happens for each one right now.

## The four states

| State | The page says | Meaning | What Mitoshi does |
|---|---|---|---|
| **Active** | GitHub is asked every 15 seconds | The repository has workflows and recent activity | Polls every `polling.fast_s` (3 s) while a run is in progress. When nothing runs, the interval doubles from `polling.slow_s` (15 s) up to `polling.idle_max_s` (300 s), or 60 s while a browser is subscribed. Any change resets it |
| **Webhook** | GitHub sends its events | A verified delivery arrived inside the hook window (`polling.hook_window_s`, default 15 minutes) | Stops polling the run list. A safety reconcile lists runs every `polling.reconcile_s` (default 600 s) |
| **Idle** | Nothing happens there | No run in progress, no push in the last 30 minutes and no browser watching | Sleeps. It asks GitHub only for the last push time and wakes on a new push |
| **No Actions** | Has no workflow | The repository defines no workflows | Does not poll runs; it checks again for workflows every 6 hours, after a push or when somebody presses refresh |

A repository stays active unless Mitoshi knows it is idle or has no workflows. All polling uses ETags, so an unchanged answer is a free conditional request, and polling pauses for a minute while fewer than 100 requests remain of the rate limit.

On a server that reads on demand the page says "Read when you open a page or refresh" instead. Each row also says how many requests of your GitHub limit the repository used in the last hour; its tooltip counts the questions that had no news and used none, and the answers that came from the store. A repository that waits because few requests are left says so and stands first.

## Webhook first, polling as the fallback

A webhook is the cheap path, so a repository with a healthy webhook is read from deliveries and polled only for the slow safety reconcile. Mitoshi moves each repository between the two by itself:

- A verified delivery makes the repository **Webhook** and starts a window of `polling.hook_window_s` (default 900 s, 1 to 3600).
- Inside the window the run list is not polled; the only poll is the reconcile every `polling.reconcile_s`.
- When no delivery arrives for the whole window, the repository drops back to **Active** or **Idle** and polling resumes at its normal cadence. The next delivery moves it back.

```yaml
polling: { reconcile_s: 600, hook_window_s: 900 }
```

## Webhook health

**Events from GitHub**, under GitHub, says whether they are on, how many were taken and how many were refused since the server started. Under **How each repository is read** two troubles stand first, each with its reason: the last event came long ago, so GitHub is asked again (`stale`), and GitHub signs its events with another secret than the server holds, so they are refused (`misconfigured`). The same data is `GET /api/integrations/webhooks` and the MCP tool `get_webhook_health` ([agents and MCP](15-agents.md)). Counts reset on restart.

## Register the webhook from Settings

An administrator (`admin_settings`) can register or check the webhook of a repository without leaving the page. **Set up events**, on the row of the repository, creates the webhook, or rewrites the secret, events and active flag of the one that already points at this server, then asks GitHub to ping it. A repository whose events arrive has **Check events** instead: it only reads the webhook and says whether it is on, sends every event and what its last delivery answered.

A webhook that was set up earlier may not send everything that Mitoshi reads today. Its row says so, for example "GitHub sends its events, the last one 10 min ago, but no reviews.", and has **Add events**, which adds what is missing. Until then an open pull request shows a review with the next look at GitHub and not at once. To know this, the server reads the webhook of a repository once after each start, when an administrator opens the page. A webhook of an organization and the GitHub App are not checked: their events are changed at GitHub.

- The server needs a webhook secret and a GitHub credential that may manage hooks: a token with `admin:repo_hook` (`admin:org_hook` for an organization), or a GitHub App with the Webhooks read and write permission. Without it GitHub answers `404` and the page names the missing scope. A server without such a credential shows no buttons and says that the events are set up at GitHub.
- The callback is `<public_url>/api/webhook`. A local `serve` has no public URL, so the page has a box for one, **Address for GitHub**; it is used for the request and not kept.
- The secret goes to GitHub and is never shown or logged. Every setup and verification is in the audit log (`webhook.setup`, `webhook.setup.done`, `webhook.setup.failed`, `webhook.verify`).

## Get a repository onto webhooks by hand

- Team server: register the App with the webhook URL `<public_url>/api/webhook` and subscribe it to `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` and `membership`. See [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).
- Local `serve`: set `MITOSHI_WEBHOOK_SECRET` (at least 16 bytes) before starting and forward deliveries with `gh webhook forward`. The repository returns to polling 15 minutes after the forward stops. See [Webhooks for a local serve](../DEPLOY.md#webhooks-for-a-local-serve).

## Local mode with gh webhook forward

```sh
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo o/r
gh webhook forward --repo=o/r --events=workflow_run,workflow_job,check_run,pull_request,pull_request_review,push \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

- Start `serve` with the secret set (at least 16 bytes) or the endpoint answers `404`. The intake path is `/api/webhook` and the port is the one `serve` listens on (`7788` by default).
- The open page of a run or a pull request goes on by itself while deliveries arrive: a job that starts or ends, a new title, a review. Mitoshi asks GitHub nothing for what a delivery says.
- The command creates a temporary webhook on the repository and GitHub removes it when the command exits. It needs admin rights on the repository.
- To test the endpoint without GitHub, replay the recorded deliveries: [E2E, step 8](../E2E.md#8-webhooks-and-the-team-server).

A missing or failed delivery is reported by the `OPS001` detector. Without an App it is inferred from timing and marked `inferred`.

## What else the page shows

| Part | Content |
|---|---|
| AI clients | What to give a client so that it reads Mitoshi over MCP, for each client; the clients that asked, with their last question; and what a client may ask, which is the read-only set in [agents and MCP](15-agents.md) |
| GitHub | The App this server signs in with (id and installation), or that it uses a token, the state of the events, and the address GitHub sends them to |
| Destinations | How many places hear of a run (`sinks` in the configuration file), with the way to the page [Alerting](21-alerting.md) |

Settings, **Connections**, Tokens shows where the GitHub token comes from, its rate limit and the sampler ingest token. Token values are never shown.

See also [Concepts](14-concepts.md#data-sources-polling-and-webhooks) and [local runs](05-local-runs.md).
