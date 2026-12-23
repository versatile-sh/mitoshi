#!/usr/bin/env bash
# Prints the machine that a result was made on: the image of the CI, or here the system and the programs that the steps use.
# A job that judges what other machines measured names them in MACHINE.
set -euo pipefail

if [ -n "${MACHINE:-}" ]; then
  echo "$MACHINE"
elif [ -n "${ImageVersion:-}" ]; then
  echo "${ImageOS:-} $ImageVersion $(uname -m)"
else
  uname -srm
  for program in node bun chromium google-chrome pg_dump; do
    if command -v "$program" > /dev/null; then "$program" --version; fi
  done
fi
