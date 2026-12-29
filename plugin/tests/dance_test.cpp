// Runs dance.h against a made-up clock and clips: the order of the parts, where they join, and every way it ends.
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <map>
#define TRUE 1
#define FALSE 0
#define RAD2DEG 57.29578f
struct Vector3 { float x, y, z; }; struct Entity { int v; };
struct PairJob { Entity a, b; uint32_t da, ca, db, cb; bool loop, active, started, sure, holding; int retries; uint64_t stopAt, checkAt, keyAt; float seen; Vector3 pa, pb, la, lb; float ha, hb, lha, lhb; } g_pair;
uint64_t T = 1000; uint64_t nowMs() { return T; }
constexpr uint64_t N_REQ_DICT = 1, N_DICT_LOADED = 2; uint32_t missing = 0;
std::map<uint32_t, std::string> names;
uint32_t joaat(const char* s) { uint32_t h = 0; for (const char* p = s; *p; ++p) { h += uint8_t(*p); h += h << 10; h ^= h >> 6; } h += h << 3; h ^= h >> 11; h += h << 15; names[h] = s; return h; }
void scpy(char* d, const char* s, size_t n) { snprintf(d, n, "%s", s); }
void appendS(char* d, size_t n, const char* s) { size_t l = strlen(d); snprintf(d + l, n - l, "%s", s); }
namespace vh { template <class R> R invoke(uint64_t n, uint32_t d) { if constexpr (!std::is_void_v<R>) return R(n == N_DICT_LOADED && d != missing); } }
namespace ENTITY { Vector3 GET_ENTITY_COORDS(Entity, int) { return {}; } float GET_ENTITY_HEADING(Entity) { return 0; } }
void pairPlaceB(float, float, float) {} void pairLogGap(const char*) {} void pairLog(const char*, const char*) {} void emoteHoldSet(Entity, uint64_t) {}
uint64_t partAt; float partFrom; std::string trail; int joins, bad; float phaseNow();
float len() { return g_pair.loop ? 5800.f : 5000.f; }
float phaseNow() { float p = partFrom + float(T - partAt) / len(); return g_pair.loop ? p - int(p) : p > 1 ? 1 : p; }
float pairPhase(Entity, uint32_t, uint32_t) { return phaseNow(); }
void pairPlay(bool second, float ph) { if (second) { partAt = T; partFrom = ph; trail += names[g_pair.ca] + " "; ++joins; } }
#include "../src/dance.h"
int fails; void ok(bool c, const char* w) { printf("%s  %s\n", c ? "ok  " : "FAIL", w); fails += !c; }
void start(int kind) { g_pair = {}; g_pair.active = g_pair.started = g_pair.sure = true; trail = ""; joins = 0; partAt = T; partFrom = 0; g_pair.keyAt = 0; danceSet(kind); }
// a frame every 16 ms; keys: held from .. to (twice, if given). Returns the ms it took to be over, 0 = still dancing
uint64_t run(uint64_t ms, uint64_t k0 = 0, uint64_t k1 = 0, uint64_t k2 = 0, uint64_t k3 = 0) {
    uint64_t s = T, end = T + ms; float before = 0;
    for (; T < end; T += 16) {
        uint64_t t = T - s; bool mv = (k1 && t >= k0 && t < k1) || (k3 && t >= k2 && t < k3);
        if (danceKeys(mv, T)) { g_pair.active = false; return T - s; }
        int j = joins; before = phaseNow(); bool wasLoop = g_pair.loop; const Dance was = g_dance;
        danceTick(T);
        if (joins != j && wasLoop) {  // left the loop: at the spot the table names, within two frames
            const DanceKind& k = kDances[g_dance.kind - 1]; float best = 1;
            auto near_ = [&](float o) { float d = before - o; if (d < 0) d += 1; if (d < best) best = d; };
            if (g_dance.part == DN_FLOURISH) near_(k.fl[g_dance.last].out); else for (auto& e : k.end) near_(e.out);
            if (best > 0.008f) ++bad;
        } else if (joins != j) {  // left the step for a couple dance: the part and the spot the table names
            const DanceMove& m = kDanceSets[was.set - 1].move[was.turn]; float d = before - m.out;
            if (was.part != DN_STEP || was.step != m.outStep || d < 0 || d > 0.008f) ++bad;
        }
        if (!g_pair.loop && phaseNow() > 0.97f && !danceNext(T)) { g_pair.active = false; return T - s; }
    }
    return 0;
}
int count(const char* w) { int n = 0; for (size_t p = 0; (p = trail.find(w, p)) != std::string::npos; ++p) ++n; return n; }
int main() {
    char m[120];
    for (int k = 1; k <= 4; ++k) {  // the step, a couple dance after every three parts
        start(k); run(14000); snprintf(m, sizeof m, "dance %d: nothing but the step at first", k); ok(!count("intro") && count("idle") == 2, m);
        uint64_t e = run(270000); const DanceSet& t = kDanceSets[k - 1];
        snprintf(m, sizeof m, "dance %d goes on: %d times the step, %d couple dances", k, count("idle"), count("intro")); ok(!e && count("intro") >= 8 && count("idle") >= 4 * count("intro") - 2 && !count("loop"), m);
        bool all = true; for (int i = 0; i < t.moves; ++i) if (!count((std::string("jason_0_") + t.move[i].clip + " ").c_str())) all = false;
        ok(all, "every one of its couple dances came");
        start(k); run(8000); e = run(30000, 100, 180); ok(e && e < 200, "a tap in the step: over at once");
        start(k); while (g_dance.part != DN_MOVE && T < 100000000) run(16);
        e = run(30000, 100, 180); ok(e > 3000 && e < 5200, "a tap in a couple dance: over when it is through");
        start(k); while (g_dance.part != DN_MOVE) run(16);
        e = run(30000, 100, 3000); ok(e >= 500 && e < 700, "held: over after half a second");
    }
    for (int k = 5; k <= kDanceSetCount; ++k) {  // the close hold
        start(k); uint64_t e = run(120000); snprintf(m, sizeof m, "close %d goes on for two minutes: one step or two, one way in, %d flourishes", k, count("flourish"));
        ok(!e && count("intro") == 1 && count("idle") <= 2 && count("flourish") >= 5 && !count("outro"), m);
        e = run(30000, 100, 180); snprintf(m, sizeof m, "close %d: a tap, over with the way out after %d ms", k, int(e)); ok(e && e < 17000 && count("outro") == 1, m);
        start(k); run(40000); e = run(30000, 100, 5000); ok(e >= 500 && e < 700 && !g_pair.active, "held: over after half a second");
        start(k); run(40000); e = run(30000, 100, 150, 500, 600); ok(e >= 490 && e < 600, "tapped again: over at once");
    }
    ok(bad == 0, "every part began where it fits");
    start(1); uint64_t e = run(400000); ok(e > 300000 && e < 325000, "never touched: ends by itself after five minutes");
    start(5); e = run(400000); ok(e > 300000 && e < 325000 && count("outro") == 1, "the close one too, with its way out");
    start(5); missing = joaat((std::string(kDances[0].path) + "flourish@var_a").c_str()); run(90000); ok(count("flourish_a") == 0 && count("loop") >= 1 && g_pair.active, "a flourish that isn't loaded: the loop goes on"); missing = 0;
    start(1); missing = joaat(kMoveEdm[0].dict); run(200000); ok(count("idle") > 8 && g_pair.active, "a couple dance that isn't loaded: the step goes on"); missing = 0;
    start(5); missing = joaat((std::string(kDances[0].path) + "loop").c_str()); ok(run(60000) > 0, "no loop: over after the way in"); missing = 0;
    start(5); while (g_dance.part != DN_IN) run(16); run(30, 1, 30); e = run(30000); ok(e && count("outro") == 1 && !count("flourish"), "a tap during the way in ends it after the first loop");
    start(0); ok(!dancing(), "an ordinary pair is no dance"); start(9); ok(!dancing(), "an unknown number is no dance");
    ok(dancePassed(0.95f, 0.02f, 0.f) && dancePassed(0.95f, 0.02f, 0.97f) && !dancePassed(0.1f, 0.2f, 0.f) && dancePassed(0.1f, 0.2f, 0.12f) && !dancePassed(0.2f, 0.19f, 0.5f), "the loop's own join");
    printf("%d failed\n", fails); return fails != 0;
}
