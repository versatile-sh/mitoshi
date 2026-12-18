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
  <b><a href="#modes">Modes</a></b> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="#team-server">Team server</a> &nbsp;·&nbsp;
  <a href="docs/CONTRACT.md">Contract</a>
</p>

Mitoshi (見通し, Japanese for visibility and foresight) lets you see every GitHub Actions run, before it ends. It is a live x-ray of runs for developers and the agents that work with them: every run, job and step with its share of the job, the CPU, memory and disk each step used, where the runner saturated, how well shards are balanced, whether a step got better or worse against its history, and findings an AI agent can act on. **It has no published release yet: see [Install](#install).**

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
./mitoshi mcp
```

| Command | Does |
|---|---|
| `serve` | Local dashboard of every run of the repositories you name, live |
| `watch` | The same, opened on one run URL |
| `analyze` | One run to JSON or Markdown; `--fail-on high` exits 1 on a finding at or above that severity |
| `mcp` | A read-only MCP server on stdio for agents |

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

<a id="configuration"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-configuration-dark.svg">
  <img src="docs/assets/section-configuration-light.svg" alt="Configuration" width="100%">
</picture>

| Variable | Default | What it does |
|---|---|---|
| `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` | none | The GitHub token, read in this order; then `gh auth token` |
| `--api-url` | `https://api.github.com` | A GitHub Enterprise Server API URL |
| `server --config` | none | The team server's JSON config; an example is in `deploy/config/server.example.json` |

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

## Documentation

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

<a id="license"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

MIT. See [LICENSE](LICENSE).
