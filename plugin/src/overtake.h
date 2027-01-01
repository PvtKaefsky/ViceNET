// overtake_rules.h, asked of the game. For whoever drives you in a hurry (drive_car / cruise with ",rush"), nobody else.
#include "overtake_rules.h"
struct PassRun { bool only = false; Entity who; float began = 0.f; int side = 0; float ux = 0, uy = 0; uint64_t since = 0, at = 0, order = 0, rest = 0, shutAt = 0, freeAt = 0; int freeSide = 0; Vector3 there; uint64_t gave = 0; float asked = 0.f, from = 0.f, least = 0.f; int way = 0; bool slow = false; bool against = false; float row = 0.f; uint64_t home = 0, seen = 0, halt = 0; };  // slow: out of a queue, from standing (dash::leaves). freeAt: the lane on freeSide free since then
struct RushDrive { float most = 1000.f; uint64_t mostAt = 0; bool cornerTold = false; float bend = 0.f, wasH = 0.f; uint64_t wasAt = 0; Entity p, veh; Vector3 to; float stop = 5.f, speed = 0; bool wander = false; PassRun run; uint64_t next = 0; bool game = false; uint64_t easedAt = 0, easeLog = 0; bool calm = false, queue = false, manned = false, stands = false; float gap = 99.f; dash::Queue q; } g_rush;  // game: in the game's own getaway style

