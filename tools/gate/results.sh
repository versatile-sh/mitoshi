#!/usr/bin/env bash
# The results of the steps of shinsoku.yml, between the jobs and the runs of the CI. They live in .shinsoku/cache.
# Usage: results.sh fetch             takes what the newest runs of this branch and of the default branch know
#        results.sh plan              tells the workflow which steps need not run, in the output "reused"; ONLY names the jobs of a part
#        results.sh run <steps...>    runs steps, or takes their results
#        results.sh join <folders...> puts the results of other jobs together
set -euo pipefail

cd "$(dirname "$0")/../.."
cache=.shinsoku/cache
export PATH=$PWD/.shinsoku:$PATH TURBO_CACHE_DIR=$cache/entries

# A run of a fork is never read, nor a run of another open branch: its author could plant a result.
fetch() {
  local api=repos/$GITHUB_REPOSITORY work merged artifacts id run branch
  work=$(mktemp -d)
  merged=$(gh api "$api/commits?per_page=100" --jq '[.[].sha]')
  artifacts=$(gh api "$api/actions/artifacts?name=results&per_page=100" | jq -r --arg branch "$HEAD_BRANCH" --argjson merged "$merged" '
    [.artifacts | sort_by(.created_at) | reverse[] | select((.expired | not) and .workflow_run.head_repository_id == .workflow_run.repository_id)] as $ours
    | [first($ours[] | select(.workflow_run.head_branch == $branch)), first($ours[] | select(.workflow_run.head_sha | IN($merged[])))]
    | unique[] | "\(.id) \(.workflow_run.id) \(.workflow_run.head_branch)"')
  while read -r id run branch; do
    [ -n "$id" ] || continue
    gh api "$api/actions/artifacts/$id/zip" > "$work/$id.zip"
    unzip -q "$work/$id.zip" -d "$work/$id"
    echo "results of run $run on $branch"
  done <<< "$artifacts"
  rm -f "$work"/*.zip
  join "$work"/*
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
