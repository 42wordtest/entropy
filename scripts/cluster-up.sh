#!/usr/bin/env bash
set -euo pipefail
clusters=$(kind get clusters)
if [[ ${1:-} == reset ]] && grep -Fxq chaos-lab <<<"$clusters"; then
  echo "Unexpected chaos-lab during reset. Refusing to reuse it." >&2
  exit 1
fi
if ! grep -Fxq chaos-lab <<<"$clusters"; then
  if [[ ${1:-} == cilium ]]; then
    echo "Missing chaos-lab. Run make cluster-up first." >&2
    exit 1
  fi
  kind create cluster --name chaos-lab --config kind.yaml \
    --image mirror.gcr.io/kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
fi
k=(kubectl --context kind-chaos-lab)
"${k[@]}" --request-timeout=10s get --raw=/readyz || {
  echo "Run make doctor to inspect the existing cluster." >&2
  exit 1
}
kindnet=$("${k[@]}" -n kube-system get ds kindnet --ignore-not-found -o name)
if [[ -n $kindnet ]]; then
  echo "Kindnet detected. This lab needs a dedicated cluster with the default CNI disabled." >&2
  exit 1
fi
cilium=$("${k[@]}" -n kube-system get ds cilium --ignore-not-found -o name)
if [[ -z $cilium ]]; then
  bash scripts/helm.sh --kube-context kind-chaos-lab install cilium cilium --repo https://helm.cilium.io/ \
    --version 1.20.5 -n kube-system -f infrastructure/cilium/values.yaml
fi
"${k[@]}" -n kube-system rollout status ds/cilium --timeout=300s
"${k[@]}" wait nodes --all --for=condition=Ready --timeout=300s
