#!/usr/bin/env bash
# Lighthouse CI at one version; a trace that Chrome did not record is measured again, any other failure is not.
set -euo pipefail

log=$(mktemp)
trap 'rm -f "$log"' EXIT

for attempt in 1 2 3; do
  if npx --yes @lhci/cli@0.15.1 "$@" 2>&1 | tee "$log"; then exit 0; fi
  grep -q NO_NAVSTART "$log" || exit 1
  echo "::warning::Chrome did not record the trace (NO_NAVSTART), attempt $attempt of 3"
done
exit 1
