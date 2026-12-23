# Mitoshi documentation

Start with the guide. Each page is short and task oriented.

## Guide

| Page | Read it to |
|---|---|
| [What is Mitoshi](guide/01-what-is-mitoshi.md) | Know what it shows and the modes |
| [Quick start](guide/02-quick-start-local.md) | See your runs on `127.0.0.1:7788` |
| [The portal](guide/03-the-portal.md) | Understand every page and panel |
| [Sampler action](guide/04-sampler-action.md) | Add per-step CPU, memory and disk to a workflow |
| [Local runs](guide/05-local-runs.md) | Record commands you run on your machine |
| [Team server](guide/06-team-server.md) | Run one shared instance |
| [Auth and access](guide/07-auth-and-access.md) | Sign-in, identity providers, roles |
| [Configuration](guide/08-configuration.md) | Tune detectors, rules, sinks and the dashboard |
| [Detectors and diagnosis](guide/09-detectors-and-diagnosis.md) | Know every finding and failure kind |
| [CLI, TUI and MCP](guide/10-cli-tui-mcp.md) | Every command, flag and tool |
| [HTTP API](guide/11-api.md) | Call the API |
| [Security and verification](guide/12-security-and-verification.md) | Review and verify a release |
| [Troubleshooting](guide/13-troubleshooting.md) | Fix common problems |
| [Concepts](guide/14-concepts.md) | The words Mitoshi uses |
| [Agents](guide/15-agents.md), [Agent task guides](guide/17-agent-task-guides.md), [AI assistant](guide/18-ai-assistant.md) | Use the read-only MCP tools and the optional assistant |
| [Releases](guide/16-releases.md) | Install today and what a release will carry |
| [Enterprise](guide/19-enterprise.md) | Identity, audit, retention and deployment controls |
| [Quick start (team)](guide/20-quick-start-team.md) | Run one shared server with Docker Compose |
| [Alerting](guide/21-alerting.md) | Rules, sinks and thresholds |
| [Data sources](guide/22-data-sources.md) | Webhook, active, idle and no-Actions states |
| [Settings](guide/23-settings.md) | What each Settings tab changes |
| [FAQ](guide/24-faq.md) | Short answers |
| [CI cost](guide/25-ci-cost.md) | Billable minutes and cost per repository, workflow and runner class, and the price table |
| [vtc](guide/26-vtc.md) | Read vtc run records, show cache and flaky data, and give timings back to vtc |
| [Browser tests](guide/27-end-to-end-tests.md) | Playwright and Cypress results: retries, errors, media, shards and the history of each test |

## Reference

| Document | Holds |
|---|---|
| [CONTRACT.md](CONTRACT.md) | Packages, signatures, commands, HTTP API, sample transport |
| [CONFIG.md](CONFIG.md), [config.schema.json](config.schema.json) | The `mitoshi.yaml` reference and its schema |
| [EXPORT.md](EXPORT.md) | Prometheus CI metrics, OTLP export, incident sinks and the Grafana dashboard |
| [AUTHZ.md](AUTHZ.md) | The authorization model and policy file |
| [DEPLOY.md](DEPLOY.md) | Docker Compose, Helm, systemd, Render, Postgres, backups, upgrades |
| [AUTH.md](AUTH.md), [GOVERNANCE.md](GOVERNANCE.md) | Providers and bindings; audit, retention, policy, compliance |
| [DIAGNOSIS.md](DIAGNOSIS.md) | Log parsers, failure kinds, delivery issues |
| [LOCAL-RUNS.md](LOCAL-RUNS.md), [TUI.md](TUI.md) | Local runs and the terminal dashboard |
| [SECURITY-MODEL.md](SECURITY-MODEL.md), [SECURITY-HOMOLOGATION.md](SECURITY-HOMOLOGATION.md), [VERIFY.md](VERIFY.md), [DEPENDENCIES.md](DEPENDENCIES.md) | Security and supply chain |
| [VALIDATION.md](VALIDATION.md) | How the product is validated |
