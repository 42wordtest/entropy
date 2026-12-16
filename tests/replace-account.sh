#!/usr/bin/env bash
# Called only by the manually selected regression in a hosted runner.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]]
k=(kubectl --context kind-entropy-ci -n lab --request-timeout=10s)
out=$1
job=$2
kubectl --context kind-entropy-ci -n lab wait pod -l "job-name=$job" --for=condition=Ready --timeout=90s
sleep 5
snapshot() {
  local stage=$1
  "${k[@]}" get pods -o json >"$out/$stage.json"
  for pod in $("${k[@]}" get pods -l app=gateway -o name); do
    "${k[@]}" get --raw "/api/v1/namespaces/lab/pods/${pod#pod/}:8080/proxy/metrics"
  done >"$out/$stage.prom"
}
snapshot before
original=$("${k[@]}" get pods -l app=account-service -o json |
  jq -er '[.items[] | select(.status.containerStatuses[0].ready) | .metadata.name] | select(length==2) | .[0]')
"${k[@]}" get pod -l "job-name=$job" -o json | jq -e 'any(.items[]; .status.phase=="Running")'
date -u +%FT%TZ >"$out/deleted-at.txt"
"${k[@]}" delete pod "$original" --wait=false
snapshot during
for _ in {1..45}; do
  pods=$("${k[@]}" get pod -l app=account-service -o json)
  if jq -e --arg old "$original" '[.items[] | select(.metadata.name!=$old and .metadata.deletionTimestamp==null and .status.containerStatuses[0].ready)] | length==2' <<<"$pods"; then
    snapshot after
    exit 0
  fi
  sleep 2
done
exit 1