// read in this build of the game (0x3EB1B70): coords, which to count (1: the map), which not, out height, out material, out flags; 4 bytes each
constexpr uint64_t N_GROUND_MATERIAL = 0x004F7197441A49C1ull;  // _GET_GROUND_Z_AND_MATERIAL_FOR_3D_COORD
// what the ground is there (curbGround): road, not, or unknown (also: more than 1.6 m up or down from at.z)
char groundAt(const Vector3& at, uint32_t* mat = nullptr) {
    if (getGameVersion() != carhit::kBuild || !nativeOk(N_GROUND_MATERIAL)) return GROUND_UNKNOWN;
    alignas(16) float gz[4] = {}; alignas(16) uint32_t mt[4] = {}, fl[4] = {};
    if (!vh::invoke<bool>(N_GROUND_MATERIAL, v3(at.x, at.y, at.z + 0.8f), 1u, 0u, reinterpret_cast<Any>(gz), reinterpret_cast<Any>(mt), reinterpret_cast<Any>(fl))) return GROUND_UNKNOWN;
    if (mat) *mat = mt[0];
    if (gz[0] < at.z - 1.6f || gz[0] > at.z + 1.6f) return GROUND_UNKNOWN;
    return curbGround(mt[0]);
}
int g_passWay = dash::GAME_WAY;  // which way past somebody is tried first (dash::Way)
// the game's scripts give their getaway drivers 1.0 (37 of 41 times); with little of it the cruising style takes it easy (vehicledrivingstyles.meta: 1.5 m/s2
// at the most, 4 with much). on: that one; else whoever had it back to what a calm drive
// after you has. What they had before can't be asked
void dashNerve(const Entity& p, bool on) {
    static Entity bold;
    if (!nativeOk(N_DRIVER_AGGR) || (on && bold.valid() && bold == p) || (!on && !bold.valid())) return;
    if (bold.valid() && ENTITY::DOES_ENTITY_EXIST(bold)) vh::invoke<void>(N_DRIVER_AGGR, bold, 0.1f);
    bold = Entity{};
    if (on) { vh::invoke<void>(N_DRIVER_AGGR, p, 1.0f); if (nativeOk(N_DRIVER_ABILITY)) vh::invoke<void>(N_DRIVER_ABILITY, p, 1.0f); bold = p; }
}
bool passRay(const Vector3& a, const Vector3& b, const Entity& veh, bool all = false) {  // true: something there (map, cars, objects)
    constexpr uint64_t RAY = 0x5CE1AA79C886F927ull, RESULT = 0xAEF704E212175383ull;
    const int id = vh::invoke<int>(RAY, a, b, 1 | 2 | 16, veh, 7);
    if (!id) return all;  // all: the ground as well, and no answer: not seen
    alignas(16) uint64_t hit[2] = {0, 0}; alignas(16) float at[8] = {0}, nrm[8] = {0}; alignas(16) Entity ent;
    if (vh::invoke<int>(RESULT, id, reinterpret_cast<Any>(hit), reinterpret_cast<Any>(at), reinterpret_cast<Any>(nrm), reinterpret_cast<Any>(&ent), FALSE) != 2) return all;
    if (!(hit[0] & 0xFF)) return false;
    if (all) return true;
    return !(nrm[2] > 0.6f);  // the ground: a slope
}
// how steep the way is that the car stands on, metres up for each metre along (fx, fy: its nose); 0 when not known
float slopeOf(const Entity& veh, float& fx, float& fy) {
    fx = fy = 0.f;
    if (!nativeOk(0xA44F6468DBED263Full)) return 0.f;
    const Vector3 f = ENTITY::GET_ENTITY_FORWARD_VECTOR(veh);
    const float flat = __builtin_sqrtf(f.x * f.x + f.y * f.y);
    if (!(flat > 0.8f && flat < 1.1f && f.z > -0.6f && f.z < 0.6f)) return 0.f;
    fx = f.x / flat; fy = f.y / flat;
    return f.z / flat;
}
// the cars round there, as seen from veh along the direction (ux, uy); ids: whose they are
int passCars(const Entity& veh, const Entity& mine, const Vector3& c, float ux, float uy, pass::Car* out, Entity* ids, int most) {
    if (!nativeOk(N_NEARBY_VEHS)) return 0;
    alignas(16) uint64_t vb[8] = {};
    vh::invoke<void>(N_NEARBY_VEHS, PLAYER::PLAYER_PED_ID(), reinterpret_cast<Any>(vb));
    const uint64_t arr = vb[0];
    if (!readable(arr, 0x30)) return 0;
    const uint64_t* q = reinterpret_cast<const uint64_t*>(arr);
    const uint64_t count = carCount(q);
    if (count > 256 || !readable(arr + 0x28, size_t(count) * 16)) return 0;
    float fx, fy; const float slope = slopeOf(veh, fx, fy);
    int n = 0;
    auto add = [&](const Entity& v) {
        for (int i = 0; i < n; ++i) if (ids[i] == v) return;
        const Vector3 at = ENTITY::GET_ENTITY_COORDS(v, FALSE);
        const float dx = at.x - c.x, dy = at.y - c.y, dz = at.z - c.z;
        if (dx * dx + dy * dy > 120.f * 120.f || !dash::level(dz, slope, dx * fx + dy * fy, __builtin_sqrtf(dx * dx + dy * dy))) return;
        const float h = ENTITY::GET_ENTITY_HEADING(v);
        ids[n] = v;
        out[n++] = pass::Car{dx * ux + dy * uy, dx * uy - dy * ux, ENTITY::GET_ENTITY_SPEED(v) * (-fsin(h) * ux + fsin(h + 1.5707963f) * uy), v == mine};
        pass::Car& o = out[n - 1];
        const float hx = -fsin(h), hy = fsin(h + 1.5707963f), on = hx * ux + hy * uy;
        o.axis = dash::axis(hx * uy - hy * ux, on); o.facing = on < 0.f;
        o.side = ENTITY::GET_ENTITY_SPEED(v) * (hx * uy - hy * ux);
        o.empty = ENTITY::GET_ENTITY_SPEED(v) < 0.5f && nativeOk(N_SEAT_PED) && !vh::invoke<Entity>(N_SEAT_PED, v, -1).valid();
    };
    if (mine.valid() && mine != veh) add(mine);
    for (uint64_t k = 0; k < count && n < most; ++k) {  // those over 120 m away take no room
        Entity v; v.a = q[5 + k * 2]; v.b = q[6 + k * 2];
        if (v.valid() && v != veh && ENTITY::DOES_ENTITY_EXIST(v)) add(v);
    }
    return n;
}
// what shuts the lane beside, for the log line
enum LaneIs : uint32_t { LANE_UNASKED, LANE_FREE, LANE_BESIDE, LANE_CATCH_UP, LANE_BEHIND, LANE_NO_ROAD, LANE_THING };
constexpr uint32_t kWhyBrake = 1, kWhyCrossing = 2;  // why a getaway slows
void passLog(const char* what, float v, float ahead, uint32_t shut = 0, float asked = 0.f) {  // shut: why a lane is (LaneIs)
    char m[200] = "overtaking: "; appendS(m, sizeof m, what); appendS(m, sizeof m, ", km/h "); appendU(m, sizeof m, uint32_t(v * 3.6f));
    appendS(m, sizeof m, ", m to them "); appendU(m, sizeof m, uint32_t(ahead < 0 ? -ahead : ahead));
    static const char* const kShut[] = {"", "", "a car beside", "a car we'd be up with", "a car from behind", "no road there", "something there"};
    if (asked > 0.f) { appendS(m, sizeof m, ", km/h asked "); appendU(m, sizeof m, uint32_t(asked * 3.6f)); }
    if (shut >= 2 && shut <= 6) { appendS(m, sizeof m, ", shut: "); appendS(m, sizeof m, kShut[shut]); }
    logLine(m);
}
// the one in the way, far off: still the same one after a moment (dash::sure)
struct InWay { Entity who; uint64_t since = 0, seen = 0; } g_toPass, g_toBrake, g_cross, g_cutIn;
uint64_t stillSince(InWay& w, const Entity& who, uint64_t now) {
    if (w.who != who || now - w.seen > 400) { w.who = who; w.since = now; }
    w.seen = now;
    return now - w.since;
}
bool stillThere(InWay& w, const Entity& who, float ahead, float v, uint64_t now) { return dash::sure(true, stillSince(w, who, now), ahead, v); }
void passWas(const PassRun& r, uint64_t now) {  // which way that was, and how it went
    char m[120] = "overtaking: that was "; appendS(m, sizeof m, r.way == dash::GAME_WAY ? "the game's way" : "ours"); appendS(m, sizeof m, ", ms "); appendU(m, sizeof m, now - r.at);
    appendS(m, sizeof m, ", slowest km/h "); appendU(m, sizeof m, uint32_t(r.least * 3.6f)); logLine(m);
}
bool dashAlone();
// the side of the oncoming traffic (dash::agFree), right: where the middle of the lane of those standing is, m to our right. end: the last of them
// road all the way across to that lane, no verge nor kerb between: what the ground is made of
bool agRoad(const Vector3& c, float ux, float uy, float right, float end, float up) {
    const float on[4] = {5.f, 13.f, end, end + dash::kAgIn}, off[4] = {-0.3f, -0.5f, -1.f, -1.3f};
    for (float a : on) for (float o : off) { const float s = right + pass::kLane * o; if (groundAt(v3(c.x + ux * a + uy * s, c.y + uy * a - ux * s, c.z + up * a)) != GROUND_ROAD) return false; }
    return groundAt(v3(c.x + ux * on[3] + uy * right, c.y + uy * on[3] - ux * right, c.z + up * on[3])) == GROUND_ROAD;
}
// that lane, seen as far as len: four rays side by side, bumper high, piece by piece along the road's own height. Anything hit, or no road there: false; to: how far
bool agSeen(const Entity& veh, const Vector3& c, float ux, float uy, float right, float up, float len, float& to) {
    to = 0.f;
    if (getGameVersion() != carhit::kBuild || !nativeOk(N_GROUND_MATERIAL)) return false;
    const float mid = right - pass::kLane, step = 28.f, from = 4.f;
    auto at = [&](float a, float z, float& gz) {
        alignas(16) float g[4] = {}; alignas(16) uint32_t mt[4] = {}, fl[4] = {};
        if (!vh::invoke<bool>(N_GROUND_MATERIAL, v3(c.x + ux * a + uy * mid, c.y + uy * a - ux * mid, z + 1.5f), 1u, 0u, reinterpret_cast<Any>(g), reinterpret_cast<Any>(mt), reinterpret_cast<Any>(fl))) return false;
        gz = g[0];
        return g[0] > z - 3.f && g[0] < z + 1.5f && curbGround(mt[0]) == GROUND_ROAD;
    };
    float z0 = 0.f, a0 = from;
    if (!at(a0, c.z + up * a0, z0)) return false;
    float rise = up;
    for (; a0 < len;) {
        const float a1 = a0 + step < len ? a0 + step : len;
        float z1 = 0.f;
        if (!at(a1, z0 + rise * (a1 - a0), z1)) return false;
        for (int k = 0; k < 4; ++k) {
            const float s = mid - 1.5f + 1.f * float(k);
            if (passRay(v3(c.x + ux * a0 + uy * s, c.y + uy * a0 - ux * s, z0 + 0.7f), v3(c.x + ux * a1 + uy * s, c.y + uy * a1 - ux * s, z1 + 0.7f), veh, true)) return false;
        }
        rise = (z1 - z0) / (a1 - a0 > 1.f ? a1 - a0 : 1.f); z0 = z1; a0 = a1; to = a1;
    }
    return true;
}
// somebody standing far off yet: whoever drives on in the next lane, about as fast as we do, is gone by then
void rushGoesOn(pass::Car* c, int n, float v) { for (int i = 0; i < n; ++i) if (c[i].ahead > 12.f && v > 3.f && c[i].along > 0.85f * v) c[i].right = 99.f; }
// 103 to 54 km/h for one standing 1.9 m beside the way. Nobody on it, and off
// the road by what the ground is made of: not in the way. A car: only with all four corners off it
bool standsOff(const Entity& v, uint64_t now, float right, bool here) {
    struct Known { Entity v; uint64_t at = 0; bool off = false; };
    static Known known[48]; static int next = 0;
    for (auto& k : known) if (k.at && k.v == v && now - k.at < 4000) return k.off;
    const int cls = nativeOk(N_VEH_CLASS_E) ? vh::invoke<int>(N_VEH_CLASS_E, v) : -1;
    const Vector3 at = ENTITY::GET_ENTITY_COORDS(v, FALSE);
    bool off = groundAt(at) == GROUND_OFF;
    if (off && (cls < 0 || curbCarClass(cls))) {
        const float h = ENTITY::GET_ENTITY_HEADING(v), ux = -fsin(h), uy = fsin(h + 1.5707963f);
        for (int i = 0; i < 4 && off; ++i) {
            const float a = i & 1 ? 2.f : -2.f, s = i & 2 ? 0.95f : -0.95f;
            off = groundAt(v3(at.x + ux * a + uy * s, at.y + uy * a - ux * s, at.z)) == GROUND_OFF;
        }
    }
    const bool car = cls < 0 || curbCarClass(cls);
    if (!off && !car && nativeOk(N_POINT_ON_ROAD)) off = dash::asideOf(car, off, vh::invoke<bool>(N_POINT_ON_ROAD, at), here, right);
    known[next] = Known{v, now, off}; next = (next + 1) % 48;
    return off;
}
void leaveOff(pass::Car* c, const Entity* ids, int n, uint64_t now) {
    static uint64_t at = 0; static bool here = false;  // the ground under us, by the game
    if (now - at > 500) { at = now; here = g_rush.veh.valid() && nativeOk(N_POINT_ON_ROAD) && vh::invoke<bool>(N_POINT_ON_ROAD, ENTITY::GET_ENTITY_COORDS(g_rush.veh, FALSE)); }
    for (int i = 0; i < n; ++i) if (c[i].empty && c[i].ahead > 0.f && c[i].ahead < 80.f && pass::mag(c[i].right) < 30.f && standsOff(ids[i], now, c[i].right, here)) c[i].right = 99.f;
}
// the most to go now for the corner ahead (corner_rules.h, kRush), five times a second; up again by steps
float rushMostNow(const Entity& veh, float& turn, float& dist);
float rushCorner(uint64_t now) {
    if (!g_rush.p.valid() || !g_rush.veh.valid()) return 1000.f;
    if (now < g_rush.mostAt) return g_rush.most;
    g_rush.mostAt = now + 200;
    float turn = 0.f, dist = 0.f;
    const float to = rushMostNow(g_rush.veh, turn, dist), v = ENTITY::GET_ENTITY_SPEED(g_rush.veh);
    g_rush.most = to <= g_rush.most || g_rush.most > 45.f || g_rush.most + 0.8f >= to ? to : g_rush.most + 0.8f;
    if (g_rush.most > 45.f) g_rush.cornerTold = false;
    else if (!g_rush.cornerTold && v > to + 0.5f) {
        g_rush.cornerTold = true;
        char m[200] = "corner ahead: getaway, degrees "; appendU(m, sizeof m, uint32_t(turn * 57.29578f)); appendS(m, sizeof m, ", in m "); appendU(m, sizeof m, uint32_t(dist));
        appendS(m, sizeof m, ", km/h now "); appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, ", down to "); appendU(m, sizeof m, uint32_t(to * 3.6f)); logLine(m);
    }
    return g_rush.most;
}
float rushMost(const Entity& p, float v) { return g_rush.p.valid() && g_rush.p == p && g_rush.most < v ? g_rush.most : v; }
// about every 250 ms. true: on the way past somebody, no other drive order now; ended: that's just over, the usual order again
bool passStep(PassRun& r, const Entity& p, const Entity& veh, const Entity& mine, float want, uint64_t now, bool& ended, bool eager = false, float bend = 0.f) {  // eager: in the game's getaway style, at speed (dash::dodge)
    ended = false;
    const float v = ENTITY::GET_ENTITY_SPEED(veh);
    const bool early = g_rush.calm && g_rush.p == p;  // dash::kOff
    if (!r.side && (now < r.rest || !(r.slow || (eager ? v > (early ? 0.3f : dash::kCrawl - 1.f) : pass::heldUp(v, want))))) { r.since = 0; return false; }  // slow: standing in a queue, whatever the speed asked for
    constexpr uint64_t ON_ROAD = 0x03AC94F6EDA40B54ull;  // IS_POINT_ON_ROAD
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    if (r.side && !ENTITY::DOES_ENTITY_EXIST(r.who)) { r = PassRun{}; r.rest = now + 1000; ended = true; return false; }
    // the way of the road: ours to begin with, theirs while they drive along it
    const float h = ENTITY::GET_ENTITY_HEADING(veh);
    float ux = r.side ? r.ux : -fsin(h), uy = r.side ? r.uy : fsin(h + 1.5707963f);
    if (r.side && ENTITY::GET_ENTITY_SPEED(r.who) > 1.f) {
        const float wh = ENTITY::GET_ENTITY_HEADING(r.who), wx = -fsin(wh), wy = fsin(wh + 1.5707963f);
        if (wx * ux + wy * uy > 0.9f) { ux = r.ux = wx; uy = r.uy = wy; }
    }
    pass::Car cars[48]; Entity ids[48];
    int n = passCars(veh, mine, c, ux, uy, cars, ids, 48), b = -1;
    if (r.side) { for (int i = 0; i < n; ++i) if (ids[i] == r.who) b = i; }
    else {
        if (eager) {
            pass::Car on[48]; for (int i = 0; i < n; ++i) on[i] = cars[i];
            dash::way(on, n, bend);
            leaveOff(on, ids, n, now);
            b = dash::dodge(on, n, v, early); if (b < 0) b = dash::behind(on, n, v, dash::eagerFor(want, bend));
            if (b >= 0 && !stillThere(g_toPass, ids[b], on[b].ahead, v, now)) b = -1;
            if (b >= 0 && dash::inBend(cars[b], bend)) b = -1;
            if (b >= 0 && early && dashAlone() && !dash::stands(cars[b])) b = -1;  // whoever drives on: the game's passing
        } else b = pass::blocker(cars, n, v, want);
        if (b < 0) { r.since = 0; r.freeSide = 0; return false; }
        if (!r.since) r.since = now;
        if (!eager && now - r.since < 700) return false;
        const float bh = ENTITY::GET_ENTITY_HEADING(ids[b]), bx = -fsin(bh), by = fsin(bh + 1.5707963f);
        if (cars[b].along > 1.f && bx * ux + by * uy > 0.8f) {  // the road's way is theirs, not ours half turned out already
            const Entity who = ids[b]; ux = bx; uy = by;
            n = passCars(veh, mine, c, ux, uy, cars, ids, 48); b = -1;
            for (int i = 0; i < n; ++i) if (ids[i] == who) b = i;
        }
    }
    if (b < 0) { const bool was = r.side != 0; if (was) { if (eager) passWas(r, now); passLog("lost sight of them", v, 0.f); } r = PassRun{}; r.rest = now + 1000; ended = was; return false; }
    const float quick = r.against ? dash::kAgSpeed : r.slow ? dash::kOutSpeed : pass::faster(want, cars[b].along);
    // the lane's line runs beside them: a point on it, some way ahead
    float fx, fy; const float slope = slopeOf(veh, fx, fy);  // up or down with the road, or the look along the lane runs over things, or into the ground
    auto spot = [&](int side, float ahead) { const float s = cars[b].right + pass::kLane * float(side); return v3(c.x + ux * ahead + uy * s, c.y + uy * ahead - ux * s, c.z + slope * ahead * (ux * fx + uy * fy)); };
    char ground[2][6] = {"", ""};  // left, right: what the ground is made of, where the game said no road (dash::laneOfRoad)
    bool byCar = false; uint32_t shutWhy = 0;  // shut by a car, the last time asked; and why
    auto open = [&](int side) {
        pass::Car seen[48];  // from the middle of the lane they're in
        for (int i = 0; i < n; ++i) seen[i] = cars[i];
        if (eager) dash::way(seen, n, bend);  // along the bend: straight on, whoever comes round it isn't in the lane
        for (int i = 0; i < n; ++i) if (i != b) seen[i].right -= seen[b].right;
        seen[b].right = 0.f;
        if (early && dash::stands(cars[b])) rushGoesOn(seen, n, v);
        auto look = [&](float lanes, float ahead) {  // along the bend
            const float s = cars[b].right + pass::kLane * lanes + (eager ? dash::bentBy(bend, ahead) : 0.f);
            return v3(c.x + ux * ahead + uy * s, c.y + uy * ahead - ux * s, c.z + slope * ahead * (ux * fx + uy * fy));
        };
        const float sd = float(side);
        const Vector3 near = look(sd, 9.f), far = look(sd, 32.f);
        int shutBy = -1, why = 0;
        byCar = false;
        auto is = [&](uint32_t w) { shutWhy = w; return w == LANE_FREE; };
        if (!pass::laneFree(seen, n, b, side, v, quick, &shutBy, &why)) { byCar = true; return is(uint32_t(why)); }
        if (nativeOk(ON_ROAD) && !(vh::invoke<bool>(ON_ROAD, near) && vh::invoke<bool>(ON_ROAD, far))) {
            char* g = ground[side > 0];
            const Vector3 at[5] = {near, look(sd, 20.f), far, look(0.5f * sd, 9.f), look(0.5f * sd, 20.f)};
            for (int i = 0; i < 5; ++i) g[i] = groundAt(at[i]);
            if (!dash::laneOfRoad(g, 5)) return is(LANE_NO_ROAD);
        }
        return is(passRay(v3(near.x, near.y, near.z + 0.2f), v3(far.x, far.y, far.z + 0.2f), veh) ? LANE_THING : LANE_FREE);
    };
    // past them on the other side of the road: all of it so (dash::agFree)? why: what isn't
    auto other = [&](float end, const char** why) {
        pass::Car cs[48]; int k = 0; float lean = 0.f; int m = 1;
        for (int i = 0; i < n; ++i) { cs[k++] = cars[i]; if (pass::mag(cars[i].axis) < 0.05f && pass::mag(cars[i].right) < 9.f) { lean += 2.f * cars[i].axis; ++m; } }
        lean /= float(m);  // the road's way: ours and theirs, on average
        const float wx = ux + uy * lean, wy = uy - ux * lean, upw = slope * (ux * fx + uy * fy);
        float to = 0.f;
        static const char* const kWhy[] = {"", "too long a queue", "somebody crossing behind them", "somebody on it", "somebody coming", "somebody from behind on it"};
        const int not_ = dash::agWhy(cs, n, b, end); const float look = dash::agLook(end, r.against ? r.row : 0.f);
        *why = not_ ? kWhy[not_] : !agRoad(c, ux, uy, cars[b].right, end, upw) ? "no road across to it" :
               !agSeen(veh, c, wx, wy, cars[b].right, upw, look, to) ? "not seen far enough" : nullptr;
        if (*why) { static uint64_t s_log; if (now > s_log) { s_log = now + 5000; char t[200] = "overtaking: getaway, the other side of the road: no, "; appendS(t, sizeof t, *why); appendS(t, sizeof t, ", m seen "); appendU(t, sizeof t, uint32_t(to)); appendS(t, sizeof t, " of "); appendU(t, sizeof t, uint32_t(look)); logLine(t); } }
        return !*why;
    };
    if (!r.side) {
        const int one = eager ? dash::firstSide(cars[b].right) : r.slow ? 1 : -1;
        auto may = [&](int s) { return (!r.slow || dash::goesOurs(cars, n, b, s)) && open(s) && !(r.slow && ground[s > 0][0]); };  // out of a queue: only where the game says it's road
        int side = may(one) ? one : may(-one) ? -one : 0;
        r.against = false;
        if (!side && r.slow && early && g_rush.q.since && now - g_rush.q.since >= dash::kAgWait) {
            const char* why = nullptr;
            if (open(-1) && !ground[0][0] && other(dash::rowEnd(cars, n, b), &why)) {
                if (!r.seen) r.seen = now;
                if (now - r.seen < dash::kAgSure) return false;
                side = -1; r.against = true; r.row = dash::rowEnd(cars, n, b); r.home = r.halt = 0;
            } else r.seen = 0;
        } else r.seen = 0;
        if (eager) {
            if (!side || side != r.freeSide) { r.freeSide = side; r.freeAt = now; }
            if (side && now - r.freeAt < dash::kFreeMs) return false;
        }
        if (!side) { static uint64_t s_log; if (now > s_log) { s_log = now + 5000; passLog("held up, no lane free", v, cars[b].ahead, shutWhy);
            if (ground[0][0] || ground[1][0]) {
                uint32_t mat = 0; const char under[2] = {groundAt(c, &mat), 0};
                char m[200] = "overtaking: the game says no road; by the ground (r road, p not, ? unknown), left: "; appendS(m, sizeof m, ground[0][0] ? ground[0] : "-"); appendS(m, sizeof m, ", right: "); appendS(m, sizeof m, ground[1][0] ? ground[1] : "-");
                appendS(m, sizeof m, ", under us: "); appendS(m, sizeof m, under); appendS(m, sizeof m, " "); appendU(m, sizeof m, mat); logLine(m);
            } } return false; }
        if (r.only) return true;  // just asked: is there a way?
        if (ground[side > 0][0]) logLine("overtaking: that lane is road by the ground alone");
        r.side = side; r.ux = ux; r.uy = uy; r.who = ids[b]; r.at = now; r.order = 0; r.from = cars[b].right; r.least = r.began = v;
        r.way = eager && nativeOk(N_CRUISE_SPEED) ? g_passWay : int(dash::OUR_WAY);
        if (r.way == dash::GAME_WAY) passLog(side < 0 ? "past them on the left, the game's way" : "past them on the right, the game's way", v, cars[b].ahead, 0, quick);
        else passLog(side < 0 ? "past them on the left" : "past them on the right", v, cars[b].ahead, 0, quick);
    } else {
        if (eager) {
            const float ho = ENTITY::GET_ENTITY_HEADING(veh);  // our nose now; ux, uy: the lane's way
            const bool hold = dash::stands(cars[b]) && pass::mag(cars[b].right - r.from) < 0.5f * dash::kMoved;  // the nose alone tells nothing yet
            if (dash::late(cars[b], v, hold ? 0.f : v * (-fsin(ho) * uy - fsin(ho + 1.5707963f) * ux))) {
                passWas(r, now); g_passWay = 1 - r.way;
                passLog("not out from behind them in time: braking", v, cars[b].ahead, 0u, quick);
                r = PassRun{}; r.rest = now + 300; ended = true;
                return false;
            }
        }
        if (eager && dash::wrongWay(r.side, r.from, cars[b].right)) {
            if (!open(-r.side)) {
                passLog("it went the wrong way, no room there: back", v, cars[b].ahead, shutWhy, quick);
                r = PassRun{}; r.rest = now + 300; ended = true;
                return false;
            }
            r.side = -r.side; r.from = cars[b].right; r.gave = 0; r.order = 0; r.shutAt = 0;
            passLog(r.side < 0 ? "it went the other way: on the left then" : "it went the other way: on the right then", v, cars[b].ahead, 0u, quick);
        }
        if (v < r.least) r.least = v;
        if (r.way == dash::GAME_WAY && dash::wontGo(now - r.at, pass::mag(cars[b].right - r.from))) {
            passLog("the game's way doesn't take it out from behind them: ours", v, cars[b].ahead, 0u, quick);
            r.way = g_passWay = dash::OUR_WAY; r.order = 0; r.gave = 0; r.at = now;
        }
        if (r.against) {
            const float end = dash::rowEnd(cars, n, b);
            const char* why = nullptr;
            auto over = [&](const char* what) { passLog(what, v, cars[b].ahead, 0u, quick); r = PassRun{}; r.rest = now + 1000; ended = true; return false; };
            if (r.home) {  // past them: back in, by ourselves
                if (pass::mag(cars[b].right) < 1.2f || now - r.home > 4000) return over("past, back on our side");
            }
            else if (dash::agBack(cars[b].ahead, cars[b].right) && cars[b].along > 1.5f) return over("on the other side: they drive off, back");
            else if (dash::agBack(cars[b].ahead, cars[b].right) && !other(end, &why)) return over("on the other side: not free any more, back");
            if (dash::agMeets(cars, n, cars[b].right - (r.home ? 0.f : pass::kLane), (end > 0.f ? end : 0.f) + dash::kAgIn, v) && !r.home) {
                if (!r.halt) { r.halt = now; passLog("on the other side: somebody comes, stops", v, cars[b].ahead, 0u, quick); brakeStop(p, veh, 1000); }
                else if (now - r.halt > 900) r.halt = 0;
                r.order = now + 300;
                if (now - r.at > 20000) return over("on the other side: they don't get by, as usual");
                return true;
            }
            r.halt = 0;
        }
        bool free = r.against || open(r.side);
        if (free) r.shutAt = 0;
        else if (eager || r.slow) { if (!r.shutAt) r.shutAt = now; free = now - r.shutAt < (byCar ? dash::kShutCarMs : dash::kShutMs); }
        pass::End e = r.home ? pass::GOING : pass::over(cars[b].ahead, free, r.against ? 0 : now - r.at);
        if (e == pass::PAST && early) for (int i = 0; i < n; ++i)  // a row of them standing: not back in between
            if (i != b && dash::stands(cars[i]) && cars[i].ahead > -7.f && cars[i].ahead < (r.against ? dash::kAgGap - 7.f : 30.f) && pass::mag(cars[i].right - cars[b].right) < 1.7f) {
                passLog("past, and the next one standing there", v, cars[i].ahead, 0u, quick);
                r.who = ids[i]; r.at = now; r.shutAt = 0; b = i; e = pass::GOING; break;
            }
        if (e == pass::PAST && r.against) { r.home = now; r.order = 0; e = pass::GOING; }
        if (e != pass::GOING) {
            if (eager) {
                passWas(r, now);
                if (e == pass::PAST) g_passWay = r.way; else if (e != pass::SHUT) g_passWay = 1 - r.way;
            }
            passLog(e == pass::PAST ? "past" : e == pass::SHUT ? "the lane isn't free any more: back" : "took too long: as usual", v, cars[b].ahead, e == pass::SHUT ? shutWhy : 0u, quick);
            r = PassRun{}; r.rest = now + (e == pass::PAST ? (eager ? 100 : 500) : eager ? 300 : 3000); ended = true;
            return false;
        }
    }
    if (now >= r.order) {  // straight there, as parkAt; round things instead of braking for them
        r.order = now + (eager ? 100 : r.slow ? 250 : 600);
        float ask = eager ? dash::outAt(cars[b], v, quick) : r.slow && !dash::outYet(cars[b].right) ? dash::kOutTurn : quick;
        if (eager && dash::stands(cars[b])) ask = dash::outStanding(ask, cars[b], (r.from - cars[b].right) * float(r.side), r.began);
        if (eager && g_rush.p == p) { const float most = rushCorner(now); if (ask > most) ask = most; }
        if (r.way == dash::GAME_WAY && eager) {  // the drive goes on along its route
            if (!r.gave) { r.gave = now; r.asked = 0.f; }
            if (pass::mag(ask - r.asked) > 0.5f) { vh::invoke<void>(N_CRUISE_SPEED, p, ask); r.asked = ask; }
            return true;
        }
        float to = 1.4f * v; if (to < 18.f) to = 18.f; if (to > 45.f) to = 45.f;
        if (r.slow) to = dash::outAim(cars[b].right, v);
        Vector3 there = spot(r.home ? 0 : r.side, r.home ? 9.f : to);
        if (r.slow && !r.home) { const float s = dash::outWide(cars[b].right) * float(r.side); there.x += uy * s; there.y -= ux * s; }
        if (eager) {
            to = dash::aimBehind(v, v - cars[b].along); there = spot(r.side, to);
            const float k = dash::reach(to); there.x = c.x + (there.x - c.x) * k; there.y = c.y + (there.y - c.y) * k;
            const float ox = r.there.x - c.x, oy = r.there.y - c.y, nx = (there.x - c.x) / dash::kFar, ny = (there.y - c.y) / dash::kFar;
            if (r.gave && !dash::again(now - r.gave, ox * ny - oy * nx, ox * nx + oy * ny) && nativeOk(N_CRUISE_SPEED)) {  // it leads there still: the speed at most
                if (pass::mag(ask - r.asked) > 0.5f) { vh::invoke<void>(N_CRUISE_SPEED, p, ask); r.asked = ask; }
                return true;
            }
            r.there = there; r.gave = now; r.asked = ask;
        }
        vh::invoke<void>(N_DRIVE_TO_COORD, p, veh, there, ask, 1, 0u, int(eager ? dash::kPast : r.slow ? dash::kPast | 2u | 4u | 8u : dash::kPast | 4u | 8u), 2.f, eager ? dash::kFar * 2.f : 100.f);  // the last: straight there from that far off
        PED::SET_PED_KEEP_TASK(p, TRUE);
    }
    return true;
}

