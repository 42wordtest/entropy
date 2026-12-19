#!/usr/bin/env bash
set -euo pipefail
[[ $(uname -sm) == 'Linux x86_64' && $EUID != 0 ]] || { echo "Run as the regular Boat user on x86-64 Ubuntu." >&2; exit 1; }
root="$HOME/.local/share/entropy-ci/v1"
bin="$root/bin"
export PATH="$bin:$PATH"
check() {
  git --version
  rsync --version | sed -n "1p" || return 1
  make --version | sed -n "1p"
  jq --version
  python3 -c 'import jsonschema, yaml, sys; print(sys.version); assert sys.version_info >= (3,10)'
  docker version --format 'Docker server {{.Server.Version}}'
  go version
  kind version
  kubectl version --client
  helm version --short
  k6 version
  trivy --version
  gitleaks version
  golangci-lint version
  shellcheck --version
  actionlint -version
  hadolint --version
  kubeconform -v
  kube-linter version
  promtool --version
}
case "${1:-install}" in
  check) check; exit ;;
  install) ;;
  *) echo "Usage: bash scripts/ci/bootstrap.sh [install|check]" >&2; exit 2 ;;
esac
packages=(ca-certificates curl git rsync make build-essential jq python3 python3-yaml python3-jsonschema)
missing=()
for pkg in "${packages[@]}"; do
  if [[ $(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null || true) != "install ok installed" ]]; then
    missing+=("$pkg")
  fi
done
if (( ${#missing[@]} )); then
  sudo apt-get update
  sudo apt-get install -y --no-install-recommends "${missing[@]}"
fi
docker info >/dev/null || { echo "Boat Docker must be available to the regular user." >&2; exit 1; }
bash "$(dirname "$0")/install-tools.sh"
check
echo "Ready. Run source $root/env"
