#!/usr/bin/env bash
set -euo pipefail

[[ $(uname -sm) == 'Linux x86_64' ]] || { echo "Expected Linux x86_64" >&2; exit 1; }
root="$HOME/.local/share/entropy-ci/v1"
bin="$root/bin"
lock="$(dirname "$0")/tools.lock"
mkdir -p "$bin"
tmp=$(mktemp -d)
trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$tmp"' EXIT

if (($# == 0)); then
  mapfile -t all < <(cut -d' ' -f1 "$lock")
  set -- "${all[@]}"
fi
for name; do
  read -r digest url < <(awk -v key="$name" '$1 == key {print $2, $3}' "$lock") || {
    echo "Unknown tool: $name" >&2
    exit 1
  }
  if [[ -x "$bin/$name" && -f "$root/$name.sha256" && $(cat "$root/$name.sha256") == "$digest" ]]; then
    continue
  fi
  echo "Installing $name"
  curl -fsSL --retry 3 --connect-timeout 20 --max-time 300 --proto '=https' --proto-redir '=https' "$url" -o "$tmp/archive"
  echo "$digest  $tmp/archive" | sha256sum --check
  if [[ $name == go ]]; then
    mkdir -p "$root/go-$digest"
    tar -xzf "$tmp/archive" --strip-components=1 -C "$root/go-$digest"
    for cmd in go gofmt; do
      ln -sfn "../go-$digest/bin/$cmd" "$bin/$cmd"
    done
  else
    if [[ $url == *.tar.gz ]]; then
      member=$(tar -tzf "$tmp/archive" | grep -E "(^|/)$name$")
      tar -xOzf "$tmp/archive" "$member" > "$tmp/binary"
    else
      mv "$tmp/archive" "$tmp/binary"
    fi
    install -m 0755 "$tmp/binary" "$bin/$name"
  fi
  printf '%s\n' "$digest" > "$root/$name.sha256"
done
cat > "$root/env" <<'ENV'
export PATH="$HOME/.local/share/entropy-ci/v1/bin:$PATH"
ENV
