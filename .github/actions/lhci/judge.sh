#!/usr/bin/env bash
# Judges the runs that measure.sh kept: every page and run is there, and each preset meets the assertions of the config.
# Usage: judge.sh <config>
set -euo pipefail

config=$1
here=$(cd "$(dirname "$0")" && pwd)
failed=0

for preset in mobile desktop; do
  echo "== $preset"
  node "$here/counted.mjs" "$config" "lighthouse-runs/$preset" || { failed=1; continue; }
  rm -rf .lighthouseci
  mkdir .lighthouseci
  cp "lighthouse-runs/$preset"/lhr-*.json .lighthouseci/
  "$here/lhci.sh" assert --config="$config" || failed=1
  "$here/lhci.sh" upload --config="$config" --outputDir="lighthouse-report/$preset"
  cp .lighthouseci/assertion-results.json "lighthouse-report/$preset/" 2>/dev/null || true
done
exit "$failed"
