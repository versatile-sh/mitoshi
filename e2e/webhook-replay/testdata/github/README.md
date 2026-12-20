# Real GitHub deliveries

Each file is a GitHub webhook body, named `<event>.<action>.json`. No signature or header is stored.

## Captured deliveries

Captured on 2026-12-20 from `versatile-sh/mitoshi` with `gh webhook forward`, unchanged. Every fixture is a real delivery:

- `workflow_run.requested.json`
- `workflow_run.in_progress.json`
- `workflow_job.queued.json`
- `workflow_job.in_progress.json`
- `workflow_job.completed.json`
- `check_run.created.json`
- `check_run.completed.json`
- `pull_request.opened.json`
- `pull_request.synchronize.json`
- `workflow_run.completed.json`
