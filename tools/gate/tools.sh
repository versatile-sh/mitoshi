#!/usr/bin/env bash
# Prints the folders of the tools it is asked for, each tool pinned below, built or downloaded once and then kept.
# Usage: PATH="$(tools/gate/tools.sh shinsoku vtc):$PATH"; with --pins first it prints the names and versions, and builds nothing.
set -euo pipefail

shinsoku=c154c29873bf30738eef39a55e48b294f241631e
vtc=8aa177a659f33307eeea049728505ac4a214cf39
vxc=0.6.1
vxc_sums=22b9783ca34ab787fbd50a6219a68b9f9e636271b13591cfaea105a937ceedde
govulncheck=v1.11.0
lhci=0.15.1

root=$(cd "$(dirname "$0")/../.." && pwd)
store=${XDG_CACHE_HOME:-$HOME/.cache}/mitoshi/tools

from_source() {
  local into=$1 package=$2
  (cd "$into" && env -u GOOS -u GOARCH -u GOFLAGS GOWORK=off CGO_ENABLED=0 GOBIN="$into" GOTOOLCHAIN=auto \
    go install -trimpath -ldflags='-s -w' "$package") >&2
}

from_npm() {
  local into=$1 package=$2 program=$3
  npm install --prefix "$into" --no-audit --no-fund --ignore-scripts "$package" >&2
  ln -s "node_modules/.bin/$program" "$into/$program"
}

vxc_release() {
  local into=$1 os arch name url=https://github.com/versatile-sh/vxc/releases/download/v$vxc
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  arch=$(uname -m)
  case "$arch" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
  name=vxc_${vxc}_${os}_${arch}
  curl --fail --silent --show-error --location --retry 3 --output "$into/SHA256SUMS" "$url/SHA256SUMS"
  curl --fail --silent --show-error --location --retry 3 --output "$into/$name.tar.gz" "$url/$name.tar.gz"
  (cd "$into" && echo "$vxc_sums  SHA256SUMS" | sha256sum --check --quiet && grep " $name.tar.gz\$" SHA256SUMS | sha256sum --check --quiet) >&2
  tar -xzf "$into/$name.tar.gz" -C "$into" --strip-components=1 "$name/vxlint" "$name/vxtest"
  rm "$into/$name.tar.gz"
}

pins=
if [ "${1:-}" = --pins ]; then pins=only; shift; fi
path=
for tool in "$@"; do
  case "$tool" in
    shinsoku) pin=$shinsoku make=(from_source "github.com/versatile-sh/shinsoku/cmd/shinsoku@$shinsoku") ;;
    vtc) pin=$vtc make=(from_source "github.com/versatile-sh/vtc/cmd/vtc@$vtc") ;;
    vxc) pin=$vxc make=(vxc_release) ;;
    vlint)
      pin=$(sed -n 's|^"go:github.com/versatile-sh/go-lint/cmd/vlint" = "\(.*\)"$|v\1|p' "$root/mise.toml")
      make=(from_source "github.com/versatile-sh/go-lint/cmd/vlint@$pin")
      ;;
    govulncheck) pin=$govulncheck make=(from_source "golang.org/x/vuln/cmd/govulncheck@$govulncheck") ;;
    lhci) pin=$lhci make=(from_npm "@lhci/cli@$lhci" lhci) ;;
    mitoshi)
      pin=$(sed -n 's|.*uses: versatile-sh/mitoshi/action@\([0-9a-f]\{40\}\).*|\1|p' "$root/.github/workflows/ci.yml" | head -n 1)
      make=(from_source "github.com/versatile-sh/mitoshi/cmd/mitoshi@$pin")
      ;;
    *) echo "tools.sh: unknown tool $tool" >&2; exit 2 ;;
  esac
  if [ -n "$pins" ]; then
    path=${path:+$path,}$tool-$pin
    continue
  fi
  dir=$store/$tool-$pin
  if [ ! -d "$dir" ]; then
    mkdir -p "$store"
    work=$(mktemp -d "$store/.$tool.XXXXXX")
    "${make[0]}" "$work" "${make[@]:1}"
    mv -T "$work" "$dir" 2>/dev/null || rm -rf "$work"
  fi
  path=${path:+$path:}$dir
done
printf '%s\n' "$path"
