# Security policy

## Reporting a vulnerability

Report a vulnerability privately through GitHub: open the repository's **Security** tab and choose **Report a
vulnerability** ([private vulnerability reporting](https://github.com/versatile-sh/versatile-actions/security/advisories/new)).
Do not open a public issue, discussion or pull request for it. If the form is unavailable, open a public issue that asks
a maintainer to contact you, with no detail of the problem.

Include the affected version or commit, the command you ran, the steps to reproduce and the impact you observed. Never
include a real token: redact it before you send anything.

## What happens next

| Step | Target |
| --- | --- |
| Acknowledgement of the report | 3 business days |
| Triage: confirmed or not, severity (CVSS) and affected versions | 7 days |
| Fix released for a critical or high severity issue | 30 days |
| Fix released for a medium or low severity issue | 90 days |

The fix is prepared in a private fork of the advisory. The reporter is kept informed, can review the fix and is credited
in the advisory unless they ask not to be. Disclosure is coordinated: the advisory is published when the fixed release
is out, and no later than 90 days after the report unless the reporter and the maintainers agree otherwise.

## Supported versions

Only the latest release receives security fixes. Until the first release, only `main` is supported.

## Scope

In scope: the `versatile-actions` binary and every package of this repository, including the local server, the team
server, the sampler, the MCP server and the `analyze` command.

What the tool reads and keeps:

- **GitHub token.** It is read from `VERSATILE_ACTIONS_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`. In local
  mode it stays inside the binary: the dashboard never receives it, and it is never written to disk, logged or sent
  anywhere but the GitHub API host you configure. A report that shows a token reaching a browser, a log line, an error
  message, a stored record or a third party is in scope and treated as high severity.
- **CI text.** Job names, step names, commit titles and log lines are untrusted data. A way for them to run code, inject
  Markdown or HTML into the dashboard, a step summary or a pull request comment, or steer an agent through the findings
  or the MCP server is in scope.
- **Runner samples.** The sampler records resource readings and executable names only, never command lines, environment
  variables or file contents. Anything else it captures is a vulnerability.
- **Write access.** Reading is the default. Writing to GitHub (the check run of the sampler, the pull request comment)
  is opt-in per feature and needs the matching token permission.
- **Server mode.** Webhook signatures (HMAC, constant-time compare), OIDC token checks on sample ingest, sessions and
  the access checks are in scope.

The threat model is in [docs/SECURITY-MODEL.md](docs/SECURITY-MODEL.md).

Out of scope: vulnerabilities in GitHub itself, in a dependency with no reachable path from this code (report those
upstream), and attacks that need an already compromised runner or workstation.