// plugins\ViceNet\getaway-game-off.txt (empty): getaways in our own style again, also one going on; looked at once in 2 s at most
bool dashOn() {
    static uint64_t next = 0; static bool on = true;
    const uint64_t now = GetTickCount64();
    if (now >= next) {
        next = now + 2000;
        char f[600]; scpy(f, g_dir, sizeof f); appendS(f, sizeof f, "ViceNet\\getaway-game-off.txt");
        on = GetFileAttributesA(f) == INVALID_FILE_ATTRIBUTES;
    }
    return on;
}
bool dashFor(const Entity& p, const Entity& veh, bool wander, float speed) {
    if (!dash::rolls(wander, g_rush.p.valid() && g_rush.p == p && g_rush.veh == veh && g_rush.game, ENTITY::GET_ENTITY_SPEED(veh))) return false;
    const int cls = nativeOk(N_VEH_CLASS_E) ? vh::invoke<int>(N_VEH_CLASS_E, veh) : -1;
    return dash::use(dashOn(), PED::GET_VEHICLE_PED_IS_USING(PLAYER::PLAYER_PED_ID(), FALSE) == veh, cls >= 0 && !(cls >= 14 && cls <= 16) && cls != 21, speed);
}
void dashLog(const Entity& p, const Entity& veh, bool game, float speed) {
    char m[150] = "overtaking: getaway, "; appendS(m, sizeof m, game ? "the game's own style" : "our style"); appendS(m, sizeof m, ", km/h asked ");
    appendU(m, sizeof m, uint32_t(dash::pace(game, speed) * 3.6f)); appendS(m, sizeof m, ", going "); appendU(m, sizeof m, uint32_t(ENTITY::GET_ENTITY_SPEED(veh) * 3.6f));
    appendS(m, sizeof m, " #"); appendU(m, sizeof m, p.b & 0xFFFF); logLine(m);
}
constexpr uint32_t kInQueue = 1u | 2u | 32u;  // stop for cars and people, round things; no lane changes, no short cuts
// the order in a hurry: driving round with no place to go to, or there
void rushOrder(const Entity& p, const Entity& veh, bool wander, const Vector3& to, float stop, float speed, bool game) {
    const float v = g_rush.veh == veh ? rushMost(p, dash::pace(game, speed)) : dash::pace(game, speed);
    const bool queue = g_rush.queue && g_rush.p == p && g_rush.veh == veh;  // rushQueue: stops behind cars, goes round none
    if (wander) TASK::TASK_VEHICLE_DRIVE_WANDER(p, veh, v, queue ? kInQueue : game ? dash::kStyle : kFlee, FALSE);
    else vh::invoke<void>(N_DRIVE_TO_COORD, p, veh, to, v, 1, 0u, int(queue ? kInQueue : game ? dash::kStyle : kRushYou), stop, -1.f);
}

