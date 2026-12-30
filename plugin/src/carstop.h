// "park <driver> stay": whoever drives you stops, and the car stays stopped until another order. The brake of "park"
// alone lasts 6 s and leaves the drive to the place standing, which then goes on. So: a place at
// the curb (curb.h), driven to slowly (parkAt), 15 s at most; then the drive is dropped and the car braked again whenever it still rolls.
#include "curb.h"
#include "parkread.h"
constexpr uint64_t N_ROAD_SIDE = 0x737FF61BE90B904Eull;  // GET_POSITION_BY_SIDE_OF_ROAD (coords, side 0/1, out: 16 bytes, aligned)
// out: you got out of the car: braked at once, whatever they were doing
// waitCar: WaitInCar came while they parked (the action check added it to PullOver, and it ended the parking at once,
// unlogged, where they were: on the crossing). Now it waits for the parking to end. rebrakes: braked again because the car still rolled, 4 at most
// searching: no place where it was asked, so on slowly, looking again every 2 s (lookAt), until searchUntil; stood: since when it stands
// lining up by the map (parkgo.h): what is being done, from where, how many so far
struct ParkGo { bool on = false, over = false, second = false, temp = false, noBack = false; int what = PNEXT_SET, moves = 0, stuck = 0, worse = 0; float metres = 0, x2 = 0, y2 = 0; ParkPose from; uint64_t since = 0, at = 0, still = 0; };
struct CarStop { Entity ped, veh; Vector3 to; uint64_t since, next; bool parking, told, out, tried, waitCar; int rebrakes; float h; CurbRun run;
                 bool searching, wandered; uint64_t searchUntil, lookAt, stood;
                 bool gameTried, gamePark; uint64_t gameAt, stillSince; float gameBest; CurbEngine engine; CurbAlign align; int again; bool backIn; bool wasOn; uint64_t offAt; float fast; int looked; bool kerb; ParkMap map; ParkGo go; int halt; float wasH; bool stands; };  // kerb: the place goes by the kerb itself  // the game's own park for the last metres (curb.h)
void waitInCar(const Entity& p) { if (Companion* c = findComp(p)) { c->busyUntil = nowMs() + 1800000; c->leash = 1000.f; leaveGroup(p); } }  // as board_last_car, they being in it
CarStop g_stop;
constexpr uint64_t N_VEH_PARK = 0x9715C8B1F0C1CB16ull;  // TASK_VEHICLE_PARK (driver, car, place, heading rad, how, rad off, engine on)
// plugins\ViceNet\gamepark-off.txt (empty): the last metres driven straight in, as before; looked at once in 5 s at most, when about to begin
bool gameParkOn() {
    static uint64_t next = 0; static bool on = true;
    const uint64_t now = GetTickCount64();
    if (now >= next) {
        next = now + 5000;
        char f[600]; scpy(f, g_dir, sizeof f); appendS(f, sizeof f, "ViceNet\\gamepark-off.txt");
        on = GetFileAttributesA(f) == INVALID_FILE_ATTRIBUTES;
    }
    return on;
}

float rootOf(float v) { if (!(v > 0.f)) return 0.f; float r = v > 1.f ? v : 1.f; for (int i = 0; i < 24; ++i) r = 0.5f * (r + v / r); return r; }

const char* const kDrives[] = {"drive_car", "drive_in", "drive_pace", "cruise", "unstick", "back_out", nullptr};
void stopOver(const Entity& p) { if (g_stop.ped.valid() && p == g_stop.ped) g_stop = CarStop{}; }

// Engine off, no driving: the game's driving tasks don't switch it on here. Seen at a petrol station: a car at a pump
// with the engine off since the game loaded, the companion at the wheel, cruising: wander / round the cars / back up / to the sides for 3+ minutes, eng false and
// 0.01 m/s all along. Any order to drive, from the driver's seat: switched on first (the scripts' SET_VEHICLE_ENGINE_ON, at once, auto start left alone).
const char* const kEngineOrders[] = {"drive_car", "drive_after", "drive_to", "drive_us", "drive_in", "cruise", "car_follow", "unstick", "back_out", nullptr};
constexpr uint64_t N_ENGINE_SET = 0x3465D18749B305EBull;  // SET_VEHICLE_ENGINE_ON (car, on, at once, no auto start)
// the car whose engine stays off, parked. Off with auto start left alone, whoever sits at the wheel had it running again in 1-2 s,
// three times. So auto start goes off with it; and back on for you, or for anybody else who takes the wheel (driveEngine for whoever is told to drive).
struct EngineHeld { Entity ped, veh; } g_held;
void engineHold(const Entity& p, const Entity& veh) { VEHICLE::SET_VEHICLE_ENGINE_ON(veh, FALSE, FALSE, TRUE); g_held.ped = p; g_held.veh = veh; }
void engineHeldTick() {
    if (!g_held.veh.valid()) return;
    if (!ENTITY::DOES_ENTITY_EXIST(g_held.veh) || !nativeOk(N_ENGINE_SET) || !nativeOk(N_SEAT_PED)) { g_held = EngineHeld{}; return; }
    const Entity at = vh::invoke<Entity>(N_SEAT_PED, g_held.veh, -1);
    if (!at.valid() || at == g_held.ped) return;
    VEHICLE::SET_VEHICLE_ENGINE_ON(g_held.veh, TRUE, FALSE, FALSE);
    logLine("parking: somebody else at the wheel: the engine starts again");
    g_held = EngineHeld{};
}
void driveEngine(const char* name, const Entity& p, bool any) {
    bool drive = any;  // any: whatever the order (parking again, the engine off since the last time)
    for (const char* const* k = kEngineOrders; *k && !drive; ++k) drive = sstarts(name, *k);
    if (!drive || !nativeOk(N_VEH_ENGINE_ON) || !nativeOk(N_ENGINE_SET) || !nativeOk(N_SEAT_PED) || !PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE)) return;
    const Entity veh = PED::GET_VEHICLE_PED_IS_USING(p, FALSE);
    if (!veh.valid() || vh::invoke<Entity>(N_SEAT_PED, veh, -1) != p || vh::invoke<bool>(N_VEH_ENGINE_ON, veh)) return;
    VEHICLE::SET_VEHICLE_ENGINE_ON(veh, TRUE, TRUE, FALSE);
    if (g_held.veh == veh) g_held = EngineHeld{};
    char m[140] = "ViceNet: the engine was off: switched on to drive ("; appendS(m, sizeof m, name); appendS(m, sizeof m, ") #"); appendU(m, sizeof m, p.b & 0xFFFF);
    logLine(m);
}

const char* const kNewOrders[] = {"drive_car", "drive_after", "drive_to", "drive_us", "drive_in", "give_wheel", "cruise", "car_follow", "unstick", "back_out", "leave_vehicle", "step_out", "clear", "stop_following",
                                          "dismiss", "take_car", "jack_car", "my_wheel", "to_driver", "switch_seat", "goto", "park", "relocate_car", "flee", "wander", "tail",
                                          "board_last_car", "despawn"};
