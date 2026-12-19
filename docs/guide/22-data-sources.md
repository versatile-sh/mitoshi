# Data sources and integrations

Mitoshi reads a run either by polling the GitHub API or from a webhook delivery. The view is the same; the cost to your GitHub quota is not. **Settings, Integrations** (`#/settings/integrations`) shows which source each repository uses right now.

## The four states

| State | Meaning | What Mitoshi does |
|---|---|---|
| **Active** | The repository has workflows and recent activity | Polls every `polling.fast_s` (3 s) while a run is in progress. When nothing runs, the interval doubles from `polling.slow_s` (15 s) up to `polling.idle_max_s` (300 s), or 60 s while a browser is subscribed. Any change resets it |
| **Webhook** | A verified delivery arrived in the last 15 minutes | Stops polling the run list. A safety reconcile lists runs every `polling.reconcile_s` (default 600 s) |
| **Idle** | No run in progress, no push in the last 30 minutes and no browser watching | Sleeps. It asks GitHub only for the last push time and wakes on a new push |
| **No Actions** | The repository defines no workflows | Does not poll runs; it checks again for workflows every 6 hours or after a push |

A repository stays active unless Mitoshi knows it is idle or has no workflows. All polling uses ETags, so an unchanged answer is a free conditional request, and polling pauses for a minute while fewer than 100 requests remain of the rate limit.

Each row also shows the last delivery, the poll interval, the billed calls per hour (requests that returned a fresh body and use quota), the free conditional calls and the reads served from the store with no request. A note such as "paused near the rate limit" tells you why a repository is slower.

## Get a repository onto webhooks

- Team server: register the App with the webhook URL `<public_url>/api/webhook` and subscribe it to `workflow_run`, `workflow_job`, `check_run` and `pull_request`. See [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).
- Local `serve`: set `MITOSHI_WEBHOOK_SECRET` (at least 16 bytes) before starting and forward deliveries with `gh webhook forward`. The repository returns to polling 15 minutes after the forward stops. See [Webhooks for a local serve](../DEPLOY.md#webhooks-for-a-local-serve).

A missing or failed delivery is reported by the `OPS001` detector. Without an App it is inferred from timing and marked `inferred`.

## What else the page shows

| Panel | Content |
|---|---|
| MCP server | The command to add it to a client, a snippet per client and the connected sessions with their last tool call. The tools are the read-only set in [agents and MCP](15-agents.md) |
| GitHub | Whether an App is configured (id and installation), whether OAuth sign-in is on and whether the webhook is receiving, with a summary of recent deliveries. A local server explains that it uses your token |
| Run sources | The states above, per repository |
| Notification sinks | The configured sinks, by host only; edit them in the file ([alerting](21-alerting.md)) |

Settings, **Tokens and connection** repeats the run data source and shows where the GitHub token comes from, its rate limit and the sampler ingest token. Token values are never shown.

See also [Concepts](14-concepts.md#data-sources-polling-and-webhooks) and [local runs](05-local-runs.md).
