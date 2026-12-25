#!/usr/bin/env bash
set -euo pipefail
context=kind-chaos-lab
k=(kubectl --context "$context")
h=(bash scripts/helm.sh --kube-context "$context")
clusters=$(kind get clusters)
grep -Fxq chaos-lab <<<"$clusters"
"${k[@]}" wait --for=condition=Ready nodes --all --timeout=90s
case ${1:-} in
  monitoring)
    "${h[@]}" upgrade --install monitoring kube-prometheus-stack \
      --repo https://prometheus-community.github.io/helm-charts --version 96.4.0 \
      -n monitoring --create-namespace -f monitoring/values.yaml --wait --timeout 12m
    "${k[@]}" apply -f monitoring/service-monitor.yaml
    "${k[@]}" -n monitoring create configmap entropy-dashboard \
      --from-file=monitoring/entropy.json --dry-run=client -o yaml |
      "${k[@]}" label --local -f - grafana_dashboard=1 -o yaml |
      "${k[@]}" apply -f -
    ;;
  hubble-metrics)
    "${k[@]}" get crd servicemonitors.monitoring.coreos.com
    chart=$("${h[@]}" list -n kube-system -o json | jq -er '.[] | select(.name=="cilium") | .chart')
    "${h[@]}" upgrade cilium cilium --repo https://helm.cilium.io/ -n kube-system \
      --version "${chart#cilium-}" --reuse-values -f monitoring/hubble.yaml --wait --timeout 10m
    ;;
  autoscaling)
    "${h[@]}" upgrade --install metrics-server metrics-server --repo https://kubernetes-sigs.github.io/metrics-server/ \
      --version 3.14.0 -n kube-system --wait --timeout 5m --set "args[0]=--kubelet-insecure-tls"
    "${k[@]}" apply -f infrastructure/account-hpa.yaml
    ;;
  chaos)
    "${h[@]}" upgrade --install chaos-mesh chaos-mesh --repo https://charts.chaos-mesh.org \
      --version 2.8.10 -n chaos-mesh --create-namespace --wait --timeout 10m \
      --set chaosDaemon.runtime=containerd --set chaosDaemon.socketPath=/run/containerd/containerd.sock
    ;;
  *) echo "Use monitoring, hubble-metrics, autoscaling or chaos" >&2; exit 2 ;;
esac
