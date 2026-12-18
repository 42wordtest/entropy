#!/usr/bin/env bash
set -euo pipefail
context=${1:?pass the Kind context}
[[ $context == kind-* ]] || exit 2
k=(kubectl --context "$context" -n lab --request-timeout=15s)
tmp=$(mktemp -d)
pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  rm -rf "$tmp"
}
trap cleanup EXIT
forward() {
  local service=$1 port=$2
  kubectl --context "$context" -n lab port-forward "svc/$service" "$port:8080" >"$tmp/$service.log" 2>&1 &
  pids+=("$!")
  for _ in {1..50}; do
    if grep -q 'Forwarding from 127.0.0.1' "$tmp/$service.log"; then return; fi
    sleep .2
  done
  cat "$tmp/$service.log"
  exit 1
}
for service in gateway payment-service account-service ledger-service; do
  expected=2
  if [[ $service == ledger-service ]]; then expected=1; fi
  "${k[@]}" get deploy "$service" -o json | jq -e --argjson n "$expected" '
    .status.readyReplicas == $n and .status.updatedReplicas == $n and .spec.replicas == $n and
    (.metadata.name != "ledger-service" or .spec.strategy.type == "Recreate")'
  for endpoint in health/live health/ready metrics; do
    "${k[@]}" get --raw "/api/v1/namespaces/lab/services/$service:http/proxy/$endpoint" >/dev/null
  done
done
forward gateway 18081
forward ledger-service 18082
trace="smoke-$(date +%s)-$$"
payment() {
  local status
  status=$(curl -sS --max-time 8 -D "$tmp/headers" -o "$tmp/body" -w '%{http_code}' \
    -H "X-Correlation-ID: $trace-$1" -H 'Content-Type: application/json' \
    -d "$2" http://127.0.0.1:18081/payments)
  echo "Expected $1, received $status"
  [[ $status == "$1" ]] || { cat "$tmp/body"; exit 1; }
  grep -iq "^X-Correlation-Id: $trace-$1" "$tmp/headers"
}
payment 200 '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
id=$(jq -er 'select(.status=="accepted") | .entryId | select(length>0)' "$tmp/body")
curl -fsS --max-time 5 "http://127.0.0.1:18082/entries/$id" |
  jq -e --arg id "$id" '.id==$id and .accountId=="demo" and .amountCents==100 and .currency=="GBP"'
payment 400 '{'
payment 400 '{"accountId":"demo","amountCents":-1,"currency":"GBP"}'
payment 422 '{"accountId":"demo","amountCents":100001,"currency":"GBP"}'
for service in gateway payment-service account-service ledger-service; do
  "${k[@]}" logs -l "app=$service" --tail=-1 --since=2m >"$tmp/log"
  grep -Fq "$trace-200" "$tmp/log"
  if [[ $service == ledger-service ]]; then
    if grep -Eq "$trace-(400|422)" "$tmp/log"; then exit 1; fi
  fi
  pods=$("${k[@]}" get pods -l "app=$service" -o jsonpath='{.items[*].metadata.name}')
  for pod in $pods; do
    "${k[@]}" get --raw "/api/v1/namespaces/lab/pods/$pod:8080/proxy/metrics"
  done >"$tmp/metrics"
  grep -q '^lab_http_requests_total' "$tmp/metrics"
  grep -q '^lab_http_request_duration_seconds_bucket' "$tmp/metrics"
  if [[ $service == gateway || $service == payment-service ]]; then
    grep -q '^lab_downstream_duration_seconds_count' "$tmp/metrics"
  fi
  echo "PASS $service logs and metrics"
done

# Repeat a keyed payment through the gateway and reject a changed payload.
keyed=$(jq -nc --arg key "$trace" '{accountId:"demo",amountCents:100,currency:"GBP",idempotencyKey:$key}')
payment 200 "$keyed"
first=$(jq -er .entryId "$tmp/body")
payment 200 "$keyed"
jq -e --arg id "$first" '.entryId==$id' "$tmp/body"
payment 409 "$(jq -c '.amountCents=101' <<<"$keyed")"
