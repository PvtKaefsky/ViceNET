// parkread.h and parkgo.h against a make-believe game: ground with a kerb, a car that is driven to a point (or reversed), other cars
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <initializer_list>
#include <type_traits>
#include "../src/curb.h"
#include "../src/parkmap.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
typedef unsigned long DWORD; typedef int BOOL; typedef uint64_t Any; constexpr BOOL TRUE = 1, FALSE = 0; constexpr DWORD INVALID_FILE_ATTRIBUTES = 0xFFFFFFFFu;
struct Vector3 { float x, y, z; }; Vector3 v3(float x, float y, float z) { return {x, y, z}; }
struct Entity { int id = 0; };
constexpr uint64_t N_GROUND_Z = 1, N_GROUND_MATERIAL = 2, N_VEH_PARK = 3, N_DRIVE_TO_COORD = 4, N_TEMP_ACTION = 5;
constexpr uint32_t kStraightIn = 1u | 2u | 0x01000000u;
namespace carhit { constexpr int kBuild = 1; } int getGameVersion() { return 1; }
char g_dir[4] = ""; void scpy(char* d, const char* s, size_t n) { snprintf(d, n, "%s", s); } void appendS(char* m, size_t n, const char* s) { const size_t l = strlen(m); snprintf(m + l, n - l, "%s", s); }
void appendU(char* m, size_t n, uint64_t u) { char t[24]; snprintf(t, 24, "%llu", (unsigned long long)u); appendS(m, n, t); } void appendCm(char* m, size_t n, float x) { char t[24]; snprintf(t, 24, "%.0f", x * 100); appendS(m, n, t); }
void curbCm(char* m, size_t n, const char* w, float x) { appendS(m, n, w); appendCm(m, n, x); }
uint64_t GetTickCount64() { return 1; } DWORD GetFileAttributesA(const char*) { return INVALID_FILE_ATTRIBUTES; }
float fsin(float x) { return std::sin(x); } uint64_t modelKey(const Entity& e) { return uint64_t(e.id); }
// the world: a street along (0,1) going up `hill`, the kerb kerbX(y) out, 14 cm high
float hill = 0, bend = 0, kerbAt = 2.4f; bool flat = false, holes = false; bool swings = false; int slowStart = 0;  // swings: its reverse turns; slowStart: steps before it reverses
float kerbX(float y) { return kerbAt + bend * y * y; }
struct Car { float x, y, h, u = 0, steer = 0; } me; ParkBox others[2]; int nother = 0;
struct Order { int kind = 0; float x = 0, y = 0; int wait = 0; } order; bool steeredBack = false; int parkCalls = 0, ground = 0; bool verbose = getenv("TRACE") != nullptr;
void logLine(const char* m) { if (verbose) puts(m); }
template <class R> R as(bool b) { if constexpr (std::is_same_v<R, bool>) return b; }
namespace vh {
template <class R> R go(uint64_t, Vector3 p, Any z, Any) { ++ground; const float g = p.y * hill + (p.x > kerbX(p.y) && !flat ? .14f : 0.f); if (g > p.z || (holes && int(p.y * 3) % 7 == 0)) return as<R>(false); *reinterpret_cast<float*>(z) = g; return as<R>(true); }
template <class R> R go(uint64_t, Vector3 p, unsigned, unsigned, Any, Any m, Any) { *reinterpret_cast<uint32_t*>(m) = p.x > kerbX(p.y) ? 0x1234u : kRoadMaterials[0]; return as<R>(true); }
template <class R> R go(uint64_t, uint64_t, Any lo, Any hi) { float* l = reinterpret_cast<float*>(lo); float* h = reinterpret_cast<float*>(hi); l[0] = -.95f; h[0] = .95f; l[1] = -2.5f; h[1] = 2.4f; return as<R>(true); }
template <class R> R go(uint64_t, Entity, Entity, Vector3 to, float, int, unsigned, int how, float, float) { order = {1, to.x, to.y}; steeredBack |= (how & 1024) != 0; return as<R>(true); }
template <class R> R go(uint64_t, Entity, Entity, Vector3, float, int, float, BOOL) { ++parkCalls; return as<R>(true); }
template <class R> R go(uint64_t, Entity, Entity, int what, int) { order = {what == 3 ? 2 : 0, 0, 0, slowStart}; return as<R>(true); }
template <class R, class... A> R invoke(uint64_t id, A... a) { return go<R>(id, a...); }
}
bool nativeOk(uint64_t) { return true; }
namespace ENTITY { Vector3 GET_ENTITY_COORDS(Entity, BOOL) { return {me.x, me.y, 0}; } float GET_ENTITY_HEADING(Entity) { return me.h; } }
namespace PED { void SET_PED_KEEP_TASK(Entity, BOOL) {} } namespace TASK { void CLEAR_PED_TASKS(Entity, BOOL, BOOL) { order = {}; } }
#include "../src/parkread.h"
struct ParkGo { bool on = false, over = false, second = false, temp = false, noBack = false; int what = PNEXT_SET, moves = 0, stuck = 0, worse = 0; float metres = 0, x2 = 0, y2 = 0; ParkPose from; uint64_t since = 0, at = 0, still = 0; };
struct Stop { Entity ped, veh; Vector3 to{}; float h = 0; bool gamePark = false, gameTried = false, parking = false, waitCar = false, stands = false; uint64_t gameAt = 0, stillSince = 0; float gameBest = 0, wasH = 0; int again = 0, halt = 0; CurbEngine engine; CurbAlign align; ParkMap map; ParkGo go; } g_stop;
bool gameParkOn() { return false; } void brakeStop(Entity, Entity, int) { order = {}; } void stopHard(uint64_t) { order = {}; g_stop.parking = false; } void waitInCar(Entity) {} bool parkLookOn(Entity, uint64_t) { return false; }
float curbMoves(CurbAlign& a, const Entity&, uint64_t now, CurbRoom& room) {  // as carstop.h's, with a map
    const ParkPose at = parkFacing(me.x, me.y, me.h); const float u = a.at ? ((me.x - a.x) * at.fx + (me.y - a.y) * at.fy) / (float(now - a.at) * .001f) : 0.f, gone = a.at ? u * float(now - a.at) * .001f : 0.f;
    const float turned = fsin(me.h - g_stop.wasH); g_stop.wasH = me.h; a.x = me.x; a.y = me.y; a.at = now;
    ParkRoom r; for (int i = 0; i < nother; ++i) if (!parkOffRoad(g_stop.map, others[i])) parkRoom(r, at, g_stop.map.own, others[i]);
    room.ahead = r.ahead; room.behind = r.behind; g_stop.halt = parkStop(g_stop.map, at, g_stop.map.own, others, nother, u, parkAbs(gone) > .03f ? turned / gone : 0.f, parkRoot); return u;
}
#include "../src/parkgo.h"
void drive(float dt) {
    float want = 0, way = 1, vmax = 0;
    if (order.kind == 2) { if (order.wait > 0) --order.wait; else { way = -1; vmax = 3.f; if (swings) want = .6f; } }                        // brake and reverse, straight
    else if (order.kind == 1) {
        vmax = kParkGoSpeed;
        const ParkPose at = parkFacing(me.x, me.y, me.h); const float a = parkAlong(at, order.x, order.y), o = parkOut(at, order.x, order.y), l2 = a * a + o * o;
        want = std::atan(2.9f * -2 * o / (l2 > 1 ? l2 : 1)); want = want > .6f ? .6f : want < -.6f ? -.6f : want;
    }
    me.steer += std::fmax(-dt, std::fmin(dt, want - me.steer));
    const float to = way * vmax, most = (vmax == 0 ? 5.f : 1.5f) * dt; me.u += std::fmax(-most, std::fmin(most, to - me.u));
    me.x += -std::sin(me.h) * me.u * dt; me.y += std::cos(me.h) * me.u * dt; me.h += me.u * dt * std::tan(me.steer) / 2.9f;
}
int main() {
    // the kerb as read: on the level, up and down hill, bends, no step (material only), missed reads
    for (float hl : {0.f, .08f, -.08f}) for (float b : {0.f, .015f, -.015f}) for (int how = 0; how < 3; ++how) {
        hill = hl; bend = b; flat = how == 1; holes = how == 2; kerbAt = 1.3f;
        ParkRead r[kParkReads]; ground = 0; parkKerbs(ParkPose{0, 0, 0, 1}, 0.f, r);
        int ok = 0; for (const ParkRead& q : r) if (q.ok) { ++ok; CHECK(std::fabs(q.out - kerbX(q.along)) < (flat ? .12f : .06f)); }
        CHECK(ok >= (holes ? 6 : kParkReads)); CHECK(ground < 420);
        ParkMap m; CHECK(parkMake(m, ParkPose{0, 0, 0, 1}, parkCar(Entity{1}), r, kParkReads, nullptr, 0, parkRoot)); CHECK(m.kerb && std::fabs(m.bend - b) < .008f); if (std::fabs(m.bend - b) >= .008f) { printf("  hill %.2f bend %.3f how %d: got %.4f used %d:", hl, b, how, m.bend, m.used); for (const ParkRead& q : r) if (q.ok) printf(" %.1f/%.2f", q.along, q.out); puts(""); }
    }
    // the moves
    hill = 0; flat = holes = false; int n = 0, worse = 0, hit = 0, up = 0, never = 0, fine = 0;
    for (int rev = 0; rev < 3; ++rev) { int runs = 0, good = 0; for (float b : {0.f, .012f, -.012f}) for (float gap : {1.6f, 2.5f, 90.f}) for (float turn : {-.3f, -.12f, .12f, .3f}) for (float aside : {-.8f, -.4f, .2f}) {
        slowStart = rev == 1 ? 110 : 0; swings = rev == 2; bend = b; kerbAt = 1.35f; order = {}; g_stop = Stop{}; me = Car{0, 0, 0};
        const ParkCar own = parkCar(Entity{1}); ParkRead r[kParkReads]; parkKerbs(ParkPose{0, 0, 0, 1}, 0.f, r);
        nother = 2; for (int i = 0; i < 2; ++i) { const float y = (i ? -1.f : 1.f) * (gap + 4.9f); others[i] = ParkBox{ParkPose{kerbX(y) - 1.35f, y, 0, 1}, own}; }
        if (!parkMake(g_stop.map, ParkPose{0, 0, 0, 1}, own, r, kParkReads, others, 2, parkRoot)) continue;
        const ParkPose s = parkAtOf(g_stop.map.place, 0, aside); me = Car{s.x, s.y, std::atan2(-s.fx, s.fy) + turn};
        const ParkPose q = parkFacing(me.x, me.y, me.h); if (parkClear(g_stop.map, q, own, true) < 0 || parkHits(q, own, others[0], 0.1f) || parkHits(q, own, others[1], 0.1f)) continue;
        const float was = parkOff(g_stop.map, q);
        uint64_t now = 1000; bool h = false, c = false; parkGoStart(now, "start");
        for (int t = 0; t < 4000 && g_stop.go.on; ++t) { drive(.02f); now += 20; if (t % 8 == 0) parkGoTick(g_stop.ped, g_stop.veh, now, std::fabs(me.u)); const ParkPose e = parkFacing(me.x, me.y, me.h); for (int i = 0; i < 2; ++i) h |= parkHits(e, own, others[i], 0.f); c |= parkClear(g_stop.map, e, own, true) < -.06f; }
        const ParkPose e = parkFacing(me.x, me.y, me.h);
        const float off = parkOff(g_stop.map, e);
        ++n; ++runs; hit += h; up += c; never += g_stop.go.on; worse += off > was + .15f; if (off < .7f) ++good; const bool ends = parkFine(parkTurn(g_stop.map, e), parkAside(g_stop.map, e), parkClear(g_stop.map, e, own, true)); fine += ends; CHECK(!ends || g_stop.stands); CHECK(g_stop.go.over);
        if (h || c || g_stop.go.on) printf("  rev %d bend %.3f gap %.1f turn %.2f aside %.2f: hit %d kerb %d on %d off %.2f\n", rev, b, gap, turn, aside, h, c, g_stop.go.on, off);
    }
    printf("reverse %s: %d runs, %d stand well or nearly\n", rev == 0 ? "straight" : rev == 1 ? "slow to begin" : "swings round", runs, good); }
    printf("%d runs: hit %d, kerb %d, never ended %d, left worse %d, good enough %d\n", n, hit, up, never, worse, fine);
    CHECK(n > 100 && hit == 0 && up == 0 && never == 0 && worse * 50 <= n && !steeredBack);
    printf(bad ? "%d failed\n" : "parkgo ok\n", bad); return bad != 0;
}
