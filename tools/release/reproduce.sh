#!/usr/bin/env bash
# Shows that a commit always gives the same release. Without arguments it builds HEAD twice, in two folders and under two sets of
# settings, and compares the digests; RELEASE_OS and RELEASE_ARCH choose the platforms, as in archives.sh. With X.Y.Z and the
# checksums.txt of that release it builds the tag once and compares it with the list. Usage: reproduce.sh [X.Y.Z <checksums.txt>]
set -euo pipefail
[[ $# -eq 0 || $# -eq 2 ]] || { echo "usage: reproduce.sh [X.Y.Z <checksums.txt>]" >&2; exit 2; }
v=${1:-0.0.0-twice}
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
if [[ $# -eq 2 ]]; then
  list=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
  [[ -s $list ]] || { echo "$list is missing or empty" >&2; exit 2; }
  commit=$(git -C "$root" rev-parse "v$v^{commit}")
  unset RELEASE_OS RELEASE_ARCH
else
  commit=$(git -C "$root" rev-parse HEAD)
fi
SOURCE_DATE_EPOCH=$(git -C "$root" log -1 --format=%ct "$commit")
export SOURCE_DATE_EPOCH
work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT

build() {
  git clone --quiet --no-hardlinks "$root" "$1"
  cd "$1"
  git checkout --quiet --detach "$commit"
  git update-ref "refs/tags/v$v" "$commit"
  (cd web && pnpm install --frozen-lockfile --node-linker=hoisted --ignore-scripts --prefer-offline && pnpm build)
  tools/release/archives.sh "$v" "$2"
  tools/release/web-sbom.sh "$v" "$2"
  cd "$2"
  sha256sum "mitoshi_${v}"_web_sbom.*.json >>checksums.txt
}

release() {
  local name=$1 dir=$2
  echo "building $commit in $dir"
  mkdir -p "$(dirname "$dir")"
  (set -e; build "$dir" "$work/$name") >"$work/$name.log" 2>&1 &
  wait $! || { tail -40 "$work/$name.log" >&2; echo "the build failed" >&2; exit 1; }
}

compare() {
  local digest name other same=0 differ=0
  while read -r digest name; do
    other=$(awk -v name="$name" '$2 == name { print $1 }' "$2")
    if [[ $other == "$digest" ]]; then
      echo "same     $digest  $name"
      ((same += 1))
    else
      echo "differs  $name  ${digest:0:16} here, ${other:-nothing} there"
      ((differ += 1))
    fi
  done <"$1"
  while read -r digest name; do
    if ! awk -v name="$name" '$2 == name { found = 1 } END { exit !found }' "$1"; then
      if [[ $name == "mitoshi_$v.openvex.json" ]]; then
        echo "not rebuilt: $name states what was known on the day of the release"
      else
        echo "differs  $name  cannot be built from the source"
        ((differ += 1))
      fi
    fi
  done <"$2"
  [[ $differ -eq 0 && $same -gt 0 ]] || { echo "$differ of $((same + differ)) files are not the same for $commit" >&2; exit 1; }
  echo "$same files are the same for $commit"
}

umask 022
LC_ALL=C TZ=UTC release first "$work/a"
if [[ -n ${list:-} ]]; then
  compare "$work/first/checksums.txt" "$list"
  exit
fi
umask 077
LC_ALL=C.UTF-8 TZ=Pacific/Auckland release second "$work/another folder/with a longer name/b"
compare "$work/first/checksums.txt" "$work/second/checksums.txt"
