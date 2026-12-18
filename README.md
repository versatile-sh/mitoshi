<p align="center"><b>versatile-actions</b></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

<p align="center">
  <b><a href="#quick-start">Quick start</a></b> &nbsp;·&nbsp;
  <b><a href="#usage">Usage</a></b> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="docs/CONTRACT.md">Contract</a>
</p>

A live x-ray of GitHub Actions runs for developers and the agents that work with them: every run, job and step with its share of the job, the CPU, memory and disk each step used, where the runner saturated, how well shards are balanced, whether a step got better or worse against its history, and findings an AI agent can act on.

<a id="what-it-is"></a>

<p align="center"><b>What it is</b></p>

versatile-actions reads a run while it executes and after it ends, and shows what the GitHub run page does not: the percent of each job a step took, a progress estimate for the step under way, resource use per step, the sibling jobs of a matrix that finish far apart, and the trend of every step against earlier comparable runs. Detectors turn that into deterministic findings, each with its evidence, its baseline and a suggested fix.

It does not run anything for you, change your workflows or write to GitHub unless you opt in to a feature that does.

| For | You get | Start with |
|---|---|---|
| **A developer watching a run** | A live dashboard on your machine, token never leaves the binary | [Quick start](#quick-start) |
| **A team** | One server with webhooks, a GitHub App, storage, SSO and an audit log | [Modes](#modes) |
| **An agent or a pull request** | JSON, Markdown, a step summary, a comment and an MCP server | [Outputs](#outputs) |

<a id="how-it-works"></a>

<p align="center"><b>How it works</b></p>

1. A source reads runs, jobs and steps from the GitHub API, with ETag caching and rate-limit handling.
2. Optionally, a sampler inside the job records CPU, memory, disk and pressure readings and relays them live.
3. The engine joins both with the history of the same workflow and runs every detector.
4. The result is one view per run: the dashboard, the JSON analysis, the Markdown and the MCP tools all read the same one.

The packages and their boundaries are in [docs/CONTRACT.md](docs/CONTRACT.md).

<a id="quick-start"></a>

<p align="center"><b>Quick start</b></p>

There is no published release yet, so `go install github.com/versatile-sh/versatile-actions/cmd/versatile-actions@latest` is not available. Build from source with Go:

```sh
git clone https://github.com/versatile-sh/versatile-actions
cd versatile-actions
go build ./cmd/versatile-actions
./versatile-actions watch <run-url>
```

`watch` opens the local dashboard on that run. The token comes from `VERSATILE_ACTIONS_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`, in that order, and stays in the process.

<a id="modes"></a>

<p align="center"><b>Modes</b></p>

| Mode | Command | What it does |
|---|---|---|
| **Low-profile polling** | `serve`, `watch` | Polls the GitHub API at the pace GitHub allows. Needs nothing in your workflows. Shows runs, jobs, steps, shares, trends and shard balance |
| **Expert, in-job sampler** | `sample` | Runs inside a job and adds CPU, memory, disk and pressure per step, saturation and the live progress of supported test runners |
| **Team server** | `server` | Webhooks, a GitHub App, memory, local-file or Postgres storage, SSO, OIDC sample ingest and an audit log |

<a id="usage"></a>

<p align="center"><b>Usage</b></p>

```sh
versatile-actions serve --repo owner/name
versatile-actions watch <run-url>
versatile-actions analyze <run-url> --format md
versatile-actions analyze <run-url> --fail-on high
versatile-actions mcp
```

<a id="outputs"></a>

<p align="center"><b>Outputs</b></p>

| Output | How |
|---|---|
| JSON | `analyze <run-url>` prints the analysis, stable and indented |
| Markdown | `analyze <run-url> --format md` |
| Step summary | `analyze <run-url> --summary` appends the Markdown to `$GITHUB_STEP_SUMMARY` |
| Pull request comment | `analyze <run-url> --comment` keeps one comment up to date; needs `pull-requests: write` |
| Exit status | `--fail-on <severity>` exits 1 when a finding at or above that severity exists |
| MCP | `mcp` is a read-only server on stdio with the tools `list_runs`, `get_run`, `analyze_run`, `get_findings` and `compare_runs` |

<a id="configuration"></a>

<p align="center"><b>Configuration</b></p>

| Variable | Default | What it does |
|---|---|---|
| `VERSATILE_ACTIONS_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` | none | The GitHub token, read in this order; then `gh auth token` |
| `--api-url` | `https://api.github.com` | A GitHub Enterprise Server API URL |

<a id="development-and-tests"></a>

<p align="center"><b>Development and tests</b></p>

```sh
mise install
mise run check
```

The check runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

<a id="security"></a>

<p align="center"><b>Security</b></p>

The token never reaches the browser and is never logged or stored. Text that comes from CI, such as step names and commit titles, is treated as untrusted data and escaped wherever it is shown. Nothing is executed on your behalf, and writing to GitHub is opt-in per feature. The details are in [docs/SECURITY-MODEL.md](docs/SECURITY-MODEL.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

<a id="contributing"></a>

<p align="center"><b>Contributing</b></p>

See [CONTRIBUTING.md](CONTRIBUTING.md). How the packages fit together: [docs/CONTRACT.md](docs/CONTRACT.md).

<a id="license"></a>

<p align="center"><b>License</b></p>

MIT. See [LICENSE](LICENSE).
