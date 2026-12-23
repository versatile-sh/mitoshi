#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

have() { command -v "$1" >/dev/null 2>&1; }
skipped=()

if have helm; then
  helm lint deploy/helm/mitoshi
  helm template check deploy/helm/mitoshi >/dev/null
  helm template check deploy/helm/mitoshi --set backup.enabled=true --set backup.persistence.existingClaim=backups >/dev/null
  if helm template check deploy/helm/mitoshi | grep -q 'kind: ServiceMonitor'; then
    echo 'deploy gate: ServiceMonitor must be off by default' >&2
    exit 1
  fi
  helm template check deploy/helm/mitoshi --set metrics.serviceMonitor.enabled=true | grep -q 'kind: ServiceMonitor'
  helm template check deploy/helm/mitoshi | grep -A1 'name: GOMEMLIMIT' | grep -q 'value: "[1-9]'
  if helm template check deploy/helm/mitoshi --set networkPolicy.audit.enabled=true >/dev/null 2>&1; then
    echo 'deploy gate: an egress rule without peers must fail' >&2
    exit 1
  fi
  helm template check deploy/helm/mitoshi --set networkPolicy.audit.enabled=true --set 'networkPolicy.audit.peers[0].ipBlock.cidr=10.9.0.0/24' | grep -q 'port: 6514'
  helm template check deploy/helm/mitoshi --set networkPolicy.postgres.podSelector=null --set 'networkPolicy.postgres.cidrs={10.0.0.0/24}' --set replicaCount=2 --set ha.enabled=true --set podDisruptionBudget.enabled=true | grep -q '"mode": "ha"'
  closed=$(helm template check deploy/helm/mitoshi --set trustedCA.configMap=company-ca --set 'imagePullSecrets[0].name=company-registry' \
    --set migrations.mode=verify --set migrations.job.enabled=true --set backup.enabled=true --set backup.persistence.existingClaim=backups)
  for want in '3 name: company-registry' '3 name: "company-ca"' '3 mountPath: /etc/mitoshi-ca' '2 value: "/etc/mitoshi-ca/ca.crt"' '0 token.actions.githubusercontent.com'; do
    if [[ $(grep -cF -- "${want#* }" <<<"$closed") != "${want%% *}" ]]; then
      echo "deploy gate: in a closed network the chart must have $want" >&2
      exit 1
    fi
  done
  if helm template check deploy/helm/mitoshi | grep -q 'imagePullSecrets\|mitoshi-ca\|SSL_CERT_FILE'; then
    echo 'deploy gate: a pull secret and an own authority must be off by default' >&2
    exit 1
  fi
  for bad in 'replicaCount=2' 'replicaCount=2,ha.enabled=true,config.store=memory' 'replicaCount=2,ha.enabled=true,config.extra.platform.mode=single'; do
    if helm template check deploy/helm/mitoshi --set "$bad" >/dev/null 2>&1; then
      echo "deploy gate: $bad must fail" >&2
      exit 1
    fi
  done
else
  skipped+=(helm)
fi

if have docker && docker compose version >/dev/null 2>&1; then
  for file in docker-compose.yml docker-compose.ha.yml; do
    MITOSHI_WEBHOOK_SECRET=x MITOSHI_CLIENT_SECRET=x MITOSHI_SESSION_KEY=x POSTGRES_PASSWORD=x MITOSHI_S3_ACCESS_KEY=x MITOSHI_S3_SECRET_KEY=x \
      docker compose -f "deploy/compose/$file" config -q
  done
else
  skipped+=(docker-compose)
fi

if have hadolint; then
  hadolint deploy/Dockerfile
else
  skipped+=(hadolint)
fi

if have actionlint; then
  if shellcheck --version >/dev/null 2>&1; then
    actionlint
  else
    actionlint -shellcheck=
    skipped+=(shellcheck)
  fi
else
  skipped+=(actionlint)
fi

if ((${#skipped[@]})); then
  echo "deploy gate: skipped (not installed): ${skipped[*]}" >&2
fi
