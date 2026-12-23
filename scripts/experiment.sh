#!/usr/bin/env bash
# Run only one named fault, on the dedicated home cluster.
set -euo pipefail
case ${1:-} in
  pod-kill|dns|partition|network-delay|packet-loss|cpu-stress|memory-pressure|account-deny) ;;
  *) echo "Choose one experiment from experiments/" >&2; exit 2 ;;
esac
if [[ $# -gt 2 || ( $# == 2 && $2 != --measure ) ]]; then
  echo "Usage: bash scripts/experiment.sh FAULT [--measure]" >&2
  exit 2
fi
clusters=$(kind get clusters)
grep -Fxq chaos-lab <<<"$clusters"
k=(kubectl --context kind-chaos-lab -n lab)
file="experiments/$1.yaml"
out="results/$1-$(date -u +%Y%m%d%H%M%S)"
mkdir -p results
mkdir "$out"
echo "Evidence directory: $out"
measure() {
  python3 tests/experiments/measure.py "$out" "$1"
}
cleanup() {
  fault=removing
  "${k[@]}" get -f "$file" -o yaml >"$out/status.yaml" || true
  "${k[@]}" delete -f "$file" --ignore-not-found --timeout=90s || {
    echo "Cleanup failed. Run kubectl --context kind-chaos-lab -n lab delete -f $file" >&2
    exit 1
  }
  fault=absent
  "${k[@]}" get events --sort-by=.metadata.creationTimestamp >"$out/events.txt"
  "${k[@]}" get pods -o wide >"$out/after.txt"
}
finish() {
  trap '' INT TERM
  if [[ $fault == active ]]; then
    cleanup
  elif [[ $fault == removing ]]; then
    echo "Lock entropy-run retained. Verify fault removal and ownership before unlocking." >&2
    exit 1
  fi
  printf '{"apiVersion":"v1","kind":"DeleteOptions","preconditions":{"uid":"%s"}}' "$uid" |
    "${k[@]}" delete --raw /api/v1/namespaces/lab/configmaps/entropy-run -f - >/dev/null || {
      echo "Cannot release entropy-run. Inspect lock ownership before removing it." >&2
      exit 1
    }
}
fault=absent
if ! uid=$("${k[@]}" create configmap entropy-run --from-literal="run=${out##*/}" -o jsonpath='{.metadata.uid}') ||
  [[ ! $uid =~ ^[a-zA-Z0-9-]+$ ]]; then
  echo "Cannot acquire entropy-run. Check the lab for an active experiment or cluster operation." >&2
  exit 1
fi
trap finish EXIT
trap 'exit 130' INT TERM
"${k[@]}" get pods -o wide >"$out/before.txt"
[[ $("${k[@]}" get deploy account-service -o jsonpath='{.status.readyReplicas}') == 2 ]]
if [[ ${2:-} == --measure ]]; then
  measure before
fi
current=$("${k[@]}" get configmap entropy-run -o jsonpath='{.metadata.uid}')
[[ $current == "$uid" ]] || {
  echo "Experiment lock ownership lost." >&2
  exit 1
}
interrupted=false
trap 'interrupted=true' INT TERM
"${k[@]}" create -f "$file"
fault=active
trap 'exit 130' INT TERM
if [[ $interrupted == true ]]; then exit 130; fi
date -u | tee "$out/start.txt"
if [[ ${2:-} == --measure ]]; then
  result=0
  measure during || result=$?
  cleanup
  measure after
  exit "$result"
else
  sleep 60
fi
