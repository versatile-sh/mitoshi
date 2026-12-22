#!/bin/sh
set -eu

repo=versatile-sh/mitoshi

usage() {
  cat <<USAGE
Install mitoshi.

Usage:
  curl -fsSL mitoshi.versatile.sh/install | sh
  curl -fsSL mitoshi.versatile.sh/install | sh -s -- [-b <dir>] [vX.Y.Z]

Options:
  -b <dir>   install into <dir> (default: \$MITOSHI_INSTALL_DIR, else \$HOME/.local/bin)
  -h         print this help

Version: the argument, else \$MITOSHI_VERSION, else the latest release.
With a release: downloads the archive for your platform, checks its SHA-256
against the release checksums.txt, and when gh is installed and signed in,
verifies the build provenance attestation.
With no release yet: builds the main branch with go install (needs Go).
Needs curl or wget, tar, and sha256sum or shasum. Never needs sudo.
Linux and macOS, amd64 and arm64. Elsewhere: go install github.com/$repo/cmd/mitoshi@main
USAGE
}

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  green=$(printf '\033[32m') yellow=$(printf '\033[33m') red=$(printf '\033[31m') dim=$(printf '\033[2m') bold=$(printf '\033[1m') reset=$(printf '\033[0m')
else
  green=''
  yellow=''
  red=''
  dim=''
  bold=''
  reset=''
fi

step() { printf '%s->%s %s\n' "$bold" "$reset" "$*"; }
ok() { printf '%sok%s %s\n' "$green" "$reset" "$*"; }
warn() { printf '%s%swarning%s %s\n' "$bold" "$yellow" "$reset" "$*" >&2; }
note() { printf '%s%s%s\n' "$dim" "$*" "$reset"; }
die() {
  printf '%serror%s %s\n' "$red" "$reset" "$*" >&2
  exit 1
}

dir=${MITOSHI_INSTALL_DIR:-}
version=${MITOSHI_VERSION:-}
while [ $# -gt 0 ]; do
  case $1 in
    -h | --help)
      usage
      exit 0
      ;;
    -b)
      [ $# -ge 2 ] || die "-b needs a directory"
      dir=$2
      shift 2
      ;;
    -b?*)
      dir=${1#-b}
      shift
      ;;
    -*) die "unknown option $1 (see -h)" ;;
    *)
      version=$1
      shift
      ;;
  esac
done
home=${HOME:?HOME is not set}
[ -n "$dir" ] || dir=$home/.local/bin

shown=$dir
case $dir in "$home"/*) shown="~${dir#"$home"}" ;; esac

from_source() {
  reason=$1
  command -v go >/dev/null 2>&1 || die "$reason and Go is not installed. Install Go 1.27 or later (https://go.dev/dl), or wait for the first release"
  step "$reason; building the main branch from source with go install"
  mkdir -p "$dir" 2>/dev/null || die "cannot create $dir; pick a directory you own with -b <dir>"
  GOBIN=$dir go install "github.com/$repo/cmd/mitoshi@main" || die "go install failed"
  ok "installed mitoshi to $shown (built from main: not a release, nothing was checksum-verified)"
  warn "this binary has NO embedded dashboard: mitoshi serve shows one page with the steps to build it."
  warn "analyze, run, tui and mcp work. For the dashboard, build from a checkout: see docs/guide/02-quick-start-local.md (cd web && pnpm install --frozen-lockfile && pnpm build, then go build ./cmd/mitoshi)."
}

finish() {
  case ":$PATH:" in
    *":$dir:"*) ;;
    *)
      line="export PATH=\"$dir:\$PATH\""
      quote="'"
      printf '%s!%s %s is not on your PATH. Add it for your shell:\n' "$bold" "$reset" "$shown"
      case ${SHELL:-} in
        */fish) printf '    fish_add_path "%s"\n' "$dir" ;;
        */zsh) printf '    echo %s%s%s >> ~/.zshrc && %s\n' "$quote" "$line" "$quote" "$line" ;;
        *) printf '    echo %s%s%s >> ~/.bashrc && %s\n' "$quote" "$line" "$quote" "$line" ;;
      esac
      ;;
  esac
  printf '%snext:%s %s\n' "$dim" "$reset" "$1"
}

