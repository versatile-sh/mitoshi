#!/usr/bin/env bash
# Lists what the dashboard ships, as SPDX and CycloneDX, and stops on a licence outside the allowlist, in what ships or in the tools that build it.
# Reads the lockfile through an install of its own, because npm understands only a flat node_modules. Usage: web-sbom.sh X.Y.Z <out dir>
set -euo pipefail
v=${1:?usage: web-sbom.sh X.Y.Z <out dir>}
out=${2:?usage: web-sbom.sh X.Y.Z <out dir>}
mkdir -p "$out"
prefix=$(cd "$out" && pwd)/mitoshi_${v}_web_sbom
web=$(cd "$(dirname "$0")/../../web" && pwd)
created=$(date -u -d "@${SOURCE_DATE_EPOCH:-$(git -C "$web" log -1 --format=%ct)}" +%Y-%m-%dT%H:%M:%SZ)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/mitoshi-web"
cd "$work/mitoshi-web"
cp "$web/package.json" "$web/pnpm-lock.yaml" .
pnpm install --frozen-lockfile --node-linker=hoisted --ignore-scripts --prefer-offline >install.log 2>&1 || { cat install.log >&2; exit 1; }

accept() {
  jq -e --arg tool "$1" '
    ["MIT","BSD-2-Clause","BSD-3-Clause","Apache-2.0","ISC"] as $permissive |
    .documentDescribes[0] as $root |
    [.packages[] | select(.SPDXID != $root)] as $packages |
    ($packages | length > 0) and all($packages[];
      .licenseDeclared as $id |
      if ($permissive | index($id)) != null then true
      elif $tool != "" and $id == "MPL-2.0" and (.name | test($tool)) then true
      else error("Rejected licence for \(.name)@\(.versionInfo): \($id)") end)
  ' >/dev/null
}

settle() {
  local file=$1 id
  id=$(jq -S 'del(.serialNumber, .metadata.timestamp, .documentNamespace, .creationInfo.created)' "$file" | sha256sum)
  jq --arg id "${id:0:8}-${id:8:4}-8${id:13:3}-a${id:17:3}-${id:20:12}" --arg at "$created" --arg node "$(node --version)" '
    if has("spdxVersion") then .creationInfo.created = $at | .creationInfo.creators += ["Tool: node-" + $node[1:]]
      | .documentNamespace |= sub("[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$"; $id)
    else .metadata.timestamp = $at | .metadata.tools += [{vendor: "OpenJS Foundation", name: "node", version: $node[1:]}]
      | .serialNumber = "urn:uuid:" + $id end' "$file" >settled.json
  mv settled.json "$file"
}

npm sbom --omit=dev --sbom-format=spdx >"$prefix.spdx.json"
npm sbom --omit=dev --sbom-format=cyclonedx >"$prefix.cdx.json"
settle "$prefix.spdx.json"
settle "$prefix.cdx.json"
jq -e '.components | length > 0' "$prefix.cdx.json" >/dev/null
accept '' <"$prefix.spdx.json"
npm sbom --sbom-format=spdx | accept '^lightningcss(-|$)'
echo "$(jq '.components | length' "$prefix.cdx.json") packages ship in the dashboard, every licence accepted"
