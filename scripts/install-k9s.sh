#!/usr/bin/env bash
set -euo pipefail

version=v0.60.0
bin=${K9S_BIN_DIR:-"$HOME/.local/bin"}
os=$(uname -s)
arch=$(uname -m)
case "$arch" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
esac
case "${os}_${arch}" in
  Darwin_amd64) digest=2bce2cb1104d65a6d20ad96c336183b2d4f5f94664c751f5f95d946f650f4140 ;;
  Darwin_arm64) digest=5a4c07e8c3192791ff0a84b1a61741ae3991830bf01b5d4753d0427af147a3ed ;;
  Linux_amd64) digest=5a85507b091a02d5891c90c2265d94f3ceb87b37bd9104f463fb919e7d71c53d ;;
  Linux_arm64) digest=02f77292730706f30448a7ed30024558505b889a8d04d0a33fbb89ee9a1d3acc ;;
  *) echo "Unsupported K9s platform: $os $arch" >&2; exit 1 ;;
esac

mkdir -p "$bin"
tmp=$(mktemp -d "$bin/.k9s.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
url="https://github.com/derailed/k9s/releases/download/$version/k9s_${os}_${arch}.tar.gz"
curl -fsSL --retry 3 --connect-timeout 20 --max-time 300 --proto '=https' --proto-redir '=https' "$url" -o "$tmp/archive"
if command -v sha256sum >/dev/null; then
  checksum=$(sha256sum < "$tmp/archive")
else
  checksum=$(shasum -a 256 < "$tmp/archive")
fi
if [[ ${checksum%% *} != "$digest" ]]; then
  echo "K9s SHA-256 mismatch for $url" >&2
  exit 1
fi
tar -xzf "$tmp/archive" -C "$tmp" k9s
chmod 0755 "$tmp/k9s"
mv -f "$tmp/k9s" "$bin/k9s"
echo "Installed K9s $version to $bin/k9s"
