#!/bin/bash
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
plugin="$here/../src/vicenet.cpp"
companion=$(cd "$here/../../companion" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

cat > "$work/frame_test.go" <<'GO'
package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func Test_PAUSE_6_Frame(t *testing.T) {
	withLanguage(t, "ru", nil)
	openMenu(pgSettings)
	defer closeMenu()
	var b strings.Builder
	b.WriteString("local FRAME = \"")
	for _, c := range []byte(render()) {
		fmt.Fprintf(&b, "\\%03d", c)
	}
	b.WriteString("\"\n")
	if err := os.WriteFile(os.Getenv("FRAME_OUT"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
GO
printf '{"Replace":{"%s/zz_frame_test.go":"%s/frame_test.go"}}' "$companion" "$work" > "$work/overlay.json"
(cd "$companion" && FRAME_OUT="$work/frame.luau" go test -count=1 -overlay "$work/overlay.json" -run '^Test_PAUSE_6_Frame$' .) ||
  { echo "PAUSE-6 -> the companion made no frame"; exit 1; }

cat "$work/frame.luau" - > "$work/fork_vicenet_apps_test.luau" <<'LUAU'
local list = count_steps(hparse, FRAME)
local russian = 0
for _, c in ipairs(list) do if c.k == "T" and string.find(c.t, "[\208\209]") then russian += 1 end end
if russian < 50 then error("PAUSE-6 the frame has " .. russian .. " Russian texts") end
local got = hclean("Ёж\u{2026} \u{2018}я\u{2019} \u{201C}ю\u{201D} \u{2013} \u{2014} \u{2192} \u{2190} \u{2022} Привет")
local want = "Ёж... 'я' \"ю\" - - -> <- \u{00B7} Привет"
if got ~= want then error("PAUSE-6 got " .. got .. ", want " .. want) end
if hclean("Привет, Ёж ё ã") ~= "Привет, Ёж ё ã" then error("PAUSE-6 Russian letters changed") end
LUAU
awk -v from='  if not string.find(s, "\\226", 1, true) then return s end' -v to='  if not string.find(s, "[\\128-\\255]") then return s end' \
  '$0 == from { $0 = to; n++ } { print } END { exit n != 1 }' "$plugin" > "$work/upstream.cpp" ||
  { echo "PAUSE-6 -> the early return of hclean is not in vicenet.cpp once"; exit 1; }

check() {
  local name=$1 want_exit=$2 want=$3 file=$4 code
  bash "$here/../../probe/luau_load.sh" "$file" "$work" > "$work/$name.txt" 2>&1
  code=$?
  if [ "$code" -eq "$want_exit" ] && grep -q -F -- "$want" "$work/$name.txt"; then
    echo "PAUSE-6 $name -> pass"
  else
    echo "PAUSE-6 $name -> fail: exit $code, want $want_exit and the line: $want"
    cat "$work/$name.txt"
    touch "$work/failed"
  fi
}
check settings-page 0 'luau-load -> vicenet_apps.luau with fork_vicenet_apps_test.luau: pass' "$plugin" &
check upstream-line 1 'a callback ran past 120000 steps' "$work/upstream.cpp" &
wait
[ ! -e "$work/failed" ]