// any other order for them that drives, or takes them off the wheel, ends it. true: not that order, it was on its way when you got out.
bool stopNewOrder(const char* name, const Entity& p) {
    if (!sstarts(name, "drive_pace") && !sstarts(name, "drive_car") && !sstarts(name, "cruise")) for (const char* k : kNewOrders) if (sstarts(name, k)) { rushDrop(p); aroundDrop(p); cornerDrop(p); break; }
    const bool again = rushBacks(p) && (sstarts(name, "drive_car") || sstarts(name, "cruise") || sstarts(name, "drive_pace"));  // told again while backing out of a queue: that first
    if (!again && !sstarts(name, "back_out")) for (const char* const* k = kDrives; *k; ++k) if (sstarts(name, *k)) { backStop(p); break; }
    if (sstarts(name, "park")) backStop(p);
    if (!g_stop.ped.valid() || !(p == g_stop.ped)) return false;
    if (g_stop.out && nowMs() - g_stop.since < 3000)
        for (const char* const* k = kDrives; *k; ++k) if (sstarts(name, *k)) return true;
    if (g_stop.searching && sstarts(name, "drive_pace")) return true;  // looking for a place: slowly, whatever the ride's pace
    if ((g_stop.parking || g_stop.searching || (g_stop.map.ok && g_stop.align.since)) && sstarts(name, "board_last_car") && PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(p, FALSE) == g_stop.veh) {
        g_stop.waitCar = true; logLine("parking: wait in the car, once parked"); return true;
    }
    for (const char* k : kNewOrders)
        if (sstarts(name, k)) {
            if (g_stop.parking || g_stop.searching) { char m[120] = "parking: ended by another order: "; appendS(m, sizeof m, k); logLine(m); }
            g_stop = CarStop{}; break;
        }
    return false;
}

void stopHard(uint64_t now) {
    TASK::CLEAR_PED_TASKS(g_stop.ped, FALSE, FALSE);  // the drive as well: it went on once the brake was over
    brakeStop(g_stop.ped, g_stop.veh, 4000);
    PED::SET_PED_KEEP_TASK(g_stop.ped, TRUE);
    g_stop.parking = false; g_stop.searching = false; g_stop.next = now + 2500;
}

constexpr uint64_t N_CAR_AT_LIGHTS = 0xA6F8F9EADD35F464ull;  // IS_VEHICLE_STOPPED_AT_TRAFFIC_LIGHTS
int carsAround(const Entity& me, const Entity& own, const Vector3& at, CurbCar* out, int most, int* goingBy = nullptr, ParkBox* boxes = nullptr, float near = 16.f) {  // boxes: as big as they are, those within 16 m; as many as out
    if (!nativeOk(N_NEARBY_VEHS)) return 0;
    alignas(16) uint64_t vb[8] = {};
    vh::invoke<void>(N_NEARBY_VEHS, me, reinterpret_cast<Any>(vb));
    const uint64_t arr = vb[0];
    if (!readable(arr, 0x30)) return 0;
    const uint64_t* q = reinterpret_cast<const uint64_t*>(arr);
    const uint64_t count = carCount(q);
    if (count > 256 || !readable(arr + 0x28, size_t(count) * 16)) return 0;
    int n = 0;
    for (uint64_t k = 0; k < count && n < most; ++k) {
        Entity v; v.a = q[5 + k * 2]; v.b = q[6 + k * 2];
        if (!v.valid() || v == own || !ENTITY::DOES_ENTITY_EXIST(v)) continue;
        Vector3 c = ENTITY::GET_ENTITY_COORDS(v, FALSE);
        if (dist3(c, at) >= 70.f) continue;
        const float sv = ENTITY::GET_ENTITY_SPEED(v);  // only passing by: the parked flag asked of the moving ones alone
        if (!curbHolds(sv, sv >= kCurbGoingBy && nativeOk(N_VEH_PARKED) && vh::invoke<bool>(N_VEH_PARKED, v))) { if (goingBy) ++*goingBy; continue; }
        bool sure = false, light = false;  // the game's word: parked; waiting at a light
        if (sv < 0.3f) {
            sure = nativeOk(N_VEH_PARKED) && vh::invoke<bool>(N_VEH_PARKED, v);
            light = !sure && nativeOk(N_CAR_AT_LIGHTS) && vh::invoke<bool>(N_CAR_AT_LIGHTS, v);
        }
        bool parked = false;  // a place may line up with it: standing the way the street runs, nobody at the wheel
        // not a kick scooter, a bicycle or a motorcycle: those stand on the pavement
        if (sv < 0.3f && nativeOk(N_VEH_CLASS_E) && curbCarClass(vh::invoke<int>(N_VEH_CLASS_E, v)) && nativeOk(N_SEAT_PED) && !vh::invoke<Entity>(N_SEAT_PED, v, -1).valid()) {
            const float t = ENTITY::GET_ENTITY_HEADING(v) - ENTITY::GET_ENTITY_HEADING(own), c1 = fsin(t + 1.5707963f);
            parked = c1 > 0.94f || c1 < -0.94f;
        }
        if (boxes) { boxes[n].at = parkFacing(c.x, c.y, ENTITY::GET_ENTITY_HEADING(v)); boxes[n].car = dist3(c, at) < near ? parkCar(v) : ParkCar{}; }
        out[n++] = CurbCar{c.x, c.y, parked, parked && sure, light};
    }
    return n;
}

