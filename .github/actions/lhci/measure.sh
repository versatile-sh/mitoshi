#!/usr/bin/env bash
# Measures one part of the pages of a config, phone and desktop, and keeps every run in lighthouse-runs/<preset>.
# Usage: measure.sh <config> <part, from 0> <parts>
set -euo pipefail

config=$1
part=$2
parts=$3
here=$(cd "$(dirname "$0")" && pwd)

said=$(mktemp -d)
mkdir "$said/bin"
cat > "$said/bin/node" << WRAPPER
#!/usr/bin/env bash
case "\$*" in *lighthouse/cli/index.js*) ;; *) exec "$(command -v node)" "\$@" ;; esac
words=\$(mktemp)
began=\$(date +%s%N)
"$(command -v node)" "\$@" 2> "\$words"
code=\$?
echo "\$(date +%T) Lighthouse ended with \$code after \$(((\$(date +%s%N) - began) / 1000000)) ms" >> "$said/log"
[ \$code = 0 ] || tail -n 25 "\$words" >> "$said/log"
cat "\$words" >&2
exit \$code
WRAPPER
chmod +x "$said/bin/node"
PATH=$said/bin:$PATH

trial=$(mktemp --suffix .json)
trap 'rm -f "$trial"' EXIT
rm -rf .lighthouseci lighthouse-runs
while read -r -a line; do
  preset=${line[0]}
  pages=("${line[@]:1}")
  args=(--config="$config" "${pages[@]/#/--url=}")
  if [ "$preset" = desktop ]; then
    args+=(--settings.preset=desktop)
  else
    jq --arg page "${pages[0]}" \
      '.ci.collect |= (.numberOfRuns = 1 | .url = [$page] | .settings |= {chromeFlags, onlyAudits: ["doctype"]})' \
      "$config" > "$trial"
    "$here/lhci.sh" collect --config="$trial"
    multiplier=$(node "$here/cpu.mjs" .lighthouseci)
    args+=("--settings.throttling.cpuSlowdownMultiplier=$multiplier")
  fi
  "$here/lhci.sh" collect "${args[@]}"
  mkdir -p "lighthouse-runs/$preset"
  for run in .lighthouseci/lhr-*; do
    mv "$run" "lighthouse-runs/$preset/lhr-$((part + 1))${run##*/lhr-}"
  done
done < <(node "$here/pages.mjs" "$config" "$part" "$parts")
cat "$said/log"
