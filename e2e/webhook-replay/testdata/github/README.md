# Real-shaped GitHub deliveries

Each file is a GitHub webhook payload copied unchanged from the official examples of [octokit/webhooks](https://github.com/octokit/webhooks), licensed MIT. Name is `<event>.<action>.json`.

| File | Source (`payload-examples/api.github.com/`) |
| --- | --- |
| `workflow_run.requested.json` | `workflow_run/requested.payload.json` |
| `workflow_run.completed.json` | `workflow_run/completed.payload.json` |
| `workflow_job.queued.json` | `workflow_job/queued.payload.json` |
| `workflow_job.in_progress.json` | `workflow_job/in_progress.payload.json` |
| `workflow_job.completed.json` | `workflow_job/completed.success.with-organization.payload.json` |
| `check_run.completed.json` | `check_run/completed.payload.json` |
| `pull_request.opened.json` | `pull_request/opened.payload.json` |
| `pull_request.synchronize.json` | `pull_request/synchronize.payload.json` |

octokit publishes no `workflow_run` `in_progress` example, so that action is not covered.

MIT, Copyright (c) 2019 Octokit contributors: https://github.com/octokit/webhooks/blob/main/LICENSE.md