os=$(printf '%s' "${MITOSHI_INSTALL_UNAME_S:-$(uname -s)}" | tr '[:upper:]' '[:lower:]')
case $os in
  linux | darwin) ;;
  *) die "unsupported OS: $os. Elsewhere use: go install github.com/$repo/cmd/mitoshi@main (needs Go 1.27)" ;;
esac
machine=${MITOSHI_INSTALL_UNAME_M:-$(uname -m)}
case $machine in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture: $machine. Elsewhere use: go install github.com/$repo/cmd/mitoshi@main (needs Go 1.27)" ;;
esac

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -sSfL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
else
  die "curl or wget is required"
fi

base=${MITOSHI_INSTALL_BASE_URL:-}
if [ -z "$version" ]; then
  [ -z "$base" ] || die "MITOSHI_INSTALL_BASE_URL needs an explicit version"
  final=
  if command -v curl >/dev/null 2>&1; then
    final=$(curl -sSfL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest" 2>/dev/null) || final=
  else
    final=$(wget -q --server-response --spider --max-redirect=0 "https://github.com/$repo/releases/latest" 2>&1 | sed -n 's/^ *[Ll]ocation: *//p' | tr -d '\r' | head -n 1) || final=
  fi
  case $final in
    */releases/tag/*) version=${final##*/} ;;
    *)
      from_source "there is no published release yet"
      finish "mitoshi tui --repo owner/name"
      exit 0
      ;;
  esac
fi
version=v${version#v}
number=${version#v}
printf '%s\n' "$number" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "bad version $version (want vX.Y.Z)"

if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "sha256sum or shasum is required to verify the download; refusing to install an unverified binary"
fi
command -v tar >/dev/null 2>&1 || die "tar is required"

name=mitoshi_${number}_${os}_${arch}
archive=$name.tar.gz
[ -n "$base" ] || base=https://github.com/$repo/releases/download/$version

tmp=$(mktemp -d "${TMPDIR:-/tmp}/mitoshi-install.XXXXXX") || die "cannot create a temporary directory"
staged=
cleanup() {
  rm -rf "$tmp"
  [ -z "$staged" ] || rm -f "$dir/.mitoshi.new"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

step "downloading mitoshi $version ($os/$arch)"
fetch "$base/$archive" "$tmp/$archive" || die "download failed: $base/$archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "download failed: $base/checksums.txt"

want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
[ -n "$want" ] || die "$archive is not listed in checksums.txt"
got=$(sha256 "$tmp/$archive")
[ "$got" = "$want" ] || die "checksum mismatch for $archive (want $want, got $got); refusing to install"
ok "checksum ok"

if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
  gh attestation verify "$tmp/$archive" --repo "$repo" >/dev/null 2>&1 || die "attestation verification failed for $archive; refusing to install"
  ok "build provenance attested"
else
  note "gh is missing or not signed in: build provenance not checked (gh attestation verify $archive --repo $repo)"
fi

tar -xzf "$tmp/$archive" -C "$tmp" || die "cannot extract $archive"
[ -f "$tmp/$name/mitoshi" ] || die "the archive has no mitoshi"

mkdir -p "$dir" 2>/dev/null || die "cannot create $dir; pick a directory you own with -b <dir>"
[ -w "$dir" ] || die "$dir is not writable; pick a directory you own with -b <dir> (no sudo needed)"

staged=1
cp "$tmp/$name/mitoshi" "$dir/.mitoshi.new" || die "cannot write $dir/.mitoshi.new; nothing was installed"
chmod 755 "$dir/.mitoshi.new" || die "cannot make $dir/.mitoshi.new executable; nothing was installed"
cmp -s "$tmp/$name/mitoshi" "$dir/.mitoshi.new" || die "$dir/.mitoshi.new differs from the archive (disk full?); nothing was installed"
mv -f "$dir/.mitoshi.new" "$dir/mitoshi" || die "cannot move mitoshi into $dir"
staged=

ok "installed mitoshi $version to $shown"
finish "mitoshi serve --open"
