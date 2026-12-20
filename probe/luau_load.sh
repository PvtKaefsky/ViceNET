#!/bin/bash
set -uo pipefail
plugin=$1
tests=${2:-}
luau=${LUAU_DIR:-/opt/luau}
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
python3 "$here/luau_scripts.py" "$plugin" "$work" || exit 1
${CXX:-clang++} -std=c++17 -O1 -w -I"$luau/include" -o "$work/luau_load" "$here/luau_load.cpp" \
  -Wl,--start-group "$luau"/lib/*.a -Wl,--end-group || exit 1
status=0
for name in vicenet_ui vicenet_apps; do
  timeout 120 "$work/luau_load" "$name.luau" "$work/$name.luau" || status=1
  test="$tests/fork_${name}_test.luau"
  if [ -n "$tests" ] && [ -f "$test" ]; then
    timeout 120 "$work/luau_load" "$name.luau" "$work/$name.luau" "$test" || status=1
  fi
done
exit "$status"
