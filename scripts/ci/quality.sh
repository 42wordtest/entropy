#!/usr/bin/env bash
set -euo pipefail

case ${1:-} in
  workflows) actionlint ;;
  shell) git ls-files -z '*.sh' | xargs -0 shellcheck ;;
  images) hadolint services/*/Dockerfile ;;
  secrets) gitleaks dir --redact . ;;
  kubernetes)
    kube-linter lint k8s --do-not-auto-add-defaults --fail-if-no-objects-found \
      --include dangling-service,duplicate-env-var,latest-tag,privileged-container,no-readiness-probe,no-liveness-probe
    ;;
  gitops) bash tests/gitops.sh ;;
  charts)
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    export HELM_REPOSITORY_CONFIG="$tmp/repositories.yaml"
    export HELM_REPOSITORY_CACHE="$tmp/missing"
    printf 'repositories: [{name: cilium, url: https://helm.cilium.io/}]\n' > "$HELM_REPOSITORY_CONFIG"
    make verify-charts
    ;;
  experiments) python3 -B -m unittest discover -s tests/experiments ;;
  static) golangci-lint run --enable-only staticcheck,ineffassign,unused ./... ;;
  stable)
    go mod tidy -diff
    make check
    ;;
  coverage)
    make coverage
    awk 'NR > 1 { total += $2; if ($3 > 0) hit += $2 }
         END { if (!total || 100 * hit < 75 * total) {
           print "Statement coverage below 75% or missing"; exit 1
         }}' coverage.out
    ;;
  cli)
    make cli
    ./bin/entropy tui --help | grep -F -- "--readonly"
    ./bin/entropy cluster --help | grep -F "up|status|down|reset"
    ./bin/entropy version | grep -F "$(git rev-parse HEAD)"
    ./bin/entropy experiments --json | jq -er '.[].name' | sort |
      diff -u <(find experiments -name '*.yaml' -printf '%f\n' | sed 's/\.yaml$//' | sort) -
    ./bin/entropy run pod-kill --dry-run | grep -F 'Plan only'
    for fault in network-delay packet-loss cpu-stress; do
      ./bin/entropy run "$fault" --dry-run | grep -F "Plan only"
    done
    ;;
  account)
    run=$(python3 -B tests/experiments/local.py | tee /dev/stderr | sed -n '1p')
    make cli
    ./bin/entropy report --json "$run" |
      jq -e '.during.outcomes["503"] == 70 and .after.recovered_at_s != null'
    ;;
  database) make database-recovery ;;
  *) echo "Unknown quality check: ${1:-}" >&2; exit 2 ;;
esac
