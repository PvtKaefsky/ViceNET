#!/bin/bash
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
awk '$0 == "local okKit, UI = pcall(require, \"ui_kit\")" {
  print "local phoneTick; getmetatable(vise.on_tick).__call = function(_, f) phoneTick = f end"; n++
} { print } END { exit n != 1 }' "$here/../src/vicenet.cpp" > "$work/vicenet.cpp" ||
  { echo "PLUG-1 -> the first line of vicenet_apps.luau's body is not in vicenet.cpp once"; exit 1; }
cat > "$work/fork_vicenet_apps_test.luau" <<'LUAU'
do
  local function expect(what, got, want)
    if got ~= want then error("PLUG-1, PLUG-2 " .. what .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end
  end
  local page, drawn, tile
  local up = true
  getmetatable(vise.gameui.phone.is_open).__call = function() return up end
  GameUI = { phone = { app = function(opts) tile = opts; return 1 end } }
  SCREEN = { tick = function(_, v) drawn = v; return true end, close = function() end }
  readBlock = function(seqOff)
    local text = page
    if seqOff ~= 16 then return nil end
    page = nil
    return text
  end

  phoneTick(0.016)
  tile.on_open()
  expect("the phone is offered before the page comes", phoneOk(), true)
  page = "Messages\31\31\31\31\31\31\0311"
  phoneTick(0.016)
  expect("the tile's page is drawn", drawn ~= nil and drawn.title, "Messages")
  expect("on the phone's screen", onScreen, true)
  for _ = 1, 5 do phoneTick(1) end
  expect("the phone stays offered", phoneOk(), true)
  expect("on_hud never ran", hudFrames, 0)

  local function phonePage(text)
    page = text
    phoneTick(0.016)
    return phoneOk()
  end
  local notTile = "Messages\31\31\31\31\31\31\0310"
  phonePage("")
  expect("a page opened without the tile", phonePage(notTile), false)
  expect("its page closed for the panel", phonePage(""), false)
  tile.on_open()
  expect("the tile tapped after it", phonePage(""), true)
  phonePage(notTile)
  up = false
  expect("the phone put away", phonePage(""), false)
  up = true
  expect("the phone up again", phonePage(""), true)
end
LUAU
bash "$here/../../probe/luau_load.sh" "$work/vicenet.cpp" "$work"
