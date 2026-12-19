#!/usr/bin/env bash
set -euo pipefail
k=(kubectl --context kind-chaos-lab -n lab)
clusters=$(kind get clusters)
grep -Fxq chaos-lab <<<"$clusters"
if [[ -z $("${k[@]}" get secret ledger-db --ignore-not-found -o name) ]]; then
  if [[ -n $("${k[@]}" get pvc data-postgres-0 --ignore-not-found -o name) ]]; then
    echo "Restore the ledger-db Secret for the existing volume first." >&2
    exit 1
  fi
  password=$(openssl rand -hex 24)
  printf 'password=%s\nurl=postgres://postgres:%s@postgres:5432/postgres?sslmode=disable&connect_timeout=2\n' "$password" "$password" |
    "${k[@]}" create secret generic ledger-db --from-env-file=/dev/stdin
fi
"${k[@]}" apply -f infrastructure/postgres/postgres.yaml
"${k[@]}" rollout status statefulset/postgres --timeout=300s
"${k[@]}" patch deployment ledger-service --type=strategic -p '
  {"spec":{"template":{"spec":{"containers":[{"name":"ledger-service","env":[
    {"name":"DATABASE_URL","valueFrom":{"secretKeyRef":{"name":"ledger-db","key":"url"}}}
  ]}]}}}}'
"${k[@]}" rollout status deployment/ledger-service --timeout=180s
