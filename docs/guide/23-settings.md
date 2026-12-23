# Settings

**Settings** (`g` then `s`) is one page with four tabs: General, Detection, Connections and Security. A tab that holds several pages has a switch at the end of the tabs. Every page has its own address, such as `/settings/data`, so you can link to one, and so has every setting (`/settings/data?at=<name>`): **Find a setting**, on every page, takes you to it. Changes to followed repositories, polling, detectors and thresholds are written to the `mitoshi.yaml` in use and applied to the running server.

## Tabs

| Page | What you do there |
|---|---|
| **General**, Repositories | Add a repository (follow it) by its name or its address, after a check that the token can read it, take one away (unfollow it), and star favourites. On your own machine it also lists the ones that Mitoshi follows because your token can read them |
| **General**, Display | Light or dark (dark mode), how close the rows stand, the GitHub requests in the menu, the time zone, how numbers and durations are written, and the time range and the refresh that a page opens with. Kept in this browser only, and applied at once |
| **General**, Server | How often GitHub is asked, how many earlier runs the detectors compare with, the store (kind and path), how long runs, samples, logs and the audit log are kept, the caches of the server and of this browser with a button to clear each, the state of the configuration file (when it was read, the line of a mistake, the keys that wait for a start), and how people sign in: on your own machine nobody has to |
| **Detection**, Detectors | Turn a detector on or off and tune its numbers. Each number has a name, its unit, the usual range and the default, and the row of the detector says how many of the last 30 finished runs the detector flags, or would flag with what you typed. An empty box goes back to the default |
| **Detection**, CI prices | Administrators only: the multiplier and the dollars per minute of each runner class, and the self-hosted rate, that price the [CI cost](25-ci-cost.md) page. Saves are versioned and audited |
| **Connections**, Tokens | Where the GitHub token comes from, its permissions (scopes) and rate limit, the token of the sampler and the tokens for scripts. Values are never shown |
| **Connections**, Organizations | Administrators only, when the server discovers repositories: tick the owners to show (with their repository counts) or choose **Every one**. Saved, audited and applied at once to the sidebar, fleet pages and polling; read-only with the reason when `--org` or `discover.orgs` fixes it. See [which repositories appear](33-which-repositories-appear.md#choose-the-repositories) |
| **Connections**, Integrations | AI clients, the GitHub App and its events, the destinations of alerts, and how each repository is read: [data sources](22-data-sources.md) |
| **Connections**, Extensions | On a local server, and for administrators of a team server: the [extensions](31-extensions.md) that are installed, each with a switch, what it adds and did, what is wrong and where; **Read it now**, and templates to copy |
| **Security**, Access | Administrators of a team server only: who is signed in, with the role of each person, the line it came from and **Sign out**; the lines that say who may read what, changed in place and saved at the foot; **Check a person**, before they ever sign in; service accounts and the tokens of everyone; the ways to sign in; and erasing a person, a repository or an organization. See [auth and access](07-auth-and-access.md) |
| **Security**, Policy | Administrators and auditors: the rules in the order of the policy file, each with who, where and what, what every role may do, and **Ask the policy** for a person and a repository. The rules are changed in the file |
| **Security**, Audit log | Administrators and auditors: what was done on this server, day by day, one sentence for each thing, such as "Ana opened the runs of vtc, 14 times". A line opens on the person, the action, the target, the request and the hash, each with a button that copies it. The filter takes who, what, to which repository or setting, the answer and the days. The foot says whether the log was changed and downloads what the filter shows. See [governance](../GOVERNANCE.md#audit-log) |
| **Security**, Compliance | Administrators and auditors: the version and the commit of this build, its list of parts with their licences, every library, and the documents a reviewer asks for |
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

Your own rules and destinations are edited on the page [Alerting](21-alerting.md). External detectors, the dashboard panels, `features`, the [Jira project](../CONFIG.md#issues) of new issues and the repositories with a [badge](../CONFIG.md#badges) are edited in `mitoshi.yaml`: see [configuration](08-configuration.md). Keys the page does not manage are left untouched when it saves.

The API behind the page is `GET` and `PATCH /api/settings`, described in [CONFIG.md](../CONFIG.md#repos-and-polling).
