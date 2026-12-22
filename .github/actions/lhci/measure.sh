#!/usr/bin/env bash
# Measures one part of the pages of a config, phone and desktop, and keeps every run in lighthouse-runs/<preset>.
# Usage: measure.sh <config> <part, from 0> <parts>
set -euo pipefail

config=$1
part=$2
parts=$3
here=$(cd "$(dirname "$0")" && pwd)

rm -rf .lighthouseci lighthouse-runs
while read -r -a line; do
  preset=${line[0]}
  pages=("${line[@]:1}")
  args=(--config="$config" "${pages[@]/#/--url=}")
  if [ "$preset" = desktop ]; then
    args+=(--settings.preset=desktop)
  else
    "$here/lhci.sh" collect --config="$config" --numberOfRuns=1 --url="${pages[0]}"
    multiplier=$(node "$here/cpu.mjs" .lighthouseci)
    args+=("--settings.throttling.cpuSlowdownMultiplier=$multiplier")
  fi
  "$here/lhci.sh" collect "${args[@]}"
  mkdir -p "lighthouse-runs/$preset"
  for run in .lighthouseci/lhr-*; do
    mv "$run" "lighthouse-runs/$preset/lhr-$((part + 1))${run##*/lhr-}"
  done
done < <(node "$here/pages.mjs" "$config" "$part" "$parts")
