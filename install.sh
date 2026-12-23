#!/bin/sh
set -eu

repo=versatile-sh/mitoshi
site=mitoshi.versatile.sh
byhand=https://$site/docs/start/quick-start-local#other-ways-to-install-it

usage() {
  cat <<USAGE
Install mitoshi.

Usage:
  curl -fsSL https://$site/install | sh
  curl -fsSL https://$site/install | sh -s -- [-b <dir>] [vX.Y.Z]

Options:
  -b <dir>   install into <dir> (default: \$MITOSHI_INSTALL_DIR, else \$HOME/.local/bin)
  -h         print this help

Version: the argument, else \$MITOSHI_VERSION, else the latest release.
With a release: downloads the archive for your platform, checks its SHA-256
against the release checksums.txt, and when gh is installed and signed in,
verifies the build provenance attestation.
With no release yet: downloads the newest code and builds it here, pages and
program, in a few minutes. That needs Go 1.21 or later and Node 22.18 or later.
Needs curl or wget, tar, and sha256sum or shasum. Never needs sudo.
Linux and macOS, amd64 and arm64. Elsewhere, and with Docker:
$byhand

Remove it: delete the program, ~/.local/state/mitoshi (what it read) and
~/.config/mitoshi (what you set in it).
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

has() { command -v "$1" >/dev/null 2>&1; }

lack() { missing="${missing:+$missing and }$1"; }

go_builds() { [ "$(cd / && go env GOVERSION 2>/dev/null </dev/null | sed -n 's/.*go1\.\([0-9]*\).*/\1/p')" -ge 21 ] 2>/dev/null; }

node_builds() {
  node -e 'const [major, minor] = process.versions.node.split(".").map(Number); process.exit(major >= 26 || (major === 24 && minor >= 11) || (major === 22 && minor >= 18) ? 0 : 1)' >/dev/null 2>&1 </dev/null
}

own_pnpm() { [ "$(cd / && pnpm --version 2>/dev/null </dev/null | cut -d. -f1)" -ge 9 ] 2>/dev/null; }

pages() { if own_pnpm; then pnpm "$@"; else npx --yes pnpm@9 "$@"; fi; }

quietly() {
  "$@" >"$tmp/log" 2>&1 </dev/null && return
  tail -n 20 "$tmp/log" >&2
  die "$told did not work, the lines above say why. Nothing was installed. Help: https://$site/docs/start/troubleshooting"
}

build_pages() (
  export CI=1
  cd "$tmp/code/web" && pages install --frozen-lockfile && pages build
)

build_program() (
  names=github.com/$repo/internal
  cd "$tmp/code" && CGO_ENABLED=0 GOTOOLCHAIN=${GOTOOLCHAIN:-auto} go build -trimpath -buildvcs=false -o "$tmp/mitoshi" \
    -ldflags "-s -w -X main.version=$built -X $names/mcp.version=$built -X $names/server/governance.buildVersion=$built" ./cmd/mitoshi
)

from_source() {
  missing=
  go_builds || lack "Go 1.21 or later (https://go.dev/dl)"
  if ! node_builds; then
    lack "Node 22.18, 24.11, 26 or later (https://nodejs.org)"
  elif ! has npx && ! own_pnpm; then
    lack "npm, which comes with Node from https://nodejs.org"
  fi
  [ -z "$missing" ] || die "there is no published release yet, so it has to be built on this machine, and that needs $missing. Install what is missing, then run the same command again. With Docker you need neither: $byhand"
  place
  step "there is no published release yet, so it is built here from the newest code; that takes a few minutes"
  work=${TMPDIR:-$home/.cache}
  [ -d "$work" ] || work=/tmp
  workspace "$work"
  told="1/3 getting the code"
  step "$told"
  fetch "https://github.com/$repo/archive/refs/heads/main.tar.gz" "$tmp/code.tar.gz" || die "download failed: https://github.com/$repo/archive/refs/heads/main.tar.gz"
  commit=$(gzip -dc "$tmp/code.tar.gz" 2>/dev/null | dd bs=1024 count=1 2>/dev/null | tr '\0' '\n' | sed -n 's/^[0-9]* comment=\([0-9a-f]\{8\}\)[0-9a-f]*$/\1/p') || commit=
  built=main${commit:+-$commit}
  mkdir "$tmp/code"
  tar -xzf "$tmp/code.tar.gz" -C "$tmp/code" --strip-components=1 || die "cannot extract the code"
  told="2/3 building the pages"
  step "$told"
  quietly build_pages
  told="3/3 building the program"
  step "$told"
  quietly build_program
  put "$tmp/mitoshi"
  ok "installed mitoshi to $shown (built from $built: not a release, no checksum vouches for it)"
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
  printf '%snext:%s mitoshi serve --open\n' "$dim" "$reset"
  signed_in || note "      it needs to read GitHub: sign in first with gh auth login, or let it tell you how"
}

signed_in() { has gh && gh auth status >/dev/null 2>&1 </dev/null; }

workspace() {
  tmp=$(mktemp -d "$1/mitoshi-install.XXXXXX") || die "cannot create a temporary directory in $1"
  trap cleanup EXIT
  trap 'exit 1' HUP INT TERM
}

staged=
cleanup() {
  chmod -R u+w "$tmp" 2>/dev/null || :
  rm -rf "$tmp"
  [ -z "$staged" ] || rm -f "$dir/.mitoshi.new"
}

place() {
  mkdir -p "$dir" 2>/dev/null || die "cannot create $dir; pick a directory you own with -b <dir>"
  [ -w "$dir" ] || die "$dir is not writable; pick a directory you own with -b <dir> (no sudo needed)"
}

put() {
  staged=1
  cp "$1" "$dir/.mitoshi.new" || die "cannot write $dir/.mitoshi.new; nothing was installed"
  chmod 755 "$dir/.mitoshi.new" || die "cannot make $dir/.mitoshi.new executable; nothing was installed"
  cmp -s "$1" "$dir/.mitoshi.new" || die "$dir/.mitoshi.new differs from what was built or downloaded (disk full?); nothing was installed"
  mv -f "$dir/.mitoshi.new" "$dir/mitoshi" || die "cannot move mitoshi into $dir"
  staged=
}

os=$(printf '%s' "${MITOSHI_INSTALL_UNAME_S:-$(uname -s)}" | tr '[:upper:]' '[:lower:]')
case $os in
  linux | darwin) ;;
  *) die "unsupported OS: $os. Build it by hand: $byhand" ;;
