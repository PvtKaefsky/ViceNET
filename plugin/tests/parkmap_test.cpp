#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <initializer_list>
#include "../src/parkmap.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
float root(float v) { return std::sqrt(v); }
float noise(float a) { return (std::rand() / float(RAND_MAX) * 2 - 1) * a; }
// the kerb as it is in the world: out = o + s*a + b*a*a in the picked place's frame
struct True { float o, s, b; };
int reads(const True& t, ParkRead* r, float n) { for (int i = 0; i < kParkReads; ++i) { const float a = (i - kParkReads / 2) * kParkStep; r[i] = ParkRead{a, t.o + (t.s + t.b * a) * a + noise(n), true}; } return kParkReads; }
ParkBox boxAt(const ParkPose& f, float a, float o, ParkCar c, float turn = 0) { ParkPose p = parkAtOf(f, a, o); p.fx = f.fx * std::cos(turn) - f.fy * std::sin(turn); p.fy = f.fy * std::cos(turn) + f.fx * std::sin(turn); return ParkBox{p, c}; }
ParkPose frameAt(int deg) { const float h = deg * 0.0174533f; return ParkPose{100, 200, -std::sin(h), std::cos(h)}; }

// a car on two axles, driven as the plugin would: straight back; forwards steering for the point. mean: the worst seen
struct Run { int moves; float turn, aside, clear; bool hit; int end; };
Run drive(const ParkMap& m, ParkPose p, const ParkBox* b, int n, float vmax, float hand) {
    Run w{0, 0, 0, 99, false, 0};
    for (;;) {
        ParkRoom r; for (int i = 0; i < n; ++i) if (!parkOffRoad(m, b[i])) parkRoom(r, p, m.own, b[i]);
        const ParkNext g = parkNext(m, p, r, w.moves, false, root);
        w.turn = parkTurn(m, p); w.aside = parkAside(m, p); w.end = g.what;
        if (getenv("TRACE")) printf("  T along %.2f aside %.2f turn %.3f clear %.2f room %.2f/%.2f -> %s %.2f\n", parkAlong(m.place, p.x, p.y), w.aside, w.turn, parkClear(m, p, m.own, true), r.ahead, r.behind, parkNextWord(g.what), g.metres);
        if (g.what == PNEXT_SET || g.what == PNEXT_LEAVE) return w;
        ++w.moves;
        float u = 0, steer = 0, gone = 0, next = 0; bool brake = false; ParkPose was = p; float k = 0, seen = 0;
        for (float t = 0; t < 12; t += 0.02f) {
            const float way = g.what == PNEXT_BACK ? -1.f : 1.f;
            float want = 0;
            const bool half = gone > g.metres * 0.5f; const float a = parkAlong(p, half ? g.x2 : g.x, half ? g.y2 : g.y), o = parkOut(p, half ? g.x2 : g.x, half ? g.y2 : g.y), l2 = a * a + o * o;
            want = std::atan(2.9f * -2 * o / (l2 > 1 ? l2 : 1)); want = want > .6f ? .6f : want < -.6f ? -.6f : want;
            steer += std::fmax(-0.02f * hand, std::fmin(0.02f * hand, want - steer));
            if (t >= next) {  // the plugin's look, every 150 ms
                next = t + 0.15f;
                const float d = parkAlong(was, p.x, p.y); seen = d / 0.15f;
                k = std::fabs(d) > 0.02f ? (was.fx * p.fy - was.fy * p.fx) / d : 0; was = p;
                if (!brake && parkMove(gone, g.metres, std::fabs(seen), parkStop(m, p, m.own, b, n, seen, k, root), int(t * 1000), 0)) brake = true;
            }
            if (brake) u -= way * std::fmin(std::fabs(u), 5.f * 0.02f); else u += way * std::fmin(1.5f * 0.02f, vmax - std::fabs(u));
            if (brake && std::fabs(u) < 0.01f) break;
            p = parkOn(p, u * 0.02f, std::tan(steer) / 2.9f, root); gone += std::fabs(u) * 0.02f;
            const float c = parkClear(m, p, m.own, true); if (c < w.clear) w.clear = c;
            for (int i = 0; i < n; ++i) if (parkHits(p, m.own, b[i], 0.f)) w.hit = true;
        }
    }
}
int main() {
    const ParkCar mid{0.95f, 2.4f, 2.5f}, wide{1.15f, 2.9f, 3.0f};
    { const float lo[4] = {-1.02f, -2.6f, -.5f}, hi[4] = {1.02f, 2.4f, 1.f}; const ParkCar c = parkCarOf(lo, hi); CHECK(c.half == 1.02f && c.nose == 2.4f && c.tail == 2.6f); }
    { const float lo[4] = {}, hi[4] = {}; const ParkCar c = parkCarOf(lo, hi); CHECK(c.half == 1.f && c.nose == 2.6f); }
    for (int deg = 0; deg < 360; deg += 15) {
        const ParkPose f = frameAt(deg); ParkRead r[kParkReads]; ParkMap m;
        // straight, at a small angle
        reads({1.4f, 0.03f, 0}, r, 0.05f);
        CHECK(parkMake(m, f, mid, r, kParkReads, nullptr, 0, root)); CHECK(m.kerb && m.bend == 0 && std::fabs(m.out0 - 1.4f) < .06f && std::fabs(m.slope - .03f) < .02f);
        CHECK(std::fabs(parkClear(m, m.place, mid, false) - kParkAir) < .02f);
        // coarse reads (35 cm apart) are still a straight kerb
        reads({1.4f, 0, 0}, r, 0.17f); CHECK(parkMake(m, f, mid, r, kParkReads, nullptr, 0, root)); CHECK(m.kerb && std::fabs(m.out0 - 1.4f) < .15f);
        // bends both ways, 14 m and 30 m
        for (float R : {14.f, -14.f, 30.f, -30.f}) {
            reads({1.5f, 0.05f, 0.5f / R}, r, 0.05f); CHECK(parkMake(m, f, wide, r, kParkReads, nullptr, 0, root));
            CHECK(m.kerb && std::fabs(m.bend - .5f / R) < .008f); CHECK(std::fabs(parkClear(m, m.place, wide, false) - kParkAir) < .03f);
        }
        // a driveway: three reads gone deep, two missed
        reads({1.4f, 0, 0}, r, 0.05f); r[4].out += 3; r[5].out += 3.1f; r[6].out += 2.9f; r[0].ok = r[10].ok = false;
        CHECK(parkMake(m, f, mid, r, kParkReads, nullptr, 0, root)); CHECK(m.kerb && m.bend == 0 && std::fabs(m.out0 - 1.4f) < .1f);
        // no kerb: the place stays, only the cars count
        for (auto& q : r) q.ok = false;
        ParkBox two[3] = {boxAt(f, 5.2f, 0.1f, mid), boxAt(f, -6.5f, 0, mid), boxAt(f, 0, -3.5f, wide)};
        CHECK(parkMake(m, f, mid, r, kParkReads, two, 3, root)); CHECK(!m.kerb && std::fabs(m.moved) < .001f);
        CHECK(std::fabs(m.front - 2.7f) < .01f && std::fabs(m.rear + 4.1f) < .01f); CHECK(std::fabs(m.slid + .3f) < .01f);  // rear bumper ahead, front bumper behind; back a little
        // a gap too short, a van; and scooters on the pavement that don't count
        two[1] = boxAt(f, -4.5f, 0, mid); CHECK(!parkMake(m, f, wide, r, kParkReads, two, 3, root));
        reads({1.3f, 0, 0}, r, .02f); two[0] = boxAt(f, 2, 2.2f, ParkCar{.3f, .8f, .8f}); two[1] = boxAt(f, -9, 0, mid);
        CHECK(parkMake(m, f, mid, r, kParkReads, two, 2, root)); CHECK(m.front == 99.f && parkOffRoad(m, two[0]) && !parkOffRoad(m, two[1]));
        // bumper to bumper
        ParkRoom room; parkRoom(room, m.place, mid, boxAt(m.place, 7.5f, 0, mid)); parkRoom(room, m.place, mid, boxAt(m.place, -6, .4f, wide)); parkRoom(room, m.place, mid, boxAt(m.place, 5, -3, wide));
        CHECK(std::fabs(room.ahead - 2.6f) < .01f && std::fabs(room.behind - .6f) < .01f);
        // brakes for the one behind and for the kerb, not for what it leaves
        const ParkBox behind = boxAt(m.place, -6, 0, mid);
        CHECK(parkStop(m, m.place, mid, &behind, 1, -2.f, 0, root) == PSTOP_CAR); CHECK(parkStop(m, m.place, mid, &behind, 1, 2.f, 0, root) == PSTOP_NO); CHECK(parkStop(m, m.place, mid, &behind, 1, -.5f, 0, root) == PSTOP_NO);
        const ParkBox slant = boxAt(m.place, 0, -.1f, mid, -.5f);
        CHECK(parkStop(m, slant.at, mid, nullptr, 0, 3.f, 0, root) == PSTOP_KERB); CHECK(parkStop(m, m.place, mid, nullptr, 0, 3.f, 0, root) == PSTOP_NO);
    }
    // left askew, in gaps: moved until it stands well. Cars never touched, the kerb never climbed, never left worse. hand: how fast the driver steers, rad/s
    for (float hand : {0.5f, 1.f, 2.f}) {
    int gr[4] = {}, gs[4] = {}, runs = 0, set = 0, hits = 0, up = 0, worse = 0, most = 0, total = 0; float worst = 99;
    for (int deg = 0; deg < 360; deg += 90) for (float gap : {2.4f, 3.2f, 5.f, 40.f}) for (float bend : {0.f, .5f / 25, -.5f / 25}) for (const ParkCar& own : {mid, wide})
    for (float turn : {-.32f, -.15f, 0.f, .15f, .32f}) for (float aside : {-.9f, -.5f, 0.f, .25f}) for (float v : {1.2f, 2.5f}) {
        const ParkPose f = frameAt(deg); ParkRead r[kParkReads]; reads({own.half + .3f, 0, bend}, r, .04f);
        const float free = gap / 2;
        const ParkBox b[2] = {boxAt(f, own.nose + free + mid.tail, bend * 25, mid, -bend * 10), boxAt(f, -own.tail - free - mid.nose, bend * 25, mid, bend * 10)};
        ParkMap m; if (!parkMake(m, f, own, r, kParkReads, b, 2, root)) continue;
        const ParkPose p = boxAt(m.place, 0, aside, own, turn).at;
        if (parkHits(p, own, b[0], .1f) || parkHits(p, own, b[1], .1f)) continue;
        const float before = parkClear(m, p, own, true);
        const Run w = drive(m, p, b, 2, v, hand);
        const int gi = gap < 3 ? 0 : gap < 4 ? 1 : gap < 6 ? 2 : 3; ++gr[gi]; gs[gi] += w.end == PNEXT_SET || (std::fabs(w.turn) < .07f && w.aside > -.5f); ++runs; set += w.end == PNEXT_SET; hits += w.hit; worse += std::fabs(w.aside) + 4 * std::fabs(w.turn) > parkOff(m, p) + .15f; total += w.moves; if (w.moves > most) most = w.moves;
        if (before > 0) { up += w.clear < -.12f; if (w.clear < worst) worst = w.clear; }
        if (w.end != PNEXT_SET && getenv("SHOW")) printf("gap %.1f bend %.3f half %.2f turn %.2f aside %.2f v %.1f -> moves %d turn %.3f aside %.2f end %d\n", gap, bend, own.half, turn, aside, v, w.moves, w.turn, w.aside, w.end);
    }
    printf("moves: %d runs, stands well %d (%.1f%%), touched a car %d, over the kerb %d (worst %.2f m), moves mean %.1f most %d\n", runs, set, 100.f * set / runs, hits, up, worst, float(total) / runs, most);
    printf("well, or nearly (4 degrees, 50 cm), by free room in the gap: 2.4 m %d%%, 3.2 m %d%%, 5 m %d%%, open %d%%\n", 100 * gs[0] / gr[0], 100 * gs[1] / gr[1], 100 * gs[2] / gr[2], 100 * gs[3] / gr[3]);
    printf("hand %.1f, left worse than it was: %d\n", hand, worse);
    CHECK(hits == 0); CHECK(up == 0); CHECK(worse * 100 <= runs); CHECK(gs[2] * 100 >= gr[2] * 80);  // was 85: since a move that gains less than 30 cm isn't made
     CHECK(gs[3] * 100 >= gr[3] * 95);
    }
    printf(bad ? "%d BAD\n" : "parkmap ok\n", bad); return bad != 0;
}
