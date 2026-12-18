# Security and verification

## What Mitoshi does with your data

- The GitHub token stays in the process. It never reaches the browser, and it is never logged or stored.
- Text that comes from CI (step names, commit titles, log lines) is treated as untrusted. It is bounded, stripped of control characters and escaped wherever it is shown. Findings keep it apart from their action text.
- Nothing runs on your behalf. Suggested fixes are text. Writing to GitHub (a check run for the sampler, a pull request comment) is opt-in per feature.
- The sampler reads counters, process names and memory. It never records process arguments or environment.
- External detectors and `mitoshi.yaml` rules run with no token and no shell, and only from a file you pass with `--config`.

## Documents

| Document | For |
|---|---|
| [SECURITY-MODEL.md](../SECURITY-MODEL.md) | Threat model, data inventory, retention and controls |
| [SECURITY-HOMOLOGATION.md](../SECURITY-HOMOLOGATION.md) | A checklist for teams that review it before approving it |
| [AUTHZ.md](../AUTHZ.md) | Who may read which repository, and the bypass analysis |
| [VERIFY.md](../VERIFY.md) | Verify a release: checksums, signatures, provenance and SBOMs |
| [DEPENDENCIES.md](../DEPENDENCIES.md) | Review of direct dependencies |
| [SECURITY.md](../../SECURITY.md) | Report a vulnerability, response targets |

## Verify a release

There is no published release yet. Releases will ship six archives, `checksums.txt`, provenance attestations, cosign signatures and SBOMs. The order of the checks is in [VERIFY.md](../VERIFY.md); the core is:

```sh
gh release download "v$VERSION" -R versatile-sh/mitoshi
gh attestation verify checksums.txt -R versatile-sh/mitoshi --signer-workflow versatile-sh/mitoshi/.github/workflows/release.yml
sha256sum --check --strict checksums.txt
```

Use the full blocks of VERIFY.md for approval, since they also pin the source ref and digest.

## SBOM and VEX

Each release carries SBOMs for the Go binaries and the web dependency tree. `docs/vex.template.json` is the template for vulnerability exploitability statements. The generator is `tools/release/sbom`.

## Report a vulnerability

Use GitHub private vulnerability reporting on the repository's Security tab. Do not open a public issue. Never include a real token.
