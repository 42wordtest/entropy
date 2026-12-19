#!/usr/bin/env bash
set -euo pipefail

case "$*" in
  "") profile=cli ;;
  --deep) profile=deep ;;
  *) echo "Usage: bash scripts/ci/resilience.sh [--deep]" >&2; exit 2 ;;
esac
export KIND_EXPERIMENTAL_PROVIDER=docker
unset KIND_EXPERIMENTAL_DOCKER_NETWORK HELM_KUBEAPISERVER HELM_KUBECAFILE HELM_KUBETOKEN HELM_KUBEINSECURE_SKIP_TLS_VERIFY
endpoint=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}
[[ $endpoint == unix://* ]] || { echo "Use a dedicated local Docker daemon." >&2; exit 1; }
clusters=$(kind get clusters)
[[ -z $clusters ]] || { echo "Refusing a worker with existing Kind clusters: $clusters" >&2; exit 1; }

mkdir -p results
out=$(mktemp -d "$PWD/results/resilience-XXXXXXXX")
echo "Resilience evidence: $out"
tmp=$(mktemp -d /tmp/entropy-ci-XXXXXXXX)
export KUBECONFIG="$tmp/config"
k=(kubectl --context kind-chaos-lab --request-timeout=8s)
owned_nodes() {
  local ids id source
  ids=$(docker ps -aq --no-trunc --filter label=io.x-k8s.kind.cluster=chaos-lab) || return 1
  for id in $ids; do
    source=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/entropy-ci-owner"}}{{.Source}}{{end}}{{end}}' "$id") || return 1
    if [[ $source == "$tmp/owner" ]]; then echo "$id"; fi
  done
}
cleanup() {
  local status=$? nodes id
  trap - EXIT INT TERM
  if [[ -s $KUBECONFIG ]]; then
    "${k[@]}" get nodes -o wide >"$out/nodes.txt" || true
    "${k[@]}" get pods -A -o wide >"$out/pods.txt" || true
    "${k[@]}" -n lab get events --sort-by=.metadata.creationTimestamp >"$out/events.txt" || true
  fi
  nodes=$(owned_nodes) || status=1
  for id in $nodes; do
    docker container rm --force --volumes "$id" >/dev/null || status=1
  done
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir "$tmp/owner"
sed -e "/disableDefaultCNI:/s/true/$([[ $profile == deep ]] && echo true || echo false)/" \
  -e "/^  - role:/a\\    extraMounts:\n      - hostPath: $tmp/owner\n        containerPath: /entropy-ci-owner\n        readOnly: true" \
  kind.yaml >"$tmp/kind.yaml"
kind create cluster --name chaos-lab --retain --config "$tmp/kind.yaml" --kubeconfig "$KUBECONFIG" \
  --image mirror.gcr.io/kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
nodes=$(owned_nodes)
[[ $(wc -w <<<"$nodes") == 4 ]] || { echo "Expected four owned Kind nodes." >&2; exit 1; }
if [[ $profile == deep ]]; then
  make cilium
fi
kubectl --context kind-chaos-lab wait nodes --all --for=condition=Ready --timeout=300s
make CLUSTER=chaos-lab deploy
if [[ $profile == deep ]]; then
  make monitoring
  make hubble-metrics
  make chaos
  timeout 5m bash -c 'until make verify-monitoring; do sleep 15; done' | tee "$out/monitoring.txt"
fi
make CLUSTER=chaos-lab smoke
make cli
entropy="$PWD/bin/entropy"
cd "$out"
"$entropy" doctor
"$entropy" run pod-kill 2>&1 | tee run.log
"$entropy" doctor
runs=(results/pod-kill-*)
[[ ${#runs[@]} == 1 ]]
"$entropy" report --json "${runs[0]}" >report.json
jq -e '.verdict == "PASS" and .replacement_verified_utc != null and .victim_uid != null' "${runs[0]}/metadata.json"
jq -e '[.before,.during,.after] | map(.outcomes.accepted) == [300,550,300] and all(.skipped == 0)' report.json
