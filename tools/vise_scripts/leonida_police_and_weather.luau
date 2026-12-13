-- Leonida Police Overhaul & Dynamic Coastal Weather (VISE 1.0.2.1)
-- Consolidates:
--   1. Smarter Police & Bar-Brawl Grace (unarmed 1-star brawls cool down after 6s;
--      unarmed capped at 1 star; 1-3 star chases decay smoothly when staying quiet 40s;
--      4+ star rampages untouched)
--   2. Organic South Florida / Leonida Coastal Weather & Ocean Swell synced to time of day

local Helpers = require("vise_helpers")
local World = require("world_helpers")

World.register_unload_cleanup(false)

-- === Police Overhaul State ===
local elapsed = 0.0
local last_shot_at = -999.0
local brawl_1star_timer = 0.0
local quiet_chase_timer = 0.0
local last_wl = 0
local police_accum = 0.0

local toast_text = ""
local toast_until = 0.0

local function show_toast(msg: string, duration: number)
    toast_text = msg
    toast_until = elapsed + duration
    vise.log("leonida_police_and_weather: " .. msg)
end

local function is_ped_shooting(ped: string): boolean
    local ok, shooting = pcall(vise.native.call, "PED::IS_PED_SHOOTING", "h->b", ped)
    return ok and shooting == true
end

-- === Leonida Dynamic Coastal Weather State ===
type WeatherState = {
    key: string,
    beaufort: number,
    min_dur: number,
    max_dur: number,
    next_opts: { { key: string, weight: number } },
}

local STATES: { [string]: WeatherState } = {
    extrasunny = {
        key = "extrasunny", beaufort = 1, min_dur = 360, max_dur = 540,
        next_opts = { { key = "sunny", weight = 45 }, { key = "clear", weight = 30 }, { key = "clouds", weight = 25 } },
    },
    sunny = {
        key = "sunny", beaufort = 2, min_dur = 330, max_dur = 510,
        next_opts = { { key = "extrasunny", weight = 30 }, { key = "clouds", weight = 45 }, { key = "clear", weight = 25 } },
    },
    clear = {
        key = "clear", beaufort = 2, min_dur = 300, max_dur = 480,
        next_opts = { { key = "sunny", weight = 40 }, { key = "clouds", weight = 35 }, { key = "misty", weight = 25 } },
    },
    misty = {
        key = "misty", beaufort = 1, min_dur = 180, max_dur = 280,
        next_opts = { { key = "sunny", weight = 50 }, { key = "clear", weight = 30 }, { key = "clouds", weight = 20 } },
    },
    clouds = {
        key = "clouds", beaufort = 3, min_dur = 240, max_dur = 390,
        next_opts = { { key = "sunny", weight = 40 }, { key = "overcast", weight = 40 }, { key = "drizzle", weight = 20 } },
    },
    overcast = {
        key = "overcast", beaufort = 4, min_dur = 180, max_dur = 300,
        next_opts = { { key = "drizzle", weight = 35 }, { key = "rain", weight = 30 }, { key = "clouds", weight = 25 }, { key = "thunder", weight = 10 } },
    },
    drizzle = {
        key = "drizzle", beaufort = 4, min_dur = 150, max_dur = 240,
        next_opts = { { key = "clouds", weight = 45 }, { key = "rain", weight = 30 }, { key = "sunny", weight = 25 } },
    },
    rain = {
        key = "rain", beaufort = 5, min_dur = 150, max_dur = 260,
        next_opts = { { key = "drizzle", weight = 40 }, { key = "thunder", weight = 25 }, { key = "clouds", weight = 35 } },
    },
    thunder = {
        key = "thunder", beaufort = 7, min_dur = 120, max_dur = 210,
        next_opts = { { key = "rain", weight = 55 }, { key = "overcast", weight = 30 }, { key = "drizzle", weight = 15 } },
    },
}

local rng_state = 2463534242
local function next_rand(): number
    rng_state = (rng_state * 1664525 + 1013904223) % 4294967296
    return rng_state / 4294967296.0
end

local function rand_range(lo: number, hi: number): number
    return lo + next_rand() * (hi - lo)
end

local current_key = "sunny"
local next_transition_at = 90.0
local next_lightning_at = 0.0
local weather_accum = 0.0
local seeded_from_clock = false

local function pick_next_weather(cur_key: string, hour: number): string
    local st = STATES[cur_key] or STATES.sunny
    local total = 0
    local adjusted: { { key: string, w: number } } = {}
    for _, opt in ipairs(st.next_opts) do
        local w = opt.weight
        if opt.key == "misty" then
            w *= if (hour >= 5 and hour <= 8) then 2.5 else 0.2
        end
        if (opt.key == "rain" or opt.key == "thunder") and hour >= 14 and hour <= 19 then
            w *= 1.8
        end
        if (opt.key == "clear" or opt.key == "clouds") and (hour >= 22 or hour <= 4) then
            w *= 1.5
        end
        total += w
        table.insert(adjusted, { key = opt.key, w = w })
    end
    local roll = next_rand() * total
    local acc = 0.0
    for _, item in ipairs(adjusted) do
        acc += item.w
        if roll <= acc then
            return item.key
        end
    end
    return "sunny"
