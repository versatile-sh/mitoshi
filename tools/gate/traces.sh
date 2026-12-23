#!/usr/bin/env bash
# Run the layout tests that just failed once more, with a trace. The first run stays the verdict and keeps its
# screenshots in layout-report/failed; the traces are in layout-report/artifacts.
set -euo pipefail

cd "$(dirname "$0")/../../web"
last=layout-report/artifacts/.last-run.json
if ! jq -e '.failedTests | length > 0' "$last" > /dev/null 2>&1; then
  echo "no layout test failed, so there is nothing to trace"
  exit 0
fi
rm -rf layout-report/failed
mv layout-report/artifacts layout-report/failed
mkdir layout-report/artifacts
cp layout-report/failed/.last-run.json "$last"
pnpm exec playwright test --last-failed --trace on --max-failures 10 --reporter list
