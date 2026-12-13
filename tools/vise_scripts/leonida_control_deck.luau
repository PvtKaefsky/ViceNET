-- Leonida Control Deck (VISE 1.0.2.1)
-- Native GTA VI controller menu inside VISE (RB + D-Pad Left or F4 -> Extensions & Custom Menus -> Leonida Control Deck).
-- Provides 1-click controller access to Vehicle tools (Repair, Flip, Nitrous, Fuel, Locks, Lights, Summon),
-- World/Weather/Time/Slow-Mo/Lively Crowds, Police Clear, Player perks, Waypoint Teleport, and 4 persistent Hangout Bookmarks.

local Helpers = require("vise_helpers")
local Vehicle = require("vehicle_helpers")
local World = require("world_helpers")
local MenuBridge = require("menu_bridge")

World.register_unload_cleanup(false)

local elapsed = 0.0
local last_poll = 0.0
local started = false
local last_cmd: string? = nil

-- Persistent state
local state = {
    slowmo = false,
    lively_city = false,
    inf_stamina = false,
    no_ragdoll = false,
    doors_locked = false,
    all_lights = false,
}

-- Track last driven vehicle for Summon / remote control
local last_veh: string? = nil

-- Toast banner (render-thread read-only; never call natives in on_hud)
local toast_text = ""
local toast_until = 0.0

local function toast(msg: string, dur: number?)
    toast_text = msg
    toast_until = elapsed + (dur or 2.4)
    vise.log("leonida_control_deck: " .. msg)
end

-- Persistent Hangout Bookmarks via vise.storage ("hangout_1" .. "hangout_4")
local function save_hangout(slot: number)
    local ped = Helpers.player_ped()
    if ped == nil then
        toast("No active player")
        return
    end
    local ok, x, y, z = Helpers.entity_coords(ped, true)
    if not ok then
        toast("Could not read position")
        return
    end
    local payload = string.format("%.2f,%.2f,%.2f", x, y, z)
    if type(vise.storage) == "table" and type(vise.storage.set) == "function" then
        pcall(vise.storage.set, "lcd_hangout_" .. tostring(slot), payload)
    end
    toast(string.format("SAVED HANGOUT %d (%.0f, %.0f)", slot, x, y))
end

local function goto_hangout(slot: number)
    if type(vise.storage) ~= "table" or type(vise.storage.get) ~= "function" then
        toast("Storage unavailable")
        return
    end
    local ok_g, raw = pcall(vise.storage.get, "lcd_hangout_" .. tostring(slot))
    if not ok_g or type(raw) ~= "string" or #raw == 0 then
        toast("Hangout " .. tostring(slot) .. " is empty — save a spot first")
        return
    end
    local parts = string.split(raw, ",")
    local x, y, z = tonumber(parts[1]), tonumber(parts[2]), tonumber(parts[3])
    if x == nil or y == nil or z == nil then
        toast("Hangout " .. tostring(slot) .. " data invalid")
        return
    end
    local ped = Helpers.player_ped()
    if ped == nil then
        return
    end
    local veh = Vehicle.current_vehicle(ped)
    local target = if veh ~= nil and Vehicle.is_valid_vehicle(veh) then veh else ped
    Helpers.teleport_entity(target, x, y, z + 0.6)
    toast("TELEPORTED TO HANGOUT " .. tostring(slot))
end

local function active_or_last_veh(): string?
    local ped = Helpers.player_ped()
    if ped ~= nil then
        local v = Vehicle.current_vehicle(ped)
        if v ~= nil and Vehicle.is_valid_vehicle(v) then
            last_veh = v
            return v
        end
    end
    if last_veh ~= nil and Vehicle.is_valid_vehicle(last_veh) then
        return last_veh
    end
    return nil
end

local bridge = MenuBridge.new()
local page = bridge:add_menu(
    "leonida_control_deck",
    "Leonida Control Deck",
    "Vehicle tools, Nitrous, Weather/Time, Slow-Mo, Crowds, Waypoint & Hangout Bookmarks."
)

-- === Vehicle Actions ===
page:add_action("veh_repair", "Repair & Wash Vehicle", "Instantly fixes engine, body, dirt, and restarts engine.", function()
    local v = active_or_last_veh()
    if v == nil then toast("Get in a vehicle first"); return end
    Vehicle.repair(v, true, true)
    Helpers.set_petrol_level_fraction(v, 1.0)
    toast("VEHICLE REPAIRED & FUELED")
end)

page:add_action("veh_nitrous", "Install & Fill Nitrous (Any Car)", "Enables native GTA VI nitrous boost at 100% on your current vehicle.", function()
    local v = active_or_last_veh()
    if v == nil then toast("Get in a vehicle first"); return end
    Helpers.override_nitrous_capacity(v, 100.0)
    Helpers.set_nitrous_level(v, 1.0)
    toast("NITROUS INSTALLED (100%)")
end)

