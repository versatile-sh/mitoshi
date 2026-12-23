#!/usr/bin/env bash
# Runs jobs of the CI on GitHub for the branch of the folder it is called from, waits for them, and prints what failed.
# Usage: on-github.sh <jobs, with commas between them, or all> [files of web/e2e, for layout-integrity]
# It pushes nothing: push the branch first. It ends with 0 when every job passed, and with 1 when one did not.
set -euo pipefail

[ $# -gt 0 ] || { sed -n 2,4p "$0" >&2; exit 2; }
cd "$(git rev-parse --show-toplevel)"
only=$1
shift
specs=()
for spec in "$@"; do
  spec=${spec##*/}
  specs+=("${spec%.e2e.ts}.e2e.ts")
done
if [ "$only" = all ] && [ ${#specs[@]} = 0 ]; then
  only=
else
  tools/gate/asked.sh "$only" "${specs[@]}"
fi

repo=$(git remote get-url origin | sed -E 's|^.*github\.com[:/]||; s|\.git$||')
branch=$(git symbolic-ref --short HEAD)
commit=$(git rev-parse HEAD)
pushed=$(git ls-remote origin "refs/heads/$branch" | cut -f 1)
if [ "$pushed" != "$commit" ]; then
  echo "GitHub has ${pushed:-no commit} on $branch, and this folder ${commit}: push the branch first" >&2
  exit 2
fi
[ -z "$(git status --porcelain)" ] || echo "What is not committed here is not part of the run."

started=$(gh workflow run ci.yml -R "$repo" --ref "$branch" -f only="$only" -f specs="${specs[*]}")
run=${started##*/actions/runs/}
[[ $run =~ ^[0-9]+$ ]] || { echo "gh did not print the address of the run; update gh, or look for the run on GitHub: ${started}" >&2; exit 2; }
echo "https://github.com/$repo/actions/runs/$run runs ${only:-every job}${specs[*]:+ (${specs[*]})} of $branch at ${commit:0:8}"

# GitHub does not count a question whose answer is the same as before.
kept=$(mktemp -d)
trap 'rm -rf "$kept"' EXIT
answer=$kept/answer
touch "$answer"
same=none
until [ "$(tail -n 1 "$answer" | jq -r .status 2> /dev/null)" = completed ]; do
  [ $SECONDS -lt 7200 ] || { echo "The run has not ended after two hours."; exit 1; }
  sleep 20
  if gh api -i "repos/$repo/actions/runs/$run" -H "If-None-Match: $same" > "$answer.new" 2> /dev/null; then
    mv "$answer.new" "$answer"
    same=$(sed -n 's/^etag: //Ip' "$answer" | tr -d '\r')
  fi
done
verdict=$(tail -n 1 "$answer" | jq -r .conclusion)

jobs=$(gh api "repos/$repo/actions/runs/$run/jobs?per_page=100" --jq '.jobs')
jq -r --arg only "$only" '
  def took: ((.completed_at | fromdate) - (.started_at | fromdate)) | "\(. / 60 | floor)m\(. % 60)s";
  all(.[]; .conclusion | IN("success", "skipped")) as $green
  | (map(select(.conclusion == "success") | "\(.name) \(took)") | select(. != []) | "passed: \(join(", "))"),
    (map(select(.conclusion == "skipped" and .name != "judge" and ($only == "" or (.name | IN($only | split(",")[])))) | .name) | select(. != [])
      | "not run: \(join(", ")), because \(if $green then "an earlier run with the same inputs is green, the job plan names it" else "a job before it is red" end)")' <<< "$jobs"
if [ "$verdict" = cancelled ]; then
  echo "Somebody cancelled the run. Do not start it again before you know why."
  exit 1
fi
red=$(jq -c '.[] | select(.conclusion | IN("success", "skipped") | not)' <<< "$jobs")
[ -n "$red" ] || { [ "$verdict" = success ] && exit 0; echo "GitHub calls the run $verdict"; exit 1; }
for name in $(jq -r '.name | sub(" .*"; "")' <<< "$red" | sort -u); do
  echo
  machines=$(jq -c --arg name "$name" 'select((.name | sub(" .*"; "")) == $name)' <<< "$red")
  jq -r '"red: \(.name) (\([.steps[] | select(.conclusion == "failure") | .name] | join(", "))), \(.html_url)"' <<< "$machines"
  logs=()
  for id in $(jq -r .id <<< "$machines"); do
    gh api --allow-escape-sequences "repos/$repo/actions/jobs/$id/logs" > "$kept/$id" || echo "  GitHub has no log of the machine $id"
    logs+=("$kept/$id")
  done
  tools/gate/failures.py 60 "${logs[@]}"
done
exit 1