ParkMap g_spotMap;  // and what is known of it
bool g_spotKerb;  // curbPlaceOf's last place: by the kerb found
// a free place at the curb for that car, the way it faces there, and how far it is to the side; false: why not
// avoid: a place it could not reach, counted as taken; note: what was seen around, for the log
bool curbPlaceOf(const Entity& veh, Vector3& to, float& heading, float& side, int& gap, const char** why, const Vector3* avoid, char* note, size_t noteCap, bool looseOk) {
    auto no = [&](const char* w) { *why = w; return false; };
    if (!g_curbPark) return no("switched off in the settings");
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    const int cls = nativeOk(N_VEH_CLASS_E) ? vh::invoke<int>(N_VEH_CLASS_E, veh) : -1;
    alignas(16) float a[4] = {}, b[4] = {};
    if (cls < 0 || cls == 14 || cls == 15 || cls == 16 || cls == 21) return no("not a car");
    if (!nativeOk(N_ROAD_SIDE) || !nativeOk(N_DRIVE_TO_COORD)) return no("the game lacks a function for it");
    if (!vh::invoke<bool>(N_ROAD_SIDE, v3(c.x, c.y, c.z), 0, reinterpret_cast<Any>(a)) || !vh::invoke<bool>(N_ROAD_SIDE, v3(c.x, c.y, c.z), 1, reinterpret_cast<Any>(b))) return no("no road here");
    if (a[2] - c.z > 3.f || c.z - a[2] > 3.f) return no("the road is above or below");
    CurbCar others[52];  // 48 parked, and the one it missed
    int goingBy = 0;
    const bool maps = parkMapOn();
    static ParkBox boxes[48];
    g_spotMap = ParkMap{};
    int n = carsAround(PLAYER::PLAYER_PED_ID(), veh, c, others, 48, &goingBy, maps ? boxes : nullptr, 45.f);
    const int parked = n;
    if (avoid) others[n++] = CurbCar{avoid->x, avoid->y};
    const float h = ENTITY::GET_ENTITY_HEADING(veh);  // radians, 0 north, counter-clockwise
    auto road = [&](float x, float y, CurbCar& e0, CurbCar& e1) -> int {  // the street again, at the place and around it
        alignas(16) float p[4] = {}, q[4] = {};
        if (!vh::invoke<bool>(N_ROAD_SIDE, v3(x, y, c.z), 0, reinterpret_cast<Any>(p)) || !vh::invoke<bool>(N_ROAD_SIDE, v3(x, y, c.z), 1, reinterpret_cast<Any>(q))) return 0;
        e0 = CurbCar{p[0], p[1]}; e1 = CurbCar{q[0], q[1]};
        return 1;
    };
    float z[20]; char gr[21] = {}; uint32_t mats[20] = {}; int m = 0;
    const bool material = getGameVersion() == carhit::kBuild && nativeOk(N_GROUND_MATERIAL);
    auto kerb = [&](float x, float y, float rx, float ry) -> float {  // the ground every 35 cm out, 7 m at most: the kerb's step (curbKerbAt)
        m = 0;
        if (!nativeOk(N_GROUND_Z)) return -2.f;
        float base = c.z;  // the street may go up or down on the way there: the ground at the place, not by our car
        if (maps && !parkGround(x, y, c.z, 2.5f, base)) base = c.z;
        for (; m < 20; ++m) {
            alignas(16) float g[4] = {}, nr[4] = {};
            const float s = 0.35f * float(m);
            if (!vh::invoke<bool>(N_GROUND_Z, v3(x + rx * s, y + ry * s, base + 0.8f), reinterpret_cast<Any>(g), reinterpret_cast<Any>(nr))) break;
            if (g[0] < base - 3.f || g[0] > base + 3.f) break;
            z[m] = g[0]; gr[m] = GROUND_UNKNOWN; mats[m] = 0;
            if (material) {
                alignas(16) float gz[4] = {}; alignas(16) uint32_t mt[4] = {}, fl[4] = {};
                if (vh::invoke<bool>(N_GROUND_MATERIAL, v3(x + rx * s, y + ry * s, base + 0.8f), 1u, 0u, reinterpret_cast<Any>(gz), reinterpret_cast<Any>(mt), reinterpret_cast<Any>(fl))) { mats[m] = mt[0]; gr[m] = curbGround(mt[0]); }
            }
            if (m >= 2 && curbEdgeAt(z, gr, m + 1, 0.35f) >= 0.f) return curbEdgeAt(z, gr, m + 1, 0.35f);  // found: no more of the ground read
        }
        const float k = curbEdgeAt(z, gr, m, 0.35f);
        return k >= 0.f || curbPlain(z, m) ? k : -2.f;
    };
    auto pick = [&] { return curbSpot(c.x, c.y, -fsin(h), fsin(h + 1.5707963f), ENTITY::GET_ENTITY_SPEED(veh), CurbCar{a[0], a[1]}, CurbCar{b[0], b[1]}, others, n, rootOf, road, kerb); };
    CurbSpot s = pick();
    int refused = 0;
    if (maps) {  // the kerb all along it, our size, their bumpers: where to stand, or no room for this car and the next place
        const ParkCar own = parkCar(veh);
        while (s.ok) {
            const ParkPose first{s.x, s.y, s.dx, s.dy};
            float z0 = a[2]; parkGround(s.x, s.y, c.z, 2.5f, z0);
            ParkRead reads[kParkReads]; parkKerbs(first, z0, reads);
            if (parkMake(g_spotMap, first, own, reads, kParkReads, boxes, parked, parkRoot)) { if (g_spotMap.kerb) s.loose = false; break; }
            g_spotMap = ParkMap{};
            if (++refused > (g_stop.searching ? 1 : 2) || n >= 60) { s.ok = false; s.why = "no gap at the curb"; break; }
            others[n++] = CurbCar{s.x, s.y};
            s = pick();
        }
    }
    if (note && noteCap) {
        appendS(note, noteCap, ", cars seen: "); appendU(note, noteCap, uint64_t(parked));
        int sure = 0, lights = 0; for (int i = 0; i < parked; ++i) { sure += others[i].sure; lights += others[i].light; }
        if (sure) { appendS(note, noteCap, ", the game says parked: "); appendU(note, noteCap, uint64_t(sure)); }
        if (lights) { appendS(note, noteCap, ", at a light: "); appendU(note, noteCap, uint64_t(lights)); }
        if (goingBy) { appendS(note, noteCap, " (going by, not counted: "); appendU(note, noteCap, uint64_t(goingBy)); appendS(note, noteCap, ")"); }
        if (s.corner) { appendS(note, noteCap, ", left out by a corner: "); appendU(note, noteCap, uint64_t(s.corner)); }
        if (s.ok) { appendS(note, noteCap, s.kerb > 0.f ? ", kerb cm out: " : s.byCar ? ", kerb: not found, in line with a parked car" : ", kerb: not found, at the lane's edge"); if (s.kerb > 0.f) appendU(note, noteCap, uint64_t(s.kerb * 100.f)); }
        if (s.ok && s.guided) appendS(note, noteCap, ", in line with a parked car");
        if (refused) { appendS(note, noteCap, ", too tight for this car or no kerb there: "); appendU(note, noteCap, uint64_t(refused)); }
        if (g_spotMap.ok) parkNote(note, noteCap, g_spotMap);
        float al = 0, as = 0;
        if (s.ok && curbNearest(s, others, parked, al, as)) { appendS(note, noteCap, ", nearest to it: along "); appendCm(note, noteCap, al); appendS(note, noteCap, ", aside "); appendCm(note, noteCap, as); }
        for (int i = 0; i < s.nmiss; ++i) {  // why: metres along from the car where the street was read, what was off, got / want
            const CurbMiss& q = s.miss[i];
            appendS(note, noteCap, i ? "; " : " | left out at m "); if (i) appendS(note, noteCap, "m ");
            appendU(note, noteCap, uint64_t(q.at < 0 ? 0 : q.at)); appendS(note, noteCap, " "); appendS(note, noteCap, curbMissWord(q.what));
            if (q.what == CURB_MISS_WAY) { appendS(note, noteCap, " "); appendU(note, noteCap, uint64_t(q.got)); appendS(note, noteCap, "/"); appendU(note, noteCap, uint64_t(q.want)); }
            else if (q.what != CURB_MISS_ROAD && q.what != CURB_MISS_CROSS && q.what != CURB_MISS_LIGHT) { appendS(note, noteCap, " "); appendCm(note, noteCap, q.got); appendS(note, noteCap, " / "); appendCm(note, noteCap, q.want); }
        }
    }
    if (!s.ok) return no(s.why);
    static uint64_t groundAt = 0;
    if (s.kerb <= 0.f && note && nowMs() - groundAt > 6000) {  // why no kerb: the ground from a metre inside the place on, cm against the first, every 35 cm
        groundAt = nowMs();
        kerb(s.x - s.dy, s.y + s.dx, s.dy, -s.dx);
        char g[220] = "parking: no kerb seen; the ground out from there, cm:"; if (!m) appendS(g, sizeof g, " not read");
        for (int i = 0; i < m; ++i) { appendS(g, sizeof g, " "); appendCm(g, sizeof g, z[i] - z[0]); }
        logLine(g);
        char q[200] = "parking: what it's made of (r road, p not, ? unknown): "; for (int i = 0; i < m; ++i) { const char one[2] = {gr[i], 0}; appendS(q, sizeof q, one); }
        uint32_t was = 0; int told = 0;
        for (int i = 0; i < m && told < 6; ++i) if (mats[i] != was) { was = mats[i]; ++told; appendS(q, sizeof q, " "); appendU(q, sizeof q, was); }
        logLine(q);
    }
    if (s.loose && !looseOk) return no("no place out of the lane");
    to = v3(s.x, s.y, a[2]); heading = fatan2(-s.dx, s.dy); gap = s.gap; g_spotKerb = s.kerb > 0.f;
    if (g_spotMap.ok) { const ParkPose& q = g_spotMap.place; to.x = q.x; to.y = q.y; heading = fatan2(-q.fx, q.fy); g_spotKerb = g_spotMap.kerb; }
    side = (s.x - c.x) * s.dy - (s.y - c.y) * s.dx;
    return true;
}
// Straight there at a walking pace, stopping for cars and people; the brake comes from whoever watches it (curbRun). TASK_VEHICLE_PARK did nothing of the
// kind: the car stood where it was, or drove on, 173 m in the 15 s.
constexpr uint32_t kStraightIn = 1u | 2u | 0x01000000u;
// heading: the way the place faces (curbPlaceOf); the order goes kCurbShort further along it
void parkAt(const Entity& p, const Entity& veh, const Vector3& to, float heading) {
    const CurbCar a = curbAim(to.x, to.y, -fsin(heading), fsin(heading + 1.5707963f));
    vh::invoke<void>(N_DRIVE_TO_COORD, p, veh, v3(a.x, a.y, to.z), 4.5f, 1, 0u, int(kStraightIn), 1.f, 100.f);
    PED::SET_PED_KEEP_TASK(p, TRUE);
}

