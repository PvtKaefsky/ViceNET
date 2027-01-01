// E at your own car, its wheel empty and a companion by you: you get in as the passenger (the seat of the door you're at,
// doorseat.h) and the nearest one takes the wheel; F is still the driver's seat, the game's own. The car: the one you were last in. E is kept from
// the game only beside it (besideCar) and only with somebody there to drive, so behind it (the trunk), or alone, E is the game's as before.
#include "deadwheel.h"
Entity g_wheelVeh, g_wheelPed, g_wheelDead;  // g_wheelDead: whose body was at the wheel
DeadWheel g_dead;
bool takingWheel(const Entity& p) { return g_wheelPed.valid() && p == g_wheelPed; }
uint64_t g_wheelSince, g_wheelStep, g_deadNext;
// "You drive!", said on foot: they get in at the wheel of your car first and wait there for you (driveyours.go). The companion loop keeps off them
// all the while, or it would have them out again to follow you.
bool g_wheelAhead;
constexpr uint64_t kAheadWaits = 180000;
bool g_wheelHurry;  // a fight, or the police after you: not much waiting for them to walk round

// where p stands from the car: x to its right, y to its front
void carFrame(const Entity& veh, const Entity& p, float& x, float& y) {
    Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE), m = ENTITY::GET_ENTITY_COORDS(p, FALSE);
    float h = ENTITY::GET_ENTITY_HEADING(veh), sn = fsin(h), cs = fsin(h + 1.5707963f);  // radians, 0 north, counter-clockwise
    x = (m.x - c.x) * cs + (m.y - c.y) * sn; y = (m.y - c.y) * cs - (m.x - c.x) * sn;
}
bool wheelEmpty(const Entity& veh) { return !vh::invoke<Entity>(N_SEAT_PED, veh, -1).valid(); }
Entity wheelBody(const Entity& veh) {  // the dead one at the wheel
    Entity d = vh::invoke<Entity>(N_SEAT_PED, veh, -1);
    return d.valid() && d != PLAYER::PLAYER_PED_ID() && ENTITY::DOES_ENTITY_EXIST(d) && PED::IS_PED_DEAD_OR_DYING(d, TRUE) ? d : Entity{};
}

