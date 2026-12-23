#!/usr/bin/env bash
# Says whether the CI has the jobs that a run was asked for, and web/e2e the files.
# Usage: asked.sh <jobs, with commas between them> [files of web/e2e, for layout-integrity]
set -euo pipefail

cd "$(dirname "$0")/../.."
only=$1
shift
jobs=$(sed -n '/^jobs:$/,$s/^  \([a-z-]*\):$/\1/p' .github/workflows/ci.yml | grep -vx 'plan\|judge\|ci-ok')

while IFS= read -r job; do
  grep -qFx -- "$job" <<< "$jobs" && continue
  echo "the CI has no job \"$job\"; name one or more of $(paste -sd , <<< "$jobs"), with commas and no spaces" >&2
  exit 2
done < <(tr , '\n' <<< "$only")

for spec in "$@"; do
  [[ ,$only, == *,layout-integrity,* ]] || { echo "files of web/e2e go with the job layout-integrity" >&2; exit 2; }
  [[ $spec == *.e2e.ts && -f web/e2e/$spec ]] || { echo "web/e2e has no test file \"$spec\"" >&2; exit 2; }
done
