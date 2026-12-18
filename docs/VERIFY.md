# Verify a release

Run these Bash blocks in order from a clean checkout of the reviewed tag. Use a trusted local commit, an authenticated GitHub CLI, cosign 3, jq, Docker Buildx and GNU coreutils. Stop on any missing asset, failed verification or unexpected identity. Record the output with the approval decision. The [manual release workflow](../.github/workflows/release.yml) uploads draft assets and pushes a versioned image before a maintainer publishes the draft. A registry tag alone does not indicate approval.

## Binary

Set `VERSION` to the approved numeric version without the leading v. Confirm that HEAD is the independently reviewed commit. The example selects Linux amd64. Other targets are Linux, Darwin and Windows on amd64 and arm64, with ZIP archives on Windows.

```bash
set -euo pipefail
: "${VERSION:?Set VERSION to the reviewed X.Y.Z}"
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
repo=versatile-sh/versatile-actions
tag="v$VERSION"
commit=$(git rev-parse HEAD)
test "$(git rev-parse "$tag^{commit}")" = "$commit"
workflow="$repo/.github/workflows/release.yml"
identity="https://github.com/$workflow@refs/tags/$tag"
issuer=https://token.actions.githubusercontent.com
policy=(-R "$repo" --signer-workflow "$workflow" --source-ref "refs/tags/$tag" --source-digest "$commit" --deny-self-hosted-runners)
prefix="versatile-actions_$VERSION"
archive="${prefix}_linux_amd64.tar.gz"
bundle="${prefix}_provenance.sigstore.json"
mkdir "verify-$tag"
cd "verify-$tag"
gh release download "$tag" -R "$repo"
for file in checksums.txt "$archive"; do
  gh attestation verify "$file" "${policy[@]}" --bundle "$bundle"
  cosign verify-blob --bundle "$file.sigstore.json" --certificate-identity "$identity" \
    --certificate-oidc-issuer "$issuer" "$file"
done
sha256sum --check --strict checksums.txt
```

The authenticated manifest covers six archives, four SBOMs and the release-wide Go notices. Every archive includes the binary, licence, README, security policy and platform-specific Go notices. The provenance bundle covers those release assets and the checksum manifest. The per-file cosign bundles are separate signatures. Repeat the loop for each archive you intend to use.

## SBOM

The Go inventories use linked module build information and the copied-code manifest across all six targets. The web inventories cover the installed npm dependency tree including development tools on the build host. They do not establish which modules survive bundling. The image attestations describe application components only. Review the distroless base separately.

Verify provenance for each downloaded SBOM and match its JSON content to a signed predicate for the subject. Checking only the predicate type could accept one inventory twice.

```bash
verify_sboms() {
  local subject=$1 kind predicate file
  for kind in spdx cdx; do
    predicate=https://cyclonedx.org/bom
    if [[ $kind == spdx ]]; then predicate=https://spdx.dev/Document/v2.3; fi
    gh attestation verify "$subject" "${policy[@]}" --predicate-type "$predicate" --format json > "verified-$kind.json"
    for file in "${prefix}_sbom.$kind.json" "${prefix}_web_sbom.$kind.json"; do
      gh attestation verify "$file" "${policy[@]}" --bundle "$bundle"
      jq -e --slurpfile expected "$file" 'any(.[]; .verificationResult.statement.predicate == $expected[0])' "verified-$kind.json"
    done
  done
}
verify_sboms "$archive"
jq '.packages[] | {name, versionInfo, licenseDeclared}' "${prefix}"*_sbom.spdx.json
jq '.components[] | {name, version, licenses}' "${prefix}"*_sbom.cdx.json
```

The release allows MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0 and ISC. Unknown or compound npm declarations require review and block publication. Go checks linked modules and recorded copied components. Review the OSV-Scanner results for go.mod and the pnpm lockfile, plus govulncheck results for source and the Linux amd64 executable. Assess each finding against the exact version before issuing a [VEX statement](vex.template.json). Report vulnerabilities through [SECURITY.md](../SECURITY.md).

## Container image

Resolve the registry reference once. Compare the resulting digest with the release record and deploy only the verified digest.

```bash
image="ghcr.io/$repo"
digest=$(docker buildx imagetools inspect "$image:$VERSION" --format '{{.Manifest.Digest}}')
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
subject="$image@$digest"
cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$subject"
gh attestation verify "oci://$subject" "${policy[@]}"
verify_sboms "oci://$subject"
printf '%s\n' "$subject"
```

## SLSA provenance and rebuilds

Use [gh attestation verify](https://cli.github.com/manual/gh_attestation_verify) above for this workflow. The [slsa-verifier GitHub command](https://github.com/slsa-framework/slsa-verifier/blob/v2.7.1/README.md#verification-for-github-attest-build-provenance-attestations) restricts trusted builders. Version 2.7.1 excludes this repository's workflow. The exact compatibility check below is expected to reject that builder. If independent verification with this tool is mandatory, keep approval pending. Never substitute an unrelated builder identity.

```bash
slsa-verifier verify-github-attestation --source-uri "github.com/$repo" \
  --builder-id "https://github.com/$workflow" --attestation-path "$bundle" "$archive"
```

The workflow sets SOURCE_DATE_EPOCH from the tagged commit, uses the Go version in go.mod, CGO_ENABLED=0, -trimpath and -buildvcs=false, and normalizes archive order and modification times. The image uses the scanned Linux amd64 archive. Compare archive hashes across independent builds. npm SBOM UUIDs and creation times, signatures and attestations can vary. Build L3 remains a [target](SECURITY-HOMOLOGATION.md) because the build and signing steps share trust.
