#!/usr/bin/env bash
# Read-only checks. Keep inspecting nodes even if the API is down.
set -uo pipefail
cluster=${1:-chaos-lab}
failed=0
check() {
  local name=$1
  shift
  if "$@" >/dev/null; then
    echo "PASS $name"
  else
    echo "FAIL $name"
    failed=1
  fi
}
check Docker docker info
nodes=$(kind get nodes --name "$cluster") || exit 1
[[ -n "$nodes" ]] || { echo "No nodes for $cluster"; exit 1; }
for node in $nodes; do
  check "$node runtime" docker exec "$node" systemctl is-active containerd
  check "$node kubelet" docker exec "$node" systemctl is-active kubelet
  check "$node kubeconfig" docker exec "$node" test -s /etc/kubernetes/kubelet.conf
  if [[ $node == *-control-plane ]]; then
    for component in etcd kube-apiserver kube-controller-manager kube-scheduler; do
      check "$component manifest" docker exec "$node" test -s "/etc/kubernetes/manifests/$component.yaml"
    done
    check "control plane CA" docker exec "$node" test -s /etc/kubernetes/pki/ca.crt
  fi
done
k=(kubectl --context "kind-$cluster" --request-timeout=8s)
check "API readiness" "${k[@]}" get --raw=/readyz
check "node readiness" "${k[@]}" wait nodes --all --for=condition=Ready --timeout=5s
"${k[@]}" -n lab get deployments || failed=1
exit "$failed"