page:add_action("veh_flip", "Flip Vehicle Upright", "Snaps your current or last vehicle cleanly onto its wheels.", function()
    local v = active_or_last_veh()
    if v == nil then toast("No vehicle found"); return end
    Helpers.set_vehicle_on_ground_properly(v, true, 0, false)
    toast("VEHICLE UPRIGHT")
end)

page:add_action("veh_summon", "Summon Last Personal Car", "Teleports your last driven vehicle right next to you.", function()
    local ped = Helpers.player_ped()
    if ped == nil or last_veh == nil or not Vehicle.is_valid_vehicle(last_veh) then
        toast("No recent personal vehicle saved")
        return
    end
    local ok, px, py, pz = Helpers.entity_coords(ped, true)
    if not ok then return end
    Helpers.teleport_entity(last_veh, px + 4.0, py + 4.0, pz + 0.8)
    Helpers.set_vehicle_on_ground_properly(last_veh, true, 0, false)
    Vehicle.repair(last_veh, false, true)
    toast("PERSONAL CAR SUMMONED")
end)

page:add_toggle("veh_lock", "Lock Vehicle Doors", "Locks or unlocks your current/last vehicle doors.", false, function(on)
    state.doors_locked = on
    local v = active_or_last_veh()
    if v ~= nil then
        Helpers.set_vehicle_doors_locked(v, if on then 2 else 1)
    end
    toast(if on then "DOORS LOCKED" else "DOORS UNLOCKED")
end)

page:add_toggle("veh_lights", "Force All Vehicle Lights On", "Keeps headlights & accents blazing for night meets.", false, function(on)
    state.all_lights = on
    local v = active_or_last_veh()
    if v ~= nil then
        Helpers.set_vehicle_all_lights_on(v, on)
    end
    toast(if on then "ALL LIGHTS ON" else "LIGHTS AUTO")
end)

-- === World, Weather & Cinema ===
page:add_toggle("world_slowmo", "Cinematic Slow-Mo (0.35x)", "Bullet-time & drift slow-motion (also RS + LB).", false, function(on)
    state.slowmo = on
    if on then
        World.set_time_scale(0.35)
        toast("SLOW-MO ON (0.35x)")
    else
        World.reset_time_scale()
        toast("NORMAL SPEED (1.0x)")
    end
end)

page:add_toggle("world_crowds", "Lively Vice City Crowds (1.4x)", "Boosts street & beach traffic/peds for richer ViceNet AI encounters.", false, function(on)
    state.lively_city = on
    if not on then
        Helpers.set_vehicle_density_cap(1.0)
    end
    toast(if on then "LIVELY CROWDS ON (1.4x)" else "STANDARD CROWDS")
end)

page:add_action("w_sunny", "Weather: Extra Sunny", "Smoothly shifts to bright Leonida sunshine.", function()
    World.transition_weather("extrasunny", 8.0, false)
    World.set_ocean_beaufort(1, true)
    toast("WEATHER -> EXTRA SUNNY")
end)

page:add_action("w_rain", "Weather: Tropical Rain", "Smoothly shifts to coastal Florida rain.", function()
    World.transition_weather("rain", 8.0, false)
    World.set_ocean_beaufort(5, true)
    toast("WEATHER -> TROPICAL RAIN")
end)

page:add_action("w_thunder", "Weather: Thunder Storm", "Smoothly shifts to dramatic lightning squall + rough surf.", function()
    World.transition_weather("thunder", 8.0, false)
    World.set_ocean_beaufort(8, true)
    World.trigger_lightning()
    toast("WEATHER -> THUNDER STORM")
end)

page:add_action("w_mist", "Weather: Dawn Mist", "Smoothly shifts to atmospheric coastal mist.", function()
    World.transition_weather("misty", 8.0, false)
    World.set_ocean_beaufort(1, true)
    toast("WEATHER -> DAWN MIST")
end)

page:add_action("w_reset", "Weather: Reset Auto", "Returns weather & ocean waves to live dynamic simulation.", function()
    World.reset_weather()
    World.reset_ocean_beaufort()
    toast("WEATHER -> LIVE AUTO")
end)

page:add_action("t_dawn", "Time: Dawn (06:00)", "Sets clock to early sunrise.", function()
    World.set_clock(6, 0, 0, true); toast("TIME -> 06:00 DAWN")
end)
page:add_action("t_noon", "Time: Noon (12:00)", "Sets clock to bright midday.", function()
    World.set_clock(12, 0, 0, true); toast("TIME -> 12:00 NOON")
end)
page:add_action("t_sunset", "Time: Golden Hour (18:15)", "Sets clock to Vice City sunset.", function()
    World.set_clock(18, 15, 0, true); toast("TIME -> 18:15 GOLDEN HOUR")
end)
page:add_action("t_midnight", "Time: Midnight (00:00)", "Sets clock to neon midnight.", function()
    World.set_clock(0, 0, 0, true); toast("TIME -> 00:00 MIDNIGHT")
end)

