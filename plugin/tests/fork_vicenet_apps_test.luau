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
end
