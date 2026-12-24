#!/usr/bin/env bash
# Explicitly adopt the four lab applications. Leave cluster provisioning separate.
set -euo pipefail
clusters=$(kind get clusters)
grep -Fxq chaos-lab <<<"$clusters"
k=(kubectl --context kind-chaos-lab)
"${k[@]}" wait nodes --all --for=condition=Ready --timeout=90s
"${k[@]}" apply -f k8s/namespace.yaml
"${k[@]}" apply --dry-run=server -k gitops/lab
bash scripts/helm.sh --kube-context kind-chaos-lab upgrade --install argocd argo-cd \
  --repo https://argoproj.github.io/argo-helm --version 10.20.12 \
  -n argocd --create-namespace -f gitops/values.yaml --wait --timeout 10m
"${k[@]}" apply -f gitops/project.yaml
"${k[@]}" apply -f gitops/application.yaml
"${k[@]}" -n argocd wait application/entropy --for=jsonpath='{.status.sync.status}'=Synced --timeout=300s
"${k[@]}" -n argocd wait application/entropy --for=jsonpath='{.status.health.status}'=Healthy --timeout=300s
