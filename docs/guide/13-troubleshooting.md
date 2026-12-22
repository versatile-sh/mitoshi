# Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `no GitHub token found` | None of `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` is set and `gh auth token` fails. Run `gh auth login`: a `serve` that is running notices it and starts anew. After you export one, start Mitoshi again. `serve` without a token and without `--repo` shows only the runs of this machine |
| `it is already running on http://127.0.0.1:7788` | Open that address. For a second one, `mitoshi serve --addr 127.0.0.1:0` takes a free port |
| `another program uses 127.0.0.1:7788` | Choose another port with `--addr`; port 0 takes a free one |
| `a non-loopback --addr needs --allow-remote` | `serve` and `watch` bind to loopback by default. Add `--allow-remote` and use the one-time URL it prints, or use the [team server](06-team-server.md) |
| `mitoshi tui: stdout is not a terminal` | The TUI needs a terminal. Run it in one, not in a pipe |
| `say what to show` from `mitoshi tui` | Give at least one `--repo`, or the address of a run |
| `that is not the address of a run` | Use `https://github.com/<owner>/<repo>/actions/runs/<id>` |
| A request in the page fails and the terminal says nothing | Start with `--verbose`: it prints every request with its status |
| Rate limited (`429`, code `rate_limited`) | The GitHub API budget is used up. Wait `retry_after_s`, raise `--slow`, follow fewer repositories, or use a GitHub App on the team server |
| `too many requests from you` on a team server | The [limits of the server](../SECURITY-MODEL.md#limits-of-a-request). When it happens to everybody at once, the proxy in front is missing in `trusted_proxies` and all people count as one address |
| "GitHub did not find `owner/name`" at the top of the page | The name is mistyped, or the token cannot read it. Change it in Settings, General; the other repositories keep working |
| 404 on a repository you can open on GitHub | The token cannot read it, or on a team server the repository is not in `repos` or the policy denies it |
| The config stops start-up with `file:line: message` lines | Decoding is strict. Fix every listed line; compare with the [schema](../config.schema.json) |
| `declares external detectors; pass it with --config` | A file found by name never runs programs. Pass it explicitly with `--config` |
| `403 account link required` | On a team server with an identity provider, link your GitHub login at `/auth/link` first ([auth](07-auth-and-access.md)) |
| `401` on every call of a team server | No valid session. Sign in at `/auth/login` |
| Job log answers `409 not_ready` | GitHub serves a job log only after the job completes. Wait and reload |
| No CPU, memory or disk per step | The [sampler](04-sampler-action.md) did not run in that job, or it was not stopped (`command: stop` with `if: always()`). RES002 to RES004 are listed as skipped |
| Sampler warns about `checks: write` | Relay `checkrun` needs that permission. Add it, or use relay `none` and read the artifact |
| Matrix samples overwrite each other | Set `artifact-suffix` from the matrix values |
| The store directory is busy | One process may use a `file:` store. Stop the other process |
| Local run missing from the dashboard | `mitoshi run` and `serve` must share the same `--store` (default `~/.local/state/mitoshi`) |
| `/healthz` fails on the team server | Check the Postgres DSN and that `mitoshi_role` exists; read the server log for the migration error |
| Webhooks never arrive | Check the App's recent deliveries on GitHub, the `public_url`, the webhook secret and that the repository is in `repos` |
| A repository shows **Idle** or **No Actions** in Integrations | Idle: no run in progress and no push for 30 minutes, so polling sleeps and wakes on a push. No Actions: the repository has no workflows. Neither is an error; see [data sources](22-data-sources.md) |
| A repository is polled although you set up a webhook | The state is **Webhook** only while a verified delivery arrived in the last 15 minutes. Check the delivery list of the App, the secret and the URL `<public_url>/api/webhook` |
| Settings cannot be saved | The page is read only when the file or the server manages that section; it says why. Edit the file, or see [settings](23-settings.md) |

Quick answers are in the [FAQ](24-faq.md). Still stuck? Open an issue with the command, the output (token redacted) and `mitoshi version`. For a team server, `mitoshi support-bundle` writes one file with what a maintainer asks for, without your secrets and names ([support-bundle](10-cli-tui-mcp.md#support-bundle)); send it in private, not in the issue.
