#!/usr/bin/env bash
set -euo pipefail
context=${1:-kind-chaos-lab}
[[ $context == kind-* ]] || exit 2
duration=${DURATION:-2m}
[[ $duration =~ ^([1-9][0-9]?s|1[01][0-9]s|120s|[12]m)$ ]] || exit 2
k=(kubectl --context "$context" -n lab --request-timeout=15s)
name="payments-$(date -u +%Y%m%d%H%M%S)-$$"
out="results/$name"
mkdir -p "$out"
for svc in gateway payment-service account-service ledger-service; do
  kubectl --context "$context" -n lab rollout status "deployment/$svc" --timeout=90s
  [[ $("${k[@]}" get deploy "$svc" -o jsonpath='{.status.readyReplicas}') -ge 1 ]]
done
# shellcheck disable=SC2329 # Invoked by the EXIT trap.
cleanup() {
  "${k[@]}" logs "job/$name" >"$out/k6.log" 2>&1 || true
  cat "$out/k6.log"
  "${k[@]}" get job "$name" -o json >"$out/job.json" || true
  "${k[@]}" get pods -l "job-name=$name" -o json >"$out/pods.json" || true
  "${k[@]}" delete "job/$name" "configmap/$name" --ignore-not-found --wait=false
}
"${k[@]}" create configmap "$name" --from-file=tests/payments.js
trap cleanup EXIT
sed -e "s/RUN_NAME/$name/g" -e "s/RUN_DURATION/$duration/g" tests/k6-job.yaml | "${k[@]}" create -f -
deadline=$((SECONDS + 260))
while (( SECONDS < deadline )); do
  status=$("${k[@]}" get job "$name" -o jsonpath='{.status.conditions[?(@.status=="True")].type}')
  case "$status" in
    *Failed*) exit 1 ;;
    *Complete*) exit 0 ;;
  esac
  sleep 2
done
exit 1
