# Security homologation checklist

For teams that review versatile-actions before approving it. Each row names a control, where it is implemented and the
evidence a reviewer can open. The threat model and data inventory are in [SECURITY-MODEL.md](SECURITY-MODEL.md); how to
check a release is in [VERIFY.md](VERIFY.md); the machine-readable facts are in
[security-insights.yml](../security-insights.yml).

Status: **Implemented** means the control exists in the code or the repository settings and a test or workflow checks it.
**Planned (#n)** means it is not delivered; the number is the tracking issue, and "no issue yet" means none was opened.
Controls in `internal/` and `deploy/` are named by path; confirm them at the tag you approve.

## Supply chain

| Control | Where | Evidence | Status |
| --- | --- | --- | --- |
| SBOM, SPDX 2.3 and CycloneDX 1.6, built from the binaries | `tools/release/sbom`, `tools/release/archives.sh` | Release assets `*_sbom.spdx.json` and `*_sbom.cdx.json`; [VERIFY.md](VERIFY.md#sbom) | Implemented (first release) |
| SBOM of the dashboard's JavaScript packages | Release job `web` | Not in the Go SBOMs today | Planned (no issue yet) |
| Build provenance (SLSA) for archives and image | `.github/workflows/release.yml`, `actions/attest-build-provenance` | `gh attestation verify`; bundle asset `*_provenance.sigstore.json` | Implemented (first release) |
| Signing | Keyless Sigstore signatures from the attestations; no long-lived key | `gh attestation verify --signer-workflow` | Implemented (first release) |
| Reproducible builds | `archives.sh`: `-trimpath`, `-buildvcs`, `CGO_ENABLED=0`, `go.mod` toolchain, sorted tar entries, commit-time mtimes | Rebuild the tag and compare `checksums.txt` | Implemented; no independent rebuild job yet (no issue yet) |
| Release is manual, from a tag, draft only | `release.yml` (`workflow_dispatch`, version checked against the ref) | The workflow; maintainers publish the draft | Implemented |
| Least-privilege workflow tokens | `permissions:` per workflow and per job | Read the workflows | Implemented |
| Actions pinned to commit SHAs | Every `uses:` in `.github/workflows` | `grep -rn "uses:" .github/workflows` | Implemented |
| Dependency licences | `dependency-review.yml` denies GPL, LGPL, AGPL, MPL, SSPL and EUPL on every pull request; the release tool refuses any non-permissive Go licence | Workflow runs; release job log | Implemented |
| Known-vulnerable dependencies | `dependency-review.yml` fails on high severity; `security.yml` runs govulncheck; the release scans the binary with `govulncheck -mode=binary` | Workflow runs | Implemented |
| Dependabot | `.github/dependabot.yml` (Go, npm, Actions), grouped weekly | The file; open and merged pull requests | Implemented |
| OpenSSF Scorecard | `scorecard.yml`, results published | [scorecard.dev viewer](https://scorecard.dev/viewer/?uri=github.com/versatile-sh/versatile-actions) | Implemented |
| CodeQL (Go, JavaScript/TypeScript, workflows) | `codeql.yml` | Code scanning alerts | Implemented |
| Semgrep | `security.yml`, shared rules at a pinned tag, gating on new findings | Workflow runs | Implemented |
| gosec through go-lint | `.config/lint/.golangci.yml`, run by `mise run check` | The lint config | Implemented |
| Security Insights file validated against the 2.2.0 schema | `security-insights.yml`, `.github/workflows/security-insights.yml` | Workflow runs | Implemented |
| Vulnerability disclosure | [SECURITY.md](../SECURITY.md): private reporting, response targets | The policy | Implemented |

## Application

| Control | Where | Evidence | Status |
| --- | --- | --- | --- |
| GitHub token never reaches the browser | `internal/server`, `internal/provider` | [SECURITY-MODEL.md](SECURITY-MODEL.md#token-handling); server tests | Implemented |
| OIDC validation on sample ingest: issuer and audience pinned, run identity from claims | `internal/server/oidc.go`, `ingest.go` | `oidc_test.go` | Implemented |
| Webhook HMAC, constant-time compare | `internal/server/webhook.go` | `webhook_test.go` | Implemented |
| CSP and security headers (`nosniff`, framing and referrer policy) | `internal/server/security.go` | Response headers; server tests | Implemented |
| DNS-rebinding guard on the local server (Host allow-list, per-launch access token) | `internal/server/security.go` | `hostGuard`, `accessGate`; tests | Implemented |
| Rate limits per token and client IP | `internal/server/security.go` | Limiter tests | Implemented |
| Request body and per-run sample limits, request timeouts | `internal/server/ingest.go`, `server.go` | Handler tests | Implemented |
| No logs stored | Poller and sampler keep timings and counters only | [Data inventory](SECURITY-MODEL.md#data-inventory) | Implemented |
| Process names only, never arguments or environment | `internal/sampler` | Sampler tests | Implemented |
| Untrusted CI text isolated: escaped in the dashboard, never fed into an action or an agent instruction | `web/`, `internal/view`, `internal/server` | Rendering tests; [SECURITY.md](../SECURITY.md#scope) | Implemented |
| Session cookies signed, `HttpOnly`, `Secure`, `SameSite=Lax` | `internal/server/auth.go` | `auth_test.go` | Implemented |

## Identity and access

| Control | Where | Evidence | Status |
| --- | --- | --- | --- |
| Visitor access mirrors GitHub: each request asks GitHub whether the user can see the repository | `internal/server/auth.go` | `auth_test.go` | Implemented |
| Permission cache of at most 60 s, so a revoked access ends within a minute | `internal/server/auth.go` | Test with an injected clock | Implemented |
| Read-only GitHub App permissions; writes are opt-in per feature | App manifest in `deploy/` | [Permissions per mode](SECURITY-MODEL.md#permissions-per-mode) | Implemented |
| SSO through OIDC | Server | None yet | Planned (no issue yet) |
| RBAC and ABAC | Server | Tracked in the issue | Planned (#11) |

## Data

| Control | Where | Evidence | Status |
| --- | --- | --- | --- |
| Data inventory, with what is never stored | [SECURITY-MODEL.md](SECURITY-MODEL.md#data-inventory) | The document | Implemented |
| Retention: samples 30 days, analyses and run records 365 days, configurable | `internal/store`, `retention_days` | Store tests | Implemented |
| Tenant isolation: Postgres row-level security, forced, plus a Go tenant guard | `internal/store/migrations/0001_init.sql`, `internal/store` | Postgres suite proves tenant A reads nothing of tenant B in every table | Implemented |
| Application role without `BYPASSRLS` and without `UPDATE` or `DELETE` on the audit table | Migrations | Same suite | Implemented |
| Append-only audit log, guarded by grants and triggers | Migrations, `internal/store` | Store tests | Implemented |
| Encryption at rest | The operator's database and disk | Not provided by the tool | Operator responsibility |

## Operations

| Control | Where | Evidence | Status |
| --- | --- | --- | --- |
| Distroless, non-root image; one static binary | `deploy/Dockerfile` | `docker inspect` on the released image | Implemented |
| Read-only root filesystem, no capabilities, no privilege escalation, seccomp `RuntimeDefault` | `deploy/helm/versatile-actions/templates/deployment.yaml` | `helm template` output | Implemented |
| NetworkPolicy with an egress allow-list | `deploy/helm/versatile-actions/templates/networkpolicy.yaml` | `helm template` output | Implemented |
| systemd hardening (`NoNewPrivileges`, `ProtectSystem=strict`, empty capability set, syscall filter) | `deploy/systemd/versatile-actions.service` | `systemd-analyze security` | Implemented |
| Liveness and readiness probes, `/metrics` | `server` mode | Deployment template | Implemented |
| Image deployed by digest | Operator's manifest | [VERIFY.md](VERIFY.md#container-image) | Operator responsibility |

## Framework mapping

These mappings show how the controls line up. They are not a certification and not legal advice.

| Framework | Requirement | Rows above |
| --- | --- | --- |
| SOC 2 CC6 (logical access) | Authentication, least privilege, tenant separation | Identity and access; tenant isolation; token handling; read-only App permissions |
| SOC 2 CC7 (operations and monitoring) | Detect and respond | Audit log; `/metrics`; vulnerability disclosure; govulncheck, CodeQL, Semgrep, Scorecard, Dependabot |
| SOC 2 CC8 (change management) | Reviewed, controlled change | Pull-request-only changes; pinned actions; draft-only release from a tag; attested artifacts; forward-only migrations |
| LGPD art. 6 (minimisation, purpose) | Collect only what is needed | No logs, arguments, secrets or source; the actor login is the only personal datum |
| LGPD art. 15-16 (end of processing) | Delete when the purpose ends | Retention defaults; pruning deletes rows |
| LGPD art. 18 and 46 (rights, security) | Access, deletion, safeguards | Audit and run data queryable per actor; the controls above are the technical safeguards |
