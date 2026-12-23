# Sign-in, providers and bindings

This page is about who you are and which role you get. What a role may do, and the policy file, are in [AUTHZ.md](AUTHZ.md). The HTTP surface is in [CONTRACT.md](CONTRACT.md).

## Two modes

| Mode | Identity | Login screen |
| --- | --- | --- |
| `mitoshi serve` (local) | The GitHub token the binary already uses for the API (`MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`). The GitHub login behind it is read once at start and shown in the sidebar footer | None. The token never leaves the binary and the server listens on loopback |
| `mitoshi server` (team) | GitHub OAuth in the browser (PKCE), GitHub device flow in the terminal, or any OIDC provider | A page at `/login` with one button per provider. Any `401` from the API sends the browser there, and the sign-in ends at the page that was asked for |

Repository visibility always mirrors GitHub. Every endpoint that names a repository (`overview`, `runs`, `run`, `prs`, `pr`, `trends`, `run/logs`, `run/diagnosis`, `run/graph`, `run/analysis`, `run/samples`, `stream`) asks GitHub, with the person's own token, whether they can read it, and then asks the policy. `GET /api/config` lists only the repositories the caller may read, and none when signed out. With `discover` on, the list also holds the allowed repositories the caller's GitHub token can see ([Team server](guide/06-team-server.md#repository-discovery)).

## Simple mode (no bindings)

With GitHub sign-in and no `policy_file`, `policy` or `auth.bindings`, nobody has to be bound to anything. Every person who signs in gets `access.default_role` (default `viewer`) and sees exactly the repositories of the configured `org` or `repos` that their own GitHub token can read. `access.admins` lists GitHub logins that also get `admin`.

```yaml
public_url: https://mitoshi.acme.com
org: acme
access:
  default_role: viewer
  admins: [alice]
```

| `default_role` | Effect |
| --- | --- |
| `viewer` (default) | Read runs, samples and analyses |
| `maintainer` | Also export, use the assistant, act on GitHub and change the shared dashboards |
| `none` | Deny everyone except the admins; restores deny-all |

GitHub read permission is the ceiling in every case. Simple mode turns itself off as soon as a policy, an inline policy, bindings, an OIDC provider or `identity.provider: oidc` is configured; those keep the deny-by-default rules below. The roles of simple mode are held on the session at sign-in; changing `access` needs a restart. `mitoshi access explain --config <file> --user <login> --repo <owner/name>` prints the verdict and the deciding rule.

## Providers

```json
{
  "github": {"client_id": "Iv1.abc", "client_secret_env": "MITOSHI_GITHUB_SECRET"},
  "auth": {
    "providers": [
      {"kind": "github"},
      {"id": "okta", "kind": "okta", "tenant": "acme.okta.com", "client_id": "0oa1", "client_secret_env": "MITOSHI_OKTA_SECRET"},
      {"id": "entra", "kind": "entra", "tenant": "11111111-2222-3333-4444-555555555555", "client_id": "c3", "client_secret_env": "MITOSHI_ENTRA_SECRET"},
      {"id": "corp", "kind": "oidc", "issuer": "https://idp.acme.com", "client_id": "mitoshi", "client_secret_env": "MITOSHI_CORP_SECRET", "groups_claim": "roles", "display_name": "Acme SSO"}
    ]
  }
}
```

Several providers can be active at once. The login page lists them as buttons, in config order. The exact fields to fill at each provider are in [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md), and `mitoshi auth check --config <file>` tests all of it before anybody signs in.

| Field | Meaning |
| --- | --- |
| `id` | 1 to 32 of `a-z 0-9 -`. Defaults to the kind. `github` and `idp` are reserved for the GitHub provider and the legacy `identity` block |
| `kind` | `github`, `oidc`, or a preset: `okta`, `keycloak`, `entra`, `google`, `auth0`, `ping`, `onelogin`, `jumpcloud`, `authentik`, `zitadel`, `gitlab`, `cognito`, `adfs` |
| `issuer` | HTTPS issuer. Required for `oidc`; for a preset it is derived from `tenant` unless you set it |
| `tenant` | Preset input, which [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) shows for each one. `entra`: the tenant id; `common`, `organizations` and `consumers` are refused |
| `client_id` | The confidential client at the provider |
| `client_secret_env` or `client_secret_file` | One of the two. The first is the **name** of an environment variable; a value that is not an uppercase variable name is refused at start. The second is the path of a file, read again within seconds of a change, so a new secret needs no restart |
| `scopes` | Must contain `openid`. Default `openid email profile`, plus what the preset needs |
| `groups_claim` | Claim with the groups, a list or a string. Default `groups`, or what the preset sends. A name that is not in the token is read as a path with dots: `realm_access.roles` |
| `display_name` | Button label. Defaults to the product name |
| `require` | The sign-in level that this server demands, see [below](#a-second-factor) |
| `logout` | `mitoshi` (default) or `provider`: also end the session at the provider, see [below](#sign-out) |

Presets only fill in defaults; every field can be overridden. A preset is data on top of the one OpenID Connect client, never code of its own. Google sends no groups, so bind Google people with `email_domain`. Entra does not send `email_verified` for most tenants, so bind Entra people with groups.

The `github` entry takes its OAuth app from the top-level `github` section and accepts only `id`, `kind`, `display_name` and extra `scopes`. With no `auth.providers` the server behaves as before: GitHub, or the single `identity` provider. Using `auth.providers` together with `identity.provider: "oidc"` is refused.

Every OIDC provider needs two redirect URIs registered: `<public_url>/auth/callback/<id>` at the provider, and `<public_url>/auth/link/callback` at the GitHub OAuth app, because an OIDC session must be linked to one GitHub login before any repository is served ([AUTHZ.md](AUTHZ.md#sign-in-and-link)). GitHub itself uses `<public_url>/auth/callback`.

### The check

`mitoshi auth check --config server.yaml` reads the configuration as the server does and tests every provider: the secret, discovery and its issuer, the clock, the keys, the client, the redirect address, the scopes, the claims, the level, the sign-out and the roles, and at the end the keys of the tokens with which jobs send their measurements. It says what to fix, prints the addresses to register, and never signs anybody in or prints a secret. It exits 0 when everything is ready, 1 when something is to fix and 2 when the configuration does not load; `--provider <id>` tests one and `--json` prints the result as data.

To test the client it sends one made-up code to the token endpoint. A provider that answers `invalid_grant` knows the client and its secret; one that answers `invalid_client` does not.

### A second factor

`require` makes the server refuse a sign-in that was not strong enough, whatever the provider let through:

```yaml
auth:
  providers:
    - kind: okta
      tenant: acme.okta.com
      client_id: 0oa1example
      client_secret_env: MITOSHI_OKTA_SECRET
      require:
        amr: [mfa, hwk]
        max_age_minutes: 480
```

| Field | Meaning |
| --- | --- |
| `require.acr` | The `acr` claim must be one of these. The values are also asked for with `acr_values` |
| `require.amr` | The `amr` claim must hold one of these |
| `require.max_age_minutes` | The person signed in at the provider at most this long ago, 1 to 720. It is asked for with `max_age` and also bounds the session |

The three are checked on the verified ID token, at sign-in. A session also keeps its level: when the configuration asks for more than a session has, the next request of that session ends it. A provider that sends neither claim fails every sign-in, and the check says so beforehand.

### When a sign-in is refused

The browser returns to `/login?error=<error>&reason=<reason>&provider=<id>&request=<request id>`. The page says what happened in plain words, and the request id is the one in the server log and in the audit log, where the line has the detail for the operator (the error of the provider, both issuers, the claim that is missing). Nothing of the provider's text reaches the page.

| `reason` | What to look at |
| --- | --- |
| `provider_unreachable` | The server cannot reach the provider: DNS, proxy, certificate |
| `issuer_mismatch` | `issuer` is not the text that the provider calls itself |
| `client_refused` | The client id or the secret |
| `code_refused` | The redirect address, or a code that was used twice |
| `token_invalid`, `nonce_mismatch` | The ID token does not verify; the log says which part |
| `token_expired` | The clock of one of the two machines |
| `auth_time_missing` | The provider does not send `auth_time`; see its section in [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) |
| `sign_in_too_old`, `level_too_low` | The rule of `require` |
| `provider_denied` | The provider refused the person, usually because the app is not assigned to them |
| `sign_in_expired` | The person took more than 10 minutes, or came back in another browser |
| `account_blocked` | SCIM or an administrator removed the person |
| `github_refused` | GitHub did not finish: the person cancelled there, or GitHub did not take the code or did not answer |
| `session_not_stored` | The database did not take the sign-in, the link or the session |
| `github_account_taken` | The GitHub account is linked to another person, or to the same one before the provider gave them a new id |
| `another_github_account` | The person is linked to another GitHub account |
| `github_account_pinned` | `links` in the [policy file](AUTHZ.md#policy-file) names another GitHub account for the person |

The step at GitHub that follows a company sign-in is refused with `error=link_refused` and one of these reasons, or with `error=no_access` when no binding matches the GitHub account; an account without access is not linked. The audit log has it as `link.refused`, with the subject, the GitHub account as the target and the reason. After a refusal the sign-in page offers to choose another account, and GitHub then asks which one.

The three reasons about an account come from the [link](AUTHZ.md#sign-in-and-link) between a person and a GitHub account, which is one to one. A person is the address of the issuer together with the subject there. Everybody gets a new subject when a realm is imported again, and a new issuer when the provider moves to another address or the company to another provider. They are then refused with `github_account_taken` until the old link is released.

### Release a GitHub account

**Settings, Access, Linked GitHub accounts** shows who has which account, and **Release** takes one link away. In a shell it goes for a whole provider at once:

```sh
mitoshi access release --config server.yaml --user ada
mitoshi access release --config server.yaml --provider okta --apply
mitoshi access release --config server.yaml --provider https://old.example.com/realms/acme --apply
```

`--provider` takes the id of a provider or the address of an issuer, so the links of a provider that is no longer in the configuration are found as well. Without `--apply` the command lists the links and changes nothing.

A release ends the sessions and the personal API tokens of the account, and the next sign-in asks for a GitHub account again. Nobody gets an account by it that is not theirs: linking still takes the sign-in of that account at GitHub. Each one is in the audit log as `access.release`, with the issuer and the subject; the actor of the command is `operator`.

The command needs `platform.mode: ha`, and running servers drop the sessions within 5 seconds. With `platform.mode: single` the links are in the memory of the server: release them in the page, or restart it, which releases all.

## Bindings

A binding gives one role to everyone who matches one condition at one provider.

```json
{
  "auth": {
    "bindings": [
      {"provider": "github", "github_team": "acme/platform", "role": "admin"},
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "engineering", "role": "maintainer", "repos": "acme/*"},
      {"provider": "google", "email_domain": "acme.com", "role": "viewer", "repos": ["acme/web", "infra-*"]}
    ],
    "bindings_file": "/var/lib/mitoshi/bindings.json"
  }
}
```

| Field | Meaning |
| --- | --- |
| `provider` | A provider id |
| exactly one of `group`, `github_team`, `github_org`, `email_domain` | `group`: exact, case-sensitive IdP group, from the token or from SCIM. `github_team`: `org/team-slug`, case-insensitive. `github_org`: organization login. `email_domain`: exact domain of a **verified** email; GitHub emails are never treated as verified |
| `role` | `viewer`, `maintainer`, `admin` or `auditor` ([AUTHZ.md](AUTHZ.md#policy-file)) |
| `repos` | Optional glob or list of globs. With a `/` it is matched against `owner/name`, without it against the name only. Omitted means every repository |
| `without_github` | `true` opens the repositories to people who have no GitHub account, read only, through the GitHub App. Off by default. Needs `group` or `email_domain`, the role `viewer` and full `owner/name` in `repos`, or the role `auditor` and no `repos`. The rules and the risks: [AUTHZ.md](AUTHZ.md#people-without-a-github-account) |

Rules:

- A person gets the roles of **all** matching bindings. The highest of viewer, maintainer and admin is shown as their role; `auditor` is separate.
- No match means no access: the sign-in is refused with `no_access` and audited as `login.denied`. The default answer stays no.
- GitHub teams and organizations are read with the person's own token (`read:org` is requested automatically when bindings are on).
- With a GitHub App client id (`Iv1.`), `scope` is ignored: team bindings need the App's organization Members read permission, organization bindings need Organization read.
- An OIDC binding on `github_team` or `github_org` is evaluated after the GitHub link, so the person passes the provider sign-in first and is refused at the link when nothing matches.
- Bindings feed the same engine as [AUTHZ.md](AUTHZ.md): they become the roles of the subject. With a `policy_file`, its rules decide (write `subject.roles` rules, and any deny rule wins). With bindings and no policy file, each role simply allows its actions on every repository the binding covers.
- GitHub read access is still required for every repository. A binding never opens a repository GitHub hides from that person, except when it says `without_github` and names the repository.

### Session refresh

Bindings are evaluated at sign-in and again at most every 5 minutes on the next request, and at once when an admin edits the bindings. A refresh re-reads the GitHub organizations and teams with the stored token and re-resolves every binding:

| Outcome | Result |
| --- | --- |
| Still matches | The session continues with the new roles |
| No binding matches any more | The session is dropped, the permission cache of that person is purged and `session.revoked` is audited; the next request is `401` |
| GitHub says the token is no longer valid (`401`) | Same as above |
| GitHub is unreachable or rate limited | The session keeps its last membership for another interval; bindings edited meanwhile are still applied to it |

Group changes at an OIDC provider only take effect at the next provider sign-in (at most 12 h, or `require.max_age_minutes`), or at once through SCIM ([AUTHZ.md](AUTHZ.md#scim-provisioning-optional)). A change to a binding, to a SCIM user or to a SCIM group reaches every session on its next request: at once on the replica that took the write, at once on the others through the bus, and within 5 seconds when the notification is lost.

### Session lifetime, rotation and logout

```json
{
  "session": {"ttl_minutes": 480, "idle_minutes": 30}
}
```

| Setting | Meaning |
| --- | --- |
| `session.ttl_minutes` | Absolute lifetime of a session, 5 to 10080 minutes. Default 720 (12 hours). An OIDC session also never outlives the identity provider's authentication time plus 12 hours |
| `session.idle_minutes` | A session with no request for this long ends. Default 0 (off). It cannot exceed `ttl_minutes` |

A sign-in always creates a new session id and destroys the session the browser presented. When a refresh changes the person's roles (a binding edit, a team change), the session id is replaced and the new cookie is sent with that response; the old cookie keeps working for 2 minutes so requests already in flight finish, then it is dead. Sessions used as a bearer value (the terminal) keep their id. `POST /auth/logout`, an admin revoke, a sign-out at the provider, SCIM deprovisioning and a lost membership delete the session on the server; open event streams end at their next ping.

Over HTTPS (`public_url` with `https`, or `tls_cert`) the cookies are named `__Host-mitoshi_session` and `__Host-mitoshi_oauth`. A browser takes a cookie with this prefix only from the host itself, so another site under the same domain, `wiki.example.com` next to `mitoshi.example.com`, can neither plant a session nor begin a sign-in in the browser of a colleague. Without HTTPS the names are `mitoshi_session` and `mitoshi_oauth`, because a browser refuses the prefix there.

The update that brought the prefix signs nobody out. A session from before it still counts under the plain name, and the first answer gives the browser the same session under the new name. Nothing else counts there: the id of a session that began behind the prefix carries a mark and is refused under the plain name, and so are two cookies with that name, because this server sets one. The plain name ends with the last session from before the update, after `session.ttl_minutes` at the latest. Until then another site of the domain could still plant a session that somebody began here before the update; who cannot wait for that puts a new key alone into `session_key_file`, which ends every session at once, and in `platform.mode: ha` the personal API tokens too.

### Sign-out

| Who signs out | What happens |
| --- | --- |
| The person, in Mitoshi | The session ends on the server. With `logout: provider` the answer also holds `redirect`, and the browser goes on to the sign-out of the provider and comes back to `<public_url>/` |
| The person or an administrator, at the provider | The provider posts a signed logout token to `<public_url>/auth/backchannel-logout/<id>` ([Back-Channel Logout 1.0](https://openid.net/specs/openid-connect-backchannel-1_0.html)). Every session of that provider session ends on every replica; a token without a `sid` ends all sessions of the person at that provider |

The logout token is verified as strictly as an ID token: signature, issuer, audience, expiry, the logout event, no `nonce`. It only ends sessions that started before it. The route answers `400` to anything else, writes `logout.refused` to the audit log, and is limited to 50 requests a second per address, so a provider that signs out a whole company is not turned away.

`logout: provider` needs an `end_session_endpoint` in the discovery document. The address of the provider carries the ID token as a hint, so the browser gets a single-use ticket for `GET /auth/logout/continue` instead, and no script of the page ever sees the token. An API token is not a session of the provider: it stays until it is revoked, or until SCIM removes the person.

### Shared state (`platform.mode: ha`)

`platform.mode: single` (default) keeps sessions, pending sign-ins, identity links, revocation tombstones, MCP sessions, device flows and webhook de-duplication in the process. `platform.mode: ha` needs a `postgres://` store and keeps all of them in Postgres (migration `0012_identity_state.sql`, row-level security forced, system tenant only), so a restart signs nobody out and several replicas serve the same sessions.

- Ids are stored as SHA-256 hashes. The GitHub token and the hint for a sign-out at the provider are sealed with AES-256-GCM under a key derived (HKDF) from the session key, bound to the row. No plaintext token or session id is in a table.
- A replica caches a session for at most 5 seconds. Logout, an admin revoke, SCIM deprovisioning, a lost membership and a role change delete or replace the row and publish the id on the platform bus (`state.*` events, the id hash only, always a hint): the other replicas drop it at once, and when the notification is lost the cache bound is the worst case, so a revoked session works for at most 5 seconds on another replica.
- Revocation tombstones are always written: an admin revoke by subject keeps 10 minutes, SCIM deprovisioning and deactivation keep 30 days and activating the user again lifts them; a sign-in checks the subject and the lower-cased email.
- If the membership refresh fails with anything but `401`, the session keeps its last membership, the next try is 30 seconds later, and after 30 minutes without a successful refresh the session is dropped.
- A store failure while loading a session or a tombstone fails closed (`401`/`503`); only webhook de-duplication fails open, because GitHub redelivers.
- The MCP session cap (256) is enforced in SQL under an advisory lock; device-flow polling is gated by one atomic update, so replicas never poll GitHub twice inside the interval. A janitor on every replica sweeps expired rows each minute.

Every unsafe request that carries the session cookie must come from the server's own origin; a request without a matching `Origin` header is refused with `403` and audited as `csrf.denied`. Sign-in endpoints are limited to 2 requests per second per client address (burst 60); every other route has the [limits of a request](SECURITY-MODEL.md#limits-of-a-request).

### Keys that rotate

| Key | How to change it |
| --- | --- |
| Session key, `session_key_file` | One key on each line, 32 bytes or more. The **first** signs cookies and seals tokens; every one still verifies and opens. Put the new key on the first line, keep the old one under it for a day, or for `session.ttl_minutes` when that is longer, then remove it. The file is read again within seconds, on every replica that mounts it: nobody is signed out and nothing restarts. With Postgres the server moves everything that the old key sealed to the new one within minutes, so a personal API token that nobody used in that time goes on too |
| Session key, `session_key_env` | The old key goes into the variable that `platform.session_key_previous_env` names. It needs a restart |
| Client secret, `client_secret_file`, `github.client_secret_file` | Write the new secret to the file. It is used from the next sign-in |
| SCIM token, `scim_token_file` or `auth.scim.token_file` | One token on each line. Add the new one, change the provider, then remove the old one |

A file that became empty, too short or unreadable is not taken: the last good value stays in use and a warning is logged, without the content.

### Editing bindings

Admins edit bindings at **Settings, Access** (`/settings/access`) or through `PUT /api/admin/access/bindings`. The page shows the signed-in people with their role and the binding that gave it, the bindings as lines that change in place and are saved together, the service accounts and tokens, and the providers. **Check a person** takes a login, a verified email, groups, teams or organizations (and a repository) and says who would get what without signing anyone in. A save names the version of the bindings the page read; when somebody else saved in between, it is refused, the page shows their bindings and keeps the edit.

`auth.bindings_file` makes edits survive a restart: the server writes it atomically with mode `0600`, and when the file exists it replaces `auth.bindings`. Without it, edits last until the process restarts. Every write is audited (`access.bindings.replace`, `access.revoke`, `access.resolve`), needs the `admin_access` action (the `admin` role), is refused with `403` without a same-origin `Origin` header, and is refused with `409` when it would remove the caller's own admin binding. An edit that opens a repository with `without_github` is refused with `403` when the administrator's own GitHub account does not read that repository, and with `400` when the server has no GitHub App or the edit opens more than 100 repositories.

## API tokens

A person or an automation can call the API without a browser with a token that starts with `mts_`. Tokens exist in team mode, from **Settings, Tokens** (your own) and **Settings, Access** (every token and the service accounts), and from the endpoints below.

| Property | Rule |
| --- | --- |
| Secret | 32 random bytes after the `mts_` prefix, shown once at creation. Only its SHA-256 is stored, so a database copy cannot be replayed; the 256 bits of entropy make a pepper unnecessary. The last 4 characters are kept as a hint |
| Scopes | `read` views runs, samples and analysis and never writes. `ingest` sends sampler data and reads no run. `metrics` reads `/metrics` and nothing else, for a monitoring system. `admin` reaches every action the owner's own role allows, writes included |
| Repositories | An optional list of `owner/name` or `owner/*` limits, applied to every call and to ingest |
| Expiry | Required. The default is 90 days (`tokens.default_days`), the ceiling 365 days (`tokens.max_days`, at most 3650). A token can never be extended |
| Owner | A signed-in person, or a service account. One owner holds at most 50 active tokens |
| Audit | `token.create`, `token.revoke` and `token.denied` (unknown, malformed, revoked, expired, owner gone, out of scope, out of repository; a denial of a known token names its id and owner, never the secret), plus `serviceaccount.create`, `.update`, `.delete`. Every other entry made with a token carries `via=token token=<id>`. A successful use is not an event; `last_used_at` is written at most once a minute |

What a token can do is the minimum of three things: its scopes, its owner's role, and what GitHub lets the owner read. A `read` token of an admin cannot change settings; an `admin` token of a viewer cannot read the audit log. A token cannot manage tokens or service accounts, on any endpoint below, so a leaked token, an `admin` one included, cannot mint or revoke another one.

A personal token is a long-lived copy of the creating session: it carries the owner's GitHub token and is refreshed like a session (membership every few minutes, bindings on every change). It dies when the owner loses every binding, when GitHub revokes their token, on SCIM deprovisioning (deactivate or delete) or an admin session revoke, and at its expiry. Those two also mark every token of the owner revoked at once, audited as `token.revoke` with `reason=owner_deprovisioned`, and ingest with a personal token needs the live session of the owner, so lost access ends ingest too. With `platform.mode: single` the sessions live in memory, so a restart ends every personal token; use `platform.mode: ha` for tokens that must survive restarts, or a service account.

```text
$ curl -H "Authorization: Bearer mts_..." https://mitoshi.acme.com/api/runs?repo=acme/web
```

| Endpoint | Does |
| --- | --- |
| `POST /api/tokens` | Create your own token: `{"name","scopes":["read"],"repos":["acme/*"],"expires_in_days":30}`. The answer holds `secret` once |
| `GET /api/tokens` | Your tokens with last use and status, and the limits |
| `DELETE /api/tokens/{id}` | Revoke one of your tokens |
| `GET /api/admin/tokens`, `DELETE /api/admin/tokens/{id}` | Admin (`admin_access`): list or revoke any token |

These, and the service account endpoints below, need a session (cookie or terminal sign-in), never a token.

### Service accounts

A service account is a non-human identity with a built-in role and optional repository limits, and no GitHub sign-in: it is for automation that must outlive any person. Its tokens act with that role, limited by their own scopes and repositories, and the policy decides as for any role (a rule must grant the role). The account's role is re-read on every call, so changing it reaches live tokens at once. Deleting the account revokes its tokens.

| Endpoint (admin, `admin_access`) | Does |
| --- | --- |
| `GET /api/admin/service-accounts` | List accounts |
| `PUT /api/admin/service-accounts/{name}` | Create or update: `{"role":"viewer","repos":["acme/*"],"description":"nightly report"}`; names are lowercase letters, digits, `-` and `_` |
| `DELETE /api/admin/service-accounts/{name}` | Delete and revoke its tokens |
| `POST /api/admin/service-accounts/{name}/tokens` | Create a token for the account; the answer holds `secret` once |

### Ingest

An `ingest` token works at `POST /api/ingest`, `POST /api/mcp/report` and `/metrics` (a token with repository limits is refused on the last two, which have no repository). A team server has no shared ingest token: jobs send samples with their own [OIDC token](guide/12-security-and-verification.md) or with an API token of this scope. Ingest is not a policy action, so an ingest token needs no role: its scope and repository limits are its whole authority.

```json
{
  "tokens": {"default_days": 90, "max_days": 365}
}
```

Both keys are optional; zero keeps the built-in value. Tokens live in the store (memory, `.tokens/tokens.json` of the file store, or the `api_tokens` and `service_accounts` tables of Postgres, migration `0024_api_tokens.sql`, system tenant only).

## Terminal sign-in

```text
$ mitoshi login --server https://mitoshi.acme.com
Open https://github.com/login/device and enter the code: WDJB-MJHT
signed in to https://mitoshi.acme.com as alice
```

The command runs the GitHub device flow through the team server. It is available only when GitHub is a sign-in method of that server; with an OIDC-only server it answers `404`, so the identity provider cannot be skipped. The server keeps the device code and the GitHub token; the terminal receives only a signed session value, valid until the server's session limit (12 h), and stores it in `$XDG_CONFIG_HOME/mitoshi/keyring/<server>.json` (`~/.config/...` when unset), directory `0700`, file `0600`. A file readable by others is refused when loaded. The session is sent as `Authorization: Bearer <session>`. `--server` defaults to `MITOSHI_SERVER`, must be `https` (plain `http` only on loopback), and the GitHub OAuth app needs the device flow enabled. The same bindings apply: a person with no matching binding is told so and gets no session.

## Threat notes

- The GitHub token of a person never reaches the browser or the CLI; only the signed session does.
- A session carries no group or role claim a client can edit: roles live on the server and are re-resolved.
- The device flow is rate limited per client address, polls faster than the interval answer `slow_down` without calling GitHub, handles are unguessable, single use and expire with the device code.
- `GET /api/auth/providers` is public by design and lists only id, kind, label and path.
- A redirect that a provider answers at its token endpoint is never followed, and a key under 2048 bits or marked for encryption is not used, so neither the client secret nor a forged token gets through a misconfigured provider.
- A token secret is never logged, audited or stored, only its SHA-256; the API never returns it after creation.
- `email_domain` never matches an unverified email, so a GitHub profile cannot claim a company domain.
