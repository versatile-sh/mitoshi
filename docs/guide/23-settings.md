# Settings

**Settings** (`g` then `s`) is one page with four tabs: General, Detection, Connections and Security. A tab that holds several pages has a switch at the end of the tabs. Every page has its own address, such as `#/settings/data`, so you can link to one. Changes to followed repositories, polling, detectors and thresholds are written to the `mitoshi.yaml` in use and applied to the running server.

## Tabs

| Page | What you do there |
|---|---|
| **General**, Repositories | Follow or unfollow repositories (adding one checks that the token can read it), set the fast and slow poll intervals, set how many history runs detectors compare with, star favourites, and see the state of the configuration file: when it was read, the line of a mistake, and the keys that wait for a start |
| **General**, Display | Theme, density, time zone, number and duration formats, default time range and default refresh. Kept in this browser only |
| **General**, Data | The store (kind and path), retention for runs, samples, logs and audit when the server exposes it, whether the sweep is enforced, the server caches, and buttons to clear the browser cache and the server caches |
| **Detection**, Detectors | Turn a detector on or off and tune its numbers. Each one has a name, its unit, the usual range and the default, and the card says how many of the last 30 finished runs the detector flags, or would flag with what you typed. An empty box goes back to the default |
| **Detection**, CI prices | Administrators only: the multiplier and the dollars per minute of each runner class, and the self-hosted rate, that price the [CI cost](25-ci-cost.md) page. Saves are versioned and audited |
| **Connections**, Tokens | Where the GitHub token comes from, its scopes and rate limit, the sampler ingest token, the run data source per repository and your session. Values are never shown |
| **Connections**, Organizations | Administrators only, when the server discovers repositories: tick the owners to show (with their repository counts) or choose Show all. Saved, audited and applied at once to the sidebar, fleet pages and polling; read-only with the reason when `--org` or `discover.orgs` fixes it. See [quick start](02-quick-start-local.md) |
| **Connections**, Integrations | MCP clients, the GitHub App and webhook, run sources and sinks: [data sources](22-data-sources.md) |
| **Connections**, Extensions | On a local server, and for administrators of a team server: the [extensions](29-extensions.md) that are installed, what each adds and did lately, what is wrong and where, a switch, **Read again**, and templates to copy |
| **Security**: Access, Policy, Audit log, Compliance | Administrators of a team server only: [auth and access](07-auth-and-access.md) and [governance](../GOVERNANCE.md) |
| **Assistant** | Administrators only, and only when the operator configured the assistant: the operator ceiling and the organization switches. See [the AI assistant](18-ai-assistant.md) |

## Where changes go

| Mode | Behaviour |
|---|---|
| `serve` with a config file | Edits rewrite the keys the pages manage (`repos`, `polling`, `thresholds`, `disable`, `rules`, `sinks`). Comments and ordering are kept and the write is atomic |
| `serve` with no file | The first save creates `$XDG_CONFIG_HOME/mitoshi/mitoshi.yaml` with mode 0600 |
| Read only | The page says why, for example that the file or the server manages the section |
| Team server with `platform.settings: database` | Bindings and the `detectors`, `polling` and `dashboard` sections are versioned in Postgres, and two editors cannot overwrite each other. See [governance](../GOVERNANCE.md#versioned-settings) |

The file may be changed by hand at the same time: the server follows it without a restart, and a save on the page reads it first, so neither overwrites the other. While the file has a mistake, the page says which line is wrong and saves nothing.

An invalid value is refused with the field named. A new repository is rejected when GitHub does not let the token read it.

## What stays in the file

Your own rules and sinks are edited on the page [Alerting](21-alerting.md). External detectors, the dashboard panels, `features`, the [Jira project](../CONFIG.md#issues) of new issues and the repositories with a [badge](../CONFIG.md#badges) are edited in `mitoshi.yaml`: see [configuration](08-configuration.md). Keys the page does not manage are left untouched when it saves.

The API behind the page is `GET` and `PATCH /api/settings`, described in [CONFIG.md](../CONFIG.md#repos-and-polling).