// who can drive: the one you made your driver, also out of a fight, from further away; else the nearest; nobody who was told to wait, is off on something, or in another car; one who's
// fighting too, as getting away is when it matters, but rather one who isn't
// urgent (the driver just died): also out of a fight, and whoever sits in the car first, the front passenger before the back
Companion* wheelTaker(const Entity& veh, bool urgent = false) {
    Vector3 vc = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    uint64_t now = nowMs();
    Companion *best = nullptr; float bd = 100.f;
    for (auto& c : g_comp) {
        if (!c.ped.valid() || !ENTITY::DOES_ENTITY_EXIST(c.ped) || PED::IS_PED_DEAD_OR_DYING(c.ped, TRUE)) continue;
        if (c.ofCar || c.waiting || c.boat.valid() || (c.busyUntil && now < c.busyUntil) || (c.outUntil && now < c.outUntil) || (c.freeUntil && now < c.freeUntil)) continue;
        const bool driver = carSeatOf(c.ped) == SEAT_DRIVER;
        if (PED::IS_PED_IN_ANY_VEHICLE(c.ped, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(c.ped, FALSE) != veh) continue;
        float d = dist3(ENTITY::GET_ENTITY_COORDS(c.ped, FALSE), vc);
        if (urgent && PED::IS_PED_IN_ANY_VEHICLE(c.ped, FALSE, FALSE, FALSE)) d = vh::invoke<Entity>(N_SEAT_PED, veh, 0) == c.ped ? -2.f : -1.f;
        else if (driver && d < 100.f) return &c;
        else if (d >= 40.f) continue;
        else {
            if (PED::IS_PED_IN_COMBAT(c.ped, Entity{})) d = 20.f + d * 0.49f;
            if (const auto r = carSeatOf(c.ped); r == SEAT_FRONT || r == SEAT_BACK) d += 40.f;  // told to ride along: only when nobody else can
        }
        if (d < bd) { bd = d; best = &c; }
    }
    return best;
}

// who drives when you get in now: the one already on their way to that wheel, else wheelTaker
Companion* wheelNow(const Entity& veh, bool urgent) {
    if (g_wheelPed.valid() && veh == g_wheelVeh)
        if (Companion* c = findComp(g_wheelPed); c && ENTITY::DOES_ENTITY_EXIST(c->ped) && !PED::IS_PED_DEAD_OR_DYING(c->ped, TRUE)) return c;
    return wheelTaker(veh, urgent);
}
// your parked car as ViceNet.exe knows it (parkedmine.go): after a loaded save the game has no "last vehicle" for you until you've driven once
Entity g_knownCar;
bool carWithin(const Entity& v, const Entity& me, float m) {
    return v.valid() && ENTITY::DOES_ENTITY_EXIST(v) && ENTITY::IS_ENTITY_A_VEHICLE(v) && dist3(ENTITY::GET_ENTITY_COORDS(v, FALSE), ENTITY::GET_ENTITY_COORDS(me, FALSE)) < m;
}
const char kNoDriver[] = "nobody with you is free to drive";
// your car, when E means "passenger" where you stand now; not valid: E stays the game's (why: what was in the way, for the log)
Entity passengerCar(const Entity& me, const char** why = nullptr, Entity* car = nullptr) {
    auto no = [&](const char* w) { if (why) *why = w; return Entity{}; };
    if (!g_ePassenger) return no("switched off in the settings");
    if (!nativeOk(N_SEAT_PED) || !nativeOk(N_INTO_VEH) || !nativeOk(N_VEH_CLASS_E)) return no("the game lacks a function for it");
    Entity v = PED::GET_VEHICLE_PED_IS_USING(me, TRUE);  // TRUE: the last one too
    if ((!v.valid() || !ENTITY::DOES_ENTITY_EXIST(v)) && nativeOk(0xF4F4E615D069188Dull)) v = PLAYER::GET_PLAYERS_LAST_VEHICLE();
    if (!carWithin(v, me, 8.f) && carWithin(g_knownCar, me, 8.f)) v = g_knownCar;
    if (!v.valid() || !ENTITY::DOES_ENTITY_EXIST(v)) return no("no car you were last in");
    if (car) *car = v;
    float x, y; carFrame(v, me, x, y);
    float turn = ENTITY::GET_ENTITY_HEADING(me) - ENTITY::GET_ENTITY_HEADING(v);
    if (!besideCar(x, y, -fsin(turn), fsin(turn + 1.5707963f))) return no("not beside it, or not looking at it");
    Vector3 a = ENTITY::GET_ENTITY_COORDS(v, FALSE), b = ENTITY::GET_ENTITY_COORDS(me, FALSE);
    if (a.z - b.z > 2.f || b.z - a.z > 2.f || ENTITY::GET_ENTITY_SPEED(v) > 1.f) return no("it moves, or it's above or below you");
    int cls = vh::invoke<int>(N_VEH_CLASS_E, v);
    if (cls < 0 || cls == 8 || cls == 13 || cls == 14 || cls == 15 || cls == 16 || cls == 21) return no("not a car");  // bikes, boats, aircraft, trains
    const bool body = wheelBody(v).valid();
    if ((!wheelEmpty(v) && !body) || scriptRide(v)) return no("somebody is at the wheel");
    if (!wheelNow(v, body)) return no(kNoDriver);
    return v;
}

void wheelDrop(Companion* c) { if (c) c->busyUntil = nowMs(); g_wheelVeh = Entity{}; g_wheelPed = Entity{}; g_wheelDead = Entity{}; g_dead = DeadWheel{}; g_wheelAhead = false; }  // busy ends on the next pass

void wheelStart(Companion* c, const Entity& veh) {
    g_wheelVeh = veh; g_wheelPed = c->ped; g_wheelDead = Entity{}; g_dead = DeadWheel{}; g_wheelSince = nowMs(); g_wheelStep = 0; g_wheelAhead = false;
    Entity me = PLAYER::PLAYER_PED_ID();
    const bool fights = PED::IS_PED_IN_COMBAT(c->ped, Entity{}) != FALSE;
    g_wheelHurry = fights || PED::IS_PED_IN_COMBAT(me, Entity{});
    if (fights && !PED::IS_PED_IN_ANY_VEHICLE(c->ped, FALSE, FALSE, FALSE)) {  // out of the fight, as in maintainComps
        TASK::CLEAR_PED_TASKS(c->ped, FALSE, FALSE);
        if (nativeOk(N_BLOCK_EVENTS)) PED::SET_BLOCKING_OF_NON_TEMPORARY_EVENTS(c->ped, TRUE);
        c->breakUntil = nowMs() + 8000;
    }
    c->busyUntil = nowMs() + 15000; c->leash = 100.f;  // the companion loop gives them no passenger seat meanwhile
}

// another companion is at the wheel: they move to a free seat, or to the one c sits in
bool wheelSwap(Companion* c, const Entity& veh, bool sits) {
    Companion* d = findComp(vh::invoke<Entity>(N_SEAT_PED, veh, -1));
    if (!d || d == c || ENTITY::GET_ENTITY_SPEED(veh) > 1.5f || PED::IS_PED_DEAD_OR_DYING(d->ped, TRUE)) return false;
    int maxp = nativeOk(N_MAX_PASS) ? vh::invoke<int>(N_MAX_PASS, veh) : 3, mine = -2, open = -2;
    if (maxp < 1 || maxp > 15) maxp = 3;
    if (!g_outsideSeats && maxp > 3) maxp = 3;
    for (int s = 0; s < maxp; ++s) {
        Entity o = vh::invoke<Entity>(N_SEAT_PED, veh, s);
        if (o == c->ped) mine = s;
        else if (!o.valid() && open == -2) open = s;
    }
    if (open == -2 && (!sits || mine == -2)) return false;
    TASK::CLEAR_PED_TASKS(d->ped, FALSE, FALSE);
    markWarped(d->ped);
    if (open == -2) { markWarped(c->ped); vh::invoke<void>(N_INTO_VEH, c->ped, veh, -1); }  // a full car: as giveWheel, carstop.h
    vh::invoke<void>(N_INTO_VEH, d->ped, veh, open == -2 ? mine : open);
    logLine("told to drive: the one at the wheel changes seats");
    return true;
}
// the order: at the wheel of that car, before you
void wheelAhead(const Entity& p, const Entity& car) {
    Companion* c = findComp(p);
    const bool sits = c && PED::IS_PED_IN_ANY_VEHICLE(c->ped, FALSE, FALSE, FALSE);
    const Entity veh = sits ? PED::GET_VEHICLE_PED_IS_USING(c->ped, FALSE) : car;  // in one already: the wheel of that one
    if (!c || !veh.valid() || !ENTITY::DOES_ENTITY_EXIST(veh) || !ENTITY::IS_ENTITY_A_VEHICLE(veh) || !nativeOk(N_SEAT_PED) || !nativeOk(N_INTO_VEH) || !nativeOk(N_ENTER_VEHICLE)) return;
    if (sits && vh::invoke<Entity>(N_SEAT_PED, veh, -1) == c->ped) return;  // there already
    if (scriptRide(veh) || (sits && ENTITY::GET_ENTITY_SPEED(veh) > 1.5f)) { logLine("told to drive: not in this car, or it moves"); return; }
    const bool taken = !wheelEmpty(veh);
    if (taken && !wheelSwap(c, veh, sits)) { logLine("told to drive: somebody is at the wheel who doesn't change seats"); return; }
    if (g_wheelPed.valid() && !(p == g_wheelPed)) wheelDrop(findComp(g_wheelPed));  // somebody else now
    wheelStart(c, veh);
    c->waiting = false; c->outUntil = 0; c->freeUntil = 0; c->doorAt = 0;
    leaveGroup(c->ped);
    g_wheelAhead = true;
    if (taken) g_wheelStep = nowMs() + 600;  // the game may still name the other one as the driver for a moment
    logLine("told to drive your car: a companion gets in at the wheel and waits for you");
}
// one step of it, you not in that car yet
void aheadStep(Companion* c, const Entity& at, uint64_t now) {
    Entity me = PLAYER::PLAYER_PED_ID();
    const uint64_t t = now - g_wheelSince;
    const bool sits = at == c->ped;
    const float d = dist3(ENTITY::GET_ENTITY_COORDS(me, FALSE), ENTITY::GET_ENTITY_COORDS(g_wheelVeh, FALSE));
    if ((at.valid() && !sits) || t > kAheadWaits || d > 80.f || (!sits && t > 30000) || PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE)) {
        logLine("told to drive your car: over (you took another way, or nobody came)");
        wheelDrop(c);
        return;
    }
    c->busyUntil = now + 15000;
    if (sits || (nativeOk(N_GETTING_IN) && t < 20000 && vh::invoke<bool>(N_GETTING_IN, c->ped))) return;
    if (PED::IS_PED_IN_ANY_VEHICLE(c->ped, FALSE, FALSE, FALSE)) {  // a passenger in it: over to the wheel; else still settling
        if (t > 400 && now >= c->doorAt && !at.valid() && PED::GET_VEHICLE_PED_IS_USING(c->ped, FALSE) == g_wheelVeh) {
            c->doorAt = now + 2000;
            markWarped(c->ped);
            vh::invoke<void>(N_INTO_VEH, c->ped, g_wheelVeh, -1);
        }
        return;
    }
    if (t > (g_wheelHurry ? 6000u : 15000u)) {
        clearFeet(c->ped);
        markWarped(c->ped);
        vh::invoke<void>(N_INTO_VEH, c->ped, g_wheelVeh, -1);
    } else if (now >= c->doorAt) {
        c->doorAt = now + 5000;
        TASK::TASK_ENTER_VEHICLE(c->ped, g_wheelVeh, -1, -1, 2.0f, 1);
        PED::SET_PED_KEEP_TASK(c->ped, TRUE);
    }
}