end

vise.on_tick(function(dt: number)
    local safe_dt = Helpers.safe_dt(dt, 0.1)
    elapsed += safe_dt

    if not vise.native.available() then
        return
    end

    -- 1. Police & Bar-Brawl Logic
    local ped = Helpers.player_ped()
    if ped ~= nil then
        if is_ped_shooting(ped) then
            last_shot_at = elapsed
            brawl_1star_timer = 0.0
            quiet_chase_timer = 0.0
        end

        police_accum += safe_dt
        if police_accum >= 0.25 then
            local step = police_accum
            police_accum = 0.0
            local ok_wl, wl = Helpers.get_wanted_level(ped)
            if ok_wl and type(wl) == "number" then
                if wl <= 0 then
                    brawl_1star_timer = 0.0
                    quiet_chase_timer = 0.0
                    last_wl = 0
                else
                    local since_shot = elapsed - last_shot_at
                    if wl == 1 and since_shot > 15.0 then
                        brawl_1star_timer += step
                        if brawl_1star_timer >= 6.0 then
                            Helpers.clear_wanted_level(ped)
                            brawl_1star_timer = 0.0
                            quiet_chase_timer = 0.0
                            last_wl = 0
                            show_toast("BRAWL HEAT COOLED", 2.5)
                        end
                    elseif wl == 2 and since_shot > 20.0 then
                        Helpers.set_wanted_level(ped, 1)
                        last_wl = 1
                        quiet_chase_timer = 0.0
                        show_toast("UNARMED HEAT CAPPED", 2.0)
                    elseif wl >= 1 and wl <= 3 and since_shot >= 40.0 then
                        if wl ~= last_wl then
                            quiet_chase_timer = 0.0
                        end
                        quiet_chase_timer += step
                        if quiet_chase_timer >= 40.0 then
                            if wl == 1 then
                                Helpers.clear_wanted_level(ped)
                                last_wl = 0
                                show_toast("ESCAPED POLICE", 2.5)
                            else
                                Helpers.set_wanted_level(ped, wl - 1)
                                last_wl = wl - 1
                                show_toast("HEAT DROPPING", 2.0)
                            end
                            quiet_chase_timer = 0.0
                        end
                    else
                        brawl_1star_timer = 0.0
                        quiet_chase_timer = 0.0
                    end
                    last_wl = wl
                end
            end
        end
    end

    -- 2. Dynamic Leonida Coastal Weather (1 Hz)
    weather_accum += safe_dt
    if weather_accum >= 1.0 then
        weather_accum = 0.0
        local ok_clk, hour, minute, second = World.get_clock()
        if not seeded_from_clock and ok_clk then
            rng_state = (rng_state + hour * 3607 + minute * 61 + second * 13) % 4294967296
            seeded_from_clock = true
        end

        if current_key == "thunder" and next_lightning_at > 0.0 and elapsed >= next_lightning_at then
            World.trigger_lightning()
            next_lightning_at = elapsed + rand_range(18.0, 42.0)
        end

        if elapsed >= next_transition_at then
            local next_key = pick_next_weather(current_key, if ok_clk then hour else 13)
            local st = STATES[next_key] or STATES.sunny
            local ok_w = World.transition_weather(st.key, 45.0, false)
            World.set_ocean_beaufort(st.beaufort, true)
            if ok_w then
                current_key = st.key
                local dur = rand_range(st.min_dur, st.max_dur)
                next_transition_at = elapsed + dur
                next_lightning_at = if st.key == "thunder" then elapsed + rand_range(20.0, 40.0) else 0.0
                vise.log(string.format(
                    "leonida_coastal_weather: transitioning -> %s (Beaufort %d, next shift in %ds)",
                    st.key, st.beaufort, math.floor(dur)
                ))
            else
                next_transition_at = elapsed + 60.0
            end
        end
    end
end)

vise.ui.on_hud(function()
    if elapsed >= toast_until or #toast_text == 0 then
        return
    end
    local sw, _sh = vise.ui.viewport_size()
    if not sw or sw <= 0 then return end
    local w, h = 178, 24
    local x = math.floor((sw - w) * 0.5)
    vise.ui.draw_rect(x, 52, w, h, 14, 18, 28, 195, 7)
    vise.ui.draw_text(x + 16, 57, toast_text, 150, 215, 255, 240)
end)

vise.log("leonida_police_and_weather: loaded (Brawl Grace + Fair Chase Decay + Organic Coastal Weather)")
