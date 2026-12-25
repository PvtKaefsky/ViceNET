#!/bin/bash
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
scripts="$here/../scripts"
luau=${LUAU_DIR:-/opt/luau}
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

python3 - "$scripts" <<'PY' || exit 1
import pathlib, re, struct, sys, zlib
folder = pathlib.Path(sys.argv[1])
data = (folder / "vicenet_fork_letters.png").read_bytes()
width, height = struct.unpack(">2I", data[16:24])
at, body = 8, b""
while at < len(data):
    size, kind = struct.unpack(">I4s", data[at:at + 8])
    if kind == b"IDAT":
        body += data[at + 8:at + 8 + size]
    at += size + 12
raw, stride = zlib.decompress(body), width * 4 + 1
alpha = [raw[y * stride + 4:(y + 1) * stride:4] for y in range(height)]
faces = re.split(r"\n    bold = ", (folder / "vicenet_fork_letters.luau").read_text("utf-8"))
if len(faces) != 2:
    sys.exit("PLUG-18 the table has no bold face")
wanted = {chr(c) for c in range(0x410, 0x450)} | set("Ёё«»„№−●")
taken = set()
for face, text in zip(("plain", "bold"), faces):
    rows = {m[1]: [int(n) for n in m[2].split(",")] for m in re.finditer(r'\["(.)"\] = \{ (\d+, \d+, \d+, \d+)', text)}
    if set(rows) != wanted:
        sys.exit(f"PLUG-18 {face}: the table differs from the letters it needs by {set(rows) ^ wanted}")
    for letter, (x, y, w, h) in rows.items():
        inked = [(c, r) for r in range(y, y + h) for c in range(x, x + w) if alpha[r][c]]
        columns, lines = {c - x for c, _ in inked}, {r - y for _, r in inked}
        if not inked or min(columns) > 2 or max(columns) < w - 3 or min(lines) > 2 or max(lines) < h - 3:
            sys.exit(f"PLUG-18 {face} {letter}: its ink does not fill its rectangle")
        edge = alpha[y][x:x + w] + alpha[y + h - 1][x:x + w] + bytes(alpha[r][c] for r in range(y, y + h) for c in (x, x + w - 1))
        if any(edge):
            sys.exit(f"PLUG-18 {face} {letter}: ink outside its rectangle")
        cells = {(c, r) for r in range(y, y + h) for c in range(x, x + w)}
        if cells & taken:
            sys.exit(f"PLUG-18 {face} {letter}: shares pixels with another letter")
        taken |= cells
print("phone-letters -> picture: pass")
PY

