#!/usr/bin/env bash
set -euo pipefail
demo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
mode="${1:-all}"
case "$mode" in
  all) export STATIC_DIR="${STATIC_DIR:-$demo_root/build/web}" ;;
  api)
    # Only the frontend's public origin may issue administrator commands.
    if [[ -z "${PUBLIC_ORIGIN:-}" ]]; then
      echo 'API-only deployment requires PUBLIC_ORIGIN=https://your-frontend-host.' >&2
      exit 1
    fi
    export STATIC_DIR=""
    ;;
  *) echo 'Usage: render-start.sh [all|api]' >&2; exit 1 ;;
esac
export PUBLIC_ORIGIN="${PUBLIC_ORIGIN:-${RENDER_EXTERNAL_URL:-}}"
if [[ "$PUBLIC_ORIGIN" != https://* ]]; then
  echo 'Set an HTTPS PUBLIC_ORIGIN or provide Render RENDER_EXTERNAL_URL.' >&2
  exit 1
fi
export ALLOW_INSECURE_HTTP=false
cd "$demo_root"
exec ./build/demo
