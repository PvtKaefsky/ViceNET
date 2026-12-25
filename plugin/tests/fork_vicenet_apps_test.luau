do
  local function expect(id, got, want)
    if got ~= want then error(id .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end
  end
  local function hex(s)
    local out = {}
    for i = 1, #s do out[i] = string.format("%02X", string.byte(s, i)) end
    return table.concat(out, " ")
  end
  local function on(stub, impl)
    getmetatable(stub).__call = function(_, ...) return impl(...) end
  end
  local drawn = {}
  on(vise.ui.measure_text, function(s) return #s end)
  on(vise.ui.draw_text, function(x, y, s, r, g, b, a, f) table.insert(drawn, { x = x, s = s, r = r, g = g, b = b, f = f }) end)

  expect("LUAU-1", hex(rmCode("Привет, Ёж ё")), "C3 8F C3 B0 C3 A8 C3 A2 C3 A5 C3 B2 2C 20 C2 A8 C3 A6 20 C2 B8")

  expect("LUAU-2 Cyrillic", fit("Привет", 8), "Пр...")
  expect("LUAU-2 mixed", fit("Hi Ёжик", 9), "Hi Ё...")
  expect("LUAU-2 empty", fit("", -1), "...")
  expect("LUAU-2 continuation bytes", fit("\128\129\130", 2), "\128\129\130...")

  expect("LUAU-3 Cyrillic", tail("Привет", 7), "вет")
  expect("LUAU-3 mixed", tail("Ёж hi", 3), " hi")
  expect("LUAU-3 one letter", tail("Ж", 1), "Ж")
  expect("LUAU-3 continuation byte first", tail("\150ab", 1), "\150ab")

  local function layout(label, line, col, px)
    drawn = {}
    htext(500, 40, px or 20, hcol(col), 1, hsegsNl("\3" .. "5DE0C9FF" .. label .. "\4" .. line))
    return drawn
  end
  local cases = { { "Dustin:", " Hey there" }, { "Рэй Рейес (про себя):", " Привет" } }

  on(vise.ui.measure_text, function(s) return #s * 10 end)
  for _, c in ipairs(cases) do
    local d = layout(c[1], c[2], "FFFFFFFF")
    expect("SUBNAME-4 " .. c[1] .. " runs", #d, 2)
    expect("SUBNAME-4 " .. c[1] .. " name", d[1].s, c[1])
    expect("SUBNAME-4 " .. c[1] .. " line x", d[2].x, d[1].x + #c[1] * 10)
    expect("SUBNAME-4 " .. c[1] .. " centred", d[1].x, 500 - (#c[1] + #c[2]) * 5)
  end

  on(vise.ui.load_font, function(path) return path end)
  for _, c in ipairs(cases) do
    local d = layout(c[1], c[2], "FFFFFFFF", 30)
    expect("SUBNAME-4 " .. c[1] .. " font line x", d[2].x, d[1].x + #d[1].s * 10)
    expect("SUBNAME-4 " .. c[1] .. " font", d[1].f, d[2].f)
  end
  expect("SUBNAME-4 recoded font", layout(cases[2][1], cases[2][2], "FFFFFFFF", 30)[1].f, "vicenet_fonts/vicenet_ru.ttf")

  local light = layout("Dustin:", " Hey there", "FFFFFFFF")[1]
  expect("SUBNAME-5 light pass name colour", string.format("%02X%02X%02X", light.r * 255 + 0.5, light.g * 255 + 0.5, light.b * 255 + 0.5), "5DE0C9")
  local shadow = layout("Dustin:", " Hey there", "000000A8")
  for i, run in ipairs(shadow) do
    expect("SUBNAME-5 shadow pass run " .. i .. " colour", run.r + run.g + run.b, 0)
  end

  local tile, other = { tile = true }, { tile = false }
  SCREEN = {}
  phoneOpenNow = true
  expect("PLUG-1 no view", phoneOk(), true)
  view = tile
  expect("PLUG-1 the tile's view", phoneOk(), true)
  expect("PLUG-1 on_hud silent", hudOk(), false)

  phoneOpenNow = false
  expect("PLUG-2 phone put away", phoneOk(), false)
  phoneOpenNow, SCREEN = true, nil
  expect("PLUG-2 no phone screen", phoneOk(), false)
  SCREEN, view = {}, other
  expect("PLUG-2 a view that is not the tile's", phoneOk(), false)
  hudAt = NOW
  expect("PLUG-2 on_hud alive draws any view", phoneOk(), true)

  local rects, field
  on(vise.ui.draw_rect, function(x, y, w, h, r, g, b)
    table.insert(rects, { x = x, y = y, w = w, h = h, c = r .. "," .. g .. "," .. b, light = math.min(r, g, b) > 0.9 })
  end)
  local function thread(...)
    local items = { ... }
    for _, it in items do it.b, it.c = it.b or "", "" end
    table.insert(items, { k = "i", a = "", b = "Message" })
    drawn, rects = {}, {}
    drawThread(100, 50, 300, 400, items)
    field = rects[1].y
  end
  local function bubble(text)
    local out = nil
    for i, r in rects do
      local said, ink = {}, nil
      for _, d in drawn do
        if d.x >= r.x and d.x < r.x + r.w and d.y >= r.y and d.y < r.y + r.h then
          table.insert(said, d.s)
          ink = (ink or "") .. d.r .. "," .. d.g .. "," .. d.b .. ";"
        end
      end
      if not r.light and table.concat(said, " ") == text then
        local e = rects[i - 1]
        out = { x = r.x, y = r.y, w = r.w, h = r.h, c = r.c, right = r.x + r.w, lines = #said, ink = string.split(ink, ";")[1],
          border = e ~= nil and e.light and e.x < r.x and e.y < r.y and e.x + e.w > r.x + r.w and e.y + e.h > r.y + r.h }
      end
    end
    if out == nil then error("PHONE-41 no bubble holds the whole text: " .. text, 2) end
    return out
  end
  on(vise.ui.draw_text, function(x, y, s, r, g, b) table.insert(drawn, { x = x, y = y, s = s, r = r, g = g, b = b }) end)
  local wide = "Give me ten more minutes, I am almost there"
  for _, says in { { "Yes", "Later", wide }, { "Accept", "Deny", "Deny (Silent)" } } do
    thread({ k = "m<", a = "Where are you?", b = "10:40" }, { k = "m>", a = "I am on the way to the pier now", b = "10:41" },
      { k = "s", a = says[1] }, { k = "S", a = says[2] }, { k = "s", a = says[3] })
    local mine, theirs = bubble("I am on the way to the pier now"), bubble("Where are you?")
    expect("PHONE-41 the contact's side", theirs.x, 104)
    expect("PHONE-41 the contact's colour differs", theirs.c ~= mine.c, true)
    local below, times = mine.y + mine.h, 0
    for i, text in says do
      local b = bubble(text)
      expect("PHONE-41 colour of " .. text, b.c, mine.c)
      expect("PHONE-41 letters of " .. text, b.ink, mine.ink)
      expect("PHONE-41 right edge of " .. text, b.right, mine.right)
      expect("PHONE-41 width of " .. text, b.w <= math.floor(300 * 0.86), true)
      expect("PHONE-41 lines of " .. text, b.lines, if text == wide then 3 else 1)
      expect("PHONE-41 border around " .. text, b.border, i == 2)
      expect("PHONE-43 " .. text .. " below what stands before it", b.y >= below, true)
      below = b.y + b.h
    end
    expect("PHONE-43 above the message field", below <= field, true)
    for _, d in drawn do if string.find(d.s, ":", 1, true) then times += 1 end end
    expect("PHONE-43 times", times, 2)
  end
  local long, shown, two = {}, {}, "I will be there in ten minutes"
  for i = 1, 30 do long[i] = { k = if i % 2 == 0 then "m<" else "m>", a = "text " .. i } end
  for case = 1, 2 do
    thread(table.unpack(long))
    shown[case] = #drawn - 1
    for _, a in { two, two .. " 2", two .. " 3" } do table.insert(long, { k = if a == two then "S" else "s", a = a }) end
  end
  expect("PHONE-43 fewer messages", shown[2] - 6 < shown[1] and shown[2] > 6, true)
  local above = bubble("text 30")
  for _, a in { two, two .. " 2", two .. " 3" } do
    local b = bubble(a)
    expect("PHONE-43 two lines", b.lines, 2)
    expect("PHONE-43 nothing covered", above.y + above.h <= b.y, true)
    above = b
  end
  expect("PHONE-43 the field uncovered", above.y + above.h <= field, true)
end
