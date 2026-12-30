// corner_rules.h, for a calm drive with you in the car: five times a second. Not while going round standing cars (aroundTick has the speed
// then) and not in a getaway (rushTick has it: rushCorner).
#include "corner_rules.h"
#include "queuegap_rules.h"
#include "carsize.h"
constexpr uint64_t N_WAY_AHEAD = 0xCD28527820488E8Bull;  // _GET_NAVIGATION_POSITION_AHEAD_OF_VEHICLE (car, metres): the point there; the car's own without a way
struct CornerDrive { Entity p, veh; float want = 0.f, asked = 0.f; uint64_t next = 0; bool told = false; Entity ahead; qgap::Held held; float gapMost = qgap::kNone; bool gapTold = false; } g_corner;
void cornerDrop(const Entity& p) { if (g_corner.p.valid() && g_corner.p == p) g_corner = CornerDrive{}; }
void cornerSet(const Entity& p, const Entity& veh, float v) {
    if (!yourRide(veh)) return;
    if (!(g_corner.p.valid() && g_corner.p == p && g_corner.veh == veh)) g_corner = CornerDrive{};  // told again, every 12 s: still in the same queue
    g_corner.p = p; g_corner.veh = veh; g_corner.want = g_corner.asked = v; g_corner.next = 0; g_corner.told = false;
}
bool cornerMost(const Entity& veh, corner::Bend& b, const corner::How& how = corner::kCalm) {
    if (!nativeOk(N_WAY_AHEAD)) return false;
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    corner::P w[corner::kAsked]; int n = 0;
    for (float m : corner::kAt) {
        const Vector3 q = vh::invoke<Vector3>(N_WAY_AHEAD, veh, m);
        const float dx = q.x - c.x, dy = q.y - c.y;
        if (!(dx * dx + dy * dy < 200.f * 200.f)) break;  // no answer
        w[n++] = corner::P{q.x, q.y};
    }
    const float h = ENTITY::GET_ENTITY_HEADING(veh);
    b = corner::ahead(corner::P{c.x, c.y}, w, n, how, -fsin(h), fsin(h + 1.5707963f));
    return true;
}
float rushMostNow(const Entity& veh, float& turn, float& dist) {  // overtake.h: the same in a getaway, later and harder
    corner::Bend b;
    if (!cornerMost(veh, b, corner::kRush)) return 1000.f;
    turn = b.turn; dist = b.dist;
    return b.v;
}
// "drive_pace": the speed to give now, with a corner ahead
float cornerPace(const Entity& p, float v) {
    if (!g_corner.p.valid() || !(g_corner.p == p)) return v;
    g_corner.want = v;
    corner::Bend b;
    if (cornerMost(g_corner.veh, b) && b.v < v) v = b.v;
    if (g_corner.gapMost < v) v = g_corner.gapMost;
    g_corner.asked = v;
    return v;
}
// plugins\ViceNet\queuegap-off.txt (empty): as before, the game's own distance. Looked at once in 5 s at most
bool queueGapOn() {
    static uint64_t next = 0; static bool on = true;
    const uint64_t now = GetTickCount64();
    if (now >= next) {
        next = now + 5000;
        char f[600]; scpy(f, g_dir, sizeof f); appendS(f, sizeof f, "ViceNet\\queuegap-off.txt");
        on = GetFileAttributesA(f) == INVALID_FILE_ATTRIBUTES;
    }
    return on;
}
// queuegap_rules.h: the most to drive at behind whoever is right ahead in a queue
float queueMost(CornerDrive& a, uint64_t now) {
    constexpr uint64_t LIGHTS = 0xA6F8F9EADD35F464ull;  // IS_VEHICLE_STOPPED_AT_TRAFFIC_LIGHTS
    if (!queueGapOn()) { a.held = qgap::Held{}; a.ahead = Entity{}; return qgap::kNone; }
    const float v = ENTITY::GET_ENTITY_SPEED(a.veh), h = ENTITY::GET_ENTITY_HEADING(a.veh), ux = -fsin(h), uy = fsin(h + 1.5707963f);
    pass::Car cars[48]; Entity ids[48];
    const int n = passCars(a.veh, Entity{}, ENTITY::GET_ENTITY_COORDS(a.veh, FALSE), ux, uy, cars, ids, 48);
    int near = -1, line = 0; bool lit = false;
    const bool can = nativeOk(LIGHTS);
    for (int i = 0; i < n; ++i) {
        if (cars[i].ahead < -4.f || cars[i].ahead > qgap::kReach) continue;
        const float ih = ENTITY::GET_ENTITY_HEADING(ids[i]), facing = -fsin(ih) * ux + fsin(ih + 1.5707963f) * uy;
        if (can && !lit && v < 1.f && lightNear(cars[i].ahead, cars[i].right, facing)) lit = vh::invoke<bool>(LIGHTS, ids[i]);
        if (!qgap::inQueue(cars[i].ahead, cars[i].right, facing, cars[i].empty)) continue;
        if (cars[i].along < 0.5f && cars[i].along > -0.5f) ++line;
        if (near < 0 || cars[i].ahead < cars[near].ahead) near = i;
    }
    if (near < 0) { a.held = qgap::Held{}; a.ahead = Entity{}; a.gapTold = false; return qgap::kNone; }
    if (can && !lit && v < 1.f) lit = vh::invoke<bool>(LIGHTS, a.veh);
    const bool same = a.ahead.valid() && a.ahead == ids[near], was = a.held.over;
    const float gap = cars[near].ahead - parkCar(a.veh).nose - parkCar(ids[near]).tail, w = cars[near].along;
    const float most = qgap::most(a.held, same, gap, w, v, lit || line > 1, now);
    a.ahead = ids[near];
    if (!same || w > 0.7f) a.gapTold = false;
    const bool let = a.held.over && !was, stood = !a.held.over && !a.gapTold && v < 0.3f && w < 0.3f && w > -0.3f && gap < 12.f;
    if (let || stood) {  // once a stop: how far it ended up behind them
        a.gapTold = true;
        char m[200] = "queue: "; appendS(m, sizeof m, let ? "they don't move, up to them as before" : "stands behind them"); appendS(m, sizeof m, ", dm between the bumpers ");
        appendS(m, sizeof m, gap < 0.f ? "-" : ""); appendU(m, sizeof m, uint32_t(pass::mag(gap) * 10.f)); appendS(m, sizeof m, ", dm middle to middle "); appendU(m, sizeof m, uint32_t(cars[near].ahead * 10.f));
        appendS(m, sizeof m, ", standing ahead "); appendU(m, sizeof m, uint32_t(line)); appendS(m, sizeof m, lit ? ", at a light" : ", no light seen"); logLine(m);
    }
    return most;
}
void cornerTick(uint64_t now) {
    CornerDrive& a = g_corner;
    if (!a.p.valid() || now < a.next) return;
    a.next = now + 200;
    if (!nativeOk(N_CRUISE_SPEED) || !nativeOk(N_SEAT_PED) || !ENTITY::DOES_ENTITY_EXIST(a.p) || !ENTITY::DOES_ENTITY_EXIST(a.veh) || vh::invoke<Entity>(N_SEAT_PED, a.veh, -1) != a.p) { a = CornerDrive{}; return; }
    if (backingOut(a.veh)) return;
    corner::Bend b;
    cornerMost(a.veh, b);  // no answer: no corner
    a.gapMost = queueMost(a, now);
    const bool queue = a.gapMost < b.v;
    const float to = corner::ask(a.asked, a.want, queue ? a.gapMost : b.v);
    if (to == a.asked || (pass::mag(to - a.asked) < 0.4f && to != a.want && to > 0.f)) return;
    vh::invoke<void>(N_CRUISE_SPEED, a.p, to); a.asked = to;
    if (to >= a.want) { a.told = false; return; }
    const float v = ENTITY::GET_ENTITY_SPEED(a.veh);
    if (queue || a.told || v < b.v) return;  // told once a corner, and only when it slows the car
    a.told = true;
    char m[200] = "corner ahead: degrees "; appendU(m, sizeof m, uint32_t(b.turn * 57.29578f)); appendS(m, sizeof m, ", in m "); appendU(m, sizeof m, uint32_t(b.dist));
    appendS(m, sizeof m, ", km/h now "); appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, ", asked "); appendU(m, sizeof m, uint32_t(a.want * 3.6f));
    appendS(m, sizeof m, ", down to "); appendU(m, sizeof m, uint32_t(to * 3.6f)); logLine(m);
}
