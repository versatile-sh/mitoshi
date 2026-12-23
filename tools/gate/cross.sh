#!/usr/bin/env bash
# Builds the binary for every system it is released for, and keeps none.
set -euo pipefail

cd "$(dirname "$0")/../.."
for system in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  echo "$system"
  CGO_ENABLED=0 GOOS=${system%/*} GOARCH=${system#*/} go build -buildvcs=false -o /dev/null ./cmd/mitoshi
done