// E was pressed there
void passengerIn(const Entity& me, const Entity& veh) {
    Companion* c = wheelNow(veh, wheelBody(veh).valid());
    int seat = hopSeatFor(me, veh);
    if (!c) return;
    if (seat == -3) { showNotification(tr("No free seat in there", "Там нет свободных мест")); return; }
    TASK::CLEAR_PED_TASKS(me, TRUE, FALSE);
    vh::invoke<void>(N_INTO_VEH, me, veh, seat);
    g_eBlockUntil = GetTickCount64() + 2000;  // this E, and E held
    wheelStart(c, veh);
    logLine("E at your car: you're in as the passenger, a companion takes the wheel");
}

// E was pressed on foot and it isn't that: said in the log, and to you when only a driver is missing
void passengerNot(const Entity& me) {
    const char* why = nullptr; Entity car;
    if (passengerCar(me, &why, &car).valid() || !why || !car.valid()) return;
    float x, y; carFrame(car, me, x, y);
    if (x * x + y * y > 64.f) return;
    char b[220] = "E near your car, ";
    appendU(b, sizeof b, uint64_t((x < 0 ? -x : x) * 100)); appendS(b, sizeof b, x < 0 ? " cm to its left, " : " cm to its right, ");
    appendU(b, sizeof b, uint64_t((y < 0 ? -y : y) * 100)); appendS(b, sizeof b, y < 0 ? " cm behind its middle" : " cm before its middle");
    appendS(b, sizeof b, ": not in as the passenger: "); appendS(b, sizeof b, why);
    logLine(b);
    if (why != kNoDriver) return;
    for (auto& c : g_comp) if (c.ped.valid()) { showNotification(tr("Nobody with you is free to drive", "Никто из спутников сейчас не может сесть за руль")); return; }
}

