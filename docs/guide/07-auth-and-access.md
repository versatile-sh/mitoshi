# Authentication and access

This applies to `mitoshi server`. In local mode (`serve`, `watch`, `tui`) there is no sign-in: the server listens on loopback and uses your own token. The authorization model is specified in [AUTHZ.md](../AUTHZ.md).

## What exists today

| Capability | Status |
|---|---|
| Sign in with GitHub OAuth (`github.client_id`, `client_secret_env`, `session_key_env`) | Available |
| OIDC provider sign-in with PKCE, then linking one GitHub login (`identity.provider: "oidc"`) | Available |
| Roles from IdP groups and an allow/deny policy file (`policy_file`) | Available |
| Access page showing the loaded roles and rules, read only | Available |
| Audit log of sign-ins and repository reads (`GET /api/admin/audit`) | Available |
| SCIM deprovision endpoint (`scim_token_env`) | Available |
| GitHub device flow and `gh` token sign-in in local mode | In progress (issue #45) |
| Provider presets and role bindings edited in the Access page | In progress (issue #45) |
| Mirroring GitHub organization teams and repository permissions into roles | In progress (issue #45) |

The in-progress rows are not in the code of this branch. Do not rely on them.

## How access is decided

A repository is served only when both checks pass on every request. GitHub must say the signed-in person can read it (checked with that person's own token, cached at most 60 s), and the policy must allow the action. The App installation token never answers a user request. The default answer is no.

## Providers

Any OpenID Connect issuer works. Configure it in the server config:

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

| Provider | Issuer | Notes |
|---|---|---|
| Okta | `https://<org>.okta.com` | Add a `groups` claim to the ID token |
| Keycloak | `https://<host>/realms/<realm>` | Add a groups mapper to the client |
| Entra ID | `https://login.microsoftonline.com/<tenant>/v2.0` | Tenant-specific issuer, never `common`. It sends no `email_verified`, so write rules on groups |
| Google Workspace | `https://accounts.google.com` | No groups claim; write rules on `logins` or verified `email_domains` |

The issuer values are the providers' usual forms; confirm yours in the provider's console.

Register two redirect URIs. The provider gets `<public_url>/auth/callback`. The GitHub OAuth App gets `<public_url>/auth/link/callback` with `oidc`, or `<public_url>/auth/callback` with `github`. With an IdP the person must also link one GitHub login before any repository answers; until then the answer is `403 account link required`.

## Roles and policy

| Role | Actions |
|---|---|
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | viewer plus `export` (Markdown analysis, job logs) |
| `admin` | maintainer plus `admin_audit` |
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

## Machines

Samplers authenticate with the job's OIDC token (`oidc.issuer`, `oidc.audience`) and never receive a user session. Webhooks are verified by HMAC.

## Sharing a local server

`serve --addr 0.0.0.0:7788` is refused without `--allow-remote`. With it, the server prints a one-time URL (`/?access=...`); opening it sets a cookie for that browser. For more than one person use the team server.