int curbLook(CurbRun& r, const Entity& veh, const Vector3& to, float h, float v, uint64_t t, uint64_t now, float& d) {
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    const float dx = to.x - c.x, dy = to.y - c.y;
    d = rootOf(dx * dx + dy * dy);
    return curbRun(r, d, dy * fsin(h + 1.5707963f) - dx * fsin(h), v, t, now);
}

void carStop(const Entity& p, bool here) {
    Entity veh = PED::GET_VEHICLE_PED_IS_USING(p, FALSE);
    if (!veh.valid() || !nativeOk(N_SEAT_PED) || vh::invoke<Entity>(N_SEAT_PED, veh, -1) != p) return;
    const uint64_t now = nowMs();
    g_stop = CarStop{};
    g_stop.ped = p; g_stop.veh = veh; g_stop.since = now;
    if (!here) driveEngine("park", p, true);
    const char* why = "asked to, here";  // inside a workshop
    float h = 0, side = 0; int gap = 0;
    char seen[620] = "";
    if (here || !curbPlaceOf(veh, g_stop.to, h, side, gap, &why, nullptr, seen, sizeof seen, !nativeOk(N_CRUISE_SPEED))) {
        if (!here && curbLookOn(why) && nativeOk(N_CRUISE_SPEED)) {  // on slowly, looking
            char m[760] = "parking: no place here ("; appendS(m, sizeof m, why); appendS(m, sizeof m, "), on slowly, looking: s at most "); appendU(m, sizeof m, kCurbLookMost / 1000);
            appendS(m, sizeof m, seen); logLine(m);
            vh::invoke<void>(N_CRUISE_SPEED, p, kCurbLookSpeed);
            g_stop.searching = true; g_stop.searchUntil = now + kCurbLookFor; g_stop.lookAt = now + kCurbLookEvery;
            return;
        }
        char m[760] = "parking: braked where they were: "; appendS(m, sizeof m, why); appendS(m, sizeof m, seen); logLine(m);
        stopHard(now);
        return;
    }
    char m[760] = "parking: to the curb, metres off: "; appendU(m, sizeof m, uint64_t(dist3(g_stop.to, ENTITY::GET_ENTITY_COORDS(veh, FALSE)))); appendS(m, sizeof m, ", gaps passed: "); appendU(m, sizeof m, uint64_t(gap)); appendS(m, sizeof m, seen); logLine(m);
    parkAt(p, veh, g_stop.to, h);
    g_stop.parking = true; g_stop.h = h; g_stop.kerb = g_spotKerb; g_stop.map = g_spotMap; g_stop.go = ParkGo{};
}