esac
machine=${MITOSHI_INSTALL_UNAME_M:-$(uname -m)}
case $machine in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture: $machine. Build it by hand: $byhand" ;;
esac

if has curl; then
  fetch() { curl -sSfL -o "$2" "$1"; }
elif has wget; then
  fetch() { wget -q -O "$2" "$1"; }
else
  die "curl or wget is required"
fi
has tar || die "tar is required"

base=${MITOSHI_INSTALL_BASE_URL:-}
if [ -z "$version" ]; then
  [ -z "$base" ] || die "MITOSHI_INSTALL_BASE_URL needs an explicit version"
  final=
  if has curl; then
    final=$(curl -sSfL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest" 2>/dev/null) || final=
  else
    final=$(wget -q --server-response --spider --max-redirect=0 "https://github.com/$repo/releases/latest" 2>&1 | sed -n 's/^ *[Ll]ocation: *//p' | tr -d '\r' | head -n 1) || final=
  fi
  case $final in
    */releases/tag/*) version=${final##*/} ;;
    *)
      from_source
      finish
      exit 0
      ;;
  esac
fi
version=v${version#v}
number=${version#v}
printf '%s\n' "$number" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "bad version $version (want vX.Y.Z)"

if has sha256sum; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif has shasum; then
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "sha256sum or shasum is required to verify the download; refusing to install an unverified binary"
fi

name=mitoshi_${number}_${os}_${arch}
archive=$name.tar.gz
[ -n "$base" ] || base=https://github.com/$repo/releases/download/$version

workspace "${TMPDIR:-/tmp}"

step "downloading mitoshi $version ($os/$arch)"
fetch "$base/$archive" "$tmp/$archive" || die "download failed: $base/$archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "download failed: $base/checksums.txt"

want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
[ -n "$want" ] || die "$archive is not listed in checksums.txt"
got=$(sha256 "$tmp/$archive")
[ "$got" = "$want" ] || die "checksum mismatch for $archive (want $want, got $got); refusing to install"
ok "checksum ok"

if ! signed_in; then
  note "gh is missing or not signed in: build provenance not checked (gh attestation verify $archive --repo $repo)"
elif gh attestation verify "$tmp/$archive" --repo "$repo" >"$tmp/log" 2>&1 </dev/null; then
  ok "build provenance attested"
elif grep -q 'unknown command' "$tmp/log"; then
  note "this gh is too old to check the build provenance: gh 2.49 or later can"
else
  tail -n 5 "$tmp/log" >&2
  die "GitHub does not confirm that $repo built $archive, the lines above say why; refusing to install. Without a network problem, please report it: https://github.com/$repo/security"
fi

tar -xzf "$tmp/$archive" -C "$tmp" || die "cannot extract $archive"
[ -f "$tmp/$name/mitoshi" ] || die "the archive has no mitoshi"

place
put "$tmp/$name/mitoshi"

ok "installed mitoshi $version to $shown"
finish
