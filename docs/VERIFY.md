# Verifying a release

Every release of versatile-actions is built by [release.yml](../.github/workflows/release.yml) on a GitHub-hosted runner
from a pushed tag. The workflow never creates a tag or publishes a release: it fills a draft, and a maintainer publishes
it after the assets verify. Nothing here replaces reading the workflow; each step below is a check you can run yourself.

## What a release carries

| Asset | What it is |
| --- | --- |
| `versatile-actions_<version>_<os>_<arch>.tar.gz` (`.zip` on Windows) | The binary with the dashboard embedded, `LICENSE`, `README.md`, `SECURITY.md` and its own `THIRD_PARTY_NOTICES.txt`; Linux, macOS and Windows on amd64 and arm64 |
| `checksums.txt` | SHA-256 of every archive, both SBOMs and `THIRD_PARTY_NOTICES.txt` |
| `versatile-actions_<version>_sbom.spdx.json` | SPDX 2.3 SBOM, built from the build info of the released binaries |
| `versatile-actions_<version>_sbom.cdx.json` | CycloneDX 1.6 SBOM, same source |
| `THIRD_PARTY_NOTICES.txt` | Licence and NOTICE text of every linked module |
| `versatile-actions_<version>_provenance.sigstore.json` | The SLSA provenance bundle, for offline verification |
| `ghcr.io/versatile-sh/versatile-actions:<version>` | The container image, with build provenance and an SBOM attestation |

Builds use `CGO_ENABLED=0`, `-trimpath`, `-buildvcs` and the Go release named by `go.mod`. The dashboard is built first
in `web/` with `pnpm install --frozen-lockfile` and `pnpm build` and embedded in the binary. Archives are written with
sorted entries, zeroed owners and the commit time as modification time, so the same tag gives the same archive bytes.

## Binary

Download the archive, `checksums.txt` and the bundle into one folder, then run:

```sh
sha256sum --check --ignore-missing checksums.txt
gh attestation verify versatile-actions_<version>_linux_amd64.tar.gz -R versatile-sh/versatile-actions
```

The strictest form pins the workflow that signed the build, rejects self-hosted runners and works from the downloaded
bundle:

```sh
gh attestation verify versatile-actions_<version>_linux_amd64.tar.gz -R versatile-sh/versatile-actions \
  --bundle versatile-actions_<version>_provenance.sigstore.json \
  --signer-workflow versatile-sh/versatile-actions/.github/workflows/release.yml \
  --deny-self-hosted-runners
```

A pass proves the archive was produced by `release.yml` of this repository, from the tag the attestation names, on a
GitHub-hosted runner. A failure means do not run the file.

## SBOM

Both documents are attested to every archive. Verify and read one:

```sh
gh attestation verify versatile-actions_<version>_linux_amd64.tar.gz -R versatile-sh/versatile-actions \
  --predicate-type https://spdx.dev/Document/v2.3
gh attestation verify versatile-actions_<version>_linux_amd64.tar.gz -R versatile-sh/versatile-actions \
  --predicate-type https://cyclonedx.org/bom
jq '.packages[] | {name, versionInfo, licenseConcluded}' versatile-actions_<version>_sbom.spdx.json
jq '.components[] | {name, version, licenses}' versatile-actions_<version>_sbom.cdx.json
```

The SBOMs list the Go modules linked into the binaries, with versions and checksums. Release tooling refuses any licence
outside MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, ISC, Unlicense and 0BSD. JavaScript packages bundled into the
dashboard are not in these documents yet; see [SECURITY-HOMOLOGATION.md](SECURITY-HOMOLOGATION.md).

## Container image

```sh
gh attestation verify oci://ghcr.io/versatile-sh/versatile-actions:<version> -R versatile-sh/versatile-actions \
  --signer-workflow versatile-sh/versatile-actions/.github/workflows/release.yml
gh attestation verify oci://ghcr.io/versatile-sh/versatile-actions:<version> -R versatile-sh/versatile-actions \
  --predicate-type https://cyclonedx.org/bom
```

Deploy by digest, not by tag: resolve the tag once with `docker buildx imagetools inspect
ghcr.io/versatile-sh/versatile-actions:<version>` and pin `@sha256:...` in your manifest or Helm values. The image holds
one static binary on a distroless non-root base. Its SBOM attestation is the one of the binary; the base image layers
are described by the base image's own publisher.

## Source and vulnerabilities

- Check the tag against the commit you reviewed: `git rev-parse v<version>^{commit}`.
- The release workflow runs `govulncheck -mode=binary` on the Linux amd64 binary before attesting anything.
- Report a problem privately as described in [SECURITY.md](../SECURITY.md).
