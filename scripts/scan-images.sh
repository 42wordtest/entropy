#!/usr/bin/env bash
# Scan only the images loaded into the disposable GitHub runner cluster.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 3 https://github.com/aquasecurity/trivy/releases/download/v0.77.0/trivy_0.77.0_Linux-64bit.tar.gz -o "$tmp/trivy.tar.gz"
echo "c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6  $tmp/trivy.tar.gz" | sha256sum --check
tar -xzf "$tmp/trivy.tar.gz" -C "$tmp" trivy
mkdir -p results/images
"$tmp/trivy" fs --scanners secret --exit-code 1 --no-progress .
failed=0
for service in gateway payment-service ledger-service account-service; do
  image=$(kubectl --context kind-entropy-ci -n lab get deployment "$service" -o jsonpath='{.spec.template.spec.containers[0].image}')
  [[ $(docker inspect --format '{{.Config.User}}' "$image") == 65532:65532 ]]
  "$tmp/trivy" image --image-src docker --format cyclonedx --output "results/images/$service.cdx.json" "$image"
  "$tmp/trivy" image --image-src docker --no-progress --scanners vuln --severity CRITICAL,HIGH \
    --ignore-unfixed --exit-code 1 "$image" | tee "results/images/$service.txt" || failed=1
done
exit "$failed"
