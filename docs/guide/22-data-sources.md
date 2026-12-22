# Data sources and integrations

A local `serve` reads GitHub for the page you open, for the refresh button and for an auto-refresh interval, and never on a timer, unless you start it with `--sync=background`. A page that was read before is shown from the store at once and checked behind. The team server is the opposite: webhooks first, plus a reconcile poll. The states below describe the two timer-driven paths, the team server and a local `--sync=background`.

Mitoshi reads a run either by polling the GitHub API or from a webhook delivery. The view is the same; the cost to your GitHub quota is not. **Settings, Integrations** (`#/settings/integrations`) shows which source each repository uses right now.

## The four states

| State | Meaning | What Mitoshi does |
|---|---|---|
| **Active** | The repository has workflows and recent activity | Polls every `polling.fast_s` (3 s) while a run is in progress. When nothing runs, the interval doubles from `polling.slow_s` (15 s) up to `polling.idle_max_s` (300 s), or 60 s while a browser is subscribed. Any change resets it |
| **Webhook** | A verified delivery arrived inside the hook window (`polling.hook_window_s`, default 15 minutes) | Stops polling the run list. A safety reconcile lists runs every `polling.reconcile_s` (default 600 s) |
| **Idle** | No run in progress, no push in the last 30 minutes and no browser watching | Sleeps. It asks GitHub only for the last push time and wakes on a new push |
| **No Actions** | The repository defines no workflows | Does not poll runs; it checks again for workflows every 6 hours or after a push |

A repository stays active unless Mitoshi knows it is idle or has no workflows. All polling uses ETags, so an unchanged answer is a free conditional request, and polling pauses for a minute while fewer than 100 requests remain of the rate limit.

Each row also shows the last delivery, the poll interval, the billed calls per hour (requests that returned a fresh body and use quota), the free conditional calls and the reads served from the store with no request. A note such as "paused near the rate limit" tells you why a repository is slower.

## Webhook first, polling as the fallback

A webhook is the cheap path, so a repository with a healthy webhook is read from deliveries and polled only for the slow safety reconcile. Mitoshi moves each repository between the two by itself:

- A verified delivery makes the repository **Webhook** and starts a window of `polling.hook_window_s` (default 900 s, 1 to 3600).
- Inside the window the run list is not polled; the only poll is the reconcile every `polling.reconcile_s`.
- When no delivery arrives for the whole window, the repository drops back to **Active** or **Idle** and polling resumes at its normal cadence. The next delivery moves it back.

```yaml
polling: { reconcile_s: 600, hook_window_s: 900 }
```

## Webhook health

**Settings, Integrations, Run data source** lists one row per repository above the states: **Healthy**, **Silent** (deliveries stopped, polling resumed), **Secret mismatch** (GitHub signs with a different secret than the server holds) or **No delivery**, with the last delivery, accepted and not applied counts, signature mismatches and the polling it falls back to. The same data is `GET /api/integrations/webhooks` and the MCP tool `get_webhook_health` ([agents and MCP](15-agents.md)). Counts reset on restart.

## Register the webhook from Settings

An administrator (`admin_settings`) can register or check the webhook of a repository without leaving the page. **Set up** creates the webhook, or rewrites the secret, events and active flag of the one that already points at this server, then asks GitHub to ping it; **Verify** only reads it and reports whether it is active, subscribed to every event and what its last delivery answered.

- The server needs a webhook secret and a GitHub credential that may manage hooks: a token with `admin:repo_hook` (`admin:org_hook` for an organization), or a GitHub App with the Webhooks read and write permission. Without it GitHub answers `404` and the page names the missing scope.
- The callback is `<public_url>/api/webhook`. A local `serve` has no public URL, so the page asks for one.
- The secret goes to GitHub and is never shown or logged. Every setup and verification is in the audit log (`webhook.setup`, `webhook.setup.done`, `webhook.setup.failed`, `webhook.verify`).

## Get a repository onto webhooks by hand

- Team server: register the App with the webhook URL `<public_url>/api/webhook` and subscribe it to `workflow_run`, `workflow_job`, `check_run` and `pull_request`. See [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).
- Local `serve`: set `MITOSHI_WEBHOOK_SECRET` (at least 16 bytes) before starting and forward deliveries with `gh webhook forward`. The repository returns to polling 15 minutes after the forward stops. See [Webhooks for a local serve](../DEPLOY.md#webhooks-for-a-local-serve).

## Local mode with gh webhook forward

```sh
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo o/r
gh webhook forward --repo=o/r --events=workflow_run,workflow_job,check_run,pull_request \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

- Start `serve` with the secret set (at least 16 bytes) or the endpoint answers `404`. The intake path is `/api/webhook` and the port is the one `serve` listens on (`7788` by default).
- The command creates a temporary webhook on the repository and GitHub removes it when the command exits. It needs admin rights on the repository.
- To test the endpoint without GitHub, replay the recorded deliveries: [E2E, step 8](../E2E.md#8-webhooks-and-the-team-server).

A missing or failed delivery is reported by the `OPS001` detector. Without an App it is inferred from timing and marked `inferred`.

## What else the page shows

| Panel | Content |
|---|---|
| MCP server | The command to add it to a client, a snippet per client and the connected sessions with their last tool call. The tools are the read-only set in [agents and MCP](15-agents.md) |
| GitHub | Whether an App is configured (id and installation), whether OAuth sign-in is on and whether the webhook is receiving, with a summary of recent deliveries. A local server explains that it uses your token |
| Run sources | The states above, per repository |
| Notification sinks | The configured sinks, by host only; edit them on the page [Alerting](21-alerting.md) |

Settings, **Connections**, Tokens repeats the run data source and shows where the GitHub token comes from, its rate limit and the sampler ingest token. Token values are never shown.

See also [Concepts](14-concepts.md#data-sources-polling-and-webhooks) and [local runs](05-local-runs.md).
