#!/usr/bin/env bash
set -euo pipefail

[[ $(uname -sm) == 'Linux x86_64' ]]
dest=${RUNNER_TEMP:?}/entropy-coordinator
mkdir -p "$dest"
cd "$dest"
curl -fsSL --retry 3 https://github.com/ch55secake/nova/releases/download/v1.0.29/nova_1.0.29_linux_amd64.tar.gz -o nova.tgz
echo 'ebf8f97571fdb1ca4d2520410bcf84b2863765ab63f06c82b188e8687f411839  nova.tgz' | sha256sum -c
tar -xzf nova.tgz nova
curl -fsSL --retry 3 https://github.com/ariana-dot-dev/agent-server/releases/download/boat-cli-v1.0.161/boat-linux-x64 -o boat
echo '566cc5a461ee96b25ffda3d181a1a8009590689ae8a53426737a7e5de84ebd1f  boat' | sha256sum -c
chmod 755 boat
./boat --no-update --version
./nova --version
echo "$dest" >> "${GITHUB_PATH:?}"
