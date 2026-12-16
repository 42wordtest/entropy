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
  helm template "$release" "${source[@]}" --namespace "$namespace" \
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

case ${1:-static} in
  static) static_checks ;;
  *) echo "Usage: bash scripts/verify-monitoring.sh static" >&2; exit 2 ;;
esac
