#!/usr/bin/env bash
set -euo pipefail
demo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
mode="${1:-all}"
case "$mode" in
  all) export STATIC_DIR="${STATIC_DIR:-$demo_root/build/web}" ;;
  api)
    export STATIC_DIR=""
    ;;
  *) echo 'Usage: render-start.sh [all|api]' >&2; exit 1 ;;
esac
# Leave an absent or empty origin open; never infer the frontend from the API URL.
if [[ -n "${PUBLIC_ORIGIN:-}" && "$PUBLIC_ORIGIN" != https://* ]]; then
  echo 'PUBLIC_ORIGIN must use HTTPS when configured.' >&2
  exit 1
fi
export ALLOW_INSECURE_HTTP=false
cd "$demo_root"
exec ./build/demo