{
  echo 'local SOURCE = {}'
  for name in vicenet_fork_letters vicenet_fork_text vicenet_phone_screen; do
    echo "SOURCE.$name = function(vise, require)"
    [ -f "$scripts/$name.luau" ] && cat "$scripts/$name.luau"
    echo 'end'
  done
} > "$work/phone_letters.luau"
cat > "$work/fork_phone_letters_test.luau" <<'LUAU'
local Letters = SOURCE.vicenet_fork_letters()
local function check(what, got, want)
  if got ~= want then error(what .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end
end
local function near(what, got, want)
  if math.abs(got - want) > 0.01 then error(what .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end
end

local LATIN_ADVANCE, CAP = { plain = 0.5, bold = 0.6 }, { plain = 0.7, bold = 0.8 }
local function weight(face) return if face == "bold" then "bold" else "plain" end
local pieces, rounds, count, logged, allowed, held, asked
local function kit()
  local Kit = { state = { skipped = false, frame = -1 } }
  function Kit.set_screen() end
  function Kit.end_frame() end
  function Kit.backend() return "game" end
  function Kit.begin_frame() count = 0 end
  function Kit.rect() count += 1 end
  function Kit.round_rect(x, y, w, h, _, c)
    count += 7
    rounds[string.format("%.2f|%.2f", x, y)] = { x = x, y = y, w = w, h = h, right = x + w, c = table.concat(c, ",") }
  end
  function Kit.shape() count += 1 end
  function Kit.cap_height(size, face) return size * CAP[weight(face)] end
  function Kit.measure(s, size, face)
    local _, n = string.gsub(s, "[^\128-\191]", "")
    return n * size * LATIN_ADVANCE[weight(face)]
  end
  function Kit.text(s, x, y, o)
    local w = Kit.measure(s, o.size, o.face)
    if o.align == "center" then x -= w / 2 elseif o.align == "right" then x -= w end
    check("capline", o.capline, true)
    table.insert(pieces, { s = s, x = x, y = y, stop = x + w, color = o.color })
    count += #string.gsub(string.gsub(s, "[\128-\191]", ""), " ", "")
  end
  function Kit.picture(file, name)
    check("the picture's file", file, "lib/vicenet_fork_letters.png")
    return if allowed then { key = "0x1", name = name } else nil
  end
  function Kit.native_call(name) return if name == "GRAPHICS::_IS_TEXTURE_IN_DICT" then held else nil end
  function Kit.image(p, x, y, w, h, color, uv)
    check("the picture drawn from", p.key, "0x1")
    count += 1
    for _, face in { "plain", "bold" } do
      for letter, g in Letters[face].glyphs do
        if math.abs(uv[1] * Letters.width - g[1]) < 0.01 and math.abs(uv[2] * Letters.height - g[2]) < 0.01 then
          near(letter .. " right edge", uv[3] * Letters.width, g[1] + g[3])
          near(letter .. " bottom edge", uv[4] * Letters.height, g[2] + g[4])
          local scale = w / g[3]
          near(letter .. " height", h, g[4] * scale)
          x -= g[5] * scale
          table.insert(pieces, { s = letter, x = x, y = y - g[6] * scale, stop = x + g[7] * scale, face = face,
            cap = Letters[face].cap * scale, color = color })
          return
        end
      end
    end
    error("a rectangle of no letter")
  end
  return Kit
end

local function native(name)
  if name == "PLAYER::PLAYER_PED_ID" then return "ped" end
  if name == "ENTITY::_GET_ENTITY_ATTACHED_TO_PED_RIGHT_HAND" then return "phone" end
  if name == "MOBILE::_GET_MOBILE_PHONE_MODEL_FOR_PED" or name == "ENTITY::GET_ENTITY_MODEL" then return 7 end
  if name == "0x1C97BB4B57671734" then return 5 end
  if name == "ENTITY::DOES_ENTITY_EXIST" then return true end
  return nil
end
local vise = {
  joaat = function() return 1 end,
  log = function(s) table.insert(logged, s) end,
  ui = { viewport_size = function() return 1920, 1080 end },
  native = { handle_valid = function() return true end, call = native },
  gameui = { picture_load = function() asked += 1; return false, "invalid_arg" end },
}

local function screen(pictureLoads, inDictionary)
  local ready = { ui_kit_draw = kit() }
  local function require(name)
    if ready[name] == nil then ready[name] = SOURCE[name](vise, require) end
    return ready[name]
  end
  pieces, logged, allowed, held, asked = {}, {}, pictureLoads, inDictionary, 0
  local module = require("vicenet_phone_screen")
  return module.new(function(s) vise.log("ViceNet phone: " .. s) end), module
end
local peak = 0
local function show(self, v)
  pieces, rounds = {}, {}
  for _ = 1, 12 do
    check("the page is drawn on the phone", self.tick(0.001, v), true)
    if count > 335 then error("PLUG-18 " .. count .. " pieces in one frame, more than 335") end
    peak = math.max(peak, count)
  end
end
local function lineWith(first, y)
  local seen, row = {}, {}
  for _, p in pieces do
    local key = string.format("%.2f|%.2f|%s", p.x, p.y, p.s)
    if math.abs(p.y - y) < 0.01 and not seen[key] then
      seen[key] = true
      table.insert(row, p)
    end
  end
  table.sort(row, function(a, b) return a.x < b.x end)
  local text, stop, from = "", nil, nil
  for _, p in row do
    if stop == nil and math.abs(p.x - first) < 0.01 then stop, from = p.x, p.x end
    if stop ~= nil and math.abs(p.x - stop) < 0.01 then text ..= p.s; stop = p.stop end
  end
  return text, from, stop
end
local function start(text, letter)
  for _, p in pieces do
    if p.s == letter then
      local got, from, stop = lineWith(p.x, p.y)
      if got == text then return p, from, stop end
    end
  end
  local all = {}
  for _, p in pieces do table.insert(all, p.s) end
  error("PLUG-18 the line is not drawn in its order: " .. text .. " in " .. table.concat(all, "|"), 2)
end
local function page(t)
  local v = { title = "", sub = "", hint = "", status = "", clock = "", role = "", mgr = false, tile = true, items = {}, thread = false }
  for k, x in t do v[k] = x end
  for _, it in v.items do
    for _, k in { "a", "b", "c", "role" } do it[k] = it[k] or "" end
  end
  return v
end

do
  local self = screen(true, true)
  local long = string.rep("Щётка ", 26)
  local v = page({ title = "Герман", sub = "в сети „−●", role = "друг", clock = "14:05", hint = "Назад", thread = true, items = {
    { k = "n", a = "сегодня" },
    { k = "m<", a = "Привет, Lucia! №5 «да»", b = "вчера" },
    { k = "m>", a = long },
    { k = "i", a = "", b = "Сообщение" },
  } })
  show(self, v)
  for _, p in pieces do
    if p.face == nil and string.find(p.s, "[\128-\255]") then error("PLUG-18 ui_kit_draw.text got: " .. p.s) end
  end
  start("в сети „−●", "в")
  local letter = start("Привет, Lucia! №5 «да»", "П")
  near("PLUG-18 capitals as tall as the Latin ones", letter.cap, 25 * 0.7)
  check("PLUG-18 the plain face", letter.face, "plain")
  local title = start("Герман", "Г")
  check("PLUG-18 the bold face", title.face, "bold")
  near("PLUG-18 bold capitals", title.cap, 36 * 0.8)
  local _, _, stop = start("друг", "д")
  near("PLUG-18 right alignment", stop, 618 - 26)
  local _, from, to = start("сегодня", "с")
  near("PLUG-18 centring", (from + to) / 2, 618 / 2)
  local words = 0
  for _, p in pieces do
    if p.s == "Щ" then
      local text, at, stop2 = lineWith(p.x, p.y)
      if string.find(text, "Щётка Щ", 1, true) == 1 then
        words += 1
        if stop2 - at > 440 then error("PLUG-18 a line wider than its bubble: " .. text) end
      end
    end
  end
  if words == 0 then error("PLUG-18 the long message is not drawn") end
  show(self, page({ title = "Контакты", items = { { k = "c", a = "«Щука» Иван" }, { k = "c", a = "Ївга 7" }, { k = "c", a = "lucia" } } }))
  for _, initial in { "Щ", "L" } do
    local p, from, to = start(initial, initial)
    near("PLUG-18 the initial in the circle", (from + to) / 2, 26 + 37)
  end
  check("PLUG-18 nothing logged about letters", string.find(table.concat(logged, "\n"), "no Cyrillic"), nil)
end

do
  local self = screen(true, true)
  local items = {}
  for i = 1, 12 do
    table.insert(items, { k = if i % 2 == 0 then "m>" else "m<", a = string.rep("Съешь же ещё этих булок ", 7), b = "вчера" })
  end
  table.insert(items, { k = "i", a = string.rep("ъ", 400), b = "Сообщение" })
  peak = 0
  show(self, page({ title = "Александра Константинопольская", sub = "в сети", role = "начальник", clock = "14:05", hint = string.rep("Щ", 90), thread = true, items = items }))
  if peak < 200 then error("PLUG-18 the full page is not full: " .. peak) end
end

for dot, loads in { ["●"] = true, ["-"] = false } do
  local self = screen(loads, true)
  local items = { { k = "s", a = "Yes" }, { k = "S", a = "Later" }, { k = "s", a = "No" }, { k = "i", a = "Later" } }
  show(self, page({ title = "Lucia", thread = true, items = items }))
  start(dot .. " Later", if loads then dot else "- Later")
  start("Yes", "Yes")
  start("No", "No")
  start("Later", "Later")
  local marks = {}
  for _, p in pieces do
    if string.find(p.s, dot, 1, true) then marks[p.y] = true end
  end
  local rows = 0
  for _ in marks do rows += 1 end
  check("PLUG-28 rows with the mark", rows, 1)
  check("PLUG-28 the picked suggestion's own text", items[2].a, "Later")
end

local function bubble(text)
  local letter = string.match(text, "^[\194-\244][\128-\191]*") or string.gsub(text, "● ", "")
  local first = start(text, letter)
  for _, r in rounds do
    if first.x > r.x and first.x < r.right and first.y > r.y and first.y < r.y + r.h then return r, table.concat(first.color, ",") end
  end
  error("PHONE-40 no bubble around " .. text, 2)
end
for _, says in { { "Yes", "Later", "Give me ten more minutes, I am|almost there" }, { "Accept", "Deny", "Deny (Silent)" } } do
  local self = screen(true, true)
  show(self, page({ title = "Lucia", thread = true, items = { { k = "m>", a = "On my way", b = "10:41" }, { k = "m<", a = "Hurry up", b = "10:42" },
    { k = "s", a = says[1] }, { k = "S", a = says[2] }, { k = "s", a = string.gsub(says[3], "|", " ") }, { k = "i", b = "Message" } } }))
  local mine, ink = bubble("On my way")
  local theirs = bubble("Hurry up")
  near("PHONE-40 the contact's side", theirs.x, 26)
  check("PHONE-40 the contact's colour differs", theirs.c ~= mine.c, true)
  local below = theirs.y + theirs.h
  for i, text in says do
    for n, line in string.split(text, "|") do
      local b, letters = bubble(if i == 2 then "● " .. line else line)
      check("PHONE-40 colour of " .. line, b.c, mine.c)
      check("PHONE-40 letters of " .. line, letters, ink)
      near("PHONE-40 right edge of " .. line, b.right, mine.right)
      if n == 1 and b.y < below then error("PHONE-43 " .. line .. " stands on what is above it") end
      below = b.y + b.h
    end
  end
  if below > bubble("Message").y then error("PHONE-43 the message field is covered") end
  local times, marks, seen = {}, {}, 0
  for _, p in pieces do
    if string.find(p.s, ":", 1, true) then times[p.s] = true end
    if p.s == "●" then marks[p.y] = true end
  end
  check("PHONE-40 one mark", next(marks, (next(marks))), nil)
  for _ in times do seen += 1 end
  check("PHONE-43 times", seen, 2)
end
do
  local items, shown = {}, {}
  for i = 1, 30 do table.insert(items, { k = if i % 2 == 0 then "m<" else "m>", a = "text " .. i }) end
  local two = "Give me ten more minutes, I am almost there "
  for case = 1, 2 do
    local self = screen(true, true)
    show(self, page({ title = "Lucia", thread = true, items = items }))
    local list = {}
    for _, r in rounds do table.insert(list, r) end
    table.sort(list, function(a, b) return a.y < b.y end)
    for i = 2, #list do
      if list[i - 1].y + list[i - 1].h > list[i].y then error("PHONE-43 a bubble covers another") end
    end
    shown[case] = #list
    for i = 1, 3 do table.insert(items, { k = if i == 1 then "S" else "s", a = two .. i }) end
  end
  bubble("● Give me ten more minutes, I am")
  for i = 1, 3 do bubble("almost there " .. i) end
  if shown[2] - 3 >= shown[1] then error("PHONE-43 as many messages with suggestions as without") end
end

for reason, state in { invalid_arg = { false, false }, ["its texture is not in the dictionary"] = { true, false } } do
  local self, module = screen(state[1], state[2])
  local every = {}
  for letter in Letters.plain.glyphs do table.insert(every, letter) end
  for _, text in { "Привет, Щука! №5 «да»", table.concat(every, " ") } do
    show(self, page({ title = "Герман", thread = true, items = { { k = "n", a = text } } }))
    for _, p in pieces do
      if p.face ~= nil or string.find(p.s, "[\128-\255]") then error("PLUG-19 not Latin: " .. p.s) end
    end
  end
  show(self, page({ title = "Щукин", thread = true, items = { { k = "n", a = "Привет, Щука! №5 «да»" } } }))
  start("Shchukin", "Shchukin")
  start('Privet, Shchuka! No.5 "da"', 'Privet, Shchuka! No.5 "da"')
  show(self, page({ title = "Щукин", thread = true, items = { { k = "m>", a = string.rep("Щётка ", 30) }, { k = "i", a = "" } } }))
  for _, p in pieces do
    if p.stop - p.x > 440 then error("PLUG-19 a line wider than its bubble: " .. p.s) end
  end
  if asked > 1 then error("PLUG-19 the refused picture is asked for again: " .. asked .. " times") end
  local lines = {}
  for _, s in logged do
    if string.find(s, "no Cyrillic", 1, true) then table.insert(lines, s) end
  end
  check("PLUG-19 the log line", table.concat(lines, "\n"), "ViceNet phone: no Cyrillic letters: " .. reason)
end

local CHARACTER = "[%z\1-\127\194-\244][\128-\191]*"
local failed = {}
local function attempt(what, run)
  local ok, why = pcall(run)
  if not ok then table.insert(failed, what .. ": " .. tostring(why)) end
  return ok
end
local function counted(v)
  local self = screen(true, true)
  for _ = 1, 12 do
    check("the page is drawn on the phone", count_steps(self.tick, 0.001, v), true)
    if count > 335 then error(count .. " pieces in one frame, more than 335") end
  end
end

local rows = {
  { what = "the title", text = "Александра Константинопольская", x = 26, y = 38 + 36 * 0.21, stop = 592 - 5 * 22 * 0.5,
    page = function(text) return page({ title = text, clock = "14:05", items = {} }) end },
  { what = "the name", text = "Александра Константинопольская", x = 116, y = 116 + 33 + 29 * 0.21, stop = 554,
    page = function(text) return page({ title = "Чаты", items = { { k = "c", a = text, b = "Да", c = "3", role = "Mechanic" } } }) end },
  { what = "the last text", text = "Встретимся у старой лодочной станции возле моста", x = 116, y = 116 + 72 + 24 * 0.21, stop = 554,
    page = function(text) return page({ title = "Чаты", items = { { k = "c", a = "Анна", b = text, c = "3" } } }) end },
}
for _, row in rows do
  local whole = {}
  for ch in string.gmatch(row.text, CHARACTER) do table.insert(whole, ch) end
  for _, accent in { "ã", "é", "ç", "Á", "ñ", "ü" } do
    for at = 1, #whole do
      local text = table.concat(whole, "", 1, at - 1) .. accent .. table.concat(whole, "", at + 1)
      local ok = attempt("PLUG-31 " .. row.what .. ' "' .. text .. '"', function()
        counted(row.page(text))
        local shown, _, stop = lineWith(row.x, row.y)
        check("the end of the row", string.sub(shown, -3), "...")
        if stop > row.stop then error(shown .. " ends at " .. stop .. ", past " .. row.stop) end
        if stop < (row.x + row.stop) / 2 then error(shown .. " ends at " .. stop .. ", before the middle of its row") end
      end)
      if not ok then break end
    end
  end
end

local function said(n)
  local text = string.rep("Завтра утром я жду тебя у старого причала возле моста и покажу новую лодку ", 4)
  local out = {}
  for ch in string.gmatch(text, CHARACTER) do
    if #out < n then table.insert(out, ch) end
  end
  return table.concat(out)
end
local function contacts(...)
  local items = {}
  for i, n in { ... } do
    table.insert(items, { k = if i == 1 then "C" else "c", c = "2", b = said(n),
      a = ({ "Анна Белова", "Борис Щукин", "Вера Жукова", "Глеб Орлов", "Дарья Котова", "Егор Фомин" })[i] })
  end
  return items
end
attempt("PLUG-32 three contacts", function()
  local items = contacts(125, 271, 122)
  table.insert(items, { k = "c", a = "+ Новая группа", b = "Групповой чат - выбери 2+ контакта" })
  table.insert(items, { k = "c", a = "+ Контакт по номеру", b = "Контакты - введи номер" })
  table.insert(items, { k = "c", a = "Архив чатов (2)", b = "Архив - люди, которые умерли" })
  counted(page({ title = "Сообщения", clock = "14:05", items = items }))
end)
attempt("PLUG-32 six contacts", function()
  counted(page({ title = "Сообщения", clock = "14:05", items = contacts(271, 271, 271, 271, 271, 271) }))
end)
if #failed > 0 then error(table.concat(failed, "\n"), 0) end
LUAU
${CXX:-clang++} -std=c++17 -O1 -w -I"$luau/include" -o "$work/luau_load" "$here/../../probe/luau_load.cpp" \
  -Wl,--start-group "$luau"/lib/*.a -Wl,--end-group || exit 1
timeout 120 "$work/luau_load" phone_letters.luau "$work/phone_letters.luau" "$work/fork_phone_letters_test.luau"
