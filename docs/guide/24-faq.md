# FAQ

Short answers, each with the page that says more. For an error message, start with [troubleshooting](13-troubleshooting.md).

## Using Mitoshi

**Do I have to sign in?**
Not on your own machine: `mitoshi serve` asks for no account and no password. When it may act on GitHub or answers other machines, it prints a link that lets one browser in for 30 days. Only a [team server](06-team-server.md) whose administrator added a way to sign in has a sign-in page. See [authentication and access](07-auth-and-access.md).

**Do I have to change my workflows?**
No. Mitoshi reads the runs from GitHub with your token and shows how long everything took, what waited, how it changed over time and why a run failed. Only for the CPU, memory and disk of each step do you add the [sampler](04-sampler-action.md), a small program that measures them inside the job.

**What does Mitoshi write to GitHub?**
Nothing, unless you ask for it. A GitHub App says in its manifest, the file it is created from, what it may do, and the one of Mitoshi asks for reading only. The sampler writes to GitHub in one case: when you let it send its measurements through a check run (`relay: checkrun`), which needs `checks: write`. With `relay: none` or `relay: otlp` it does not. See [security and verification](12-security-and-verification.md).

**Why does a repository say "Nothing happens there" or "Has no workflow"?**
In the first case nothing runs, nobody pushed in the last 30 minutes and nobody has the page open, so Mitoshi stopped asking GitHub about it. In the second the repository has no workflow. Both change by themselves with the next push; see [data sources](22-data-sources.md).

**Why is there no CPU or memory for a step?**
The sampler did not run in that job, or it was not stopped at the end. The checks that need its measurements are listed as skipped, so the run is not called healthy by mistake. See [concepts](14-concepts.md#samples).

**What is a shard?**
One part of a test suite that is split over several machines, so that the parts run at the same time. The run waits for the slowest one. Mitoshi shows it beside an even split: see [test results](27-end-to-end-tests.md).

**Can I use it without GitHub Actions?**
Yes, for what you run yourself. `mitoshi run` keeps a command, or a job of a workflow file, that runs on your machine as a run, and shows it on the same pages. See [local runs](05-local-runs.md).

**Where is my history kept?**
On your machine, in `~/.local/state/mitoshi/store`, when you use `serve`. A team server keeps it in memory, in a folder or in Postgres. See [what is kept](33-which-repositories-appear.md#what-is-kept) and [the team server](06-team-server.md#storage).

**How do I remove it?**
Delete the program and two folders: `rm ~/.local/bin/mitoshi` and `rm -rf ~/.local/state/mitoshi ~/.config/mitoshi`. It leaves no service and nothing in your repositories. See [remove it](02-quick-start-local.md#remove-it).

**How do I see Mitoshi data in Grafana?**
Turn on `exports.prometheus` or `exports.otlp` and import the dashboard from `deploy/grafana`. See [export](../EXPORT.md).

## Agents and AI

**Can an agent change anything through Mitoshi?**
No. An agent reads through the MCP server of Mitoshi, and that one only answers questions. See [agents and MCP](15-agents.md).

**Is the assistant on?**
Not unless the person who runs the server turns it on. Without it every page works the same. See [the AI assistant](18-ai-assistant.md).

## Team server and security

**Who can see which repository?**
A person sees a repository only when GitHub says that this person can read it and the rules of the server allow it too. The answer is no until both say yes. See [auth and access](07-auth-and-access.md) and [the authorization model](../AUTHZ.md).

**Can we sign in with Okta, Entra, Keycloak or Google?**
Yes. These four are prepared, and any other provider that speaks OIDC works too. Each person also connects one GitHub login. See [auth and access](07-auth-and-access.md).

**How do we upgrade?**
Back up Postgres, start the new image or program (it changes the database by itself when it starts) and check `/healthz` and `/readyz`. See [upgrades](../DEPLOY.md#upgrades).

**Is there a release I can download?**
No release is published yet. Until then the installer builds the newest code on your machine; see [quick start](02-quick-start-local.md), [releases](16-releases.md) and, later, [verify a release](../VERIFY.md).

**What does Mitoshi cost?**
Nothing: the code is under the MIT license. You pay for the machine and the database that you run it on.
