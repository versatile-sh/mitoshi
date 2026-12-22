# Verify a release

Run these Bash blocks in order from a clean checkout of the reviewed tag. Use a trusted local commit, an authenticated GitHub CLI, cosign 3, jq, Docker Buildx and GNU coreutils. Stop on any missing asset, failed verification or unexpected identity. Record the output with the approval decision. The [manual release workflow](../.github/workflows/release.yml) uploads draft assets and pushes a versioned image before a maintainer publishes the draft. A registry tag alone does not indicate approval.

## Binary

Set `VERSION` to the approved numeric version without the leading v. Confirm that HEAD is the independently reviewed commit. The example selects Linux amd64. Other targets are Linux, Darwin and Windows on amd64 and arm64, with ZIP archives on Windows.

```bash
set -euo pipefail
: "${VERSION:?Set VERSION to the reviewed X.Y.Z}"
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
repo=versatile-sh/mitoshi
tag="v$VERSION"
commit=$(git rev-parse HEAD)
test "$(git rev-parse "$tag^{commit}")" = "$commit"
workflow="$repo/.github/workflows/release.yml"
identity="https://github.com/$workflow@refs/tags/$tag"
issuer=https://token.actions.githubusercontent.com
policy=(-R "$repo" --signer-workflow "$workflow" --source-ref "refs/tags/$tag" --source-digest "$commit" --deny-self-hosted-runners)
prefix="mitoshi_$VERSION"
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

The authenticated manifest covers six archives, four SBOMs, the release-wide Go notices and, when the release has them, its [vulnerability statements](#vulnerability-statements). Every archive includes the binary, licence, README, security policy and platform-specific Go notices. The provenance bundle covers those release assets and the checksum manifest. The per-file cosign bundles are separate signatures. Repeat the loop for each archive you intend to use.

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

The release allows MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0 and ISC. Unknown or compound npm declarations require review and block publication. Go checks linked modules and recorded copied components. Review the OSV-Scanner results for go.mod and the pnpm lockfile, plus govulncheck results for source and the Linux amd64 executable. Report vulnerabilities through [SECURITY.md](../SECURITY.md).

## Vulnerability statements

A scanner of your own can name a vulnerability in a component that Mitoshi ships and does not use in a way that matters. When the maintainers know of one on the day of the release, the release carries `mitoshi_$VERSION.openvex.json`, an [OpenVEX 0.2.0](https://github.com/openvex/spec) document that says for each one whether the release is affected, why, and what to do. It is in `checksums.txt` and in the provenance. Trivy and Grype read it with `--vex`. No such file in a release means that no finding was known on that day.

```bash
vex="mitoshi_$VERSION.openvex.json"
if [[ -f $vex ]]; then
  gh attestation verify "$vex" "${policy[@]}" --bundle "$bundle"
  jq -r '.statements[] | [.vulnerability.name, .status, .products[0].subcomponents[0]["@id"], .impact_statement // .action_statement] | @tsv' "$vex"
fi
```

`tools/release/vex` writes the document. It takes what govulncheck proved with the call graph of the release, and what a person assessed in [`assessments.json`](../tools/release/vex/assessments.json) with the evidence and the date. An assessment holds for exact versions of a component, so it ends when the component changes. A finding that neither covers stops the release.

A vulnerability that becomes known later gets a new revision of the same document. Assets of a published release are never replaced, so the revision is committed to `docs/vex/` of `main`, with the same name and a higher `version`:

```bash
go run ./tools/release/vex -version "$VERSION" -epoch "$(git log -1 --format=%ct "v$VERSION")" -revision 2 -updated "$(date +%s)" \
  -out docs/vex -sbom "mitoshi_${VERSION}_sbom.cdx.json" -sbom "mitoshi_${VERSION}_web_sbom.cdx.json"
```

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

## Rebuild the release yourself

One commit always gives the same archives, SBOMs and notices, so you can check that what was published came from the source you reviewed. On Linux with Git, GNU tar, coreutils, zip, jq, Corepack, the Go version of `go.mod` and the versions of Node.js and npm that the first line prints, in a clone that has the tag:

```bash
jq -r '.metadata.tools[] | .name + " " + .version' "verify-v$VERSION/mitoshi_${VERSION}_web_sbom.cdx.json"
git checkout --detach "v$VERSION"
corepack enable
tools/release/reproduce.sh "$VERSION" "verify-v$VERSION/checksums.txt"
```

It builds the tag in a temporary folder and compares each digest with the list of the release. It ends with an error when one differs, or when the release has a file that the source does not explain. The release workflow does the same on a second runner before a maintainer publishes the draft. On each full CI run the job `reproducible` builds the commit twice, in folders of different names and depths and with another time zone, language and file mode, and compares the two.

## SLSA provenance

Use [gh attestation verify](https://cli.github.com/manual/gh_attestation_verify) above for this workflow. The [slsa-verifier GitHub command](https://github.com/slsa-framework/slsa-verifier/blob/v2.7.1/README.md#verification-for-github-attest-build-provenance-attestations) restricts trusted builders. Version 2.7.1 excludes this repository's workflow. The exact compatibility check below is expected to reject that builder. If independent verification with this tool is mandatory, keep approval pending. Never substitute an unrelated builder identity.

```bash
slsa-verifier verify-github-attestation --source-uri "github.com/$repo" \
  --builder-id "https://github.com/$workflow" --attestation-path "$bundle" "$archive"
```

The workflow sets SOURCE_DATE_EPOCH from the tagged commit, uses the Go version in go.mod, CGO_ENABLED=0, -trimpath and -buildvcs=false, and normalizes archive order and modification times. The image uses the scanned Linux amd64 archive. The identifiers and times of the npm SBOMs come from their content and from the commit. Signatures, attestations and the vulnerability statements are the only files that another build does not give again. Build L3 remains a [target](SECURITY-HOMOLOGATION.md) because the build and signing steps share trust.
