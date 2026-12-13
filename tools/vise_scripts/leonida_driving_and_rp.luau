-- Leonida Passive Driving & Realism Pack (VISE 1.0.2.1)
-- ZERO controller button bindings (100% vanilla GTA VI Classic & Default controls!):
--   1. Engine-On Persistence (keeps vehicle engine idling up to 3 min within 45 m on exit)
--   2. Auto-Seatbelt protection (no windshield launches on crashes)
--   3. Realistic Native Fuel burn + 4s pit-stop auto-refuel when below 25%
-- All active toggles (Slow-Mo, Repair/Nitrous, Weather, Time, Waypoint, Hangouts) live
-- cleanly inside VISE's native menu (RB + D-Pad Left -> Extensions -> Leonida Control Deck).

local Helpers = require("vise_helpers")
local Vehicle = require("vehicle_helpers")

local elapsed = 0.0
local in_car_now = false
local active_fuel = 1.0
local toast_text = ""
local toast_until = 0.0

-- Passive visual-only mirror of 2x D-Pad Left mic toggle (ZERO button blocking)
local mic_live = false
local mic_opened_at = 0.0
local mic_sending_until = 0.0
local last_left_tap = 0.0
local prev_left = false
local DOUBLE_TAP_WINDOW_SEC = 0.36
local MAX_MIC_OPEN_SEC = 15.0

local last_veh: string? = nil
local exited_at = 0.0
local ENGINE_KEEP_ALIVE_SEC = 180.0
local ENGINE_KEEP_MAX_DIST_SQ = 45.0 * 45.0
local engine_check_accum = 0.0

local seatbelt_applied_for: string? = nil
local fuel_by_veh: { [string]: number } = {}
local low_fuel_stop_timer = 0.0
local fuel_sync_accum = 0.0

local function pad_down(name: string): boolean
    if type(vise.input) ~= "table" or type(vise.input.pad_is_down) ~= "function" then
        return false
    end
    local ok, v = pcall(vise.input.pad_is_down, name)
    return ok and v == true
end

local function pad_axis(name: string): number
    if type(vise.input) ~= "table" or type(vise.input.pad_axis) ~= "function" then
        return 0.0
    end
    local ok, v = pcall(vise.input.pad_axis, name)
    return if ok and type(v) == "number" then v else 0.0
end

