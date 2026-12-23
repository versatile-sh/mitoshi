# Authentication and access

This applies to `mitoshi server`. In local mode (`serve`, `watch`, `tui`) there is no sign-in: the server listens on loopback and uses your own token. The authorization model is specified in [AUTHZ.md](../AUTHZ.md).

## What exists today

| Capability | How |
|---|---|
| Sign in with GitHub OAuth | `github.client_id`, `client_secret_env` and `session_key_env`; PKCE on the browser flow |
| Several providers at once | `auth.providers`: `github`, any `oidc` issuer, or a preset (Okta, Keycloak, Entra ID, Google, Auth0, PingOne, OneLogin, JumpCloud, authentik, ZITADEL, GitLab, Amazon Cognito, AD FS). The login page lists one button each |
| A check before anybody signs in | `mitoshi auth check --config <file>` tests each provider and says what to fix |
| A second factor | `require` on a provider refuses a sign-in without the `acr` or `amr` that you name, or one that is too old |
| Sign-out at the provider | `logout: provider` ends both sessions; a sign-out at the provider ends the session here ([AUTH.md](../AUTH.md#sign-out)) |
| Keys and secrets from files | `session_key_file`, `client_secret_file` and the SCIM token file are read again when they change ([AUTH.md](../AUTH.md#keys-that-rotate)) |
| Roles from bindings | `auth.bindings` maps an IdP group, a GitHub team, a GitHub organization or a verified email domain to `viewer`, `maintainer`, `admin` or `auditor`, optionally per repository glob. No match means no access |
| Roles and rules from a policy file | `policy_file`; an allow and deny engine on top of the roles |
| Access page | **Settings, Access** shows who is signed in and the binding that gave each role, signs a person out, changes the bindings line by line (with `auth.bindings_file` they survive a restart), and checks what a person would get before they sign in |
| Terminal sign-in | `mitoshi login --server <url>` runs the GitHub device flow through the team server |
| Audit log | Sign-ins, denials, reads and administrative actions; see [audit and governance](../GOVERNANCE.md). It can also [go to your SIEM](../GOVERNANCE.md#audit-stream) as it is written |
| SCIM 2.0 provisioning | `scim_token_env`; Okta and Entra ID create, update, deactivate and delete users and groups; deactivation ends the sessions of the person; `scim_group_roles` maps a group to a role |
| Shared sessions | `platform.mode: ha` keeps sessions in Postgres so a restart signs nobody out |

Provider fields, binding fields, session refresh and session lifetime are specified in [AUTH.md](../AUTH.md). The legacy single `identity` block below still works; it cannot be combined with `auth.providers`.

## How access is decided

A repository is served only when both checks pass on every request. GitHub must say the signed-in person can read it (checked with that person's own token, cached at most 60 s), and the policy must allow the action. The App installation token does not answer for a person, except on the repositories that a binding opens to [people without a GitHub account](#people-without-a-github-account). The default answer is no.

## Providers

Any OpenID Connect issuer works. The single-provider form below uses the `identity` block; for several providers or presets use `auth.providers` ([AUTH.md](../AUTH.md#providers)). Configure it in the server config:

```json
{
  "identity": {
    "provider": "oidc",
    "issuer": "https://idp.example.com/realms/acme",
    "client_id": "mitoshi",
    "client_secret_env": "MITOSHI_IDP_SECRET",
    "groups_claim": "groups",
    "scopes": ["openid", "email", "profile"],
    "scim_token_env": "MITOSHI_SCIM_TOKEN"
  },
  "policy_file": "/etc/mitoshi/policy.json"
}
```

To also give roles through SCIM groups, add `"scim_group_roles": [{"group": "Platform Admins", "role": "admin"}]` to the `identity` block; it needs `auth.bindings` or `auth.bindings_file`. The endpoint is `<public_url>/scim/v2`, see [AUTHZ.md](../AUTHZ.md#scim-provisioning-optional).

The exact fields to fill at Okta, Keycloak, Entra ID, Google and ten more are in [AUTH-PROVIDERS.md](../AUTH-PROVIDERS.md). No provider is required: a team server works with GitHub alone, and `mitoshi serve` has no sign-in.

Register two redirect URIs. The provider gets `<public_url>/auth/callback`. The GitHub OAuth App gets `<public_url>/auth/link/callback` with `oidc`, or `<public_url>/auth/callback` with `github`. With an IdP the person must also link one GitHub login before any repository answers; until then the answer is `403 account link required`.

## Roles and policy

| Role | Actions |
|---|---|
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | viewer plus `export` (Markdown analysis, job logs), `use_ai`, `act_github` and `share_dashboards` (share, change and delete the [dashboards](03-the-portal.md#the-dashboard) that everybody sees; each time stands in the audit log) |
| `admin` | maintainer plus `admin_audit`, `admin_access`, `admin_settings`, `admin_ai` and `admin_erasure` |
| `auditor` | `admin_audit` only |

A minimal `policy.json` that gives the group `engineering` maintainer access to one owner:

```json
{
  "version": 1,
  "roles": { "maintainer": ["engineering"] },
  "rules": [
    { "id": "engineering", "effect": "allow",
      "subject": { "roles": ["maintainer"] }, "resource": { "owners": ["acme"] } }
  ]
}
```

Any matching `deny` wins, otherwise the first matching `allow` decides, otherwise deny. Unknown fields are refused at load. The policy is read at start, so restart to change it. All rule fields, more examples and the bypass analysis are in [AUTHZ.md](../AUTHZ.md).

## Role bindings

A binding gives one role to everyone who matches one condition at one provider.

```json
{
  "auth": {
    "bindings": [
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "engineering", "role": "maintainer", "repos": "acme/*"}
    ],
    "bindings_file": "/var/lib/mitoshi/bindings.json"
  }
}
```

A person gets the roles of every matching binding, and GitHub read access is still required for each repository. Bindings are re-evaluated at most every 5 minutes, so a removed team member loses the session on the next request after that. Fields and rules: [AUTH.md](../AUTH.md#bindings).

### People without a GitHub account

Testers and managers often have no GitHub seat. Add `"without_github": true` to a binding, or switch **Without a GitHub account** on in its line on **Settings, Access**, and the people it matches read the runs of the repositories it names:

```json
{"provider": "okta", "group": "testers", "role": "viewer", "repos": ["acme/site"], "without_github": true}
```

It is off by default. It needs the GitHub App, a company provider, the role `viewer` and each repository by its full name. They read runs, timings, tests and diagnosis. They do not get source text, raw logs, exports, API tokens or any action, and each read is in the audit log with `via=github-app`. An administrator can open only a repository that their own GitHub account reads. Read what you accept before you turn it on: [AUTHZ.md](../AUTHZ.md#people-without-a-github-account).

## Terminal sign-in

```sh
mitoshi login --server https://actions.example.org
```

The command runs the GitHub device flow through the server and saves a signed session under `$XDG_CONFIG_HOME/mitoshi/keyring/`. `mitoshi tui --server`, `analyze --server`, `token --server` and `logout --server` use it. It needs GitHub as a sign-in method of the server.

## Machines

Samplers authenticate with the job's OIDC token (`oidc.issuer`, `oidc.audience`) and never receive a user session. Webhooks are verified by HMAC.

## Sharing a local server

`serve --addr 0.0.0.0:7788` is refused without `--allow-remote`. With it, the server prints a one-time URL (`/?access=...`); opening it signs that browser in for 30 days, also when the server restarts. A server on `127.0.0.1` asks for the same when it may [act on GitHub](../CONFIG.md#github-actions).

The URL works for one browser, and the robot of a chat that looks at it for a [card](03-the-portal.md#the-card-of-a-link) does not use it up. For another browser, start the server again: it prints a new URL, and the browsers that are signed in stay in. To sign all of them out, delete `browsers.json` in the state directory (`~/.local/state/mitoshi`) while the server is stopped. The file holds hashes, never what a browser sends. For more than one person use the team server.
