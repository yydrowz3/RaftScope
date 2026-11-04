#!/usr/bin/env bash
# Validate against the platform's JSON Schema, rather than just parsing YAML.
set -euo pipefail
repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
schema_dir="$(mktemp -d)"
trap 'rm -rf -- "$schema_dir"' EXIT
curl --fail --silent --show-error --location --max-time 30 \
  https://render.com/schema/render.yaml.json --output "$schema_dir/render.schema.json"
sha256sum "$schema_dir/render.schema.json"
cd "$repo_root/demo/frontend"
pnpm --package=ajv-cli@5.0.0 --package=ajv-formats@2.1.1 dlx ajv \
  validate --spec=draft2020 --strict=false -c ajv-formats \
  -s "$schema_dir/render.schema.json" -d "$repo_root/render.yaml" -d "$repo_root/render.split.yaml"
