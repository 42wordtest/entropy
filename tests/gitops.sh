#!/usr/bin/env bash
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R k8s gitops "$tmp"
script=$PWD/scripts/gitops-release.py
cd "$tmp"
kubectl kustomize gitops/lab > original.yaml
for service in gateway ledger-service account-service payment-service; do
  printf 'ghcr.io/42wordtest/entropy/%s@sha256:%064d\n' "$service" 1 >> digests.txt
done
head -n3 digests.txt > incomplete.txt
if python3 "$script" incomplete.txt 2>/dev/null; then exit 1; fi
kubectl kustomize gitops/lab | diff original.yaml -
python3 "$script" digests.txt
kubectl kustomize gitops/lab > rendered.yaml
[[ $(grep -c '^kind: Deployment$' rendered.yaml) == 4 ]]
[[ $(grep -c '^kind: Service$' rendered.yaml) == 4 ]]
[[ $(grep -c '^  namespace: lab$' rendered.yaml) == 8 ]]
while read -r image; do grep -Fq "image: $image" rendered.yaml; done < digests.txt
