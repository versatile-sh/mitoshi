<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-dark.svg">
    <img src="docs/assets/banner-hero-light.svg" alt="Mitoshi: see every GitHub Actions run, before it ends. A live x-ray with every job and step with its share of the run, resource use per step, shard balance, trends against history, and findings an AI agent can act on." width="100%">
  </picture>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-informational" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/go-1.27-informational" alt="Go 1.27">
</p>

<p align="center">
  <b><a href="#quick-start">Quick start</a></b> &nbsp;·&nbsp;
  <b><a href="#what-it-shows">What it shows</a></b> &nbsp;·&nbsp;
  <a href="#modes">Modes</a> &nbsp;·&nbsp;
  <a href="#team-server">Team server</a> &nbsp;·&nbsp;
  <a href="docs/README.md">Docs</a> &nbsp;·&nbsp;
  <a href="docs/CONTRACT.md">Contract</a>
</p>

Mitoshi (見通し, Japanese for visibility and foresight) lets you see every GitHub Actions run, before it ends. It is a live x-ray of runs for developers and the agents that work with them: every run, job and step with its share of the job, the CPU, memory and disk each step used, where the runner saturated, how well shards are balanced, whether a step got better or worse against its history, and findings an AI agent can act on. **Pre-release: no published release yet, see [Status](#status).**

<a id="what-it-is"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-what-it-is-dark.svg">
  <img src="docs/assets/section-what-it-is-light.svg" alt="What it is" width="100%">
</picture>

Mitoshi reads a run while it executes and after it ends, and shows what the GitHub run page does not: the percent of each job a step took, a progress estimate for the step under way, resource use per step, the sibling jobs of a matrix that finish far apart, and the trend of every step against earlier comparable runs. Detectors turn that into deterministic findings, each with its evidence, its baseline and a suggested fix.

It does not run anything for you, change your workflows or write to GitHub unless you opt in to a feature that does.

| For | You get | Start with |
|---|---|---|
| **A developer watching a run** | A live dashboard on your machine; the token stays in the binary | [Quick start](#quick-start) |
| **A team** | One server with webhooks, a GitHub App, storage, sign-in and an audit log | [Team server](#team-server) |
| **An agent or a pull request** | JSON, Markdown, a step summary, a comment and an MCP server | [Outputs](#outputs) |

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-architecture-dark.svg">
    <img src="docs/assets/diagram-architecture-light.svg" alt="How the parts connect. A GitHub source feeds a live poller. The poller feeds the engine, which runs the detectors and builds one view per run. The serve, watch, server, analyze and mcp commands all read that view. A sampler inside the job sends readings through a relay to the ingest of the poller or the server." width="100%">
  </picture>
</p>

<a id="what-it-shows"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-what-it-shows-dark.svg">
  <img src="docs/assets/section-what-it-shows-light.svg" alt="What it shows" width="100%">
</picture>

| Page | What you see |
|---|---|
| **Live runs** | Every run, job and step as it executes, with the percent of the job each step took and an ETA for the one under way |
| **Per-step CPU, RAM and disk** | With the sampler: CPU average and p95, memory peak, disk I/O wait and pressure per step, and where the runner saturated |
| **Diagnosis** | Failures cut out of the job logs with a hint each, and deterministic findings with their evidence and baseline |
| **Pipeline canvas** | Jobs as nodes joined by `needs:` edges in lanes, with the critical path marked |
| **Pull requests** | The state of each pull request's checks, wall time and resources, with its top findings |
| **Insights, now versus ideal** | Each finding says what happened, what it is compared with and the time or cost you would recover |
| **Cost** | Billed minutes at the hosted list price, per run, repository and time range |
| **Logs explorer** | Search the logs of completed jobs, ANSI stripped, and jump from a failure to its line |

Every page follows the repositories and time range chosen in the top bar. The tour of each page is in [the portal](docs/guide/03-the-portal.md).

<a id="why"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-why-dark.svg">
  <img src="docs/assets/section-why-light.svg" alt="Why not read the logs" width="100%">
</picture>

A run page tells you that a step took 14 minutes. It does not tell you what share of the job that was, whether the runner was out of memory or CPU while it ran, whether one shard of the matrix carried the others, or whether the step was already slower last week. Reading logs to answer those is manual and does not scale to a matrix of jobs or to an agent.

Mitoshi computes those answers once, from the run, the optional in-job readings and the history of the same workflow, and gives every consumer (dashboard, report, agent) the same view of them.

<a id="how-it-works"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-how-it-works-dark.svg">
  <img src="docs/assets/section-how-it-works-light.svg" alt="How it works" width="100%">
</picture>

1. A source reads runs, jobs and steps from the GitHub API, with ETag caching and rate-limit handling.
2. Optionally, a sampler inside the job records CPU, memory, disk and pressure readings and relays them live to the ingest.
3. The engine joins both with the history of the same workflow and runs every detector.
4. The result is one view per run: the dashboard, the JSON analysis, the Markdown and the MCP tools all read the same one.

The packages and their boundaries are in [docs/CONTRACT.md](docs/CONTRACT.md).

<a id="install"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-install-dark.svg">
  <img src="docs/assets/section-install-light.svg" alt="Install" width="100%">
</picture>

There is no published release yet, so `go install github.com/versatile-sh/mitoshi/cmd/mitoshi@latest` is not available. Build from source with Go 1.27:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
go build ./cmd/mitoshi
```

Releases will carry checksums, SBOMs and provenance; how to check them is in [docs/VERIFY.md](docs/VERIFY.md).

<a id="quick-start"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-quick-start-dark.svg">
  <img src="docs/assets/section-quick-start-light.svg" alt="Quick start" width="100%">
</picture>

```sh
./mitoshi serve --repo owner/name
./mitoshi watch <run-url>
./mitoshi analyze <run-url> --format md
./mitoshi tui --repo owner/name
./mitoshi mcp
```

| Command | Does |
|---|---|
| `serve` | Local dashboard of every run of the repositories you name, live |
| `watch` | The same, opened on one run URL |
| `analyze` | One run to JSON or Markdown; `--fail-on high` exits 1 on a finding at or above that severity |
| `tui` | The same live data inside the terminal |
| `mcp` | A read-only MCP server on stdio for agents |
| `run` | Records a local command as a run, see [local runs](#local-runs) |

The token comes from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`, in that order, and stays in the process. `serve` and `watch` print the local address of the dashboard.

<a id="modes"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-modes-dark.svg">
  <img src="docs/assets/section-modes-light.svg" alt="Modes" width="100%">
</picture>

| Mode | Command | What it does |
|---|---|---|
| **Low-profile polling** | `serve`, `watch` | Polls the GitHub API at the pace GitHub allows. Needs nothing in your workflows. Shows runs, jobs, steps, shares, trends and shard balance |
| **Expert, in-job sampler** | `sample` | Runs inside a job and adds CPU, memory, disk and pressure per step, saturation and the live progress of supported test runners. The [action](action/README.md) starts it |
| **Team server** | `server` | Webhooks, a GitHub App, memory, local-file or Postgres storage, SSO, OIDC sample ingest and an audit log |

<a id="sampler-action"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-sampler-action-dark.svg">
  <img src="docs/assets/section-sampler-action-light.svg" alt="Sampler action" width="100%">
</picture>

Add the sampler to a job to get CPU, memory, disk, network and pressure per step. Start it first, stop it last:

```yaml
permissions:
  contents: read
  actions: read

steps:
  - uses: versatile-sh/mitoshi/action@main
  - run: go test -json ./... | tee test.json
  - uses: versatile-sh/mitoshi/action@main
    if: always()
    with:
      command: stop
```

It samples every 2 s, costs under 1% of one core and under 20 MB, and never fails the job. Inputs, relays and permissions are in [the action README](action/README.md); pin the action to a commit SHA in your own workflows.

<a id="local-runs"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-local-runs-dark.svg">
  <img src="docs/assets/section-local-runs-light.svg" alt="Local runs" width="100%">
</picture>

```sh
mitoshi run -- go test ./...
mitoshi run --name ci --step "build=go build ./..." --step "test=go test ./..."
mitoshi run --workflow .github/workflows/ci.yml --job test
```

The dashboard shows local runs like any other, with step timings, samples and the trend against earlier local runs. Nothing leaves `127.0.0.1`. See [local runs](docs/guide/05-local-runs.md).

<a id="outputs"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-outputs-dark.svg">
  <img src="docs/assets/section-outputs-light.svg" alt="Outputs" width="100%">
</picture>

| Output | How |
|---|---|
| JSON | `analyze <run-url>` prints the analysis, stable and indented |
| Markdown | `analyze <run-url> --format md` |
| Step summary | `analyze <run-url> --summary` appends the Markdown to `$GITHUB_STEP_SUMMARY` |
| Pull request comment | `analyze <run-url> --comment` keeps one comment up to date; needs `pull-requests: write` |
| Exit status | `--fail-on <severity>` exits 1 when a finding at or above that severity exists |
| MCP | `mcp` is a read-only server on stdio with the tools `list_runs`, `get_run`, `analyze_run`, `get_findings` and `compare_runs` |

<a id="team-server"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-team-server-dark.svg">
  <img src="docs/assets/section-team-server-light.svg" alt="Team server" width="100%">
</picture>

`server --config <file>` runs one shared instance for a team: it receives GitHub webhooks, acts as a GitHub App with read-only permissions, stores history in Postgres, signs users in through GitHub OAuth, checks access per repository and appends every sign-in and administrative action to an audit log. Samplers push to it with the job's own OIDC token, so no shared secret sits in a workflow.

Who may see which repository, and how roles are granted, is specified in [docs/AUTHZ.md](docs/AUTHZ.md). Deployment (Docker Compose, Helm, systemd) is in [docs/DEPLOY.md](docs/DEPLOY.md).

<a id="auth-and-sso"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-auth-and-sso-dark.svg">
  <img src="docs/assets/section-auth-and-sso-light.svg" alt="Auth and SSO" width="100%">
</picture>

| Capability | Status |
|---|---|
| GitHub OAuth sign-in | Available |
| Any OpenID Connect provider (PKCE), then link one GitHub login | Available |
| Roles from IdP groups and an allow or deny policy file | Available |
| Audit log of sign-ins and repository reads; SCIM deprovision | Available |

A repository is served only when GitHub says the signed-in person can read it and the policy allows the action; the default answer is no. Local mode has no sign-in. Details: [auth and access](docs/guide/07-auth-and-access.md), [AUTHZ.md](docs/AUTHZ.md).

<a id="configuration"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-configuration-dark.svg">
  <img src="docs/assets/section-configuration-light.svg" alt="Configuration" width="100%">
</picture>

Mitoshi works with no configuration. Add `mitoshi.yaml` to the repository root, or pass any file with `--config`, to tune detectors, add your own rules, send notifications and lay out the dashboard:

```yaml
thresholds:
  PAR001: { ratio: 1.5, gap_s: 45 }
disable: [PAR004]
features: { prs: true, logs: true, diagnosis: true, graph: true }
```

Decoding is strict: an unknown key stops start-up and lists every problem as `file:line: message`. The reference is [docs/CONFIG.md](docs/CONFIG.md) and the JSON Schema is [docs/config.schema.json](docs/config.schema.json).

| Variable | Default | What it does |
|---|---|---|
| `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` | none | The GitHub token, read in this order; then `gh auth token` |
| `--api-url` | `https://api.github.com` | A GitHub Enterprise Server API URL |
| `--config` | `mitoshi.yaml` in the working directory | The configuration file |
| `server --config` | none | The team server's JSON config; an example is in `deploy/config/server.example.json` |

<a id="mcp-and-tui"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-mcp-and-tui-dark.svg">
  <img src="docs/assets/section-mcp-and-tui-light.svg" alt="MCP and terminal" width="100%">
</picture>

`mitoshi mcp` is a read-only MCP server on stdio with the tools `list_runs`, `get_run`, `analyze_run`, `get_findings` and `compare_runs`, so an agent reads the same view you do. `mitoshi tui` is a terminal dashboard of the same live data: no HTTP server, no port, and the token never leaves the binary. See [CLI, TUI and MCP](docs/guide/10-cli-tui-mcp.md) and [TUI.md](docs/TUI.md).

<a id="development-and-tests"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-development-and-tests-dark.svg">
  <img src="docs/assets/section-development-and-tests-light.svg" alt="Development and tests" width="100%">
</picture>

```sh
mise install
mise run check
```

The check runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

<a id="security-and-verification"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-security-and-verification-dark.svg">
  <img src="docs/assets/section-security-and-verification-light.svg" alt="Security and verification" width="100%">
</picture>

The token never reaches the browser and is never logged or stored. Text that comes from CI, such as step names and commit titles, is treated as untrusted data and escaped wherever it is shown. Nothing is executed on your behalf, and writing to GitHub is opt-in per feature.

| Document | For |
|---|---|
| [docs/SECURITY-MODEL.md](docs/SECURITY-MODEL.md) | Threat model, data inventory and controls |
| [docs/SECURITY-HOMOLOGATION.md](docs/SECURITY-HOMOLOGATION.md) | A checklist for teams that review it before approving it |
| [docs/VERIFY.md](docs/VERIFY.md) | How to verify a release: checksums, SBOMs and provenance |
| [SECURITY.md](SECURITY.md) | How to report a vulnerability |

<a id="documentation"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-documentation-dark.svg">
  <img src="docs/assets/section-documentation-light.svg" alt="Documentation" width="100%">
</picture>

The [guide](docs/README.md) walks through every feature, task by task:

| Start here | For |
|---|---|
| [Quick start](docs/guide/02-quick-start-local.md) | Your first run on `127.0.0.1:7788` |
| [The portal](docs/guide/03-the-portal.md) | Every page and panel |
| [Sampler action](docs/guide/04-sampler-action.md) | CPU, memory and disk per step |
| [Team server](docs/guide/06-team-server.md) | One shared instance |
| [Detectors and diagnosis](docs/guide/09-detectors-and-diagnosis.md) | Every finding |
| [CLI, TUI and MCP](docs/guide/10-cli-tui-mcp.md) | Every command and flag |

<a id="contributing"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-contributing-dark.svg">
  <img src="docs/assets/section-contributing-light.svg" alt="Contributing" width="100%">
</picture>

See [CONTRIBUTING.md](CONTRIBUTING.md). How the packages fit together: [docs/CONTRACT.md](docs/CONTRACT.md).

<a id="status"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-status-dark.svg">
  <img src="docs/assets/section-status-light.svg" alt="Status" width="100%">
</picture>

Mitoshi is pre-release. There is no published release, tag or prebuilt binary yet, so build from source ([Install](#install)) and leave the action's `version` input empty. No screenshots are published yet. Interfaces may change before the first release; [docs/CONTRACT.md](docs/CONTRACT.md) lists what is binding today.

<a id="license"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

MIT. See [LICENSE](LICENSE).
