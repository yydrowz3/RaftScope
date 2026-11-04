#!/usr/bin/env bash
set -euo pipefail
demo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
export PUBLIC_ORIGIN="${PUBLIC_ORIGIN:-${RENDER_EXTERNAL_URL:-}}"
if [[ "$PUBLIC_ORIGIN" != https://* ]]; then
  echo 'Set an HTTPS PUBLIC_ORIGIN or provide Render RENDER_EXTERNAL_URL.' >&2
  exit 1
fi
export ALLOW_INSECURE_HTTP=false
export STATIC_DIR="${STATIC_DIR:-$demo_root/build/web}"
cd "$demo_root"
exec ./build/demo
