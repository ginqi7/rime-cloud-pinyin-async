#!/bin/bash
set -euo pipefail
script_dir=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d "${TMPDIR:-/tmp}/rime service test.XXXXXX")
cleanup() {
  bash "$script_dir/manage-helper.sh" uninstall "$root" >/dev/null 2>&1 || true
  rm -rf "$root"
}
trap cleanup EXIT

(cd "$script_dir" && go build -o "$root/cloud_pinyin_async_helper" .)
bash "$script_dir/manage-helper.sh" install "$root"
for _ in {1..100}; do
  [[ -f "$root/cloud_pinyin_async.heartbeat" ]] && break
  sleep 0.2
done
[[ -f "$root/cloud_pinyin_async.heartbeat" ]] || { echo 'launchd helper did not start' >&2; exit 1; }

hash=$(printf '%s' "$(cd "$root" && pwd -P)" | shasum -a 256 | cut -d ' ' -f 1)
service="gui/$(id -u)/io.github.skykeyjoker.rime-cloud-pinyin-async.$hash"
pid=$(launchctl print "$service" | awk '/pid =/ { print $3; exit }')
[[ -n "$pid" ]] || { echo 'launchd helper has no running PID' >&2; exit 1; }

# A second instance must exit immediately without stealing the single-instance lock.
"$root/cloud_pinyin_async_helper" "$root" &
duplicate=$!
sleep 1
if kill -0 "$duplicate" 2>/dev/null; then
  kill "$duplicate" 2>/dev/null || true
  echo 'a second helper instance acquired the lock' >&2
  exit 1
fi
wait "$duplicate" || true

bash "$script_dir/manage-helper.sh" uninstall "$root"
for _ in {1..30}; do
  kill -0 "$pid" 2>/dev/null || break
  sleep 0.1
done
if kill -0 "$pid" 2>/dev/null; then
  echo 'launchd helper survived uninstall' >&2
  exit 1
fi
echo 'macOS helper service regression: PASS'
