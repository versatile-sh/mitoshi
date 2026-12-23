# FAQ

Short answers, each with the page that holds the detail. For an error message, start with [troubleshooting](13-troubleshooting.md).

## Using Mitoshi

**Do I have to sign in?**
Not on your own machine: `mitoshi serve` asks for no account and no password. When it may act on GitHub or answers other machines, it prints a link that lets one browser in for 30 days. Only a [team server](06-team-server.md) whose administrator added a way to sign in has a sign-in page. See [authentication and access](07-auth-and-access.md).

**Do I have to change my workflows?**
No. Local mode reads the GitHub API with your token and shows durations, shard balance, trends and failures with nothing added to a workflow. Add the [sampler](04-sampler-action.md) only when you want CPU, memory and disk per step.

**What does Mitoshi write to GitHub?**
Nothing by default. The App manifest requests read-only permissions. The sampler relay `checkrun` writes a check run and needs `checks: write`; use relay `none` or `otlp` to avoid it. See [security and verification](12-security-and-verification.md).

**Why does a repository show Idle or No Actions?**
Idle means nothing runs, there was no push in the last 30 minutes and no browser is watching, so Mitoshi stopped polling it. No Actions means the repository defines no workflows. Both wake up by themselves; see [data sources](22-data-sources.md).

**Why is there no CPU or memory for a step?**
The sampler did not run in that job or was not stopped. The detectors that need samples list themselves as skipped instead of reporting a healthy run. See [concepts](14-concepts.md#samples).

**Can I use it without GitHub Actions?**
`mitoshi run` records commands or a workflow job on your machine as local runs and shows them in the same portal. See [local runs](05-local-runs.md).

**Where is my history kept?**
Local `serve` keeps it in `file:$XDG_STATE_HOME/mitoshi/store` by default. A team server uses memory, a directory or Postgres. See [quick start](02-quick-start-local.md#keep-history) and [the team server](06-team-server.md#storage).

**How do I see Mitoshi data in Grafana?**
Turn on `exports.prometheus` or `exports.otlp` and import the dashboard from `deploy/grafana`. See [export](../EXPORT.md).

## Agents and AI

**Can an agent change anything through Mitoshi?**
The MCP server is read-only. See [agents and MCP](15-agents.md).

**Is the assistant on?**
Not unless the operator turns it on. Without it every page works the same. See [the AI assistant](18-ai-assistant.md).

## Team server and security

**Who can see which repository?**
A person sees a repository only when GitHub says they can read it with their own token and the policy allows it. The default answer is no. See [auth and access](07-auth-and-access.md) and [the authorization model](../AUTHZ.md).

**Can we sign in with Okta, Entra, Keycloak or Google?**
Yes, through any OIDC issuer, with presets for those four. Each person also links one GitHub login. See [auth and access](07-auth-and-access.md).

**How do we upgrade?**
Back up Postgres, roll out the new image or binary (migrations run at start) and check `/healthz` and `/readyz`. See [upgrades](../DEPLOY.md#upgrades).

**Is there a release I can download?**
No release is published yet. Install from source today; see [releases](16-releases.md) and, later, [verify a release](../VERIFY.md).

**What does Mitoshi cost?**
The code is under the MIT license. Running it costs the host and database you choose.
