#!/bin/bash
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
plugin="$here/../src/vicenet.cpp"
load="$here/../../probe/luau_load.sh"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
failed=0

check() {
  local id=$1 want_exit=$2 want=$3 file=$4 out code
  out=$(bash "$load" "$file" 2>&1)
  code=$?
  if [ "$code" -ne "$want_exit" ] || ! grep -q -E -- "$want" <<<"$out"; then
    echo "$id -> exit $code, want $want_exit and the line: $want"
    printf '%s\n' "$out"
    failed=1
  else
    echo "$id -> pass"
  fi
}

edit() {
  local name=$1 from=$2 to=$3
  awk -v from="$from" -v to="$to" '$0 == from { $0 = to; n++ } { print } END { exit n != 1 }' "$plugin" > "$work/$name.cpp" ||
    { echo "$name -> the line to replace is not in vicenet.cpp once: $from"; failed=1; }
}

edit utf8_char 'for cp = 0x410, 0x44F do RMAP[string.char(0xC0 + cp // 64, 0x80 + cp % 64)] = string.char(0xC3, 0x80 + cp - 0x410) end' \
  'for cp = 0x410, 0x44F do RMAP[utf8.char(cp)] = utf8.char(0xC0 + cp - 0x410) end'
check LUAU-4 1 "vicenet_apps\.luau:[0-9]+: attempt to index nil with 'char'" "$work/utf8_char.cpp"

edit utf8_offset '    local i = #s' '    local i = utf8.offset(s, -1)'
check LUAU-5 1 'vicenet_apps\.luau:[0-9]+: uses the global utf8, which VISE does not provide' "$work/utf8_offset.cpp"

edit utf8_local 'local function isCont(s, i)' 'local function isCont(s, i) local t = { utf8 = 1 }; local utf8 = t.utf8'
check LUAU-5_local 0 'luau-load -> vicenet_apps.luau: pass' "$work/utf8_local.cpp"

check LUAU-6 0 'luau-load -> vicenet_ui.luau: pass' "$plugin"
check LUAU-6 0 'luau-load -> vicenet_apps.luau: pass' "$plugin"

exit "$failed"
