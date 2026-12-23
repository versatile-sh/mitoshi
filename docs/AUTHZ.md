# Authorization model (server mode)

This page describes who may see what in `mitoshi server`: sign-in, account link, the policy file, the audit trail and the ways a request could try to get around them.

## Model in one paragraph

A person signs in with GitHub OAuth, or with a company identity provider (Okta, Keycloak, Entra ID, Google Workspace, or any OpenID Connect issuer; SAML through the provider's OIDC bridge). With an identity provider the person must also link one GitHub login. A repository is served only when **both** checks pass on every request: GitHub says the linked login can read the repository (checked with that user's own token, cached at most 60 s), and the organization policy allows the action. The GitHub App installation token never answers for a person, with one exception that is off until a binding asks for it: [people without a GitHub account](#people-without-a-github-account). The default answer is no.

## Simple mode

Without a policy file, inline policy or bindings, a GitHub-only server runs in simple mode: `access.default_role` (default `viewer`; `maintainer` or `none` also allowed) is the role of every signed-in person and `access.admins` adds `admin` for listed logins. The built-in role policy applies (each role allows its actions on every repository) after the GitHub read check, which stays the ceiling. See [AUTH.md](AUTH.md#simple-mode-no-bindings). Any policy, binding or OIDC provider switches it off.

## Configuration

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

| Field | Meaning |
| --- | --- |
| `identity.provider` | `github` (default) or `oidc` |
| `identity.issuer` | HTTPS issuer; discovery runs at `<issuer>/.well-known/openid-configuration` and its `issuer` must equal this value exactly. Use a tenant-specific issuer (Entra ID: `https://login.microsoftonline.com/<tenant>/v2.0`), never a multi-tenant `common` one |
| `identity.client_id`, `client_secret_env` or `client_secret_file` | The confidential client registered at the provider; the secret is read from the named environment variable, or from the file and again when it changes |
| `identity.groups_claim` | Name of the ID token claim that holds the groups, a list or a single string (default `groups`). At most 500 groups are read |
| `identity.scopes` | Must contain `openid` |
| `identity.require`, `identity.logout` | The sign-in level that is demanded, and whether a sign-out also ends the session at the provider ([AUTH.md](AUTH.md#a-second-factor)) |
| `identity.scim_token_env` or `identity.scim_token_file` | Optional. The bearer token of at least 32 bytes, in a variable or in a file with one token on each line; turns on the SCIM 2.0 endpoint under `/scim/v2` |
| `identity.scim_group_roles` | Optional list of `{"group", "role", "repos"}`. Everyone in the SCIM group with that `displayName` (case-insensitive) gets the role, limited to the `repos` globs when set. Needs the token and `auth.bindings` or `auth.bindings_file` |
| `policy_file` | Path of `policy.json`. Required with `oidc`; with `github` it adds the same rules on top of the GitHub permission check |

This is the short form for one provider. With `auth.providers` ([AUTH.md](AUTH.md#providers)) the provisioning is under `auth.scim` instead: `provider`, `token_env` or `token_file`, and `group_roles`. `provider` is the id of the provider whose people the directory holds, and may be left out when there is only one.

Register two redirect URIs: the provider gets `<public_url>/auth/callback`; the GitHub OAuth App gets `<public_url>/auth/link/callback` when the provider is `oidc`, or `<public_url>/auth/callback` when it is `github`. The policy file is read at start; restart to change it.

## Sign-in and link

1. `GET /auth/login` redirects to the provider with the authorization code flow, PKCE `S256`, a random `state` bound to a signed cookie, a random `nonce`, and `max_age=43200`.
2. `GET /auth/callback` exchanges the code (client secret and PKCE verifier) and verifies the ID token: signature (RS256 or ES256 with the keys of `jwks_uri`, rotation supported, no key under 2048 bits), `iss`, `aud` (and `azp` when several audiences), `exp`, `nbf`, `iat`, the `nonce`, a present `sub`, `auth_time` not older than 12 h, and the level of `require` when the provider has one ([AUTH.md](AUTH.md#a-second-factor)). The result is a **pre-link session** that lasts 10 minutes and reads nothing.
3. `GET /auth/link` starts a GitHub OAuth step bound to that pre-link session; `GET /auth/link/callback` finishes it. When a binding or a rule lets the account in, the server records the person (issuer and subject) with the GitHub login and issues a new **linked session** with a new id. A person can never be linked to a second login, and a login can never be claimed by a second person, until an administrator [releases the link](AUTH.md#release-a-github-account). The same subject at two issuers is two people. `links` in the policy file pins pairs ahead of time (key: IdP subject or verified email; value: GitHub login).
4. Until the link exists every repository endpoint answers `403 account link required`, before the repository is looked at. `/api/config` reports `"linked": false`.
5. Somebody whom a binding with `without_github` matches skips the link: they go to the dashboard with a whole session and see what that binding opens, and nothing else. When other bindings that need GitHub match them as well, the server offers the link first, and those roles wait for it.

The session lives at most 12 h (`session.ttl_minutes` changes it) and never beyond the IdP authentication time plus 12 h (`min(now + 12 h, auth_time + 12 h)`); after that the person signs in again. `require.max_age_minutes` makes both shorter. A sign-out, here or at the provider ([AUTH.md](AUTH.md#sign-out)), drops the session and purges that user's permission cache.

Email is used by the policy only when the token carries `email_verified: true`. Entra ID does not send that claim for most tenants, so write Entra rules on groups or on a claim you control, not on `email_domains`.

## People without a GitHub account

Testers and managers often have a company account and no GitHub seat. By default they see nothing, because the permission of GitHub is the ceiling and there is no GitHub account to ask about. A binding can make an exception for them:

```json
{ "provider": "okta", "group": "testers", "role": "viewer", "repos": ["acme/site", "acme/checkout"], "without_github": true }
```

**The decision.** For the repositories that this binding names, and only for those, the binding and a read of the GitHub App take the place of the read of the person. Everything else stays as it is: the `repos` allowlist, the policy with its deny rules, the audit trail, the limits.

| Rule | Why |
| --- | --- |
| Off by default, on per binding | Nobody gets in this way because of an upgrade. A review of the configuration finds every exception by the word `without_github` |
| Only for a `group` or an `email_domain` of a company provider | A GitHub team or organization needs a GitHub account anyway |
| Role `viewer` and no other: `read_runs`, `read_samples`, `read_analysis` | The rest changes something, leaves the server or costs money. No policy rule can widen it: the engine refuses every other action before it reads the rules |
| Every repository by its full name, no globs | A glob would open repositories that do not exist yet |
| The GitHub App reads the repository, at most 60 s ago, under the same name | An App that lost a repository, or a repository that was renamed, closes it. Without an App (`github.app_id`) the configuration is refused |
| No source text: pull request diffs and discussions, workflow files | That is what a GitHub seat is for. These routes answer `403 account link required` |
| No raw logs, no exports, no media of browser tests | They need `export`, which a viewer does not have |
| No API token, no `mitoshi login`, no MCP, no assistant, no action on GitHub | Each one acts with a GitHub account |
| An administrator opens in the dashboard only a repository that their own GitHub account reads | An administrator of Mitoshi must not reach past GitHub by editing a binding. The person who edits the configuration file already holds the key of the App |
| `via=github-app` on every decision in the audit log, `access=without-github` on the sign-in | An auditor finds each of these reads, and the binding that opened it |

An `auditor` can have the option too, without `repos`: they read the audit log, the compliance page and the policy rules, which are data of this server and not of GitHub, and no repository.

A session without a GitHub account lives as long as any other one ([AUTH.md](AUTH.md#session-lifetime-rotation-and-logout)) and ends when the binding goes away, when SCIM deactivates the person, when an administrator signs them out, or when the provider sends a back-channel logout. If the person links a GitHub account later, their other bindings start to count, and for the named repositories the binding stays enough even when GitHub refuses them.

**What you accept when you turn it on:**

- GitHub no longer has the last word for these repositories. Whoever fills the group at the identity provider decides who reads them. Put the group under the same review as an access list.
- Job names, test names, failure messages and the log lines around a failure can quote source code or data. A viewer sees them. Do not open a repository whose tests print what these people may not read.
- Removing somebody from a group takes effect at their next sign-in, not within a minute as with GitHub. Bound the session with `require.max_age_minutes`, or send the change with SCIM deactivation or a back-channel logout.
- A name is not an identity. If a repository is deleted and another one takes its name, the binding opens the new one. Remove the binding with the repository.
- A deny rule that lists `logins` cannot be compared with somebody who has no login, so it refuses them. That is on purpose.

**What was rejected.** One shared GitHub account for all of them: the audit log would name nobody. A new action in the policy for source text: explicit policies that exist would lose the diff for everybody. Repositories by glob, or a role above viewer: each one turns an exception into a second permission system next to GitHub.

`mitoshi access explain --config <file> --user <login> --repo <owner/name>` also says which bindings open the repository to people without a GitHub account.

## Policy file

`policy.json` has `version` (always `1`), `roles`, `rules` and optional `links`. Unknown fields are refused at load, so a typo never silently widens access.

**Roles** map IdP groups to a fixed set of actions:

| Role | Actions |
| --- | --- |
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | viewer plus `export`, `use_ai`, `act_github` and `share_dashboards` |
| `admin` | maintainer plus `admin_audit`, `admin_access`, `admin_settings`, `admin_ai` and `admin_erasure` |
| `auditor` | `admin_audit` only |

The role `admin` also grants `admin_settings` (`PATCH /api/settings`, token rotation, cache clear).

`"roles": {"admin": ["platform"]}` gives every member of the group `platform` the role `admin`.

**Actions** and what they protect:

| Action | Endpoints |
| --- | --- |
| `read_runs` | `/api/runs`, `/api/run` (the embedded analysis is removed without `read_analysis`), `/api/trends` |
| `read_samples` | `/api/run/samples` |
| `read_analysis` | `/api/run/analysis` (JSON) |
| `export` | `/api/run/analysis?format=md` |
| `admin_audit` | `/api/admin/audit` (matched against the tenant, which is the repository owner, or `_system`) |
| `admin_access` | `/api/admin/access*`: read and change providers, bindings and sessions; see [AUTH.md](AUTH.md) |
| `admin_erasure` | `/api/admin/erasure/*`: preview and run the erasure of a person, a repository or an organisation; see [GOVERNANCE.md](GOVERNANCE.md#data-erasure) |
| `act_github` | `/api/github/*`: rerun, cancel, dispatch, approve and merge on GitHub; off unless `github.actions.write` (approve also needs `github.actions.approve`), see [CONFIG.md](CONFIG.md#github-actions) |
| `share_dashboards` | `PUT` and `DELETE /api/dashboards/{id}`: the dashboards that everybody on the server sees (matched against `_system`, so a grant that is limited to some repositories does not give it) |

The audit log also has decisions on `read_source`, for `/api/pr/runs`, `/api/pr/files`, `/api/pr/context` and `/api/run/workflow`. It is not an action of the policy: it follows `read_runs`, and is refused to somebody whose own GitHub account does not read the repository.

`/api/stream` carries samples and analysis, so it needs `read_runs`, `read_samples` and `read_analysis` together.

**Rules** are evaluated as follows: a rule matches when its subject conditions, its resource conditions and its action all match. Inside one condition any listed value is enough; between conditions all must hold.

| Field | Matches |
| --- | --- |
| `id` | Unique name, written to the audit log as the deciding rule |
| `effect` | `allow` or `deny` |
| `subject.roles` | The user holds one of the roles (from the groups) |
| `subject.groups` | The user is in one of the groups |
| `subject.not_groups` | The user is in none of the groups |
| `subject.email_domains` | Verified email domain equals one (exact, no subdomains) |
| `subject.claims` | Each named string claim equals one of the listed values |
| `subject.logins` | The linked GitHub login, case-insensitive |
| `resource.owners` | Repository owner |
| `resource.repos` | Repository name glob (`path.Match`, lower case: `infra-*`) |
| `resource.topics` | The repository has one of the topics |
| `resource.visibility` | `public`, `private` or `internal` |
| `actions` | Allow: the actions granted (default: those of the listed `roles`). Deny: the actions refused (default: all) |

Precedence, in order: any matching `deny` wins; otherwise the first matching `allow` decides; otherwise **default deny**. An `allow` rule must name at least one of roles, groups, email domains, claims or logins, so a rule that opens a resource to everyone cannot be written by accident. Repository attributes come from GitHub with the user's own token; when they are incomplete a `deny` rule that depends on them matches and an `allow` rule does not.

`Decide(Subject, Resource, Action) Decision{Allow, Rule, Reason}` is one pure method of `*Policy` with no I/O; the rule that decided (`default-deny` when none) is always set.

### Example 1: only the platform team sees infrastructure repositories

```json
{
  "version": 1,
  "roles": {"maintainer": ["platform", "engineering"]},
  "rules": [
    {"id": "infra-platform-only", "effect": "deny",
     "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*", "terraform-*"]}},
    {"id": "engineering", "effect": "allow",
     "subject": {"roles": ["maintainer"]}, "resource": {"owners": ["acme"]}}
  ]
}
```

### Example 2: contractors read-only on repositories with topic `public-ci`

```json
{
  "version": 1,
  "rules": [
    {"id": "contractors-public-ci", "effect": "allow",
     "subject": {"groups": ["contractors"]},
     "resource": {"owners": ["acme"], "topics": ["public-ci"]},
     "actions": ["read_runs", "read_samples", "read_analysis"]}
  ]
}
```

Contractors cannot export, cannot read any other repository and cannot read audit.

### Example 3: auditors see audit only

```json
{
  "version": 1,
  "roles": {"auditor": ["auditors"]},
  "rules": [
    {"id": "audit-only", "effect": "allow",
     "subject": {"roles": ["auditor"]}, "resource": {"owners": ["acme"]}}
  ]
}
```

The role `auditor` grants `admin_audit` and nothing else, so an auditor reads `/api/admin/audit?tenant=acme` and gets `404` on every run endpoint.

## Route authorization matrix

Every route the team server registers, what it requires and who gets through. "Session" means a valid, unexpired session that is re-resolved against the live bindings; "linked" means the person has a GitHub login attached, or holds a binding with [`without_github`](#people-without-a-github-account), which then reaches the three read actions on the repositories it names and nothing more. A person who is refused sees `404` on repository and admin routes (the route does not reveal itself) and `401` without a session. Roles come from the bindings (`viewer`, `maintainer`, `admin`, `auditor`) or from the `roles` map of the policy file; a custom role name maps to the same actions through the policy rules.

| Action | Granted to |
| --- | --- |
| `read_runs`, `read_samples`, `read_analysis` | `viewer`, `maintainer`, `admin` |
| `export` | `maintainer`, `admin` |
| `admin_audit` | `auditor`, `admin` |
| `admin_access`, `admin_settings` | `admin` |
| `use_ai` | `maintainer`, `admin` |
| `act_github` | `maintainer`, `admin`; never `viewer`, `auditor` or an API token of any scope |
| `share_dashboards` | `maintainer`, `admin`; an API token needs the scope `admin` |
| `admin_ai` | `admin` |
| `admin_erasure` | `admin` |

**A check is also what opens the data.** A request of team mode starts able to read nothing. Each check in this table that allows it adds that repository, that tenant or the whole server to what the request can reach, and the store and the reader of the GitHub App answer for nothing else ([Tenant isolation](SECURITY-MODEL.md#tenant-isolation)).

**Repository scope** is the intersection of four checks, all on every request: the server allowlist (`repos`), the person's own GitHub read permission, the policy rules (owners, repository globs, topics, visibility, groups) and the repository globs of the person's binding grants. Any failure answers `404`. Audit routes check `admin_audit` against each tenant (repository owner and `_system`) and list only the tenants that allow it. Global admin routes (bindings, revoke, settings, ingest token, cache, metrics, policy check, compliance) and changes of shared dashboards check the action against `_system` only, so an admin whose grants are scoped to one organization's repositories never reaches them; grant the role with no `repos` globs, or write a rule whose resource covers `_system`.

| Route | Authentication | Action | Repository scope | Audited |
| --- | --- | --- | --- | --- |
| `GET /healthz` | none | none | none | no |
| `GET /readyz` | none | none | none | no |
| `GET /metrics` | API token with the scope `metrics` or `ingest` and no repository limits, or an admin session | `admin_settings` | none | denials |
| `GET /badge/{owner}/{repo}.svg` | none | none | the repositories the configuration lists under [`badges`](CONFIG.md#badges); every other address gets the same `404` | no |
| `GET /card/run/{owner}/{repo}/{id}/{file}`, `/card/pr/{owner}/{repo}/{file}`, `/card/repo/{owner}/{file}`, `/card/mitoshi.png`, and the tags in the head of a page | none | none | none in team mode, where all of them show the general card and look nothing up; without a login, the repositories the server follows ([the card of a link](SECURITY-MODEL.md#the-card-of-a-link)) | no |
| `GET /api/config` | optional session | none | repositories listed are the ones the person may read | no |
| `GET /api/github/budget` | none; a team server answers without a number | none | none | no |
| `GET /api/auth/providers` | none | none | none | no |
| `GET /api/runs`, `/api/trends`, `/api/prs`, `/api/prs/page`, `/api/prs/counts`, `/api/pr`, `/api/run/artifacts`, `/api/run/annotations`, `/api/run/diagnosis`, `/api/run/graph` | session, linked | `read_runs` | one repository, per request | decisions |
| `GET /api/pr/runs`, `/api/pr/files`, `/api/pr/context`, `/api/run/workflow` | session, linked | `read_runs`, and the person's own GitHub account reads the repository (`read_source`) | one repository, per request | decisions |
| `GET /api/run` | session, linked | `read_runs`; the analysis block also needs `read_analysis` | one repository | decisions |
| `GET /api/run/attempts` | session, linked | `read_runs` | one repository | decisions |
| `GET /api/run/samples` | session, linked | `read_samples` | one repository; the job must belong to the run | decisions |
| `GET /api/run/tests` | session, linked | `read_samples` | one repository | decisions |
| `GET /api/run/analysis` | session, linked | `read_analysis`; `format=md` and `prompt` need `export` | one repository | decisions |
| `GET /api/run/logs` | session, linked | `read_runs` and `export` | one repository; the job must belong to the run | decisions |
| `GET /api/logs/around` | session, linked | `read_runs` and `export` | one repository; eleven lines of a log the server holds already | decisions |
| `GET /api/run/cache` | session, linked | `read_runs` | one repository; the keys, sizes and times of the caches, never another line of the log | decisions |
| `GET /api/run/e2e`, `/api/run/e2e/timeline` | session, linked | `read_runs`; the text of failure groups also needs `export`, in the CSV too | one repository | decisions |
| `GET /api/run/e2e/test`, `/api/run/e2e/media` | session, linked | `read_runs` and `export` | one repository; the test or media must belong to the run | decisions; `e2e.download` for each media served as a download (detail: run id and kind) |
| `GET /api/run/e2e/replay`, `/api/run/e2e/replay/page`, `/frame`, `/source` | session, linked | `read_runs` and `export` | one repository; the test and the file must belong to the run | decisions; `e2e.replay` once for each replay opened (detail: run id and kind) |
| `GET /api/run/e2e/compare`, `/api/pr/e2e` | session, linked | `read_runs`; the first line of each error also needs `export` | one repository | decisions |
| `GET /api/run/interface`, `/api/run/interface/view`, `/api/run/a11y`, `/api/pr/interface` | session, linked | `read_runs`; what an accessibility tool said about an element also needs `export`, in the CSV too | one repository | decisions |
| `GET /api/stream` | session, linked | `read_runs`, `read_samples`, `read_analysis` | one repository; rechecked every ping interval | decisions |
| `GET /api/stream?answers=true` | session, never a token | `read_runs` on the repository of each answer | the addresses of the answers this person got, and whether they changed; that something changed in what they follow, without saying what; the session is rechecked every ping interval | none |
| `GET /api/follows` | session, linked, never a token | `read_runs` | the runs this person follows; each repository is filtered by the same checks | decisions |
| `POST /api/follows` | session, linked, same-origin, JSON, never a token | `read_runs` | one repository; only the destinations the operator set up that take it, and never one that opens an incident | decisions |
| `DELETE /api/follows` | session, linked, same-origin, never a token | none | what this person follows, also in a repository they can no longer read | none |
| `GET /api/fleet/runs`, `/api/fleet/options`, `/api/overview`, `/api/sync`, `/api/logs`, `/api/findings`, `/api/failures`, `/api/stats`, `/api/queue`, `/api/queue/plan`, `/api/cost`, `/api/cost/window`, `/api/cost/month`, `/api/trends/fleet`, `/api/delivery`, `/api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners`, `/api/tuning/storage`, `/api/tests` | session, linked | `read_runs` (and `read_analysis` for findings and failures) | each repository is filtered by the same checks | decisions |
| `POST /api/runs/read` | session, linked, same-origin | `read_runs` and `read_analysis` | each repository is filtered by the same checks | decisions |
| `GET /api/tests/profile`, `/api/tests/history` | session, linked | `read_runs` | each repository is filtered by the same checks | decisions |
| `GET /api/tests/timings` | session (or the bearer session of `mitoshi login`), linked; or the Actions job OIDC token, the verifier of `POST /api/ingest` | `read_runs` for a session; a token needs none and opens only the repository of its `repository` claim | one repository, required; a session passes the caller's own GitHub read check, a token must name its own repository and be on the allowlist, else `404`; read-only, rate limited per repository | decisions; `timings.oidc` per token use (actor `github-actions/<repo>`, detail `run=<id>`), `timings.denied` on a refusal |
| `GET /api/e2e`, `/api/e2e/suites`, `/api/e2e/specs`, `/api/e2e/tests`, `/api/e2e/history` | session, linked | `read_runs` | each repository is filtered by the same checks | decisions |
| `GET /api/e2e/errors`, `/api/e2e/errors/tests` | session, linked | `read_runs`; the text of an error also needs `export` on its repository, in the CSV too | each repository is filtered by the same checks | decisions |
| `GET /api/interface` | session, linked | `read_runs` | each repository is filtered by the same checks | decisions |
| `GET /api/flaky`, `/api/flaky/history`, `/api/flaky/quarantine` | session, linked | `read_runs` | each repository is filtered by the same checks | decisions |
| `PUT` and `DELETE /api/flaky/quarantine` | session, linked, same-origin, JSON | `read_runs` and `admin_settings` on the repository | one repository | yes, `flaky.quarantine` and `flaky.unquarantine` with the suite and test; fails when the audit row cannot be written |
| `GET /api/github/actions` | session, linked | `read_runs` and `act_github` (reports `allowed`, never an error, for a role without it) | one repository | no |
| `POST /api/github/runs/rerun`, `/runs/rerun-failed`, `/runs/cancel`, `/workflows/dispatch`, `/pr/approve`, `/pr/merge` | session, linked, same-origin, JSON; off (404) unless `github.actions.write` | `read_runs` and `act_github` on the repository, which must be followed and readable with the person's own GitHub token, plus `push` (merge: `maintain` or `admin`) on it with that token; the action is sent with the person's own token on a team server | one repository | yes: `github.rerun`, `github.rerun_failed`, `github.cancel`, `github.dispatch`, `github.pr.approve`, `github.pr.merge` written before the call, then `.done` or `.failed`, and `.denied` for a refusal; fails closed when the first row cannot be written |
| `GET /api/dashboards`, `/api/dashboards/{id}` | session, linked | none for the names and the layout | the repository of a panel is named only to somebody who holds `read_runs` on it; the data of a panel comes from its own route | decisions |
| `PUT` and `DELETE /api/dashboards/{id}` | session, linked, same-origin, JSON | `share_dashboards` on `_system` | a new repository in a panel must be one the caller may read | yes, `dashboard.share`, `dashboard.update` and `dashboard.delete` with digests; fails when the audit row cannot be written |
| `GET /api/alerting`, `/api/setup`, `/api/retention` | session | none | none | no |
| `GET /api/alerting/effect` | session, linked | `read_runs`, `read_analysis` | each repository is filtered by the same checks | decisions |
| `POST /api/alerting/effect` (a preview, nothing is saved) | session, linked, origin | `admin_settings` | runs are filtered by `read_runs` and `read_analysis` | denials |
| `GET /api/alerting/recent`, `/api/panel` | session, linked | `read_runs` | each repository is filtered by the same checks | decisions |
| `GET /api/extensions` | session, linked | `admin_settings` | none | decisions |
| `PATCH /api/extensions/{name}`, `POST /api/extensions/reload`, `POST /api/settings/sinks/{name}/test` | session, linked, same-origin, JSON | `admin_settings` | none | yes, `extension.switch`, `extension.reload` and `settings.sink.test`; fails when the audit row cannot be written |
| `GET /api/settings`, `/api/settings/cost`, `/api/settings/orgs`, `/api/integrations`, `/api/integrations/webhooks` | session, linked | `admin_settings` | none | decisions |
| `PUT /api/settings/cost` | session, linked, same-origin, JSON | `admin_settings` | none | yes, `settings.update` with digests; fails when the audit row cannot be written |
| `PUT /api/settings/orgs` | session, linked, same-origin, JSON | `admin_settings` | none | yes, `settings.update` with digests; fails when the audit row cannot be written |
| `PATCH /api/settings`, `POST /api/settings/ingest-token/rotate`, `POST /api/settings/cache/clear` | session, linked, same-origin, JSON | `admin_settings` | none | yes, with digests |
| `GET /api/admin/ai` | session, linked | `admin_ai` | one tenant (`?tenant=`, implied when only one is allowed) | decisions |
| `PUT /api/admin/ai` | session, linked, same-origin, JSON | `admin_ai` | one tenant | yes, `ai.settings.update` with digests; fails when the audit row cannot be written |
| `POST /api/assistant/chat` | session, linked, same-origin, JSON | `read_runs` and `use_ai` on the context repository, then the AI policy decision | the conversation's tenant; every tool call re-checks the repository through the caller's own session | yes: `ai.turn`, `ai.denied`, `ai.budget`, and `mcp.tool_call` / `mcp.read` with `via=assistant` |
| `GET /api/assistant/conversations`, `GET /api/assistant/conversations/{id}` | session, linked | `use_ai` per tenant | the caller's own conversations only | no |
| `DELETE /api/assistant/conversations/{id}` | session, linked, same-origin | `use_ai` per tenant, owner only | one conversation | yes, `ai.conversation.delete`; fails when the audit row cannot be written |
| `GET /api/admin/audit`, `/api/admin/audit/verify` | session, linked | `admin_audit` | tenants the person may audit | decisions |
| `GET /api/admin/audit/export` | session, linked | `admin_audit` and `export` | tenants the person may audit | yes |
| `GET /api/admin/policy/rules`, `/api/admin/compliance`, `/api/admin/audit/streams` | session, linked | `admin_audit` | none | decisions |
| `POST /api/admin/policy/check` | session, linked, same-origin | `admin_audit` | none | yes |
| `GET /api/admin/access`, `/api/admin/access/links`, `/api/admin/access/resolve` | session | `admin_access` | none | decisions, resolve is audited |
| `PUT /api/admin/access/bindings`, `POST /api/admin/access/revoke` | session, same-origin | `admin_access`; opening a repository without a GitHub account also needs the administrator's own GitHub read of it | none | yes, with digests; `access.bindings.refused` |
| `POST /api/admin/access/release` | session, same-origin | `admin_access` | none | yes, `access.release` with the issuer and the subject; fails when the audit row cannot be written |
| `POST /api/ingest/tests` | ingest bearer token, or the job's Actions OIDC token | none | same as `POST /api/ingest` | denials |
| `POST /api/admin/erasure/user`, `/repo`, `/org` | session, same-origin, JSON | `admin_erasure` | none (checked against `_system`) | yes: `erasure.<scope>.preview` for a dry run; `.start`, then `.done` or `.failed` for a real run, counts only; a failed `.start` write refuses the erasure |
| `POST /api/ingest` | ingest bearer token, or the job's Actions OIDC token | none | the repository must be allowlisted; with OIDC it must equal the token's repository, run and attempt | denials |
| `POST /api/integrations/webhooks/setup`, `/verify` | session, linked, JSON, allowed origin | `admin_settings` | `repos` allowlist (`owner/name` or an allowed owner) | decisions, `webhook.setup`, `webhook.setup.done`, `webhook.setup.failed`, `webhook.verify` |
| `POST /api/webhook` | HMAC-SHA256 signature | none | allowlisted repositories only | denials |
| `POST /api/mcp/report` | ingest bearer token | none | none | denials |
| `GET /scim/v2/ServiceProviderConfig`, `/ResourceTypes`, `/Schemas` | SCIM bearer token | none | none | no |
| `GET`, `POST /scim/v2/Users`, `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Users/{id}` | SCIM bearer token | none | none | every write |
| `GET`, `POST /scim/v2/Groups`, `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Groups/{id}` | SCIM bearer token | none | none | every write |
| `GET /auth/login`, `/auth/callback`, `/auth/link`, `/auth/link/callback` | none (the flow is bound to a signed state cookie) | none | none | yes |
| `POST /auth/logout` | session, same-origin or bearer | none | none | yes |
| `GET /auth/logout/continue` | none (a single-use ticket of `POST /auth/logout`, 2 minutes) | none | none | no |
| `POST /auth/backchannel-logout/{provider}` | a logout token signed by the provider | none | none | yes, `logout.provider`; `logout.refused` for a token that does not verify |
| `POST /auth/device/start`, `/auth/device/poll` | none (GitHub device flow, rate limited) | none | none | yes |
| `GET /` and assets | none | none | none | no |

Findings of the last review, all closed: `/api/alerting` answered without a session; `/metrics` answered without a credential; the settings, audit, policy, setup and retention handlers trusted a session that could be stale after a binding edit; denied attempts and bad machine credentials left no audit event; active streams outlived a revoked session.

## Audit

Every repository read decision (allow and deny) is written to the audit store with the actor (`<idp subject>/<github login>`), the action, the repository as target and `allow|deny rule=<id> reason=<text>` as detail. Sign-in, failed sign-in, link, refused link, logout, session revocation and rotation, webhook purges, SCIM deprovisioning, audit reads, every admin change and retention sweeps are written too. An entry written while a request is handled ends with `req=<request id> ip=<client address>`; entries written outside a request, such as retention sweeps, have no such suffix. Denied attempts are written as well, rate limited per person or address so a flood cannot fill the log: policy denials, unauthenticated probes (`authz.unauthenticated`), repositories outside the allowlist (`authz.repo-not-allowed`), refused cross-site writes (`csrf.denied`), throttled sign-in traffic (`ratelimit.auth`), requests over the [limits of the server](SECURITY-MODEL.md#limits-of-a-request) (`ratelimit.request`) and bad machine credentials (`ingest.denied`, `webhook.denied`, `mcp.report.denied`, `scim.denied`, `authz.metrics`). `mitoshi_audit_denials_dropped_total` counts the events the limit dropped. A failed audit write is logged and does not block the request.

`GET /api/admin/audit?tenant=<owner>&limit=<n>` (at most 500, newest first, cursor pages) needs `admin_audit` on that tenant; without `tenant` it returns the tenants the caller may audit. A caller without the right gets `404`. Filters, export, the hash chain and its verification are in [GOVERNANCE.md](GOVERNANCE.md). It needs a linked GitHub account, or a binding with the role `auditor` and `without_github`.

## SCIM provisioning (optional)

`identity.scim_token_env`, `identity.scim_token_file` or `auth.scim` turns on a SCIM 2.0 server (RFC 7643, RFC 7644) at `/scim/v2`, usable as an Okta or Entra ID provisioning app. Every request carries `Authorization: Bearer <the token>`; it is compared in constant time with every token in use, rate limited per client address, and the whole surface does not exist when no token is configured. Answers use `application/scim+json` and the SCIM error body (`schemas`, `status`, `scimType`, `detail`).

| Endpoint | Behaviour |
| --- | --- |
| `GET /ServiceProviderConfig`, `/ResourceTypes`, `/ResourceTypes/{id}`, `/Schemas`, `/Schemas/{id}` | Discovery: patch and filter supported (at most 200 results), bulk, sort, etag and password change not |
| `POST /Users` | Creates a user. `userName` is required and unique (case-insensitive, `409 uniqueness`). `active` defaults to true |
| `GET /Users`, `GET /Users/{id}` | List with `filter`, `startIndex` (1-based) and `count` (default 100, at most 200; `0` returns only `totalResults`) |
| `PUT /Users/{id}`, `PATCH /Users/{id}` | Replace, or `add`, `replace` and `remove` operations as Okta and Entra send them: with or without `path`, `active` as a boolean or the string `"False"`, `name.givenName`, `emails`, `emails[type eq "work"].value`. Unknown attributes (enterprise extension, phone numbers) are ignored |
| `DELETE /Users/{id}` | Removes the user and deprovisions them. An id the directory does not know is deprovisioned as an IdP subject or email, as before, and answers `204` |
| `POST`, `GET`, `PUT`, `PATCH`, `DELETE /Groups[/{id}]` | Groups by `displayName` (unique, case-insensitive). `PATCH` adds, removes (`members[value eq "<id>"]`) and replaces `members`; a member must be an existing user id. `excludedAttributes=members` omits the members |

Filters support `eq` on `userName`, `externalId`, `id`, `displayName` and `emails.value` (groups: `id`, `externalId`, `displayName`), joined by `and`; anything else is `400 invalidFilter`.

**Deactivation.** A user turned inactive (`active: false` by `PATCH` or `PUT`, or created inactive) loses every session, and the sign-in of their user name, emails, external id and IdP subjects stays blocked for 30 days or until the user is activated again, which lifts the block. `DELETE` blocks the same way and cannot be undone; use deactivation for offboarding that may be reversed.

**Groups to roles.** With `identity.scim_group_roles`, a person whose verified sign-in email equals the `userName` or an email of an active SCIM user in a mapped group gets that role as a grant with source `scim: group=<name>`, next to the grants of `auth.bindings`. The directory counts only for people who signed in at the provider that fills it (`auth.scim.provider`), so somebody with the same email at another provider gets nothing from it. A change to a user or group takes effect on the next request of every session, at once on every replica and within 5 seconds when the notification between them is lost; a person who no longer has any grant is signed out.

```json
{
  "identity": {
    "scim_token_env": "MITOSHI_SCIM_TOKEN",
    "scim_group_roles": [
      {"group": "Platform Admins", "role": "admin"},
      {"group": "Engineers", "role": "viewer", "repos": ["acme/*"]}
    ]
  }
}
```

Every write is audited with the actor `scim`: `scim.user.create`, `scim.user.update`, `scim.user.patch`, `scim.user.delete`, `scim.user.reactivate`, `scim.group.create`, `scim.group.update`, `scim.group.patch`, `scim.group.delete` and `scim.deprovision` (sessions dropped); a failed audit write answers `500`. Provisioned users and groups live in the `scim_users`, `scim_groups` and `scim_group_members` tables (memory without `platform.mode: ha` and a Postgres store). The identity provider remains the authority: it must stop issuing tokens for the user.

**Okta.** Create a SCIM 2.0 app with base URL `<public_url>/scim/v2`, unique identifier `userName`, HTTP header authentication with the token, and enable push of new users, profile updates, deactivation and groups. **Entra ID.** Create an enterprise application, set provisioning mode to automatic, tenant URL `<public_url>/scim/v2` and the secret token; the default mappings work.

## Bypass analysis

| Attempt | Why it fails |
| --- | --- |
| Forged `repo` parameter: other owner, other case, `..`, extra path, NUL, glob characters | The value must match a strict owner/name pattern (`.` and `..` refused, `400`); the allowlist and the policy compare lower case; a repository outside `repos` is `404`; GitHub is asked with the user's own token and refuses what that user cannot read; the policy runs on attributes GitHub returned, never on parameters |
| Reading with the App installation token | A request without a valid session is `401` whatever `Authorization` header it carries (installation token, SCIM token, Basic). The server itself uses the App for a person only on a repository that a binding with `without_github` names, for the three read actions, and writes `via=github-app` in the audit log |
| Widening a binding that needs no GitHub account | Its shape is checked when it is loaded and when it is saved: role `viewer`, full names, a company provider. The policy engine refuses every other action and every other repository before it reads the rules, so neither a role from another binding nor an allow rule adds to it |
| An administrator who opens a repository that GitHub refuses them | The edit is refused, and is in the audit log, unless their own GitHub account reads every repository that it opens |
| Stale permission cache | Entries live at most 60 s; they are purged on `member`, `membership`, `repository` and `installation_repositories` webhooks, on logout, and on SCIM deprovisioning. Negative answers are cached for the same 60 s only |
| IdP group spoofing | Groups come only from the verified ID token (signature, issuer, audience, nonce), never from a request parameter, header or cookie. The session cookie holds an opaque id and a signature, not groups; the groups stay on the server. A user removed from a group at the provider keeps the old groups until the session ends (at most 12 h, or `require.max_age_minutes`), the provider signs them out, or SCIM takes the group away |
| Unverified email claims | The email enters the policy only with `email_verified: true` and is never exposed as a plain claim |
| Algorithm confusion | Only `RS256` and `ES256` are accepted; the key type must match the algorithm; `none` and `HS256` are refused |
| Session fixation | Every sign-in and every link creates a new random session id and never adopts one presented by the browser, and a sign-in destroys the session the browser presented; the link step is bound to the pre-link session that started it, so a link callback finished from another browser session is refused |
| Login CSRF / code injection | The callback needs the signed `state` cookie, the state is single use and expires in 10 minutes, PKCE `S256` binds the code to the browser that started the flow, the ID token nonce is compared in constant time |
| Linking a stranger's GitHub account | The link needs the GitHub OAuth step of that account; a login already linked to another person, or a person already linked to another login, is refused; `links` pins known pairs. Releasing a link gives the account to nobody: the next person has to sign in to it at GitHub as well |
| The subject of somebody else at another provider | A person is the issuer and the subject together, so the same subject at a second provider is another person with a link of their own |
| Skipping the link | Every repository endpoint returns `403` for a pre-link session before touching the repository, and GitHub is not contacted |
| Open redirect or discovery downgrade | The redirect targets come from the discovery document, which must repeat the configured issuer and keep its scheme on every endpoint |
| Replay of a stolen session after logout or deprovisioning | The session is deleted server side; the signed cookie alone is useless |
| A sign-in without the second factor that the company demands | `require` is checked on the signed claims, not on what the provider was asked for; a session that is weaker than the rule of today ends on its next request |
| Forged or replayed logout token | Signature, issuer, audience, event and age are verified; a replay ends only sessions that started before it, and those are already over |
| Signing somebody out from another page | `POST /auth/logout` needs the server's own origin; the ticket of `GET /auth/logout/continue` is random, single use and only leads to the provider that the session came from |
| Missing repository attributes | Fail closed: a `deny` rule that depends on topics or visibility matches, an `allow` rule does not |

## Known limits

- With `platform.mode: single` (the default) links, sessions, MCP sessions, device flows and webhook de-duplication are in memory: a restart signs everyone out and forgets the link table, so pin important pairs with `links` in the policy file. With `platform.mode: ha` they live in Postgres and survive restarts; see [AUTH.md](AUTH.md#shared-state-platformmode-ha).
- Group changes at the provider take effect at the next sign-in, not live, unless SCIM sends them. There is no refresh token.
- A provider that has no back-channel logout (Google, GitLab, JumpCloud, AD FS and GitHub have none) cannot end a session of Mitoshi. Bound it with `require.max_age_minutes`, or use SCIM.
- Audit writes are best effort; use the Postgres store for the append-only guarantees described in `SECURITY-MODEL.md`.
