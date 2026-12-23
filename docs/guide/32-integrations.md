# Integrations

Every tool that Mitoshi reads from or sends to, by group, with the page that sets it up. Only GitHub Actions is needed. The rest is off until you turn it on in your own configuration.

The names below belong to their owners. Mitoshi is an independent project: a name says what the data comes from or where it goes, not that its owner endorses Mitoshi.

Most of the logos on our site come from [Simple Icons](https://simpleicons.org) (CC0 1.0). The one of OpenTelemetry is by the OpenTelemetry Authors (CC BY 4.0), and the one of Playwright comes from its package (Apache-2.0). Microsoft Teams, Microsoft Entra ID and VS Code have a plain icon on purpose, because Microsoft does not allow its logos without a licence.

## Runs

| Tool | What it does |
| --- | --- |
| [GitHub Actions](22-data-sources.md) | Runs, jobs, steps and logs, read with your token or a read-only GitHub App |
| [GitHub Enterprise Server](19-enterprise.md#deployment) | The same, from the API address of your own server |
| [GitHub webhooks](22-data-sources.md#webhook-first-polling-as-the-fallback) | Each change of a run as it happens, with polling as the fallback |
| [Sampler action](04-sampler-action.md) | CPU, memory, disk and processes of a job, step by step |
| [Local runs](05-local-runs.md) | Commands and workflow jobs that you run on your own machine |
| [vtc](26-vtc.md) | Test plans, cache results and timings, and timings back to it for the balance of the shards |

## Tests

Read from the artifacts your workflow uploads. No key and no recording service.

| Tool | What it brings |
| --- | --- |
| [Playwright](27-end-to-end-tests.md#playwright) | Attempts, steps, screenshots, videos and traces |
| [Cypress](27-end-to-end-tests.md#cypress) | The state of each attempt, screenshots and videos, and the steps with [our recorder](27-end-to-end-tests.md#record-the-steps-of-a-cypress-test) |
| [Go, pytest, Jest, Vitest, Node.js, Java, .NET, Rust, RSpec and more](27-end-to-end-tests.md#every-other-stack) | The report that the tool already writes |
| [Anything that writes JUnit](27-end-to-end-tests.md#only-junit) | Results, times and messages |

## Sign-in

For the team server. Several can be active at once. Mitoshi on your own machine needs none.

| Provider | Setup |
| --- | --- |
| GitHub | [OAuth app](../AUTH-PROVIDERS.md#github) |
| Okta | [OpenID Connect](../AUTH-PROVIDERS.md#okta), and accounts through SCIM |
| Keycloak | [OpenID Connect](../AUTH-PROVIDERS.md#keycloak) |
| Microsoft Entra ID | [OpenID Connect](../AUTH-PROVIDERS.md#microsoft-entra-id), and accounts through SCIM |
| Google Workspace | [OpenID Connect](../AUTH-PROVIDERS.md#google) |
| Auth0, PingOne, OneLogin, JumpCloud, authentik, ZITADEL, GitLab, Amazon Cognito, AD FS | [One section each](../AUTH-PROVIDERS.md) |
| Any other issuer | [Plain OpenID Connect](../AUTH-PROVIDERS.md#any-other-provider) |

## Alerts

| Tool | What it gets |
| --- | --- |
| [Slack](21-alerting.md#destinations) | Failures, regressions, findings and tests that broke |
| [Microsoft Teams](21-alerting.md#destinations) | The same events |
| [PagerDuty](../EXPORT.md#incident-tools) | An incident that closes itself when the workflow is green again |
| [Opsgenie](../EXPORT.md#incident-tools) | The same, as an alert |
| [incident.io](../EXPORT.md#incident-tools) | The same, as an alert event |
| [Webhook](21-alerting.md#destinations) | Signed JSON for anything of your own |

## Metrics and logs

| Tool | What it gets |
| --- | --- |
| [Prometheus](../EXPORT.md#prometheus) | The series of every repository on `/metrics` |
| [OpenTelemetry](../EXPORT.md#otlp) | Each run as a trace, and the same metrics, over OTLP |
| [Grafana](../EXPORT.md#grafana-dashboard) | A dashboard and alert rules to import |
| [Syslog, HTTPS or OpenTelemetry logs](../GOVERNANCE.md#audit-stream) | The audit log, as it is written |

## Agents

| Client | Setup |
| --- | --- |
| [Claude Code, Claude Desktop, Cursor and VS Code](15-agents.md#register-the-server-in-a-client) | The read-only MCP server, on your machine or over HTTP |
| [Any other MCP client](10-cli-tui-mcp.md#mcp) | The same server, on stdio or HTTP |

## Your own

A folder is an [extension](31-extensions.md): it adds detectors, test readers, destinations of alerts, panels, runner prices or links while Mitoshi runs.
