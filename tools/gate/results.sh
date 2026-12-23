#!/usr/bin/env bash
# The results of the steps of shinsoku.yml, between the jobs and the runs of the CI. They live in .shinsoku/cache.
# Usage: results.sh fetch             takes what the newest runs of this branch and of the default branch know
#        results.sh go-tests          takes what vxtest kept in the newest run of this branch, or of the default branch
#        results.sh plan              tells the workflow which steps need not run, in the output "reused"; ONLY names the jobs of a part
#        results.sh run <steps...>    runs steps, or takes their results
#        results.sh join <folders...> puts the results of other jobs together
set -euo pipefail

cd "$(dirname "$0")/../.."
cache=.shinsoku/cache
export PATH=$PWD/.shinsoku:$PATH TURBO_CACHE_DIR=$cache/entries

# Unpacks the newest artifact of a name from this branch, then the newest from a merged commit, at most as many as asked, into a folder each.
# A run of a fork is never read, nor a run of another open branch: its author could plant a result.
take() {
  local name=$1 most=$2 into=$3 api=repos/$GITHUB_REPOSITORY merged artifacts id run branch
  merged=$(gh api "$api/commits?per_page=100" --jq '[.[].sha]')
  artifacts=$(gh api "$api/actions/artifacts?name=$name&per_page=100" | jq -r --arg branch "$HEAD_BRANCH" --argjson merged "$merged" --argjson most "$most" '
    [.artifacts | sort_by(.created_at) | reverse[] | select((.expired | not) and .workflow_run.head_repository_id == .workflow_run.repository_id)] as $ours
    | [first($ours[] | select(.workflow_run.head_branch == $branch)), first($ours[] | select(.workflow_run.head_sha | IN($merged[])))]
    | if .[0].id == .[1].id then .[:1] else . end
    | .[:$most][] | "\(.id) \(.workflow_run.id) \(.workflow_run.head_branch)"')
  while read -r id run branch; do
    [ -n "$id" ] || continue
    gh api "$api/actions/artifacts/$id/zip" > "$into/$id.zip"
    unzip -q "$into/$id.zip" -d "$into/$id"
    rm "$into/$id.zip"
    echo "$name of run $run on $branch"
  done <<< "$artifacts"
}

fetch() {
  local work
  work=$(mktemp -d)
  take results 2 "$work"
  join "$work"/*
  rm -rf "$work"
}

go-tests() {
  local work
  work=$(mktemp -d)
  take go-tests 1 "$work"
  mkdir -p .shinsoku
  mv "$work"/* .shinsoku/go-tests 2> /dev/null || echo "no run has kept results of the Go tests"
  rm -rf "$work"
}

# Results older than a week are left out: what a step takes from the clock or from outside is an input without a name.
join() {
  local folder part ledgers=() week_ago entry dir newest
  mkdir -p "$cache/entries" "$cache/components"
  touch "$cache/ledger.jsonl"
  for folder in "$@"; do
    [ -f "$folder/ledger.jsonl" ] || continue
    for part in entries components; do
      if [ -d "$folder/$part" ]; then cp -r "$folder/$part" "$cache/"; fi
    done
    ledgers+=("$folder/ledger.jsonl")
  done
  jq -cs 'unique | sort_by(.time) | .[-1000:][]' "$cache/ledger.jsonl" "${ledgers[@]}" > "$cache/ledger.new"
  mv "$cache/ledger.new" "$cache/ledger.jsonl"
  week_ago=$(date -u -d '7 days ago' +%FT%TZ)
  while read -r entry; do
    rm -r "$entry" "${entry%.json}.d"
  done < <(find "$cache/entries" -name '*.json' -exec jq -r --arg from "$week_ago" 'select(.time < $from) | input_filename' {} +)
  for dir in "$cache"/components/*/; do
    [ -d "$dir" ] || continue
    newest=$(jq -rn '[inputs | {time, file: input_filename}] | max_by(.time).file' "$dir"*.json)
    find "$dir" -name '*.json' ! -path "$newest" -delete
  done
}

plan() {
  local steps line id decision key
  steps=$(shinsoku run --dry=json | jq -c --arg only "${ONLY:-}" '
    [.cache.steps[] | select(.id | (IN("program", "dashboard") | not) and ($only == "" or IN($only | split(",")[])))]')
  echo "reused=$(jq -c '[.[] | select(.decision == "served") | .id]' <<< "$steps")" >> "$GITHUB_OUTPUT"
  while read -r id decision key; do
    case "$decision" in
      served)
        line=$(jq -r --arg runs "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs" '
          "takes the result of \($runs)/\(.run | sub(".*-gh-"; "")), its inputs are the same (key \(.key[:12]))"' "$TURBO_CACHE_DIR/${key:0:2}/$key.json")
        ;;
      shadow) line="runs: its inputs are the same as in an earlier run, but no second run has agreed with a result of this step yet" ;;
      *) line="runs: $(shinsoku explain "$id" --json | jq -r '.tasks[0] | [.differences[:3][].line] + (if (.differences | length) > 3 then ["and \(.differences[3:] | length) more"] else [] end) | if . == [] then "no earlier result" else join(", ") end')" ;;
    esac
    echo "$id $line"
    echo "- **$id** $line" >> "$GITHUB_STEP_SUMMARY"
  done < <(jq -r '.[] | "\(.id) \(.decision) \(.key)"' <<< "$steps")
  jq -r '[.[] | select(.decision == "served") | .id] | select(. != [])
    | "::notice title=not run again::\(join(", ")): the inputs are the same as in an earlier run, which the job plan names"' <<< "$steps"
}

run() {
  local order=stream
  [ $# = 1 ] || order=grouped
  shinsoku run "$@" --concurrency 100% --label "gh-$GITHUB_RUN_ID" --log-order $order --log-prefix none
}

"$@"
