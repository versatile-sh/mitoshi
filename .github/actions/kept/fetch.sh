#!/usr/bin/env bash
# Puts the files of the newest artifact with a name in a folder. A run of a fork is never read: its author could plant a result.
# Usage: fetch.sh <name> <folder>
set -euo pipefail

name=$1
into=$2
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

artifact=$(gh api "repos/$GITHUB_REPOSITORY/actions/artifacts?name=$name&per_page=50" --jq '
  [.artifacts[] | select((.expired | not) and .workflow_run.head_repository_id == .workflow_run.repository_id)][0]
  | select(.) | "\(.id) \(.workflow_run.id) \(.workflow_run.head_branch)"')
if [ -z "$artifact" ]; then
  echo "no run kept $name yet"
  exit 0
fi
read -r id run branch <<< "$artifact"
gh api "repos/$GITHUB_REPOSITORY/actions/artifacts/$id/zip" > "$work/kept.zip"
mkdir -p "$into"
unzip -q -o "$work/kept.zip" -d "$into"
echo "$name: from run $run on $branch"