// in the game's style: slower for the one right ahead (dash::ease), and the usual again half a second after there's nobody
// passing: on the way past somebody: only for who comes across or cuts in. true: it slows down
// plugins\ViceNet\getaway-helped.txt (empty): the script passes people and slows down early for them, as before; looked at once in 2 s, also with a getaway going on
bool dashAlone() {
    static uint64_t next = 0; static bool alone = true, told = false;
    const uint64_t now = GetTickCount64();
    if (now >= next) {
        next = now + 2000;
        char f[600]; scpy(f, g_dir, sizeof f); appendS(f, sizeof f, "ViceNet\\getaway-helped.txt");
        const bool was = alone; alone = GetFileAttributesA(f) == INVALID_FILE_ATTRIBUTES;
        if (!told || was != alone) { told = true; logLine(alone ? "overtaking: getaways: the game does the passing: past them, else round them, else behind them with room to brake" : "overtaking: getaways: helped by the script, as before"); }
    }
    return alone;
}
bool rushEase(uint64_t now, bool passing) {
    const bool alone = dashAlone();
    if (!nativeOk(N_CRUISE_SPEED)) return false;
    const float v = ENTITY::GET_ENTITY_SPEED(g_rush.veh);
    float to = 0.f; Entity who; uint32_t why = kWhyBrake;
    if (v > 0.3f) {
        const float h = ENTITY::GET_ENTITY_HEADING(g_rush.veh);
        pass::Car cars[48]; Entity ids[48];
        const int n = passCars(g_rush.veh, Entity{}, ENTITY::GET_ENTITY_COORDS(g_rush.veh, FALSE), -fsin(h), fsin(h + 1.5707963f), cars, ids, 48);
        pass::Car all[48]; for (int i = 0; i < n; ++i) all[i] = cars[i];
        leaveOff(cars, ids, n, now);
        bool off[48]; for (int i = 0; i < n; ++i) off[i] = cars[i].right != all[i].right;
        // whoever comes across: the one it takes most for, still so after a moment (or it's nearly there)
        int over = -1; float most = 0.f, slow = 0.f;
        for (int i = 0; i < n; ++i) { float t = 0.f; const float a = dash::cross(cars[i], v, g_rush.bend, t); if (a > most) { most = a; slow = t; over = i; } }
        // slowed down for somebody already: no faster until they're out of the way
        if (over < 0 && g_cross.who.valid() && now - g_cross.seen <= 400) for (int i = 0; i < n; ++i)
            if (ids[i] == g_cross.who && dash::holds(cars[i], v, g_rush.bend)) { g_cross.seen = now; if (g_rush.easedAt) { to = v < dash::kCreep ? dash::kCreep : v; who = ids[i]; why = kWhyBrake | kWhyCrossing; } }
        if (over >= 0 && (stillSince(g_cross, ids[over], now) >= 200 || most > 7.f)) { to = dash::soft(v, slow, most); who = ids[over]; why = kWhyBrake | kWhyCrossing; }
        // into our lane from the one beside
        int cut = -1;
        for (int i = 0; i < n; ++i) if (dash::cutsIn(cars[i], g_rush.bend) && (cut < 0 || cars[i].ahead < cars[cut].ahead)) cut = i;
        const bool in = cut >= 0 && stillSince(g_cutIn, ids[cut], now) >= 200;
        float heads[48]; bool head[48];  // an empty one we're driving at, bend or no bend
        for (int i = 0; i < n; ++i) head[i] = !off[i] && dash::headsFor(cars[i], g_rush.bend, v, heads[i]);
        dash::way(cars, n, g_rush.bend); dash::way(all, n, g_rush.bend);
        if (in) cars[cut].right = 0.f;
        // us into theirs: where each was, every 0.1 s
        if (alone && !passing) {
            struct Was { Entity who; float right; uint64_t at, since; };
            static Was was[48]; static int wasN = 0; static Entity told; Was is[48];
            for (int i = 0; i < n; ++i) {
                is[i] = Was{ids[i], cars[i].right, now, 0};
                if (in && i == cut) continue;
                for (int j = 0; j < wasN; ++j) if (was[j].who == ids[i]) {
                    if (now - was[j].at < 50) { is[i] = was[j]; break; }
                    if (head[i] || dash::mergesInto(cars[i], was[j].right, float(now - was[j].at) * 0.001f, v)) is[i].since = was[j].since ? was[j].since : now;
                    if (is[i].since && now - is[i].since >= dash::kMergeMs) {
                        const bool hid = head[i] && pass::mag(cars[i].right) > dash::ours(cars[i]);
                        if (told != ids[i] && (hid || !head[i])) { told = ids[i]; char m[200] = "overtaking: getaway, "; appendS(m, sizeof m, head[i] ? "at an empty one, whatever the bend, km/h " : "into a lane with somebody in it, km/h "); appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, ", m to them "); appendU(m, sizeof m, uint32_t(cars[i].ahead)); appendS(m, sizeof m, ", they km/h "); appendU(m, sizeof m, uint32_t(pass::mag(cars[i].along) * 3.6f)); appendS(m, sizeof m, cars[i].right < 0.f ? ", dm to the left " : ", dm to the right "); appendU(m, sizeof m, uint32_t(pass::mag(cars[i].right) * 10.f)); logLine(m); }
                        if (hid || !head[i]) cars[i].right = head[i] ? heads[i] : 0.f;
                    }
                    break;
                }
            }
            for (int i = 0; i < n; ++i) was[i] = is[i];
            wasN = n;
        }
        if (passing) for (int i = 0; i < n; ++i) if (!in || i != cut) cars[i].right = 99.f;  // the lane itself is looked at by passStep
        int one = -1;
        float t = 0.f; bool free = false;
        if (alone) {
            // whoever is right ahead: do they brake?
            static Entity lead; static float leadW = 0.f, leadA = 0.f; static uint64_t leadAt = 0;
            int near = -1; for (int i = 0; i < n; ++i) if (cars[i].ahead >= 3.f && pass::mag(cars[i].right) <= dash::ours(cars[i]) && (near < 0 || cars[i].ahead < cars[near].ahead)) near = i;
            if (near >= 0) {
                const float w = cars[near].along, dt = float(now - leadAt) * 0.001f;
                if (ids[near] == lead && dt < 0.5f) { if (dt > 0.03f) { leadA = 0.5f * leadA + 0.5f * (w - leadW) / dt; leadW = w; leadAt = now; } }
                else { lead = ids[near]; leadW = w; leadA = 0.f; leadAt = now; }
                if (leadA < -1.f && w > 0.f) cars[near].slowing = leadA < -9.f ? 9.f : -leadA;
            }
            const Vector3 me = ENTITY::GET_ENTITY_COORDS(g_rush.veh, FALSE);
            float fx, fy; const float slope = slopeOf(g_rush.veh, fx, fy), ux = -fsin(h), uy = fsin(h + 1.5707963f), quick = dash::pace(true, g_rush.speed);
            auto road = [&](float s, float a) {  // along the bend: road, by the game or by the ground
                s += dash::bentBy(g_rush.bend, a);
                const Vector3 q = v3(me.x + ux * a + uy * s, me.y + uy * a - ux * s, me.z + slope * a);
                return (nativeOk(N_POINT_ON_ROAD) && vh::invoke<bool>(N_POINT_ON_ROAD, q)) || groundAt(q) == GROUND_ROAD;
            };
            int side = 0, choice = 0;
            static dash::Run run; static Entity runBy; static int runSide = 0;
            bool ran = false; int no[2] = {0, 0};  // why not past them on the left, on the right
            auto round = [&](int i) -> int {
                if (g_rush.queue || (g_rush.calm && dash::stands(cars[i]))) return dash::NOBODY;
                const int first = dash::firstSide(cars[i].right);
                const bool moves = cars[i].along > 2.f, on = i == near && ids[i] == runBy && run.since;  // under way: only what's in the lane counts, not the time left
                auto go = [&](bool open) { if (i != near || !moves) return false; ran = true; const bool y = dash::running(run, ids[i] == runBy, open, cars[i].right, cars[i].ahead, cars[i].along, now); runBy = ids[i]; return y; };
                if (i == near) no[0] = no[1] = 0;
                auto shut = [&](int sd, int why) { if (i == near && !no[sd > 0]) no[sd > 0] = why; };
                int held = 0, swerve = 0;  // free, but no run-up there
                for (int what = dash::GO_PAST; what <= dash::SWERVE && !held && !swerve; ++what) for (int k = 0; k < 2; ++k) {
                    const int sd = k ? -first : first;
                    if (!dash::inTime(cars[i], sd, v) && !(on && what == dash::GO_PAST)) { shut(sd, 1); continue; }
                    const float mid = cars[i].right + (what == dash::GO_PAST ? pass::kLane : dash::kRoom) * float(sd), out = mid + 0.9f * float(sd);
                    if (what == dash::GO_PAST) {
                        pass::Car seen[48]; for (int j = 0; j < n; ++j) { seen[j] = cars[j]; if (off[j]) seen[j].right = all[j].right; seen[j].right -= cars[i].right; }  // not braked for, but no driving over it either
                        int why = 0; if (!pass::laneFree(seen, n, i, sd, v, pass::faster(quick, cars[i].along), nullptr, &why)) { shut(sd, why); continue; }
                    } else {
                        pass::Car seen[48]; for (int j = 0; j < n; ++j) { seen[j] = cars[j]; if (off[j]) seen[j].right = all[j].right; }
                        if (!dash::roomBeside(seen, n, i, mid, v)) continue;
                    }
                    if (!road(out, 0.5f * cars[i].ahead) || !road(out, cars[i].ahead) || !road(out, cars[i].ahead + 8.f)) { shut(sd, 5); continue; }
                    if (what == dash::SWERVE) { swerve = sd; break; }
                    if (moves && !dash::runBend(cars[i], g_rush.bend) && dash::noneComing(cars, n, sd, cars[i].right, v)) { side = runSide = sd; return go(true) ? dash::RUN : dash::GO_PAST; }
                    if (moves) shut(sd, dash::runBend(cars[i], g_rush.bend) ? 6 : 7);
                    if (!held) held = sd;
                }
                // under way, and the whole lane isn't free in this reading (the nose a degree or two off), but room beside them there is: on
                if (go(on && swerve == runSide && dash::noneComing(cars, n, runSide, cars[i].right, v))) { side = runSide; return dash::RUN; }
                side = held ? held : swerve;
                return held ? dash::GO_PAST : swerve ? dash::SWERVE : dash::NOBODY;
            };
            t = dash::decide(cars, n, v, quick, round, &one, &choice, g_rush.calm);
            free = choice == dash::GO_PAST || choice == dash::SWERVE;
            if (!ran && run.since && now - run.open > 1000) run.since = 0;
            static Entity last; static int was = 0; static uint64_t said = 0;
            if (one >= 0 && (ids[one] != last || choice != was) && now - said > 700) {
                last = ids[one]; was = choice; said = now;
                char m[300] = "overtaking: getaway, "; appendS(m, sizeof m, choice == dash::GO_PAST ? "1 past them" : choice == dash::SWERVE ? "2 round them" : "3 behind them");
                if (choice != dash::SLOW) appendS(m, sizeof m, side < 0 ? " on the left" : " on the right");
                if (run.since) appendS(m, sizeof m, ", run-up");
                appendS(m, sizeof m, ", km/h "); appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, ", m to them "); appendU(m, sizeof m, uint32_t(cars[one].ahead)); appendS(m, sizeof m, ", they km/h "); appendU(m, sizeof m, uint32_t(pass::mag(cars[one].along) * 3.6f));
                static const char* const kNo[] = {"", "no time", "a car beside", "a car ahead", "one from behind", "no road", "a bend", "one coming"};
                if (!run.since) for (int k = 0; k < 2; ++k) if (no[k] > 0 && no[k] < 8) { appendS(m, sizeof m, k ? ", right: " : ", left: "); appendS(m, sizeof m, kNo[no[k]]); }
                if (t > 0.f) { appendS(m, sizeof m, ", asked "); appendU(m, sizeof m, uint32_t(t * 3.6f)); }
                logLine(m);
            }
        } else if (!alone && v > dash::kSlow + 0.5f) t = dash::ease(cars, n, v, &one);
        if (t > 0.f && one >= 0 && (stillThere(g_toBrake, ids[one], cars[one].ahead, v, now) || (alone && t >= v))) {
            if (!alone) t = dash::soft(v, t, dash::need(cars[one], v));
            if (!(to > 0.f) || t < to) { to = t; who = ids[one]; why = one == cut ? kWhyBrake | kWhyCrossing : alone && t >= v && free ? 0u : kWhyBrake; }  // the slower of the two
        }
    }
    if (const float most = rushCorner(now); most < (to > 0.f ? to : passing ? 0.f : dash::pace(g_rush.game, g_rush.speed))) { to = most; who = Entity{}; why = 0; }
    if (to > 0.f) {
        vh::invoke<void>(N_CRUISE_SPEED, g_rush.p, to);
        if (!g_rush.easedAt && (why & kWhyBrake) && now >= g_rush.easeLog) {
            g_rush.easeLog = now + 3000;
            char m[360] = "overtaking: getaway, slowing for "; appendS(m, sizeof m, (why & kWhyCrossing) ? "one coming across" : "the one ahead");
            if (nativeOk(N_VEH_CLASS_E)) { appendS(m, sizeof m, " (class "); appendU(m, sizeof m, uint32_t(vh::invoke<int>(N_VEH_CLASS_E, who))); appendS(m, sizeof m, vh::invoke<Entity>(N_SEAT_PED, who, -1).valid() ? ")" : ", nobody in it)"); }
            appendS(m, sizeof m, ", km/h "); appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, " to "); appendU(m, sizeof m, uint32_t(to * 3.6f));
            if (ENTITY::DOES_ENTITY_EXIST(who)) {  // how near they were by then, and how fast
                const Vector3 a = ENTITY::GET_ENTITY_COORDS(g_rush.veh, FALSE), b = ENTITY::GET_ENTITY_COORDS(who, FALSE);
                const float dx = b.x - a.x, dy = b.y - a.y;
                appendS(m, sizeof m, ", m between: "); appendU(m, sizeof m, uint32_t(__builtin_sqrtf(dx * dx + dy * dy)));
                appendS(m, sizeof m, ", they km/h "); appendU(m, sizeof m, uint32_t(ENTITY::GET_ENTITY_SPEED(who) * 3.6f));
                const float h = ENTITY::GET_ENTITY_HEADING(g_rush.veh), side = dx * fsin(h + 1.5707963f) + dy * fsin(h);  // off our nose, not our lane
                appendS(m, sizeof m, side < 0.f ? ", dm to the left " : ", dm to the right "); appendU(m, sizeof m, uint32_t(pass::mag(side) * 10.f));
                float turned = (ENTITY::GET_ENTITY_HEADING(who) - h) * 57.29578f; if (turned > 180.f) turned -= 360.f; if (turned < -180.f) turned += 360.f;
                appendS(m, sizeof m, turned < 0.f ? ", its nose deg right " : ", its nose deg left "); appendU(m, sizeof m, uint32_t(pass::mag(turned)));
                appendS(m, sizeof m, g_rush.bend < 0.f ? ", we bend left /km " : ", we bend right /km "); appendU(m, sizeof m, uint32_t(pass::mag(g_rush.bend) * 1000.f));
            }
            logLine(m);
        }
        g_rush.easedAt = now;
        return true;
    }
    if (!passing && g_rush.easedAt && now - g_rush.easedAt > 500) {
        g_rush.easedAt = 0;
        vh::invoke<void>(N_CRUISE_SPEED, g_rush.p, dash::pace(true, g_rush.speed));
    }
    return false;
}
// whoever drives you: the order that's going on, given again once they're past
void rushSet(const Entity& p, const Entity& veh, bool wander, const Vector3& to, float stop, float speed, bool game) {
    if (!(g_rush.p.valid() && g_rush.p == p && g_rush.game == game) && PED::GET_VEHICLE_PED_IS_USING(PLAYER::PLAYER_PED_ID(), FALSE) == veh) dashLog(p, veh, game, speed);
    const bool same = g_rush.p.valid() && g_rush.p == p && g_rush.veh == veh, queue = same && g_rush.queue;
    const dash::Queue q = same ? g_rush.q : dash::Queue{};
    const float most = same ? g_rush.most : 1000.f; const bool cornerTold = same && g_rush.cornerTold;
    PassRun run;  // the same drive told again, every 12 s: on the way past somebody, that goes on
    if (g_rush.p.valid() && g_rush.p == p && g_rush.veh == veh) { run = g_rush.run; run.order = 0; run.gave = 0; }
    g_rush = RushDrive{}; g_rush.most = most; g_rush.cornerTold = cornerTold; g_rush.run = run; g_rush.p = p; g_rush.veh = veh; g_rush.wander = wander; g_rush.to = to; g_rush.stop = stop; g_rush.speed = speed; g_rush.game = game; g_rush.queue = queue; g_rush.q = q; g_rush.calm = queue;
}
void rushDrop(const Entity& p) { if (g_rush.p.valid() && g_rush.p == p) { g_rush = RushDrive{}; dashNerve(p, false); } }
float rushPace(const Entity& p, float v) { if (!(g_rush.p.valid() && g_rush.p == p)) return v; g_rush.speed = v; return rushMost(p, dash::pace(g_rush.game, v)); }  // the speed to ask for
// Speed lost faster than any brake does it: who was right by, and
// where: m on and m aside, off our nose and (lane) as the brake reckons it. For the log only
void rushHit(uint64_t now, float v) {
    static float was = 0.f; static uint64_t at = 0, next = 0; static Entity veh;
    const bool hit = veh == g_rush.veh && now - at <= 160 && now >= next && was - v > 0.025f * float(now - at) + 1.f;  // over 25 m/s2
    const float before = was; was = v; at = now; veh = g_rush.veh;
    if (!hit) return;
    next = now + 2000;
    const float h = ENTITY::GET_ENTITY_HEADING(veh);
    pass::Car cars[48], lane[48]; Entity ids[48];
    const int n = passCars(veh, Entity{}, ENTITY::GET_ENTITY_COORDS(veh, FALSE), -fsin(h), fsin(h + 1.5707963f), cars, ids, 48);
    for (int i = 0; i < n; ++i) lane[i] = cars[i];
    dash::way(lane, n, g_rush.bend);
    char m[300] = "overtaking: getaway, hit something, km/h "; appendU(m, sizeof m, uint32_t(before * 3.6f)); appendS(m, sizeof m, " to "); appendU(m, sizeof m, uint32_t(v * 3.6f));
    appendS(m, sizeof m, g_rush.run.side ? ", going past" : g_rush.easedAt ? ", braking" : ", just driving");
    auto num = [&](const char* w, float x) { appendS(m, sizeof m, w); if (x < 0.f) appendS(m, sizeof m, "-"); appendU(m, sizeof m, uint32_t(pass::mag(x) + 0.5f)); };
    bool told[48] = {};
    for (int k = 0; k < 3; ++k) {
        int b = -1; float best = 15.f * 15.f;
        for (int i = 0; i < n; ++i) { const float d = cars[i].ahead * cars[i].ahead + cars[i].right * cars[i].right; if (!told[i] && d < best) { best = d; b = i; } }
        if (b < 0) break;
        told[b] = true;
        num(" | m on ", cars[b].ahead); num(", dm right ", cars[b].right * 10.f); num(", lane dm ", lane[b].right * 10.f); num(", km/h ", ENTITY::GET_ENTITY_SPEED(ids[b]) * 3.6f);
        appendS(m, sizeof m, cars[b].empty ? ", empty" : cars[b].facing ? ", facing us" : "");
    }
    logLine(m);
}
// whoever goes round cars out of a jam: the speed by who's right in front (dash::creep). You're driven by one; those after you may be at it too
struct AroundDrive { Entity p, veh; float want = 0.f, asked = 0.f; uint64_t next = 0, until = 0; bool told = false; } g_around[4];
void aroundDrop(const Entity& p) { for (auto& a : g_around) if (a.p.valid() && a.p == p) a = AroundDrive{}; }
void aroundSet(const Entity& p, const Entity& veh, float v) {
    aroundDrop(p);
    AroundDrive* s = &g_around[0];
    for (auto& a : g_around) if (!a.p.valid()) { s = &a; break; } else if (a.until < s->until) s = &a;
    *s = AroundDrive{}; s->p = p; s->veh = veh; s->want = s->asked = v; s->until = nowMs() + 60000;
}
void aroundPace(const Entity& p, float v) { for (auto& a : g_around) if (a.p.valid() && a.p == p) { a.want = v; a.asked = v; } }
void aroundTick(uint64_t now) {
    for (auto& a : g_around) {
        if (!a.p.valid() || now < a.next) continue;
        a.next = now + 100;
        if (now > a.until || !nativeOk(N_CRUISE_SPEED) || !nativeOk(N_SEAT_PED) || !ENTITY::DOES_ENTITY_EXIST(a.p) || !ENTITY::DOES_ENTITY_EXIST(a.veh) ||
            vh::invoke<Entity>(N_SEAT_PED, a.veh, -1) != a.p) { a = AroundDrive{}; continue; }
        if (backingOut(a.veh)) continue;
        const float v = ENTITY::GET_ENTITY_SPEED(a.veh), h = ENTITY::GET_ENTITY_HEADING(a.veh);
        pass::Car cars[48]; Entity ids[48];
        const int n = passCars(a.veh, Entity{}, ENTITY::GET_ENTITY_COORDS(a.veh, FALSE), -fsin(h), fsin(h + 1.5707963f), cars, ids, 48);
        const float to = dash::creep(cars, n, v, a.want);
        if (to == a.asked || (pass::mag(to - a.asked) < 0.4f && to != a.want)) continue;
        vh::invoke<void>(N_CRUISE_SPEED, a.p, to); a.asked = to;
        if (!a.told && to < a.want - 1.f) {
            a.told = true;
            char m[140] = "overtaking: round the cars, slower for the one right ahead, km/h "; appendU(m, sizeof m, uint32_t(v * 3.6f)); appendS(m, sizeof m, " to "); appendU(m, sizeof m, uint32_t(to * 3.6f)); logLine(m);
        }
    }
}
// ",stuck" as well: the light hasn't changed for long, no more waiting for it (jam.go)
bool rushStuck(const char* q) { for (; q && *q; ++q) if (q[0] == ',' && q[1] == 's' && q[2] == 't' && q[3] == 'u') return true; return false; }
// backing up to get out of a queue, or about to turn out: the same drive told again waits
bool rushBacks(const Entity& p) { return g_rush.p.valid() && g_rush.p == p && g_rush.q.back; }
// somebody on foot right behind?
bool footBehind(const Entity& veh, float metres) {
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    const float h = ENTITY::GET_ENTITY_HEADING(veh), ux = -fsin(h), uy = fsin(h + 1.5707963f);
    for (int i = 0; i < g_pedCount; ++i) {
        if (!ENTITY::DOES_ENTITY_EXIST(g_peds[i]) || PED::IS_PED_IN_ANY_VEHICLE(g_peds[i], FALSE, FALSE, FALSE)) continue;
        const Vector3 at = ENTITY::GET_ENTITY_COORDS(g_peds[i], FALSE); const float dx = at.x - c.x, dy = at.y - c.y;
        if (pass::mag(at.z - c.z) < 2.5f && dash::underneath(-(dx * ux + dy * uy), dx * uy - dy * ux, metres)) return true;
    }
    return false;
}
// ",calm" in the order: nobody is after you
bool rushCalm(const char* q) { for (; q && *q; ++q) if (q[0] == ',' && q[1] == 'c' && q[2] == 'a' && q[3] == 'l') return true; return false; }
// behind people who stand and wait? (dash::queued)
bool rushQueue(uint64_t now, float v) {
    constexpr uint64_t LIGHTS = 0xA6F8F9EADD35F464ull;  // IS_VEHICLE_STOPPED_AT_TRAFFIC_LIGHTS
    g_rush.manned = g_rush.stands = false;
    if (!g_rush.calm) return false;
    const float h = ENTITY::GET_ENTITY_HEADING(g_rush.veh), ux = -fsin(h), uy = fsin(h + 1.5707963f);
    pass::Car cars[48]; Entity ids[48];
    const int n = passCars(g_rush.veh, Entity{}, ENTITY::GET_ENTITY_COORDS(g_rush.veh, FALSE), ux, uy, cars, ids, 48);
    const bool can = nativeOk(LIGHTS);
    bool lit = can && v < 1.f && vh::invoke<bool>(LIGHTS, g_rush.veh);
    int near = -1;
    for (int i = 0; i < n; ++i) {
        const float ih = ENTITY::GET_ENTITY_HEADING(ids[i]), along = -fsin(ih) * ux + fsin(ih + 1.5707963f) * uy;
        if (!lit && can && lightNear(cars[i].ahead, cars[i].right, along)) lit = vh::invoke<bool>(LIGHTS, ids[i]);
        if (queueAhead(cars[i].ahead, cars[i].right, along) && (near < 0 || cars[i].ahead < cars[near].ahead)) near = i;
    }
    if (near >= 0 && !vh::invoke<Entity>(N_SEAT_PED, ids[near], -1).valid()) near = -1;
    g_rush.manned = near >= 0 && cars[near].ahead < dash::kNear && now >= g_rush.q.over;
    g_rush.gap = near >= 0 ? cars[near].ahead : 99.f;
    g_rush.stands = false;  // somebody standing in our lane, as far as they're seen
    pass::Car on[48]; for (int i = 0; i < n; ++i) on[i] = cars[i];
    dash::way(on, n, g_rush.bend);
    leaveOff(on, ids, n, now);
    for (int i = 0; i < n; ++i) if (on[i].ahead > 3.f && dash::stands(on[i]) && pass::mag(on[i].right) <= dash::ours(on[i])) g_rush.stands = true;
    dash::stillFor(g_rush.q, near >= 0, near >= 0 ? cars[near].along : 0.f, v, now);
    const bool was = g_rush.queue, is = dash::queued(g_rush.q, was, near >= 0 ? cars[near].ahead : 99.f, near >= 0 ? cars[near].along : 0.f, v, lit, now);
    if (is != was) {
        char m[200] = "overtaking: getaway, "; appendS(m, sizeof m, is ? "too near somebody standing: waits behind them, " : now < g_rush.q.over ? "they don't move: round them if there's room, " : "the queue moves: on, ");
        appendS(m, sizeof m, lit ? "at a light" : "no light seen"); appendS(m, sizeof m, ", km/h "); appendU(m, sizeof m, uint32_t(v * 3.6f));
        if (near >= 0) { appendS(m, sizeof m, ", m to them "); appendU(m, sizeof m, uint32_t(cars[near].ahead)); appendS(m, sizeof m, ", they km/h "); appendU(m, sizeof m, uint32_t(pass::mag(cars[near].along) * 3.6f)); }
        if (!is && g_rush.q.since) { appendS(m, sizeof m, ", after ms "); appendU(m, sizeof m, now - g_rush.q.since); }
        logLine(m);
    }
    return is;
}
void rushArg(const char* q) {
    g_rush.calm = rushCalm(q);
    if (g_rush.calm && rushStuck(q)) g_rush.q.still = nowMs() - dash::kStuck;
}
// at a light that doesn't change, too near to turn out, a lane free: backs up a little first (dash::backs)
void rushBack(uint64_t now, float v, bool queue) {
    if (!dash::backs(g_rush.q, queue, g_rush.gap, v, now)) return;
    const float m = dash::backBy(g_rush.gap);
    bool ended = false;
    g_rush.run.slow = g_rush.run.only = true;
    const bool way = passStep(g_rush.run, g_rush.p, g_rush.veh, Entity{}, g_rush.speed, now, ended);
    g_rush.run.only = g_rush.run.against = false;
    if (!way) return;
    const bool foot = footBehind(g_rush.veh, m);
    if (foot || solidBy(g_rush.veh, kBumper + m + 1.f, true, 1 | 2 | 16)) {
        static uint64_t s_log; if (now > s_log) { s_log = now + 10000; logLine(foot ? "overtaking: getaway, the light doesn't change, a way out, but somebody on foot behind: waits" : "overtaking: getaway, the light doesn't change, a way out, but no room behind to back up: waits"); }
        return;
    }
    char t[180] = "overtaking: getaway, the light doesn't change and a way out is free: backs up first, dm to them "; appendU(t, sizeof t, uint32_t(g_rush.gap * 10.f)); appendS(t, sizeof t, ", dm back "); appendU(t, sizeof t, uint32_t(m * 10.f)); logLine(t);
    backStart(g_rush.p, g_rush.veh, m, 3500);
    for (auto& b : g_back) if (b.p.valid() && b.p == g_rush.p) b.pushed = true;  // not pushed free: it isn't wedged
    g_rush.q.back = now; g_rush.q.backed = 0; g_rush.q.again = now + dash::kBackAgain;
}
void rushTick(uint64_t now) {
    if (!g_rush.p.valid() || now < g_rush.next) return;
    g_rush.next = now + (g_rush.game ? 100 : 250);
    const Entity me = PLAYER::PLAYER_PED_ID();
    if (!ENTITY::DOES_ENTITY_EXIST(g_rush.p) || !ENTITY::DOES_ENTITY_EXIST(g_rush.veh) || PED::IS_PED_DEAD_OR_DYING(g_rush.p, TRUE) || !nativeOk(N_SEAT_PED) ||
        vh::invoke<Entity>(N_SEAT_PED, g_rush.veh, -1) != g_rush.p || PED::GET_VEHICLE_PED_IS_USING(me, FALSE) != g_rush.veh) { g_rush = RushDrive{}; dashNerve(g_rush.p, false); return; }
    if (g_rush.q.back && backingOut(g_rush.veh)) {
        g_rush.next = now + 100;
        if (footBehind(g_rush.veh, 0.5f)) { backStop(g_rush.p); brakeStop(g_rush.p, g_rush.veh, 700); logLine("overtaking: getaway, backing up: somebody on foot behind, stops"); }
        return;
    }
    if (g_rush.q.back && !g_rush.q.backed) g_rush.q.backed = now;
    const int cls = nativeOk(N_VEH_CLASS_E) ? vh::invoke<int>(N_VEH_CLASS_E, g_rush.veh) : -1;
    if (cls < 0 || (cls >= 14 && cls <= 16) || cls == 21 || backingOut(g_rush.veh) || !nativeOk(N_DRIVE_TO_COORD)) return;
    bool ended = false;
    const float vq = ENTITY::GET_ENTITY_SPEED(g_rush.veh);
    if (g_rush.q.out) {  // out of a queue: dash::leaves
        rushHit(now, vq);
        if (passStep(g_rush.run, g_rush.p, g_rush.veh, Entity{}, g_rush.speed, now, ended)) return;
        g_rush.q.out = false; g_rush.q.over = now; g_rush.q.next = now + dash::kOutAgain;
        g_rush.run = PassRun{}; g_rush.easedAt = 0; g_rush.bend = 0.f; g_rush.wasH = ENTITY::GET_ENTITY_HEADING(g_rush.veh); g_rush.wasAt = now;
        g_rush.game = dashFor(g_rush.p, g_rush.veh, g_rush.wander, g_rush.speed); dashNerve(g_rush.p, g_rush.game);
        rushOrder(g_rush.p, g_rush.veh, g_rush.wander, g_rush.to, g_rush.stop, g_rush.speed, g_rush.game);
        PED::SET_PED_KEEP_TASK(g_rush.p, TRUE);
        if (g_rush.game) rushEase(now, false);
        return;
    }
    if (const bool queue = rushQueue(now, vq); queue || g_rush.queue) {  //
        if (queue != g_rush.queue) {
            g_rush.q.back = 0;
            g_rush.queue = queue; g_rush.run = PassRun{}; g_rush.easedAt = 0; g_rush.bend = 0.f; g_rush.wasH = ENTITY::GET_ENTITY_HEADING(g_rush.veh); g_rush.wasAt = now;
            g_rush.game = dashFor(g_rush.p, g_rush.veh, g_rush.wander, g_rush.speed); dashNerve(g_rush.p, g_rush.game && !queue);
            rushOrder(g_rush.p, g_rush.veh, g_rush.wander, g_rush.to, g_rush.stop, g_rush.speed, g_rush.game);
            PED::SET_PED_KEEP_TASK(g_rush.p, TRUE);
        }
        if (vq > 2.f) rushEase(now, false);  // still coming up to them
        if (dash::leaves(g_rush.q, queue, g_rush.gap, vq, now)) {
            g_rush.run.slow = true;
            if (passStep(g_rush.run, g_rush.p, g_rush.veh, Entity{}, g_rush.speed, now, ended)) {
                logLine(g_rush.run.against ? "overtaking: getaway, out of the queue: by the other side of the road, nobody coming" : "overtaking: getaway, out of the queue: a lane beside them is free");
                g_rush.queue = false; g_rush.q.out = true; g_rush.q.since = g_rush.q.back = 0; g_rush.q.over = now + 15000;
            }
        } else rushBack(now, vq, queue);
        if (g_rush.q.back && g_rush.q.backed && now - g_rush.q.backed > dash::kBackThen) {  // backed up, and no way out after all: in the queue again
            g_rush.q.back = 0; logLine("overtaking: getaway, backed up, and no way out now: waits on");
            rushOrder(g_rush.p, g_rush.veh, g_rush.wander, g_rush.to, g_rush.stop, g_rush.speed, g_rush.game);
            PED::SET_PED_KEEP_TASK(g_rush.p, TRUE);
        }
        return;
    }
    const bool game = dashFor(g_rush.p, g_rush.veh, g_rush.wander, g_rush.speed);
    dashNerve(g_rush.p, game);
    if (game != g_rush.game) { g_rush.game = game; g_rush.run = PassRun{}; ended = true; dashLog(g_rush.p, g_rush.veh, game, g_rush.speed); }  // it rolls, or stands; or the file came or went
    else if (game) {
        rushHit(now, ENTITY::GET_ENTITY_SPEED(g_rush.veh));
        const float h = ENTITY::GET_ENTITY_HEADING(g_rush.veh);
        float turned = h - g_rush.wasH; if (turned > 3.1415927f) turned -= 6.2831853f; if (turned < -3.1415927f) turned += 6.2831853f;
        g_rush.bend = dash::bendOf(g_rush.bend, turned, float(now - g_rush.wasAt) * 0.001f, ENTITY::GET_ENTITY_SPEED(g_rush.veh));
        g_rush.wasH = h; g_rush.wasAt = now;
        // it doesn't go round cars reliably: ours round them, and slower only with no way round
        const bool alone = dashAlone() && !(g_rush.calm && (g_rush.run.side || g_rush.stands));  // round somebody standing: looked for by us, early
        if (alone) {
            if (g_rush.run.side) { g_rush.run = PassRun{}; ended = true; }  // the other way until now: its own route again
            if (!ended) { rushEase(now, false); return; }
        }
        else if (g_rush.run.side && rushEase(now, true)) { g_rush.run.order = now + 300; g_rush.run.asked = 0.f; return; }  // straight on the way it goes, slower
        const bool kept = g_rush.run.side && g_rush.run.way == dash::GAME_WAY && g_rush.run.gave;  // on its route all along
        if (!alone && passStep(g_rush.run, g_rush.p, g_rush.veh, Entity{}, dash::pace(true, g_rush.speed), now, ended, true, g_rush.bend)) { g_rush.easedAt = 0; return; }
        if (ended && kept) {  // nothing to be told anew but the speed
            g_rush.easedAt = 0;
            if (!rushEase(now, false)) { const float s = rushMost(g_rush.p, dash::pace(true, g_rush.speed)); vh::invoke<void>(N_CRUISE_SPEED, g_rush.p, s); }
            return;
        }
        if (!ended) { rushEase(now, false); return; }
        g_rush.easedAt = 0;
    }
    else if (g_rush.manned && vq < 5.f && !g_rush.run.side) {}  // too near them to get out
    else passStep(g_rush.run, g_rush.p, g_rush.veh, Entity{}, g_rush.speed, now, ended);
    if (!ended) return;
    rushOrder(g_rush.p, g_rush.veh, g_rush.wander, g_rush.to, g_rush.stop, g_rush.speed, g_rush.game);
    PED::SET_PED_KEEP_TASK(g_rush.p, TRUE);
    if (g_rush.game) rushEase(now, false);  // back behind somebody: slower from the first moment
}