// a body at the wheel: one step of deadwheel.h
void deadWheelDo(Companion* c, const Entity& body, uint64_t now) {
    int seat = -2;
    for (int s = 0; s < 8 && seat == -2; ++s) if (vh::invoke<Entity>(N_SEAT_PED, g_wheelVeh, s) == c->ped) seat = s;
    if (seat == -2 && PED::IS_PED_IN_ANY_VEHICLE(c->ped, FALSE, FALSE, FALSE)) return;  // on their way out
    float x, y; carFrame(g_wheelVeh, c->ped, x, y);
    const float dx = x + 1.7f, dy = y - 0.3f;
    const bool pulling = (nativeOk(N_IS_JACKING) && vh::invoke<bool>(N_IS_JACKING, c->ped)) || (nativeOk(N_BEING_JACKED) && vh::invoke<bool>(N_BEING_JACKED, body));
    g_wheelDead = body;
    g_wheelSince = now;                  // the time limits of an empty wheel start when it is empty
    c->busyUntil = now + 15000;
    Vector3 at = ENTITY::GET_ENTITY_COORDS(g_wheelVeh, FALSE);
    float h = ENTITY::GET_ENTITY_HEADING(g_wheelVeh), sn = fsin(h), cs = fsin(h + 1.5707963f);
    auto spot = [&](float right, float front) { Vector3 v = at; v.x += cs * right - sn * front; v.y += sn * right + cs * front; return v; };
    const bool frontFree = !vh::invoke<Entity>(N_SEAT_PED, g_wheelVeh, 0).valid();
    switch (deadWheelStep(g_dead, seat, frontFree, dx * dx + dy * dy < 1.6f * 1.6f, pulling, ENTITY::GET_ENTITY_SPEED(g_wheelVeh), now)) {
    case DW_SLIDE:
        logLine("the driver is dead: the companion in front slides over to the wheel");
        TASK::CLEAR_PED_TASKS(c->ped, FALSE, FALSE);
        if (nativeOk(N_SHUFFLE)) TASK::TASK_SHUFFLE_TO_NEXT_VEHICLE_SEAT(c->ped, g_wheelVeh, 0);
        break;
    case DW_ENTER:
        logLine("the driver is dead: sliding over did nothing, told to take the driver's seat");
        if (nativeOk(N_ENTER_VEHICLE)) TASK::TASK_ENTER_VEHICLE(c->ped, g_wheelVeh, -1, -1, 2.0f, 9);  // 1 resume, 8 jack anyone (as jack_car)
        break;
    case DW_FRONT:
        logLine("the driver is dead: a companion in the back moves to the front seat");
        markWarped(c->ped);
        vh::invoke<void>(N_INTO_VEH, c->ped, g_wheelVeh, 0);
        g_wheelStep = now + 400;  // seated first, then over to the wheel
        break;
    case DW_OUT: TASK::TASK_LEAVE_ANY_VEHICLE(c->ped, 0, 0); break;
    case DW_WALK: pathTo(c->ped, Entity{}, spot(-1.7f, 0.3f), 2.0f, 0.6f, "to the driver's door: the driver is dead"); break;
    case DW_PULL:
        logLine("the driver is dead: a companion pulls the body out");
        clearFeet(c->ped);
        if (nativeOk(N_ENTER_VEHICLE)) TASK::TASK_ENTER_VEHICLE(c->ped, g_wheelVeh, -1, -1, 2.0f, 9);
        break;
    case DW_FORCE: {
        logLine("the driver is dead: the game didn't take the body out, put next to the car");
        Vector3 to = spot(-2.2f, -0.6f); to.z += 0.3f;
        if (nativeOk(N_SET_COORDS)) ENTITY::SET_ENTITY_COORDS(body, to, FALSE, FALSE, FALSE, FALSE, 0.f);
        break;
    }
    case DW_GIVEUP:
        logLine("the driver is dead: nobody could take the wheel");
        g_deadNext = now + 60000;
        wheelDrop(c);
        break;
    default: break;
    }
}