// "drive_in <driver> x,y,z,<m/s>": along the known way into a workshop, off the road (companion/workshop.go): straight to the point at a walking pace,
// still stopping for cars and people. The game's usual drive to a place, told to leave the road network out.
void driveIn(const Entity& p, const char* arg) {
    Entity veh = PED::GET_VEHICLE_PED_IS_USING(p, FALSE);
    if (!arg || !veh.valid() || !nativeOk(N_DRIVE_TO_COORD) || !nativeOk(N_SEAT_PED) || vh::invoke<Entity>(N_SEAT_PED, veh, -1) != p) return;
    const Vector3 d = parseXYZ(arg);
    if (dist3(d, ENTITY::GET_ENTITY_COORDS(veh, FALSE)) > 80.f) return;
    float v = 3.f;
    int commas = 0;
    for (const char* q = arg; *q; ++q) if (*q == ',' && ++commas == 3) { v = parseF(q + 1); break; }
    if (!(v >= 2.f && v <= 6.f)) v = 3.f;
    vh::invoke<void>(N_DRIVE_TO_COORD, p, veh, d, v, 1, 0u, int(kStraightIn), 1.f, 100.f);
    PED::SET_PED_KEEP_TASK(p, TRUE);
}
// "give_wheel <driver> [now]": you two change seats, as "drive_us" does the other way round; in the standing car, or now: at any speed.
// One step after another (swapStep). Looked at again half a second later: at what speed the car goes on, and whether you're in it at all.
#include "seatswap_rules.h"
struct SeatSwap { Entity veh, driver, other; uint64_t at; float v; int seat = 0; bool going = false; seatswap::State step; } g_swapped;
void swapSeats(const Entity& veh, const Entity& to, const Entity& from, int seat) {  // to: gets the wheel, and leaves that seat to from
    g_swapped.veh = veh; g_swapped.driver = to; g_swapped.at = nowMs(); g_swapped.v = ENTITY::GET_ENTITY_SPEED(veh);
    const Entity me = PLAYER::PLAYER_PED_ID();
    g_swapped.other = from; g_swapped.seat = seat; g_swapped.going = true; g_swapped.step = seatswap::State{};
    g_guardUntil = 0; g_paxDone = true;  // asked for: not put right as a jack, nor the wheel filled while it's empty for a moment
    const Entity npc = to == me ? from : to;
    markWarped(npc);
    if (Companion* c = findComp(npc)) c->busyUntil = nowMs() + 2000;  // no seat from the companion loop meanwhile
}
// seatswap_rules.h, one step a tick; false: over
bool swapStep(uint64_t now) {
    SeatSwap& w = g_swapped;
    if (!ENTITY::DOES_ENTITY_EXIST(w.veh) || !ENTITY::DOES_ENTITY_EXIST(w.driver) || !ENTITY::DOES_ENTITY_EXIST(w.other)) return false;
    auto in = [&](int s) { return vh::invoke<Entity>(N_SEAT_PED, w.veh, s); };
    int most = nativeOk(N_MAX_PASS) ? vh::invoke<int>(N_MAX_PASS, w.veh) : 3, open = -2;
    if (most < 1 || most > 3) most = most < 1 ? 1 : 3;  // seats inside
    for (int s = 0; s < most; ++s) if (s != w.seat && !in(s).valid()) { open = s; break; }
    const Entity wheel = in(-1), there = in(w.seat);
    const seatswap::Do d = seatswap::step(w.step, seatswap::Seen{wheel == w.driver, wheel == w.other, !wheel.valid(), !there.valid(), there == w.other, open, ENTITY::GET_ENTITY_SPEED(w.veh)}, now);
    switch (d) {
        case seatswap::TO_FREE: vh::invoke<void>(N_INTO_VEH, w.other, w.veh, open); break;
        case seatswap::OUT: if (nativeOk(0x834CDF67555CB075ull)) TASK::CLEAR_PED_TASKS_IMMEDIATELY(w.other, FALSE, FALSE); break;
        case seatswap::TO_WHEEL: vh::invoke<void>(N_INTO_VEH, w.driver, w.veh, -1); break;
        case seatswap::TO_SEAT: vh::invoke<void>(N_INTO_VEH, w.other, w.veh, w.seat); break;
        case seatswap::BACK: vh::invoke<void>(N_INTO_VEH, w.other, w.veh, -1); break;
        case seatswap::FAILED: logLine(open == -2 && wheel == w.other ? "changing seats: no seat free while it moves: not now" : "changing seats: it didn't work out"); return false;
        case seatswap::DONE: return false;
        default: return true;
    }
    static const char* const kSay[] = {"", "the driver to a free seat", "the driver out for a moment", "to the wheel", "the driver to the seat left", "the driver back to the wheel"};
    char m[160] = "changing seats: "; appendS(m, sizeof m, kSay[d]); appendS(m, sizeof m, ", ms "); appendU(m, sizeof m, now - w.at); logLine(m);
    return true;
}
int seatIn(const Entity& veh, const Entity& p) { for (int s = 0; s < 8; ++s) if (vh::invoke<Entity>(N_SEAT_PED, veh, s) == p) return s; return -2; }
void giveWheel(const Entity& p, bool now) {
    Entity me = PLAYER::PLAYER_PED_ID();
    Entity veh = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
    if (!veh.valid() || !PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) || PED::GET_VEHICLE_PED_IS_USING(p, FALSE) != veh || !nativeOk(N_SEAT_PED) || !nativeOk(N_INTO_VEH)) return;
    if ((!now && ENTITY::GET_ENTITY_SPEED(veh) > 1.5f) || vh::invoke<Entity>(N_SEAT_PED, veh, -1) != p) return;
    const int mine = seatIn(veh, me);
    if (mine < 0) return;
    TASK::CLEAR_PED_TASKS(p, FALSE, FALSE);
    swapSeats(veh, me, p, mine);
    logLine("give_wheel: you two change seats");
}
// the one beside you before those in the back
Entity swapPassenger(const Entity& veh) {
    for (int s = 0; s < 8; ++s) { const Entity p = vh::invoke<Entity>(N_SEAT_PED, veh, s); if (p.valid() && findComp(p) && !PED::IS_PED_DEAD_OR_DYING(p, TRUE)) return p; }
    return Entity{};
}
void swapTick() {
    static uint64_t next = 0;
    const uint64_t now = nowMs();
    g_swapSeen = GetTickCount64();
    const Entity me = PLAYER::PLAYER_PED_ID();
    if (g_swapped.going) { if (swapStep(now)) return; g_swapped.going = false; }
    if (g_swapped.at && now - g_swapped.at > 500) {
        const SeatSwap w = g_swapped; g_swapped = SeatSwap{};
        if (ENTITY::DOES_ENTITY_EXIST(w.veh)) {
            const bool in = PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) != FALSE;
            const Entity at = vh::invoke<Entity>(N_SEAT_PED, w.veh, -1);
            char m[200] = "changing seats: "; appendS(m, sizeof m, at == w.driver ? "done" : "the wheel isn't theirs"); appendS(m, sizeof m, in ? "" : ", you're out of the car"); appendS(m, sizeof m, ", km/h before "); appendU(m, sizeof m, uint32_t(w.v * 3.6f));
            appendS(m, sizeof m, ", now "); appendU(m, sizeof m, uint32_t(ENTITY::GET_ENTITY_SPEED(w.veh) * 3.6f)); logLine(m);
            if (!in && !PED::IS_PED_DEAD_OR_DYING(me, TRUE) && dist3(ENTITY::GET_ENTITY_COORDS(me, FALSE), ENTITY::GET_ENTITY_COORDS(w.veh, FALSE)) < 30.f)
                for (int s = -1; s < 4; ++s) if (!vh::invoke<Entity>(N_SEAT_PED, w.veh, s).valid()) { vh::invoke<void>(N_INTO_VEH, me, w.veh, s); break; }
        }
    }
    if (now >= next) {
        next = now + 200;
        int can = 0;
        if (g_ePassenger && me.valid() && nativeOk(N_SEAT_PED) && nativeOk(N_INTO_VEH) && nativeOk(N_VEH_CLASS_E) && PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) && !PED::IS_PED_DEAD_OR_DYING(me, TRUE)) {
            const Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
            const int k = v.valid() ? vh::invoke<int>(N_VEH_CLASS_E, v) : -1;
            if (k >= 0 && k != 15 && k != 16 && k != 21 && !scriptRide(v)) {  // not in the air, nor on rails
                const Entity d = vh::invoke<Entity>(N_SEAT_PED, v, -1);
                can = d == me ? (swapPassenger(v).valid() ? 2 : 0) : d.valid() && findComp(d) && !PED::IS_PED_DEAD_OR_DYING(d, TRUE) ? 1 : 0;
            }
        }
        g_swapCan = can;
    }
    const int ask = g_swapAsk;
    if (!ask) return;
    g_swapAsk = 0;
    if (GetTickCount64() - g_swapAskAt > 400 || g_swapped.at || !g_swapCan || !PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE)) return;
    const Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE), d = v.valid() ? vh::invoke<Entity>(N_SEAT_PED, v, -1) : Entity{};
    if (ask == 1 && d.valid() && d != me) { logLine("E: you take the wheel"); runAction("give_wheel", d, Entity{}, "now"); }
    else if (ask == 2 && d == me) {
        const Entity p = swapPassenger(v);
        const int seat = p.valid() ? seatIn(v, p) : -2;
        if (seat < 0) return;
        logLine("Shift+E: you give them the wheel");
        TASK::CLEAR_PED_TASKS(p, FALSE, FALSE);
        swapSeats(v, p, me, seat);
        Out& o = g_out; o.reset(); o.raw("{\"t\":\"wheel_taken\",\"id\":"); o.id(p); o.raw(",\"dead\":"); o.id(Entity{}); o.raw("}"); sendLine();  // as when they take the wheel after E at the car
    }
    g_swapCan = 0; next = now + 600;
}

void carStopOut(const Entity& p, const Entity& veh) {
    if (g_stop.ped == p && g_stop.veh == veh && g_stop.out) return;
    g_stop = CarStop{};
    g_stop.ped = p; g_stop.veh = veh; g_stop.since = nowMs(); g_stop.out = true;
    stopHard(g_stop.since);
    logLine("you got out: whoever drives your car brakes");
}
// "park <driver> out": ViceNet.exe says the ride is over because you got out
void carStopOrder(const Entity& p) {
    Entity veh = PED::GET_VEHICLE_PED_IS_USING(p, FALSE);
    if (veh.valid() && nativeOk(N_SEAT_PED) && vh::invoke<Entity>(N_SEAT_PED, veh, -1) == p) carStopOut(p, veh);
}

