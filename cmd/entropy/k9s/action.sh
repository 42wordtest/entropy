#!/bin/sh
set -u

run_action() {
  if [ "$1" != kind-chaos-lab ] || [ "$2" != lab ]; then
    echo "Select a lab resource in kind-chaos-lab first." >&2
    return 1
  fi
  shift 2
  "$ENTROPY_CLI" "$@"
}

run_action "$@"
status=$?
printf '\nPress Enter to return to K9s. '
IFS= read -r _ || true
exit "$status"
