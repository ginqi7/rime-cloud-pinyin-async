#!/bin/bash
set -euo pipefail

script_dir=$(cd "$(dirname "$0")" && pwd)
dist_dir="$script_dir/dist"
output="$dist_dir/libcloudpinyinrefresh.so"

mkdir -p "$dist_dir"

if [[ "$(uname -s)" == "Darwin" ]]; then
  app_contents=$(printenv FCITX5_APP_CONTENTS || true)
  fcitx_source=$(printenv FCITX5_SOURCE || true)
  architecture=$(printenv ARCHS || true)

  if [[ -z "$app_contents" ]]; then
    app_contents="/Library/Input Methods/Fcitx5.app/Contents"
  fi
  if [[ -z "$architecture" ]]; then
    architecture=$(uname -m)
  fi

  if [[ -z "$fcitx_source" ]]; then
    for candidate in \
      "$(dirname "$script_dir")/fcitx5-source" \
      "$(dirname "$script_dir")/fcitx5-macos-source/fcitx5"; do
      if [[ -f "$candidate/src/lib/fcitx/instance.h" ]]; then
        fcitx_source="$candidate"
        break
      fi
    done
  fi
  if [[ -z "$fcitx_source" || ! -f "$fcitx_source/src/lib/fcitx/instance.h" ]]; then
    version=$(ls "$app_contents/lib" 2>/dev/null |
      sed -nE 's/^libFcitx5Core\.([0-9]+\.[0-9]+\.[0-9]+)\.dylib$/\1/p' | head -1)
    echo "Set FCITX5_SOURCE to an fcitx5 source tree matching the installed Fcitx5-Mac version${version:+ (fcitx5 $version)}." >&2
    if [[ -n "$version" ]]; then
      echo "For example: git clone --depth 1 --branch $version https://github.com/fcitx/fcitx5.git ../fcitx5-source" >&2
    fi
    exit 2
  fi
  if [[ ! -d "$app_contents/lib" ]]; then
    print -u2 "Fcitx5.app was not found at: $app_contents"
    exit 2
  fi

  sdk_path=$(xcrun --sdk macosx --show-sdk-path)
  clang++ \
    -std=c++20 \
    -O2 \
    -fvisibility=hidden \
    -mmacosx-version-min=13.3 \
    -arch "$architecture" \
    -I"$script_dir/compat" \
    -I"$fcitx_source/src/lib" \
    -bundle \
    -L"$app_contents/lib" \
    -Wl,-rpath,"$app_contents/lib" \
    -lFcitx5Core \
    -lFcitx5Config \
    -lFcitx5Utils \
    "$script_dir/cloudpinyinrefresh.cpp" \
    -o "$output"
else
  if ! command -v pkg-config >/dev/null 2>&1; then
    echo "pkg-config is required to build the Fcitx 5 addon." >&2
    echo "Install the Fcitx 5 development packages (Fcitx5Core, Fcitx5Config, Fcitx5Utils)." >&2
    exit 2
  fi
  cflags=()
  libs=()
  read -r -a cflags <<< "$(pkg-config --cflags Fcitx5Core Fcitx5Config Fcitx5Utils)"
  read -r -a libs <<< "$(pkg-config --libs Fcitx5Core Fcitx5Config Fcitx5Utils)"
  c++ \
    -std=c++20 \
    -O2 \
    -fvisibility=hidden \
    -fPIC \
    -shared \
    "${cflags[@]}" \
    "$script_dir/cloudpinyinrefresh.cpp" \
    "${libs[@]}" \
    -o "$output"
fi

chmod 0755 "$output"
echo "$output"