// you getting out while a companion drives you: F already eases the car (the drive goes on by itself after that brake, should you stay in), out: it stops
Entity g_rodeVeh, g_rodeBy;
void rideOutTick(const Entity& me, uint64_t now) {
    if (!nativeOk(N_SEAT_PED)) return;
    if (PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE)) {
        Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
        Entity d = v.valid() ? vh::invoke<Entity>(N_SEAT_PED, v, -1) : Entity{};
        if (d.valid() && d != me && findComp(d)) { g_rodeVeh = v; g_rodeBy = d; } else { g_rodeVeh = Entity{}; g_rodeBy = Entity{}; }
        static uint64_t eased = 0;
        if (g_rodeBy.valid() && now - g_exitKeyAt < 600 && now - eased > 1500 && !g_stop.ped.valid() && nativeOk(N_TEMP_ACTION)) {
            eased = now;
            vh::invoke<void>(N_TEMP_ACTION, g_rodeBy, v, 6, 1500);
        }
        return;
    }
    if (!g_rodeBy.valid()) return;
    Entity p = g_rodeBy, v = g_rodeVeh;
    g_rodeBy = Entity{}; g_rodeVeh = Entity{};
    if (ENTITY::DOES_ENTITY_EXIST(p) && ENTITY::DOES_ENTITY_EXIST(v) && !PED::IS_PED_DEAD_OR_DYING(p, TRUE) && vh::invoke<Entity>(N_SEAT_PED, v, -1) == p) carStopOut(p, v);
}

