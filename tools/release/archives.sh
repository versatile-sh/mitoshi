#!/usr/bin/env bash
# Builds the release assets of the pushed tag vX.Y.Z into <out dir>:
#   tools/release/archives.sh X.Y.Z <out dir>
# versatile-actions_<version>_<os>_<arch>.tar.gz (.zip on Windows), each with the binary, LICENSE, README.md, SECURITY.md
# and THIRD_PARTY_NOTICES.txt; the release-wide THIRD_PARTY_NOTICES.txt; the SPDX 2.3 and CycloneDX 1.6 SBOMs; checksums.txt.
# The dashboard must already be built into web/static (pnpm build in web/): it is embedded in every binary. Each binary is
# built from the checkout of the tag with the Go release its go.mod names, -trimpath, -buildvcs and CGO_ENABLED=0.
set -euo pipefail
v=${1:?usage: archives.sh X.Y.Z <out dir>}
out=${2:?usage: archives.sh X.Y.Z <out dir>}
[[ $v =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || { echo "version must be X.Y.Z" >&2; exit 2; }
product=versatile-actions
cd "$(git rev-parse --show-toplevel)"
[[ $(git rev-parse HEAD) == "$(git rev-parse "v$v^{commit}")" ]] || { echo "HEAD is not v$v" >&2; exit 1; }
[[ -f web/static/index.html ]] || { echo "web/static/index.html is missing: build the dashboard first" >&2; exit 1; }
[[ -z $(git status --porcelain) ]] || { echo "the tree is not clean after the dashboard build; web/static must be ignored or committed as built" >&2; git status --porcelain >&2; exit 1; }
want=$(sed -n 's/^toolchain //p' go.mod)
[[ -n $want ]] || want=go$(sed -n 's/^go //p' go.mod)
[[ $(go env GOVERSION) == "$want" ]] || { echo "go is $(go env GOVERSION); v$v is built with $want" >&2; exit 1; }
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'chmod -R u+w "$work" 2>/dev/null; rm -rf "$work"' EXIT
stamp=$(git log -1 --format=%ct "v$v")
export GOENV=off GOWORK=off CGO_ENABLED=0 GOBIN='' GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOPATH=$work/gopath GOMODCACHE=$work/modcache
host=$(go env GOHOSTOS)_$(go env GOHOSTARCH)
mkdir -p "$work/src" "$work/stage"
git archive "v$v" | tar -x -C "$work/src"
(cd "$work/src" && go build -trimpath -o "$work/sbom" ./tools/release/sbom)
flags=(-version "$v" -src "$work/src" -modcache "$GOMODCACHE" -stage "$work/stage" -go "$want")
goroot=$(go env GOROOT)
for os in ${RELEASE_OS:-linux darwin windows}; do
  for arch in ${RELEASE_ARCH:-amd64 arm64}; do
    name=${product}_${v}_${os}_${arch}
    exe=$product
    [[ $os == windows ]] && exe=$product.exe
    mkdir -p "$work/stage/$name"
    GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=true -ldflags "-s -w -X main.version=v$v" -o "$work/stage/$name/$exe" ./cmd/versatile-actions
    for f in LICENSE README.md SECURITY.md; do git show "v$v:$f" >"$work/stage/$name/$f"; done
  done
done
for dir in "$work"/stage/${product}_"$v"_*; do
  name=$(basename "$dir")
  "$work/sbom" notices "${flags[@]}" -goroot "$goroot" -platform "${name#"${product}"_"$v"_}" >"$dir/THIRD_PARTY_NOTICES.txt"
  find "$dir" -exec touch -h -d "@$stamp" {} +
  if [[ $name == *_windows_* ]]; then
    (cd "$work/stage" && find "$name" -print | LC_ALL=C sort | TZ=UTC zip -X -D -q -@ "$out/$name.zip")
  else
    tar -C "$work/stage" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$stamp" -cf - "$name" | gzip -n >"$out/$name.tar.gz"
  fi
  echo "built $name"
done
"$work/sbom" notices "${flags[@]}" -goroot "$goroot" >"$out/THIRD_PARTY_NOTICES.txt"
"$work/sbom" documents "${flags[@]}" -dist "$out" -epoch "$stamp"
(cd "$out" && shopt -s nullglob && sha256sum ${product}_"${v}"_*.tar.gz ${product}_"${v}"_*.zip ${product}_"${v}"_sbom.spdx.json ${product}_"${v}"_sbom.cdx.json THIRD_PARTY_NOTICES.txt >checksums.txt)
if [[ -x $work/stage/${product}_${v}_$host/$product ]]; then
  got=$("$work/stage/${product}_${v}_$host/$product" version 2>&1 | head -1)
  [[ $got == *"v$v"* ]] || { echo "$product version printed '$got', not v$v" >&2; exit 1; }
  echo "$got"
fi