// every frame: the one who drives, to the driver's door and in
void wheelTick() {
    if (!g_wheelPed.valid()) return;
    uint64_t now = nowMs();
    if (now < g_wheelStep) return;
    g_wheelStep = now + 200;
    Companion* c = findComp(g_wheelPed);
    Entity me = PLAYER::PLAYER_PED_ID();
    if (!c || !ENTITY::DOES_ENTITY_EXIST(g_wheelVeh) || !ENTITY::DOES_ENTITY_EXIST(c->ped) || PED::IS_PED_DEAD_OR_DYING(c->ped, TRUE)) { wheelDrop(c); return; }
    Entity at = vh::invoke<Entity>(N_SEAT_PED, g_wheelVeh, -1);
    if (g_wheelAhead) {
        if (!(PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(me, FALSE) == g_wheelVeh)) { aheadStep(c, at, now); return; }
        g_wheelAhead = false; g_wheelSince = now;  // you're in: as after E
    }
    // taking over from a dead driver: the game's animation is left to finish (g_wheelSince: when the body was last at the wheel)
    if (g_wheelDead.valid() && !wheelBody(g_wheelVeh).valid() && g_dead.last != DW_FORCE &&
        (now - g_wheelSince < 1500 || (now - g_wheelSince < 9000 && nativeOk(N_IS_JACKING) && vh::invoke<bool>(N_IS_JACKING, c->ped)))) { c->busyUntil = now + 15000; return; }
    if (at == c->ped) {
        Out& o = g_out; o.reset();
        o.raw("{\"t\":\"wheel_taken\",\"id\":"); o.id(c->ped); o.raw(",\"dead\":"); o.id(g_wheelDead); o.raw("}");
        sendLine();
        wheelDrop(c);
        return;
    }
    // you slid over or got out, or somebody else is there: no longer wanted
    bool meIn = PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(me, FALSE) == g_wheelVeh;
    if (PED::IS_PED_DEAD_OR_DYING(me, TRUE)) { wheelDrop(c); return; }
    if (Entity body = wheelBody(g_wheelVeh); body.valid() && (meIn || now - g_wheelSince <= 1500)) { if (meIn) deadWheelDo(c, body, now); return; }
    if (at.valid() || (!meIn && now - g_wheelSince > 1500) || now - g_wheelSince > 15000) { wheelDrop(c); return; }
    if (!meIn) return;
    float x, y; carFrame(g_wheelVeh, c->ped, x, y);
    bool inside = PED::IS_PED_IN_ANY_VEHICLE(c->ped, FALSE, FALSE, FALSE);
    float dx = x + 1.7f, dy = y - 0.3f;  // the driver's door, as the seats' doors in maintainComps
    if (inside || dx * dx + dy * dy < 1.6f * 1.6f || now - g_wheelSince > (g_wheelHurry ? 2500u : 7000u)) {
        if (!inside) clearFeet(c->ped);
        markWarped(c->ped);
        vh::invoke<void>(N_INTO_VEH, c->ped, g_wheelVeh, -1);
        return;
    }
    if (now < c->doorAt || (nativeOk(N_GETTING_IN) && vh::invoke<bool>(N_GETTING_IN, c->ped))) return;
    c->doorAt = now + 1500;
    Vector3 to = ENTITY::GET_ENTITY_COORDS(g_wheelVeh, FALSE);
    float h = ENTITY::GET_ENTITY_HEADING(g_wheelVeh), sn = fsin(h), cs = fsin(h + 1.5707963f);
    to.x += cs * -1.7f - sn * 0.3f; to.y += sn * -1.7f + cs * 0.3f;
    pathTo(c->ped, Entity{}, to, 2.0f, 0.6f, "to the driver's door of your car");
}