// our speed along our own nose, from where we were the last time (150 ms ago), and the room to those before and behind us
float curbMoves(CurbAlign& a, const Entity& veh, uint64_t now, CurbRoom& room) {
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    const float h = ENTITY::GET_ENTITY_HEADING(veh), fx = -fsin(h), fy = fsin(h + 1.5707963f);
    const float u = a.at && now - a.at < 600 && now > a.at ? ((c.x - a.x) * fx + (c.y - a.y) * fy) / (float(now - a.at) * 0.001f) : 0.f;
    const uint64_t dt = a.at ? now - a.at : 0;
    a.x = c.x; a.y = c.y; a.at = now;
    CurbCar other[48];
    const float wasH = g_stop.wasH; g_stop.wasH = h; g_stop.halt = PSTOP_NO;
    if (g_stop.map.ok && !g_stop.searching) {  // bumper to bumper, and the kerb
        static ParkBox box[48];
        const ParkMap& m = g_stop.map;
        const int n = carsAround(PLAYER::PLAYER_PED_ID(), veh, c, other, 48, nullptr, box);
        const ParkPose at = parkFacing(c.x, c.y, h);
        ParkRoom r; for (int i = 0; i < n; ++i) if (!parkOffRoad(m, box[i])) parkRoom(r, at, m.own, box[i]);
        room.ahead = r.ahead; room.behind = r.behind;
        const float gone = u * (dt < 600 ? float(dt) * 0.001f : 0.f), turned = fsin(h - wasH);
        g_stop.halt = parkStop(m, at, m.own, box, n, u, parkAbs(gone) > 0.03f ? turned / gone : 0.f, parkRoot);
        return u;
    }
    const int n = carsAround(PLAYER::PLAYER_PED_ID(), veh, c, other, 48);
    for (int i = 0; i < n; ++i) {
        const float dx = other[i].x - c.x, dy = other[i].y - c.y;
        if (g_stop.kerb && curbOnPavement(other[i].x - g_stop.to.x, other[i].y - g_stop.to.y, -fsin(g_stop.h), fsin(g_stop.h + 1.5707963f))) continue;          curbRoom(room, dx * fx + dy * fy, dx * fy - dy * fx);
    }
    return u;
}
// about to touch: by the map, else by the middles.
// the game's own park isn't cut short for the kerb: it cuts in at a slant and straightens up by itself. Only for somebody in the way
bool parkTouches(const CurbRoom& room, float u) { return g_stop.map.ok && !g_stop.searching ? g_stop.halt == PSTOP_CAR : curbTouches(room, u); }
// on slowly, looking for another place, not left in the street; twice at most
bool parkLookOn(const Entity& p, uint64_t now) {
    const Vector3 at = ENTITY::GET_ENTITY_COORDS(g_stop.veh, FALSE);
    if (g_stop.looked >= 2 || !nativeOk(N_DRIVE_WANDER) || !nativeOk(N_POINT_ON_ROAD) || !vh::invoke<bool>(N_POINT_ON_ROAD, at)) return false;
    ++g_stop.looked;
    g_stop.parking = false; g_stop.tried = false; g_stop.gameTried = false; g_stop.gamePark = false; g_stop.again = 0; g_stop.backIn = false; g_stop.run = CurbRun{}; g_stop.align = CurbAlign{}; g_stop.map = ParkMap{}; g_stop.go = ParkGo{};
    g_stop.searching = true; g_stop.wandered = true; g_stop.stood = 0; g_stop.since = now; g_stop.searchUntil = now + kCurbLookFor; g_stop.lookAt = now + kCurbLookEvery;
    TASK::TASK_VEHICLE_DRIVE_WANDER(p, g_stop.veh, kCurbLookSpeed, kCruise, FALSE);
    PED::SET_PED_KEEP_TASK(p, TRUE);
    return true;
}
void curbCm(char* m, size_t n, const char* w, float x) { appendS(m, n, w); if (x < 0.f) appendS(m, n, "-"); appendU(m, n, uint64_t((x < 0.f ? -x : x) * 100.f)); }
#include "parkgo.h"
// true: still lining up
bool alignTick(const Entity& p, const Entity& veh, uint64_t now) {
    CurbAlign& a = g_stop.align;
    if (!a.since) return false;
    CurbRoom room; const float u = curbMoves(a, veh, now, room);
    const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
    const float h = g_stop.h, fx = -fsin(h), fy = fsin(h + 1.5707963f), dx = c.x - g_stop.to.x, dy = c.y - g_stop.to.y;
    const float turn = fsin(ENTITY::GET_ENTITY_HEADING(veh) - h), aside = dx * fy - dy * fx;
    const int w = curbAlign(a, turn, aside, rootOf(dx * dx + dy * dy), u, parkTouches(room, u), now, g_stop.again > 0);
    static uint64_t said = 0;
    if (w == ALIGN_GOING && now - said < 1000) return true;
    said = now;
    char m[300] = "parking: lining up: "; appendS(m, sizeof m, w == ALIGN_GOING ? "going on" : curbAlignWord(w)); appendS(m, sizeof m, ", ms "); appendU(m, sizeof m, now - a.since);
    curbCm(m, sizeof m, ", turned deg x100 ", turn * 57.29578f); curbCm(m, sizeof m, ", aside cm ", aside); curbCm(m, sizeof m, ", km/h x100 ", u * 3.6f);
    curbCm(m, sizeof m, ", room ahead cm ", room.ahead); curbCm(m, sizeof m, ", behind cm ", room.behind);
    const bool mapped = g_stop.map.ok && !g_stop.go.over;
    const float wheels = g_stop.map.ok ? parkClear(g_stop.map, parkPoseOf(veh), g_stop.map.own, true) : 99.f;
    if (wheels < 90.f) curbCm(m, sizeof m, ", wheels to the kerb cm ", wheels);
    logLine(m);
    if (w == ALIGN_GOING) return true;
    a = CurbAlign{};
    const bool fine = g_stop.map.ok && parkFine(turn, aside, wheels);  // good enough: left so
    if (mapped && !fine && (w != ALIGN_DONE || wheels < 0.f) && !curbAgain(w, turn, aside, room, g_stop.again + 1)) {  // not lined up, or up the kerb: by the map
        parkGoStart(now, "parking: not lined up: by the map from here");
        return true;
    }
    if (!fine && curbAgain(w, turn, aside, room, g_stop.again) && nativeOk(N_VEH_PARK) && gameParkOn()) {  // askew: the game's park once more
        ++g_stop.again; a.since = now;
        vh::invoke<void>(N_VEH_PARK, p, veh, g_stop.to, g_stop.h, kGameParkHow, kGameParkTurn, TRUE);
        PED::SET_PED_KEEP_TASK(p, TRUE);
        logLine("parking: askew: the game's park once more");
        return true;
    }
    if (!g_stop.backIn && curbBackIn(w, rootOf(dx * dx + dy * dy), g_stop.again > 0)) {
        g_stop.backIn = true; g_stop.parking = true; g_stop.since = now; g_stop.run = CurbRun{}; g_stop.run.grace = kCurbOffAgain;
        parkAt(p, veh, g_stop.to, g_stop.h);
        logLine("parking: out of the place again: straight in");
        return true;
    }
    stopHard(now);
    g_stop.engine.since = now; g_stop.stands = parkStands(turn, 0.f, wheels);
    if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: parked, now waits in the car"); }
    return false;
}
void carStopTick() {
    static uint64_t step = 0;
    const uint64_t now = nowMs();
    if (now < step) return;
    step = now + 150;
    Entity me = PLAYER::PLAYER_PED_ID();
    if (me.valid()) rideOutTick(me, now);
    engineHeldTick();
    if (!g_stop.ped.valid()) return;
    Entity p = g_stop.ped, veh = g_stop.veh;
    // over: they or the car are gone, somebody else drives, you're no longer in it (you got out: a minute at most), or back in it
    if (!ENTITY::DOES_ENTITY_EXIST(p) || !ENTITY::DOES_ENTITY_EXIST(veh) || PED::IS_PED_DEAD_OR_DYING(p, TRUE) || vh::invoke<Entity>(N_SEAT_PED, veh, -1) != p) { g_stop = CarStop{}; return; }
    const bool inIt = PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(me, FALSE) == veh;
    if (g_stop.out ? (inIt || now - g_stop.since > 60000) : !inIt) { g_stop = CarStop{}; return; }
    const float v = ENTITY::GET_ENTITY_SPEED(veh);
    if (g_stop.searching) {  // on slowly, a look every 2 s
        if (v < 1.f) { if (!g_stop.stood) g_stop.stood = now; } else g_stop.stood = 0;
        if (nativeOk(N_POINT_ON_ROAD)) {  // curbLookOff
            const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
            if (vh::invoke<bool>(N_POINT_ON_ROAD, c)) { g_stop.wasOn = true; g_stop.offAt = 0; }
            else if (!g_stop.offAt) g_stop.offAt = now;
            CurbRoom room; const float u = curbMoves(g_stop.align, veh, now, room);
            bool wall = false;
            if (g_stop.offAt && v > 0.3f) {
                const float h = ENTITY::GET_ENTITY_HEADING(veh), fx = -fsin(h), fy = fsin(h + 1.5707963f), way = u < 0.f ? -1.f : 1.f, len = 2.7f + 0.6f + 0.5f * v + v * v / 6.f;
                for (int k = -1; k <= 1 && !wall; ++k) {
                    const float x = c.x + fy * 0.7f * float(k), y = c.y - fx * 0.7f * float(k);
                    wall = passRay(v3(x, y, c.z + 0.3f), v3(x + fx * way * len, y + fy * way * len, c.z + 0.3f), veh, true);
                }
            }
            const bool bumped = g_stop.fast - v > 1.5f;  // m/s in 150 ms: no brake does that
            g_stop.fast = v;
            if (const int w = curbLookOff(g_stop.wasOn, g_stop.offAt ? now - g_stop.offAt + 1 : 0, g_stop.stood ? now - g_stop.stood : 0, wall || curbTouches(room, u), bumped, g_stop.offAt && groundAt(c) == GROUND_ROAD)) {
                char m[200] = "parking: looking, "; appendS(m, sizeof m, curbLookOffWord(w)); appendS(m, sizeof m, ": stopped there, km/h "); appendU(m, sizeof m, uint64_t(v * 3.6f));
                appendS(m, sizeof m, ", after ms "); appendU(m, sizeof m, now - g_stop.since); logLine(m);
                stopHard(now);
                g_stop.align = CurbAlign{}; g_stop.engine.since = now;
                if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: stopped, now waits in the car"); }
                return;
            }
        }
        if (now < g_stop.lookAt) return;
        g_stop.lookAt = now + kCurbLookEvery;
        float h = 0, side = 0; int gap = 0; const char* why = "";
        char seen[620] = "";
        if (curbPlaceOf(veh, g_stop.to, h, side, gap, &why, nullptr, seen, sizeof seen, now - g_stop.since > kCurbTight)) {
            char m[820] = "parking: a place found on the way, after ms "; appendU(m, sizeof m, now - g_stop.since); appendS(m, sizeof m, ", metres off: ");
            appendU(m, sizeof m, uint64_t(dist3(g_stop.to, ENTITY::GET_ENTITY_COORDS(veh, FALSE)))); appendS(m, sizeof m, seen); logLine(m);
            g_stop.searching = false; g_stop.since = now; g_stop.h = h; g_stop.kerb = g_spotKerb; g_stop.map = g_spotMap; g_stop.go = ParkGo{}; g_stop.run = CurbRun{};
            parkAt(p, veh, g_stop.to, h);
            g_stop.parking = true;
            return;
        }
        const Vector3 at = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
        const bool onRoad = nativeOk(N_POINT_ON_ROAD) && vh::invoke<bool>(N_POINT_ON_ROAD, at);
        if (curbGiveUp(why, now - g_stop.since, onRoad) || !curbLookOn(why)) {
            char m[820] = "parking: looked on "; appendS(m, sizeof m, onRoad ? "(on the road) for ms " : "(off the road) for ms "); appendU(m, sizeof m, now - g_stop.since); appendS(m, sizeof m, ", no place: braked where they were: "); appendS(m, sizeof m, why); appendS(m, sizeof m, seen); logLine(m);
            stopHard(now);
            if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: stopped, now waits in the car"); }
            return;
        }
        // the drive it had came to its end (or there was none): around the block, slowly, still stopping for cars, people and lights
        if (onRoad && g_stop.stood && now - g_stop.stood > 6000 && !g_stop.wandered && nativeOk(N_DRIVE_WANDER)) {
            g_stop.wandered = true;
            TASK::TASK_VEHICLE_DRIVE_WANDER(p, veh, kCurbLookSpeed, kCruise, FALSE);
            PED::SET_PED_KEEP_TASK(p, TRUE);
            logLine("parking: standing while looking: on round the block, slowly");
        }
        return;
    }
    if (parkGoTick(p, veh, now, v)) return;
    if (g_stop.parking) {
        const uint64_t t = now - g_stop.since;
        float d;
        if (g_stop.gamePark) {  // the game parks it: done, or back to driving straight in
            const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
            const float dx = g_stop.to.x - c.x, dy = g_stop.to.y - c.y;
            d = rootOf(dx * dx + dy * dy);
            if (d < g_stop.gameBest) g_stop.gameBest = d;
            if (v > 0.3f) g_stop.stillSince = 0; else if (!g_stop.stillSince) g_stop.stillSince = now;
            const bool parked = nativeOk(N_VEH_PARKED) && vh::invoke<bool>(N_VEH_PARKED, veh);
            const int w = curbGamePark(d, g_stop.gameBest, v, now - g_stop.gameAt, g_stop.stillSince ? now - g_stop.stillSince : 0, parked);
            CurbRoom room; const float u = curbMoves(g_stop.align, veh, now, room);  // it backs up as well
            const bool touches = w == GPARK_GOING && parkTouches(room, u);
            if (touches) { char t[160] = "parking: the game's park was about to "; appendS(t, sizeof t, "touch somebody"); appendS(t, sizeof t, u < 0.f ? " behind, room cm " : " ahead, room cm "); curbCm(t, sizeof t, "", u < 0.f ? room.behind : room.ahead); logLine(t); brakeStop(p, veh, 1500); }
            if (w == GPARK_GOING && !touches) return;
            char m[220] = "parking: the game's park: "; appendS(m, sizeof m, touches ? "stopped" : curbGameParkWord(w)); appendS(m, sizeof m, ", after ms "); appendU(m, sizeof m, now - g_stop.gameAt);
            appendS(m, sizeof m, ", cm from the spot: "); appendU(m, sizeof m, uint64_t(d * 100.f)); appendS(m, sizeof m, parked ? ", the game says parked" : "");
            if (curbGameParkEnded(w)) {
                logLine(m);
                stopHard(now);
                g_stop.align = CurbAlign{}; g_stop.align.since = now;  // lined up first, then the engine
                if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: parked, now waits in the car"); }
                return;
            }
            if (g_stop.map.ok && !g_stop.go.over && d < kParkNear) { appendS(m, sizeof m, "; by the map from here"); parkGoStart(now, m); return; }              appendS(m, sizeof m, "; straight in as before"); logLine(m);
            g_stop.gamePark = false; g_stop.since = now; g_stop.run = CurbRun{}; g_stop.run.grace = kCurbOffAgain;
            parkAt(p, veh, g_stop.to, g_stop.h);
            return;
        }
        if (g_stop.map.ok && !g_stop.go.over) {  // driving in: not up the kerb
            CurbRoom room; curbMoves(g_stop.align, veh, now, room);
            const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
            if (g_stop.halt == PSTOP_KERB && dist3(c, g_stop.to) < kParkNear) { parkGoStart(now, "parking: driving in, about to climb the kerb: by the map from here"); return; }
        }
        if (const int w = curbLook(g_stop.run, veh, g_stop.to, g_stop.h, v, t, now, d)) {
            char m[820] = "parking: "; appendS(m, sizeof m, curbRunWord(w)); appendS(m, sizeof m, ", stopped after ms: "); appendU(m, sizeof m, t); appendS(m, sizeof m, ", cm from the spot: "); appendU(m, sizeof m, uint64_t(d * 100.f));
            if (curbTryNext(w, d, g_stop.tried)) {
                g_stop.tried = true;
                const Vector3 missed = g_stop.to;
                float h = 0, side = 0; int gap = 0; const char* why = "";
                char seen[620] = "";
                if (curbPlaceOf(veh, g_stop.to, h, side, gap, &why, &missed, seen, sizeof seen)) {
                    appendS(m, sizeof m, "; the next place on, metres off: "); appendU(m, sizeof m, uint64_t(dist3(g_stop.to, ENTITY::GET_ENTITY_COORDS(veh, FALSE)))); appendS(m, sizeof m, seen); logLine(m);
                    g_stop.since = now; g_stop.h = h; g_stop.kerb = g_spotKerb; g_stop.map = g_spotMap; g_stop.go = ParkGo{}; g_stop.run = CurbRun{};
                    parkAt(p, veh, g_stop.to, h);
                    return;
                }
                appendS(m, sizeof m, "; no next place: "); appendS(m, sizeof m, why);
            }
            const Vector3 at = ENTITY::GET_ENTITY_COORDS(veh, FALSE);
            if (nativeOk(N_DRIVE_WANDER) && curbLookAgain(w, d, nativeOk(N_POINT_ON_ROAD) && vh::invoke<bool>(N_POINT_ON_ROAD, at), g_stop.looked)) {  // not left in the street
                appendS(m, sizeof m, "; on slowly, looking again"); logLine(m);
                ++g_stop.looked;
                g_stop.parking = false; g_stop.tried = false; g_stop.gameTried = false; g_stop.run = CurbRun{}; g_stop.align = CurbAlign{};
                g_stop.searching = true; g_stop.wandered = true; g_stop.stood = 0; g_stop.since = now; g_stop.searchUntil = now + kCurbLookFor; g_stop.lookAt = now + kCurbLookEvery;
                TASK::TASK_VEHICLE_DRIVE_WANDER(p, veh, kCurbLookSpeed, kCruise, FALSE);
                PED::SET_PED_KEEP_TASK(p, TRUE);
                return;
            }
            logLine(m);
            stopHard(now);
            if (curbParked(w, d)) { g_stop.align = CurbAlign{}; g_stop.align.since = now; }  // alignTick; then the engine
            if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: parked, now waits in the car"); }
        } else if (curbGameParkNow(d, g_stop.gameTried) && nativeOk(N_VEH_PARK) && gameParkOn()) {
            g_stop.gameTried = true; g_stop.gamePark = true; g_stop.gameAt = now; g_stop.gameBest = d; g_stop.stillSince = 0;
            vh::invoke<void>(N_VEH_PARK, p, veh, g_stop.to, g_stop.h, kGameParkHow, kGameParkTurn, TRUE);
            PED::SET_PED_KEEP_TASK(p, TRUE);
            char m[120] = "parking: the game's park for the last metres, from cm: "; appendU(m, sizeof m, uint64_t(d * 100.f)); logLine(m);
        }
        return;
    }
    if (alignTick(p, veh, now)) return;
    if (g_stop.engine.since && nativeOk(N_VEH_ENGINE_ON) && nativeOk(N_ENGINE_SET) && curbEngineOff(g_stop.engine, v, vh::invoke<bool>(N_VEH_ENGINE_ON, veh), now)) {
        engineHold(p, veh);
        logLine(g_stop.engine.offs == 1 ? g_stop.stands ? "parking: parked, the engine off" : "parking: stopped, the engine off" : "parking: the engine ran again: off once more");
    }
    const bool getOut = g_stop.out && now - g_stop.since < 3000;  // just got out: braked at once, not counted
    if (v > 0.7f && (getOut || g_stop.rebrakes < 4) && (now >= g_stop.next || (getOut && now + 1700 >= g_stop.next))) {
        if (!getOut) {
            ++g_stop.rebrakes;
            char m[120] = "parking: the car still rolled, km/h "; appendU(m, sizeof m, uint64_t(v * 3.6f)); appendS(m, sizeof m, ": braked again, time "); appendU(m, sizeof m, uint64_t(g_stop.rebrakes));
            if (g_stop.rebrakes == 4) appendS(m, sizeof m, ", the last"); logLine(m);
        }
        stopHard(now);
    }
}
