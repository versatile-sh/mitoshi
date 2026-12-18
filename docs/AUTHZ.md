# Authorization model (server mode)

This page describes who may see what in `mitoshi server`: sign-in, account link, the policy file, the audit trail and the ways a request could try to get around them.

## Model in one paragraph

A person signs in with GitHub OAuth, or with a company identity provider (Okta, Keycloak, Entra ID, Google Workspace, or any OpenID Connect issuer; SAML through the provider's OIDC bridge). With an identity provider the person must also link one GitHub login. A repository is served only when **both** checks pass on every request: GitHub says the linked login can read the repository (checked with that user's own token, cached at most 60 s), and the organization policy allows the action. The GitHub App installation token is never used to answer a user request. The default answer is no.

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
| `identity.client_id`, `client_secret_env` | The confidential client registered at the provider; the secret is read from the named environment variable |
| `identity.groups_claim` | Name of the ID token claim that holds the groups, a list or a single string (default `groups`). At most 500 groups are read |
| `identity.scopes` | Must contain `openid` |
| `identity.scim_token_env` | Optional. Names the variable holding a bearer token of at least 32 bytes; turns on the SCIM deprovision endpoint |
| `policy_file` | Path of `policy.json`. Required with `oidc`; with `github` it adds the same rules on top of the GitHub permission check |

Register two redirect URIs: the provider gets `<public_url>/auth/callback`; the GitHub OAuth App gets `<public_url>/auth/link/callback` when the provider is `oidc`, or `<public_url>/auth/callback` when it is `github`. The policy file is read at start; restart to change it.

## Sign-in and link

1. `GET /auth/login` redirects to the provider with the authorization code flow, PKCE `S256`, a random `state` bound to a signed cookie, a random `nonce`, and `max_age=43200`.
2. `GET /auth/callback` exchanges the code (client secret and PKCE verifier) and verifies the ID token: signature (RS256 or ES256 with the keys of `jwks_uri`, rotation supported), `iss`, `aud` (and `azp` when several audiences), `exp`, `nbf`, `iat`, the `nonce`, a present `sub`, and `auth_time` not older than 12 h. The result is a **pre-link session** that lasts 10 minutes and reads nothing.
3. `GET /auth/link` starts a GitHub OAuth step bound to that pre-link session; `GET /auth/link/callback` finishes it. The server records the pair (IdP subject, GitHub login) and issues a new **linked session** with a new id. A subject can never be linked to a second login and a login can never be claimed by a second subject until the process restarts. `links` in the policy file pins pairs ahead of time (key: IdP subject or verified email; value: GitHub login).
4. Until the link exists every repository endpoint answers `403 account link required`, before the repository is looked at. `/api/config` reports `"linked": false`.

The session lives at most 12 h and never beyond the IdP authentication time plus 12 h (`min(now + 12 h, auth_time + 12 h)`); after that the person signs in again. Logout drops the session and purges that user's permission cache.

Email is used by the policy only when the token carries `email_verified: true`. Entra ID does not send that claim for most tenants, so write Entra rules on groups or on a claim you control, not on `email_domains`.

## Policy file

`policy.json` has `version` (always `1`), `roles`, `rules` and optional `links`. Unknown fields are refused at load, so a typo never silently widens access.

**Roles** map IdP groups to a fixed set of actions:

| Role | Actions |
| --- | --- |
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | viewer plus `export` |
| `admin` | maintainer plus `admin_audit`, `admin_access` and `admin_settings` |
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

## Audit

Every repository read decision (allow and deny) is written to the audit store with the actor (`<idp subject>/<github login>`), the action, the repository as target and `allow|deny rule=<id> reason=<text>` as detail. Sign-in, failed sign-in, link, refused link, logout, webhook purges, SCIM deprovisioning and audit reads are written too. A failed audit write is logged and does not block the read.

`GET /api/admin/audit?tenant=<owner>&limit=<n>` (at most 500, newest first, cursor pages) needs `admin_audit` on that tenant; without `tenant` it returns the tenants the caller may audit. A caller without the right gets `404`. Filters, export, the hash chain and its verification are in [GOVERNANCE.md](GOVERNANCE.md). It does not require the GitHub link, because audit data belongs to this server and not to GitHub.

## SCIM deprovisioning (optional)

`DELETE /scim/v2/Users/{id}` with `Authorization: Bearer <token from scim_token_env>`. `{id}` is the IdP subject or the verified email. The server drops every session of that user, purges their permission cache, and refuses a new sign-in of that subject for 10 minutes (the window of a sign-in already in flight). The answer is `204` whether or not a session existed. The endpoint is rate limited per client address and does not exist when no token is configured. The identity provider remains the authority: it must stop issuing tokens for the user.

## Bypass analysis

| Attempt | Why it fails |
| --- | --- |
| Forged `repo` parameter: other owner, other case, `..`, extra path, NUL, glob characters | The value must match a strict owner/name pattern (`.` and `..` refused, `400`); the allowlist and the policy compare lower case; a repository outside `repos` is `404`; GitHub is asked with the user's own token and refuses what that user cannot read; the policy runs on attributes GitHub returned, never on parameters |
| Reading with the App installation token | User requests never use it. A request without a valid session is `401` whatever `Authorization` header it carries (installation token, SCIM token, Basic) |
| Stale permission cache | Entries live at most 60 s; they are purged on `member`, `membership`, `repository` and `installation_repositories` webhooks, on logout, and on SCIM deprovisioning. Negative answers are cached for the same 60 s only |
| IdP group spoofing | Groups come only from the verified ID token (signature, issuer, audience, nonce), never from a request parameter, header or cookie. The session cookie holds an opaque id and a signature, not groups; the groups stay on the server. A user removed from a group at the provider keeps the old groups until the session ends (at most 12 h) or SCIM deprovisions them; shorten the provider's token lifetimes and use SCIM to bound this |
| Unverified email claims | The email enters the policy only with `email_verified: true` and is never exposed as a plain claim |
| Algorithm confusion | Only `RS256` and `ES256` are accepted; the key type must match the algorithm; `none` and `HS256` are refused |
| Session fixation | Every sign-in and every link creates a new random session id and never adopts one presented by the browser; the link step is bound to the pre-link session that started it, so a link callback finished from another browser session is refused |
| Login CSRF / code injection | The callback needs the signed `state` cookie, the state is single use and expires in 10 minutes, PKCE `S256` binds the code to the browser that started the flow, the ID token nonce is compared in constant time |
| Linking a stranger's GitHub account | The link needs the GitHub OAuth step of that account; a login already linked to another subject, or a subject already linked to another login, is refused; `links` pins known pairs |
| Skipping the link | Every repository endpoint returns `403` for a pre-link session before touching the repository, and GitHub is not contacted |
| Open redirect or discovery downgrade | The redirect targets come from the discovery document, which must repeat the configured issuer and keep its scheme on every endpoint |
| Replay of a stolen session after logout or deprovisioning | The session is deleted server side; the signed cookie alone is useless |
| Missing repository attributes | Fail closed: a `deny` rule that depends on topics or visibility matches, an `allow` rule does not |

## Known limits

- Links and sessions are in memory: a restart signs everyone out and forgets the link table, so pin important pairs with `links` in the policy file.
- Group changes at the provider take effect at the next sign-in, not live. There is no refresh token and no back-channel logout.
- Audit writes are best effort; use the Postgres store for the append-only guarantees described in `SECURITY-MODEL.md`.
