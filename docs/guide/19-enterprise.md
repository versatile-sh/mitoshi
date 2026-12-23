# Mitoshi for enterprise

This page is for the people who review a tool before a company runs it: platform, security and compliance teams. It lists what the team server does today and where each control is specified and tested. It claims no certification. The approval checklist in [SECURITY-HOMOLOGATION.md](../SECURITY-HOMOLOGATION.md) marks every control as implemented, configured, operator-owned or planned, and its first line says approval is pending.

Everything here applies to `mitoshi server`. Local mode has no sign-in: it listens on loopback and uses your own token.

## Deployment

- One binary. `mitoshi server` is the same executable as the CLI. The container image is distroless and runs without a shell.
- State in Postgres 14 or newer. Optional S3-compatible storage (or a directory on one host) holds stored job logs; it is off by default. See [Deploy Mitoshi](../DEPLOY.md).
- Self-hosted. Nothing is uploaded to a vendor-hosted Mitoshi service. GitHub, your identity provider and any AI client you connect have their own data flows.
- GitHub Enterprise Server and GHE.com are supported through the API URL.
- It runs without internet access: images from your own registry, certificates of your own authority, and a test that proves which addresses the server asks. See [Without internet access](../DEPLOY.md#without-internet-access).
- Run it with Docker Compose, Helm (network policy on by default), systemd or the Render blueprint. Several replicas work as one server with `ha.enabled` in the chart: see [Several replicas](../DEPLOY.md#several-replicas).

## Identity and access

- Sign in with GitHub OAuth, or with any OpenID Connect issuer: Okta, Keycloak, Microsoft Entra ID or Google Workspace. The callback checks a single-use state, PKCE S256, nonce, issuer, audience and expiry.
- Roles come from identity provider groups, GitHub teams and organizations, or verified email domains. The built-in roles are `viewer`, `maintainer`, `admin` and `auditor`; a policy file adds your own.
- A repository is served only when GitHub says the person can read it and the policy allows the action. The default answer is no. Both checks run on every request, including live streams.
- The tenant is the repository owner. Every table in Postgres forces row-level security, and the server refuses to start on a database role that is a superuser or can bypass it.
- A person who lacks an action sees `404` on admin routes, so the route does not reveal itself.
- Sessions have an absolute lifetime and an optional idle timeout, rotate on a role change, and end at once on logout, revocation or SCIM deactivation or deletion.
- Personal access tokens and service accounts replace shared secrets for automation: scopes (`read`, `ingest`, `metrics`, `admin`), repository limits, a required expiry (90 days by default, 365 at most), last-used time, listing and revocation for the owner and for admins, every create, revoke and refusal audited, the tokens of a person revoked with SCIM deprovisioning or an admin session revoke, secrets stored only as a SHA-256 and shown once. A token never exceeds its owner's role, and a service account acts with a configured role binding ([AUTH.md](../AUTH.md#api-tokens)).
- SCIM 2.0 provisioning (`/scim/v2`: Users, Groups, filters, pagination, `PATCH` as Okta and Entra ID send it) keeps the directory in step with the identity provider, and `identity.scim_group_roles` turns group membership into roles. Every write is audited.
- Access bindings are replaced through an admin endpoint and every change is audited. With database-backed settings they are also versioned, and a concurrent edit is refused instead of overwritten.

See [Authentication and access](../guide/07-auth-and-access.md) and [AUTHZ.md](../AUTHZ.md).

## Audit and compliance

- Every sign-in, policy decision, admin change, denied credential and retention sweep writes an audit row with the actor, action, target, request id and source address. Admin changes carry before and after digests, never the values.
- Each tenant has its own hash chain. In Postgres the rows are append-only by trigger and the application role cannot delete them. `GET /api/admin/audit/verify` walks the chain and names the first broken row. The chain makes edits evident but cannot stop a writer who rewrites the whole store: keep the reported head outside the server to detect that.
- Audit export streams CSV or NDJSON, needs both the audit and export permissions, and writes its own audit row first.
- The audit log also leaves as it is written: syslog over TLS, HTTPS JSON lines with a token, or OpenTelemetry logs. Delivery is at least once and in the order of each chain, a gap is announced, and the server says how far behind each stream is. See [Audit stream](../GOVERNANCE.md#audit-stream).
- The compliance page reports the build version and commit, the provenance status, an SBOM summary and the dependency policy. It is evidence to review, not a certification.
- Data erasure answers LGPD art. 18 and GDPR art. 17: an admin can erase a person, a repository or an organisation from **Settings, Access, Erase**, or through `POST /api/admin/erasure/{user,repo,org}`. Every request can be a dry run that returns row counts per table and the number of stored objects; a real run needs the typed name, is audited with who, scope and counts (never the erased content), and is safe to repeat. Erasing a person keeps the audit chain verifiable: their rows keep a pseudonym instead of their login. See [Governance](../GOVERNANCE.md#data-erasure).
- Retention is a setting per kind of data. Defaults are 365 days for runs, 30 for samples, 7 for logs and 365 for audit; `-1` keeps a kind forever.

See [Governance](../GOVERNANCE.md).

## Supply chain

- Releases are built to ship checksums, keyless signatures, build provenance attestations and SBOMs, and you verify them with `gh attestation` and `cosign` ([VERIFY.md](../VERIFY.md)). No release is published yet.
- A build with the `sbom` tag embeds the SBOM for the compliance page; the release archives ship the SBOM files next to the binary instead.
- Dependencies are permissive licences only, with the standard library first. [DEPENDENCIES.md](../DEPENDENCIES.md) reviews each direct one.
- The SLSA Build L3 target is listed as planned in the checklist. No build level is claimed.

## Browser and network hardening

- A strict Content Security Policy with no inline script and no inline style markup, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, COOP and CORP, HSTS under TLS, and `no-store` on API and auth paths.
- Every unsafe request that carries the session cookie needs a same-origin `Origin`. Sign-in endpoints are rate limited per address.
- Over HTTPS the names of the cookies start with `__Host-`: a browser takes them from this host only, so another site of the same domain cannot plant a session.
- GitHub webhooks are verified with HMAC-SHA256 in constant time and deduplicated by delivery id. Samplers authenticate with the job's own Actions OIDC token.

## The AI assistant and MCP

- The MCP server and the optional assistant only read. They call the same tools, with the same per-repository checks and audit entries as a signed-in person.
- The assistant is off by default at two layers, the operator and the organization, and needs the `use_ai` action. Each turn is audited with digests of the redacted prompt and answer.
- Log text reaches a model only inside a fixed untrusted envelope, redacted first and cut at a byte cap.

See [The assistant](../guide/18-ai-assistant.md) and [Agents](../guide/15-agents.md).

## What is not claimed

- No certification, attestation of compliance or achieved SLSA level.
- The checklist lists open gaps, for example independent reproducible builds and a requirement-by-requirement ASVS assessment.
- Several replicas are off by default. With `ha.enabled` in the chart they work as one server, which a test proves with two processes on one Postgres; what they do not share is listed in [Several replicas](../DEPLOY.md#several-replicas).
- Without SCIM, a changed group at the identity provider applies at the next sign-in. A sign-out there ends the session here when the provider sends back-channel logout.