vise.on_tick(function(dt: number)
    local safe_dt = Helpers.safe_dt(dt, 0.1)
    elapsed += safe_dt

    -- Passive visual mirror of 2x D-Pad Left mic toggle (no game controls blocked)
    local d_left = pad_down("DPAD_LEFT")
    if d_left and not prev_left then
        if (elapsed - last_left_tap) <= DOUBLE_TAP_WINDOW_SEC then
            last_left_tap = 0.0
            mic_live = not mic_live
            if mic_live then
                mic_opened_at = elapsed
                mic_sending_until = 0.0
            else
                mic_sending_until = elapsed + 0.55
            end
        else
            last_left_tap = elapsed
        end
    end
    prev_left = d_left
    if mic_live and (elapsed - mic_opened_at) >= MAX_MIC_OPEN_SEC then
        mic_live = false
        mic_sending_until = elapsed + 0.55
    end

    if not vise.native.available() then
        in_car_now = false
        return
    end

    local ped = Helpers.player_ped()
    if ped == nil then
        in_car_now = false
        return
    end

    if seatbelt_applied_for ~= ped then
        Helpers.set_seatbelt(ped, true)
        seatbelt_applied_for = ped
    end

    local veh = Vehicle.current_vehicle(ped)
    if veh ~= nil and Vehicle.is_valid_vehicle(veh) then
        in_car_now = true
        last_veh = veh
        exited_at = 0.0

        if fuel_by_veh[veh] == nil then
            fuel_by_veh[veh] = 0.85
        end
        local fuel = fuel_by_veh[veh]
        local ok_sp, cur_mps = Vehicle.get_speed_mps(veh)
        local speed = if ok_sp then cur_mps else 0.0
        local rt = pad_axis("RT")

        if Vehicle.is_engine_running(veh) and speed > 1.0 then
            local rate = 0.00028 + (rt * 0.00035) + (speed * 0.000008)
            fuel = math.max(0.02, fuel - rate * safe_dt)
            fuel_by_veh[veh] = fuel
            low_fuel_stop_timer = 0.0
        elseif fuel < 0.25 and speed < 0.4 then
            low_fuel_stop_timer += safe_dt
            if low_fuel_stop_timer >= 4.0 then
                fuel = math.min(1.0, fuel + 0.18 * safe_dt)
                fuel_by_veh[veh] = fuel
                if fuel >= 0.99 then
                    low_fuel_stop_timer = 0.0
                    toast_text = "TANK FULL"
                    toast_until = elapsed + 1.6
                end
            end
        end

        active_fuel = fuel
        fuel_sync_accum += safe_dt
        if fuel_sync_accum >= 2.0 then
            fuel_sync_accum = 0.0
            Helpers.set_petrol_level_fraction(veh, fuel)
        end
    else
        in_car_now = false
        if last_veh ~= nil then
            if exited_at == 0.0 then
                exited_at = elapsed
            end
            engine_check_accum += safe_dt
            if engine_check_accum >= 0.4 then
                engine_check_accum = 0.0
                if (elapsed - exited_at) > ENGINE_KEEP_ALIVE_SEC or not Vehicle.is_valid_vehicle(last_veh) then
                    last_veh = nil
                    exited_at = 0.0
                else
                    local ok_p, px, py, pz = Helpers.entity_coords(ped, true)
                    local ok_v, vx, vy, vz = Helpers.entity_coords(last_veh, false)
                    if ok_p and ok_v then
                        local dx, dy, dz = px - vx, py - vy, pz - vz
                        if (dx * dx + dy * dy + dz * dz) <= ENGINE_KEEP_MAX_DIST_SQ then
                            if not Vehicle.is_engine_running(last_veh) then
                                pcall(vise.native.call, "VEHICLE::SET_VEHICLE_ENGINE_ON", "h,b,b,b->", last_veh, true, true, true)
                            end
                        else
                            last_veh = nil
                            exited_at = 0.0
                        end
                    end
                end
            end
        end
    end
end)

vise.ui.on_hud(function()
    local sw, sh = vise.ui.viewport_size()
    if not sw or sw <= 0 then
        return
    end
    if mic_live then
        local w, h = 76, 22
        local x = math.floor((sw - w) * 0.5)
        vise.ui.draw_rect(x, 16, w, h, 14, 14, 18, 200, 11)
        vise.ui.draw_rect(x + 9, 22, 10, 10, 255, 55, 65, 255, 5)
        vise.ui.draw_text(x + 25, 20, "MIC", 245, 245, 248, 245)
    elseif elapsed < mic_sending_until then
        local w, h = 44, 22
        local x = math.floor((sw - w) * 0.5)
        vise.ui.draw_rect(x, 16, w, h, 14, 14, 18, 175, 11)
        vise.ui.draw_text(x + 12, 20, "...", 185, 215, 255, 230)
    end
    if elapsed < toast_until and #toast_text > 0 then
        local w = 130
        local x = math.floor((sw - w) * 0.5)
        vise.ui.draw_rect(x, 108, w, 24, 18, 16, 28, 205, 7)
        vise.ui.draw_text(x + 24, 113, toast_text, 255, 205, 115, 245)
    end
    if in_car_now and active_fuel < 0.25 then
        local pct = math.floor(active_fuel * 100 + 0.5)
        local lbl = string.format("LOW FUEL %d%% - STOP 4s TO REFUEL", pct)
        local w = 238
        local x = math.floor((sw - w) * 0.5)
        vise.ui.draw_rect(x, sh - 72, w, 22, 35, 14, 14, 205, 6)
        vise.ui.draw_text(x + 12, sh - 68, lbl, 255, 140, 95, 245)
    end
end)

vise.log("leonida_driving_and_rp: loaded v11 (minimal native MIC pill + instant Whisper caption)")
