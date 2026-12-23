#!/usr/bin/env bash
# Downloads the prebuilt sampler of a release into <cache dir> and prints its path:
#   fetch.sh [--slot] <version> <cache dir>
# --slot only prints the directory the binary of this runner is cached in.
# Verifies the SHA-256 against the release checksums.txt and, when gh is installed, the build provenance attestation.
# Exits 1 on any failure so the caller can fall back to building from source.
set -euo pipefail
slot_only=false
if [[ ${1:-} == --slot ]]; then slot_only=true; shift; fi
version=${1:?usage: fetch.sh [--slot] <version> <cache dir>}
dest=${2:?usage: fetch.sh [--slot] <version> <cache dir>}
version=${version#v}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || { echo "version must be X.Y.Z" >&2; exit 1; }
repo=${MITOSHI_REPOSITORY:-versatile-sh/mitoshi}
case "${RUNNER_OS:-$(uname -s)}" in
  Linux) os=linux ;;
  macOS | Darwin) os=darwin ;;
  Windows | MINGW* | MSYS*) os=windows ;;
  *) echo "unsupported OS" >&2; exit 1 ;;
esac
case "${RUNNER_ARCH:-$(uname -m)}" in
  X64 | x86_64 | amd64) arch=amd64 ;;
  ARM64 | arm64 | aarch64) arch=arm64 ;;
  *) echo "unsupported architecture" >&2; exit 1 ;;
esac
exe=mitoshi
ext=tar.gz
if [[ $os == windows ]]; then exe=mitoshi.exe; ext=zip; fi
target=$dest/$version/${os}_$arch
if [[ $slot_only == true ]]; then echo "$target"; exit 0; fi
if [[ -x $target/$exe ]]; then echo "$target/$exe"; exit 0; fi
name=mitoshi_${version}_${os}_$arch
base=https://github.com/$repo/releases/download/v$version
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --connect-timeout 10 --retry 3 --max-time 120 -o "$tmp/$name.$ext" "$base/$name.$ext"
curl -fsSL --connect-timeout 10 --retry 3 --max-time 60 -o "$tmp/checksums.txt" "$base/checksums.txt"
want=$(awk -v f="$name.$ext" '($2 == f || $2 == "*" f) { print $1; exit }' "$tmp/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$name.$ext" | cut -d' ' -f1); else got=$(shasum -a 256 "$tmp/$name.$ext" | cut -d' ' -f1); fi
if [[ -z $want || $want != "$got" ]]; then echo "checksum mismatch for $name.$ext" >&2; exit 1; fi
if command -v gh >/dev/null 2>&1; then
  gh attestation verify "$tmp/$name.$ext" --repo "$repo" >/dev/null 2>&1 || { echo "attestation verification failed for $name.$ext" >&2; exit 1; }
fi
mkdir "$tmp/x"
if [[ $ext == zip ]]; then
  if command -v unzip >/dev/null 2>&1; then unzip -q "$tmp/$name.$ext" -d "$tmp/x"; else 7z x -y "-o$tmp/x" "$tmp/$name.$ext" >/dev/null; fi
else
  tar -xzf "$tmp/$name.$ext" -C "$tmp/x"
fi
[[ -f $tmp/x/$name/$exe ]] || { echo "the archive has no $exe" >&2; exit 1; }
mkdir -p "$target"
cp "$tmp/x/$name/$exe" "$target/$exe"
chmod +x "$target/$exe"
echo "$target/$exe"
