#!/usr/bin/env bash
# Run from the repository root. Static verification requires no Kubernetes access.
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

render() {
  local release=$1 namespace=$2 chart=$3 version=$4 repo=$5
  shift 5
  local source=("$chart" --repo "$repo" --version "$version")
  if [[ -n ${CHART_DIR:-} ]]; then
    source=("$CHART_DIR/$chart")
    grep -Fxq "version: $version" "$CHART_DIR/$chart/Chart.yaml" || {
      echo "Need $chart $version under $CHART_DIR" >&2
      exit 1
    }
  fi
  bash scripts/helm.sh template "$release" "${source[@]}" --namespace "$namespace" \
    --kube-version 1.36.4 "$@" >"$tmp/$chart.yaml"
}

static_checks() {
  render monitoring monitoring kube-prometheus-stack 96.4.0 \
    https://prometheus-community.github.io/helm-charts -f monitoring/values.yaml
  render cilium kube-system cilium 1.20.5 https://helm.cilium.io/ \
    -f infrastructure/cilium/values.yaml -f monitoring/hubble.yaml
  render chaos-mesh chaos-mesh chaos-mesh 2.8.10 https://charts.chaos-mesh.org \
    --include-crds --set chaosDaemon.runtime=containerd \
    --set chaosDaemon.socketPath=/run/containerd/containerd.sock
  python3 monitoring/validate.py "$tmp"
  promtool check rules "$tmp/dashboard-rules.yaml"
}

live_checks() {
  local k=(kubectl --context kind-chaos-lab --request-timeout=15s)
  local component
  "${k[@]}" wait nodes --all --for=condition=Ready --timeout=10s
  for component in deployment/monitoring-grafana deployment/monitoring-kube-prometheus-operator; do
    kubectl --context kind-chaos-lab -n monitoring rollout status "$component" --timeout=30s
  done
  "${k[@]}" -n monitoring get configmap entropy-dashboard -o json |
    jq -e --slurpfile expected monitoring/entropy.json \
      '.metadata.labels.grafana_dashboard=="1" and (.data["entropy.json"] | fromjson)==$expected[0]' >/dev/null
  echo 'Dashboard ConfigMap matches checkout'
  "${k[@]}" -n kube-system get pods -l k8s-app=cilium -o json >"$tmp/cilium.json"
  "${k[@]}" -n lab get pods -l 'app in (account-service,payment-service,gateway,ledger-service)' -o json >"$tmp/lab.json"
  "${k[@]}" get --raw '/api/v1/namespaces/monitoring/services/monitoring-kube-prometheus-prometheus:http-web/proxy/api/v1/targets?state=active' >"$tmp/targets.json"
  jq -er --slurpfile lab "$tmp/lab.json" --slurpfile agents "$tmp/cilium.json" \
    -f monitoring/targets.jq "$tmp/targets.json"
  for component in daemonset/chaos-daemon deployment/chaos-controller-manager deployment/chaos-dashboard deployment/chaos-dns-server; do
    kubectl --context kind-chaos-lab -n chaos-mesh rollout status "$component" --timeout=30s
  done
  "${k[@]}" get crd podchaos.chaos-mesh.org networkchaos.chaos-mesh.org \
    stresschaos.chaos-mesh.org dnschaos.chaos-mesh.org
}

case ${1:-static} in
  static) static_checks ;;
  live) live_checks ;;
  *) echo "Usage: bash scripts/verify-monitoring.sh [static|live]" >&2; exit 2 ;;
esac
