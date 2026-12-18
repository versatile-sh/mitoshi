# Releases

**No release has been published yet.** There is no version number, no download and no checksum to verify today. This page says what you can do now and what the release process is built to provide once a tag exists.

## Install from source today

The installer detects that no release exists and builds the `main` branch with `go install`. It needs Go 1.27.3 or later, `curl` or `wget`, and `tar`, and it never needs sudo. It supports Linux and macOS on amd64 and arm64.

```sh
curl -fsSL mitoshi.versatile.sh/install | sh
mitoshi version
```

It installs into `~/.local/bin` (`-b <dir>` or `MITOSHI_INSTALL_DIR` changes that). To build by hand:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
go build ./cmd/mitoshi
```

A build from `main` is not a reviewed release: it has no version, no checksum and no provenance. The sampler action behaves the same way: `setup-go: "true"` builds it from source, and `version: X.Y.Z` only works once a release exists.

## What a release will contain

This is the design of the release workflow (`.github/workflows/release.yml`) and of the procedure in [verify a release](../VERIFY.md). Nothing has been published, and no release has been verified.

- **Versions** are `vX.Y.Z` tags. Archives are named `mitoshi_<version>_<os>_<arch>.tar.gz`, with ZIP on Windows, for Linux, macOS and Windows on amd64 and arm64.
- **Checksums**: a `checksums.txt` with the SHA-256 of every archive. The installer checks the archive it downloads against it.
- **Attestations**: build provenance that you check with `gh attestation verify`, tied to the release workflow and the tag, plus Sigstore signatures that you check with `cosign`.
- **SBOMs** in SPDX and CycloneDX for the Go and web inventories.
- **A container image**, verified by digest, once one is published. None exists yet, so the Docker and Helm paths of the [deploy guide](../DEPLOY.md) build from a clone.
- **A manual release**: the workflow runs only when a maintainer starts it, and the maintainer reviews the draft assets before publishing.

## Verify, once a release exists

The installer verifies the SHA-256 for you and, when `gh` is installed and signed in, the attestation. To check by hand, follow [verify a release](../VERIFY.md). It covers the binary, the SBOMs, the container image and SLSA provenance, with commands you run from a clean checkout of the tag. If an asset is missing or a check fails, do not install it.

## Changelog

There is no changelog until the first release. After it, each release lists its changes in the GitHub release notes.

## License

Mitoshi is MIT licensed ([LICENSE](https://github.com/versatile-sh/mitoshi/blob/main/LICENSE)). The reviewed direct dependencies are listed in [dependencies](../DEPENDENCIES.md).
