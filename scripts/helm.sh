#!/usr/bin/env bash
# Direct --repo lookups can still read a registered repository's missing index.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HELM_REPOSITORY_CONFIG="$tmp/repositories.yaml"
export HELM_REPOSITORY_CACHE="$tmp/repository"
helm "$@"
