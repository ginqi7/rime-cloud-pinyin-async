#!/bin/bash
set -euo pipefail

script_dir=$(cd "$(dirname "$0")" && pwd)
cd "$script_dir"

dist="$script_dir/dist"
mkdir -p "$dist"

build_target() {
    local goos=$1
    local goarch=$2
    local output=$3
    echo "building $goos/$goarch -> $output"
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
        go build -trimpath -ldflags "-s -w" -o "$output" .
}

if [[ $# -eq 0 ]]; then
    goos=${GOOS:-$(go env GOOS)}
    goarch=${GOARCH:-$(go env GOARCH)}
    build_target "$goos" "$goarch" "$dist/cloud_pinyin_async_helper"
elif [[ $1 == "all" ]]; then
    build_target linux amd64 "$dist/cloud_pinyin_async_helper-linux-amd64"
    build_target linux arm64 "$dist/cloud_pinyin_async_helper-linux-arm64"
    build_target darwin arm64 "$dist/cloud_pinyin_async_helper-darwin-arm64"
    build_target darwin amd64 "$dist/cloud_pinyin_async_helper-darwin-amd64"
else
    echo "usage: bash $0 [all]" >&2
    exit 2
fi
