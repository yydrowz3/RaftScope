#!/usr/bin/env bash
# Run from any directory; never change the developer's global tool versions.
set -euo pipefail
demo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
tool_dir="$demo_root/.cache/render-tools"
mode="${1:-all}"
case "$mode" in
  all|frontend|backend) ;;
  *) echo 'Usage: render-build.sh [all|frontend|backend]' >&2; exit 1 ;;
esac

if [[ "$mode" == backend ]]; then
  export GOTOOLCHAIN=go1.27.3
  [[ "$(go env GOVERSION)" == go1.27.3 ]]
  printf 'Backend build tool: Go %s\n' "$(go env GOVERSION)"
  exec make -C "$demo_root" build-backend
fi

if [[ "$(node --version)" != v20.19.2 ]]; then
  if [[ "${RENDER:-}" != true ]]; then
    echo 'Expected Node 20.19.2; the local toolchain was left unchanged.' >&2
    exit 1
  fi
  # A new Render build can have a different platform Node despite NODE_VERSION.
  npm install --prefix "$tool_dir" --no-save --no-package-lock node@20.19.2 pnpm@12.16.1
  export PATH="$tool_dir/node_modules/.bin:$PATH"
fi
[[ "$(node --version)" == v20.19.2 ]]

cd "$demo_root/frontend"
if ! command -v pnpm >/dev/null || [[ "$(pnpm --version)" != 12.16.1 ]]; then
  # Only a new build environment needs this isolated copy; no global install.
  npm install --prefix "$tool_dir" --no-save --no-package-lock pnpm@12.16.1
  export PATH="$tool_dir/node_modules/.bin:$PATH"
fi
[[ "$(pnpm --version)" == 12.16.1 ]]
printf 'Frontend build tools: Node %s, pnpm %s\n' "$(node --version)" "$(pnpm --version)"
if [[ "$mode" == frontend ]]; then
  exec make -C "$demo_root" build-frontend
fi
# Render floats its platform Go version. Go's toolchain selector pins our build.
export GOTOOLCHAIN=go1.27.3
[[ "$(go env GOVERSION)" == go1.27.3 ]]
printf 'Backend build tool: Go %s\n' "$(go env GOVERSION)"
exec make -C "$demo_root" build
