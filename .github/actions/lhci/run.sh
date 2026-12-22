#!/usr/bin/env bash
set -euo pipefail

preset=$1
config=$2
here=$(cd "$(dirname "$0")" && pwd)
log=$(mktemp)
trap 'rm -f "$log"' EXIT

lhci() {
  local attempt
  for attempt in 1 2 3; do
    if npx --yes @lhci/cli@0.15.1 "$@" 2>&1 | tee "$log"; then return 0; fi
    grep -q NO_NAVSTART "$log" || return 1
    echo "::warning::Chrome did not record the trace (NO_NAVSTART), attempt $attempt of 3"
  done
  return 1
}

args=(--config="$config" "--upload.outputDir=.lighthouseci/$preset")
if [ "$preset" = desktop ]; then
  args+=(--collect.settings.preset=desktop)
else
  first=$(node -p 'JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8")).ci.collect.url[0]' "$config")
  lhci collect --config="$config" --numberOfRuns=1 --url="$first"
  multiplier=$(node "$here/cpu.mjs" .lighthouseci)
  args+=("--collect.settings.throttling.cpuSlowdownMultiplier=$multiplier")
fi
lhci autorun "${args[@]}"
