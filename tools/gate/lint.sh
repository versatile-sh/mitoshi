#!/usr/bin/env bash
# The analyzers of vlint, run by vxlint: fails on every finding of this tree that the base commit does not have.
# Usage: lint.sh [base, by default the merge base with origin/main]
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
base=$(git -C "$root" rev-parse --verify --quiet "${1:-$(git -C "$root" merge-base HEAD origin/main)}^{commit}")
work=$(mktemp -d)
trap 'git -C "$root" worktree remove --force "$work/base" 2>/dev/null; rm -rf "$work"' EXIT

findings() {
  local status=0
  (cd "$1" && vxlint -no-config -uniq-by-line=false -format json \
    -rules doc-comment,adr-ref,clock-seam,env-root,layout -typed errstring,noskipenv .) > "$2.all" 2> "$2.log" || status=$?
  [ "$status" -le 1 ] || { cat "$2.all" "$2.log"; echo "vxlint ended with status $status in $1"; exit "$status"; }
  jq 'map(select(.file | test("(^|/)node_modules/") | not))' "$2.all" > "$2"
}

git -C "$root" worktree add --quiet --detach "$work/base" "$base"
findings "$work/base" "$work/base.json"
findings "$root" "$work/head.json"
git -C "$root" diff --name-status --find-renames --diff-filter=R "$base" | cut -f 2,3 > "$work/renames"

new=$(jq --raw-output --slurpfile base "$work/base.json" --rawfile renames "$work/renames" '
  def kind: [.file, .rule, .message] | tojson;
  ($renames | split("\n") | map(select(. != "") | split("\t") | {(.[0]): .[1]}) | add // {}) as $now
  | ($base[0] | map(.file = ($now[.file] // .file)) | group_by(kind) | map({(.[0] | kind): length}) | add // {}) as $old
  | group_by(kind)[] | select(length > ($old[.[0] | kind] // 0))
  | ($old[.[0] | kind] // 0) as $before
  | .[] | "\(.file):\(.line):\(.col): \(.rule): \(.message)" + (if $before > 0 then " (\($before) of these are on the base)" else "" end)
' "$work/head.json")

echo "base $(git -C "$root" rev-parse --short "$base"): $(jq length "$work/base.json") findings; this tree: $(jq length "$work/head.json")"
[ -z "$new" ] || { printf 'not on the base:\n%s\n' "$new"; exit 1; }