-- === Police & Player ===
page:add_action("clear_wanted", "Clear Wanted Level", "Instantly drops all police stars.", function()
    local ped = Helpers.player_ped()
    if ped ~= nil then
        Helpers.clear_wanted_level(ped)
        toast("WANTED LEVEL CLEARED")
    end
end)

page:add_toggle("inf_stamina", "Infinite Stamina", "Sprint & swim without running out of breath.", false, function(on)
    state.inf_stamina = on
    local ped = Helpers.player_ped()
    if ped ~= nil then Helpers.set_infinite_stamina(ped, on) end
    toast(if on then "INFINITE STAMINA ON" else "NORMAL STAMINA")
end)

page:add_toggle("no_ragdoll", "Steady Footing (No Ragdoll)", "Prevents awkward knockdowns during brawls.", false, function(on)
    state.no_ragdoll = on
    local ped = Helpers.player_ped()
    if ped ~= nil then Helpers.set_no_ragdoll(ped, on) end
    toast(if on then "NO RAGDOLL ON" else "NORMAL RAGDOLL")
end)

-- === Teleport & Hangout Bookmarks ===
page:add_action("tp_waypoint", "Teleport to Map Waypoint", "Moves you (and your car) to your active map marker.", function()
    local ok, wx, wy, wz = Helpers.get_waypoint_coords()
    if not ok then
        toast("Set a map waypoint first")
        return
    end
    local ped = Helpers.player_ped()
    if ped == nil then return end
    local veh = Vehicle.current_vehicle(ped)
    local target = if veh ~= nil and Vehicle.is_valid_vehicle(veh) then veh else ped
    local safe_z = if wz ~= 0 then wz + 1.5 else 38.0
    Helpers.teleport_entity(target, wx, wy, safe_z)
    toast("TELEPORTED TO WAYPOINT")
end)

for slot = 1, 4 do
    local s = slot
    page:add_action("save_h" .. s, "Save Spot -> Hangout " .. s, "Saves your current location permanently to slot " .. s .. ".", function()
        save_hangout(s)
    end)
    page:add_action("go_h" .. s, "Go to Hangout " .. s, "Teleports you (or your car) back to saved Hangout " .. s .. ".", function()
        goto_hangout(s)
    end)
end

-- Poll menu commands cleanly
local function poll_menu()
    local ok, raw = pcall(vise.menu.poll_cmd)
    if not ok or type(raw) ~= "string" or #raw == 0 or raw == last_cmd then
        return
    end
    last_cmd = raw
    bridge._last_seq = -math.huge
    bridge:dispatch_command_json(raw)
end

vise.on_tick(function(dt: number)
    local safe_dt = Helpers.safe_dt(dt, 0.1)
    elapsed += safe_dt

    if not started then
        started = true
        local ok, raw = pcall(vise.menu.poll_cmd)
        if ok and type(raw) == "string" then
            last_cmd = raw
        end
        bridge:sync(true)
        vise.log("leonida_control_deck: loaded (VISE Menu RB+D-Pad Left -> Extensions -> Leonida Control Deck)")
        return
    end

    if elapsed - last_poll >= 0.1 then
        last_poll = elapsed
        poll_menu()
        if bridge:is_dirty() then
            bridge:sync(false)
        end

        if vise.native.available() then
            local ped = Helpers.player_ped()
            if ped ~= nil then
                local v = Vehicle.current_vehicle(ped)
                if v ~= nil and Vehicle.is_valid_vehicle(v) then
                    last_veh = v
                end
                if state.inf_stamina then
                    Helpers.set_infinite_stamina(ped, true)
                end
            end
        end
    end

    -- Per-frame Lively Vice City density multiplier when toggled on
    if state.lively_city and vise.native.available() then
        Helpers.set_vehicle_density_cap(1.4)
        Helpers.set_vehicle_density_this_frame(1.4)
        Helpers.set_ped_density_this_frame(1.4)
    end
end)

vise.ui.on_hud(function()
    if elapsed >= toast_until or #toast_text == 0 then
        return
    end
    local sw, _sh = vise.ui.viewport_size()
    if not sw or sw <= 0 then return end
    local w = math.max(190, #toast_text * 8 + 28)
    local h = 24
    local x = math.floor((sw - w) * 0.5)
    local y = 80
    vise.ui.draw_rect(x, y, w, h, 14, 18, 28, 205, 7)
    vise.ui.draw_text(x + 14, y + 5, toast_text, 120, 235, 195, 245)
end)

vise.on_unload(function()
    if state.slowmo then
        World.reset_time_scale()
    end
    if state.lively_city then
        Helpers.set_vehicle_density_cap(1.0)
    end
end)
