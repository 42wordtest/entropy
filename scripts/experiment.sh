#!/usr/bin/env bash
# Run only one named fault, on the dedicated home cluster.
set -euo pipefail
case ${1:-} in
  pod-kill|dns|partition|network-delay|packet-loss|cpu-stress|memory-pressure|account-deny) ;;
  *) echo "Choose one experiment from experiments/" >&2; exit 2 ;;
esac
kind get clusters | grep -Fxq chaos-lab
k=(kubectl --context kind-chaos-lab -n lab)
file="experiments/$1.yaml"
out="results/$1-$(date -u +%Y%m%d%H%M%S)"
mkdir -p "$out"
"${k[@]}" get pods -o wide >"$out/before.txt"
[[ $("${k[@]}" get deploy account-service -o jsonpath='{.status.readyReplicas}') == 2 ]]
# shellcheck disable=SC2329 # Invoked by the EXIT trap.
cleanup() {
  "${k[@]}" get -f "$file" -o yaml >"$out/status.yaml" || true
  "${k[@]}" delete -f "$file" --ignore-not-found --timeout=90s || {
    echo "Cleanup failed. Run kubectl --context kind-chaos-lab -n lab delete -f $file" >&2
    exit 1
  }
  "${k[@]}" get events --sort-by=.metadata.creationTimestamp >"$out/events.txt"
  "${k[@]}" get pods -o wide >"$out/after.txt"
}
"${k[@]}" create -f "$file"
trap cleanup EXIT
trap 'exit 130' INT TERM
date -u | tee "$out/start.txt"
sleep 60