// Any other car: you got in as the passenger the game's own way, nobody drives it: they take the wheel too. Once per getting in; not after F (from the
// passenger's side the game slides you across to the wheel).
uint64_t g_paxSince, g_fSeatAt;
bool g_paxDone;
void emptyWheelTick() {
    uint64_t now = nowMs();
    if (g_keyDown[0x46]) g_fSeatAt = now;
    static uint64_t next = 0;
    if (now < next) return;
    next = now + 200;
    Entity me = PLAYER::PLAYER_PED_ID();
    if (!me.valid() || !PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE)) { g_paxSince = 0; g_paxDone = false; return; }
    // the driver died with you in the car: whatever the setting says about E
    if (!g_wheelPed.valid() && now >= g_deadNext && nativeOk(N_SEAT_PED) && nativeOk(N_INTO_VEH) && nativeOk(N_VEH_CLASS_E)) {
        Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
        if (v.valid() && wheelBody(v).valid() && !scriptRide(v) && !PED::IS_PED_DEAD_OR_DYING(me, TRUE)) {
            g_deadNext = now + 1000;
            int k = vh::invoke<int>(N_VEH_CLASS_E, v);
            Companion* t = k < 0 || k == 8 || k == 13 || k == 14 || k == 15 || k == 16 || k == 21 ? nullptr : wheelTaker(v, true);
            if (t) { wheelStart(t, v); g_paxDone = true; logLine("the driver died with you in the car: a companion takes over"); return; }
        }
    }
    if (g_paxDone || g_wheelPed.valid() || !g_ePassenger || !nativeOk(N_SEAT_PED) || !nativeOk(N_INTO_VEH) || !nativeOk(N_VEH_CLASS_E)) return;
    if (!g_paxSince) { g_paxSince = now; return; }
    if (now - g_paxSince < 1200) return;
    if (now - g_paxSince > 4000 || now - g_fSeatAt < 8000) { g_paxDone = true; return; }
    Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
    if (!v.valid() || !wheelEmpty(v) || scriptRide(v) || ENTITY::GET_ENTITY_SPEED(v) > 1.f) return;
    int cls = vh::invoke<int>(N_VEH_CLASS_E, v);
    if (cls < 0 || cls == 8 || cls == 13 || cls == 14 || cls == 15 || cls == 16 || cls == 21) { g_paxDone = true; return; }
    Companion* c = wheelTaker(v);
    if (!c) return;
    g_paxDone = true;
    wheelStart(c, v);
    logLine("you're in as the passenger and nobody drives: a companion takes the wheel");
}
