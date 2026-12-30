#!/usr/bin/env bash
set -euo pipefail

release_version="${1:?用法: bash scripts/build-release.sh v主版本.次版本.修订版本}"
if [[ ! "$release_version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf '版本号必须采用 v主版本.次版本.修订版本 格式\n' >&2
  exit 1
fi

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_dir"

bash "$repo_dir/scripts/build-web.sh"

output_dir="$repo_dir/dist/$release_version"
rm -rf "$output_dir"
mkdir -p "$output_dir"
artifacts=()

for target_os in linux windows darwin; do
  for target_arch in amd64 arm64; do
    filename="ocs-tiku-$release_version-$target_os-$target_arch"
    if [[ "$target_os" == windows ]]; then
      filename+=".exe"
    fi
    printf '构建单二进制 %s/%s\n' "$target_os" "$target_arch"
    CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" \
      go build -p 2 -trimpath -ldflags "-s -w -X main.version=$release_version" \
      -o "$output_dir/$filename" ./cmd/ocs-tiku
    artifacts+=("$filename")
  done
done

if [[ "${SKIP_DESKTOP:-0}" != "1" ]]; then
  desktop_platforms="${DESKTOP_PLATFORMS:-linux/amd64,linux/arm64,windows/amd64,windows/arm64}"
  desktop_tmp="$(mktemp -d "${TMPDIR:-/tmp}/ocs-tiku-desktop.XXXXXX")"
  trap 'rm -rf "$desktop_tmp"' EXIT

  printf '构建桌面版 (%s)\n' "$desktop_platforms"
  go tool mygo build -version "$release_version" -o "$desktop_tmp" -platform "$desktop_platforms"

  shopt -s nullglob
  for file in "$desktop_tmp"/linux-*/*.deb "$desktop_tmp"/linux-*/*.AppImage "$desktop_tmp"/windows-*/*-setup-*.exe "$desktop_tmp"/darwin-*/*.dmg; do
    base="$(basename "$file")"
    cp "$file" "$output_dir/$base"
    artifacts+=("$base")
  done
  for arch in amd64 arm64; do
    win_exe="$desktop_tmp/windows-$arch/OCS-Tiku.exe"
    if [[ -f "$win_exe" ]]; then
      base="ocs-tiku-desktop-$release_version-windows-$arch.exe"
      cp "$win_exe" "$output_dir/$base"
      artifacts+=("$base")
    fi
  done
  shopt -u nullglob
fi

(
  cd "$output_dir"
  sha256sum "${artifacts[@]}" > SHA256SUMS
)
printf '发布产物已生成: %s\n' "$output_dir"
