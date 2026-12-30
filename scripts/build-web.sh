#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_dir"

dist_dir="$repo_dir/internal/webui/dist"
mkdir -p "$dist_dir"

goroot="$(go env GOROOT)"
wasm_exec="$goroot/lib/wasm/wasm_exec.js"
if [[ ! -f "$wasm_exec" ]]; then
  wasm_exec="$goroot/misc/wasm/wasm_exec.js"
fi
if [[ ! -f "$wasm_exec" ]]; then
  printf '未在 GOROOT (%s) 找到 wasm_exec.js\n' "$goroot" >&2
  exit 1
fi

cp "$wasm_exec" "$dist_dir/wasm_exec.js"

tmp_wasm="$(mktemp "${TMPDIR:-/tmp}/ocs-tiku-web.XXXXXX.wasm")"
trap 'rm -f "$tmp_wasm"' EXIT

printf '编译浏览器端 WASM...\n'
GOOS=js GOARCH=wasm go build -trimpath -tags mygo_noinspector -ldflags="-s -w" -o "$tmp_wasm" ./cmd/ocs-tiku-web
gzip -9 -c "$tmp_wasm" > "$dist_dir/app.wasm.gz"
rm -f "$dist_dir/app.wasm"

printf '浏览器端产物已生成: %s (app.wasm.gz: %s)\n' "$dist_dir" "$(du -h "$dist_dir/app.wasm.gz" | cut -f1)"
