// overtake_rules.h: when they overtake, on which side, and when not
#include <initializer_list>
#include <cmath>
#include <cstdio>
#include "../src/overtake_rules.h"
using namespace pass;
static int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; std::printf("FAIL line %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    const float v = 9, want = 22;
    CHECK(heldUp(9, 22) && heldUp(18, 22) && !heldUp(20, 22) && !heldUp(3, 8));
    // the case: a truck ahead, nobody beside it
    Car a[] = {{14, 0.3f, 9, false}};
    CHECK(blocker(a, 1, v, want) == 0 && laneFree(a, 1, 0, -1, v, want) && laneFree(a, 1, 0, 1, v, want));
    // nobody ahead in the lane, too far, as fast as we want to be, coming towards us, or yours
    { Car c[] = {{14, 3.6f, 9, false}}; CHECK(blocker(c, 1, v, want) < 0); }
    { Car c[] = {{40, 0, 9, false}}; CHECK(blocker(c, 1, v, want) < 0); }
    { Car c[] = {{14, 0, 21, false}}; CHECK(blocker(c, 1, v, want) < 0); }
    { Car c[] = {{14, 0, -9, false}}; CHECK(blocker(c, 1, v, want) < 0); }
    { Car c[] = {{30, 0, 5, false}, {14, 0, 9, true}}; CHECK(blocker(c, 2, v, want) < 0); }
    // standing in the way: past it as well
    { Car c[] = {{12, 0, 0, false}}; CHECK(blocker(c, 1, 2, want) == 0); }
    // the lane: somebody beside us, beside them, coming towards us, fast from behind; far off or behind and slow: free
    { Car c[] = {a[0], {0, -3.6f, 9, false}}; CHECK(!laneFree(c, 2, 0, -1, v, want) && laneFree(c, 2, 0, 1, v, want)); }
    { Car c[] = {a[0], {16, -3.4f, 9, false}}; CHECK(!laneFree(c, 2, 0, -1, v, want)); }
    { Car c[] = {a[0], {70, -3.6f, -14, false}}; CHECK(!laneFree(c, 2, 0, -1, v, want)); }
    { Car c[] = {a[0], {-20, 3.6f, 22, false}}; CHECK(!laneFree(c, 2, 0, 1, v, want)); }
    { Car c[] = {a[0], {-20, 3.6f, 9, false}, {115, -3.6f, -14, false}, {60, 3.6f, 20, false}}; CHECK(laneFree(c, 4, 0, 1, v, want) && !laneFree(c, 4, 0, -1, v, 14)); }
    { Car c[] = {a[0], {45, 3.6f, 0, false}}; CHECK(!laneFree(c, 2, 0, 1, v, want)); }  // a parked one further on
    CHECK(over(-9, true, 3000) == PAST && over(5, true, 3000) == GOING && over(10, false, 1000) == SHUT && over(2, false, 1000) == GOING && over(5, true, 9000) == LONG);
    CHECK(faster(22, 9) == 22 && faster(22, 18) == 25 && faster(40, 38) == 42);
    // a getaway in the game's own style: with you aboard a road car only, the file not there, and not for a slow move out of a tight spot
    CHECK(dash::use(true, true, true, 22) && !dash::use(false, true, true, 22) && !dash::use(true, false, true, 22) && !dash::use(true, true, false, 22) && !dash::use(true, true, true, 10));
    CHECK((dash::kStyle & (1u | 2u | 0x80u)) == 0 && dash::kStyle == (4u | 8u | 0x10u | 0x20u | 0x100000u));
    // to a place, from standing: ours up to 5 m/s, then the game's down to 1; with no place, the game's
    CHECK(!dash::rolls(false, false, 0) && !dash::rolls(false, false, 4) && dash::rolls(false, false, 5) && dash::rolls(false, true, 3) && !dash::rolls(false, true, 0.5f));
    CHECK(dash::rolls(true, false, 0));
    {   // the one right ahead: in time, and to their speed
        auto one = [](float a, float r, float w, float v) { const pass::Car c{a, r, w, false}; return dash::ease(&c, 1, v); };
        CHECK(one(60, 0, 0, 20) == 0 && one(40, 0, 0, 20) == 5);                    // standing there: 43 m to slow down in, and the cars themselves
        CHECK(one(30, 0, 15, 30) > 15.5f && one(30, 0, 15, 30) < 16.5f && one(45, 0, 15, 30) == 0);
        CHECK(one(20, 3.5f, 0, 20) == 0 && one(20, 0, -10, 20) == 0);               // the next lane; coming towards us
        CHECK(one(20, 0, 19, 20) == 0 && one(-10, 0, 0, 20) == 0 && one(8, 0, 0, 4) == 0);  // as fast as us; behind; slow already
        const pass::Car two[2] = {{25, 0, 12, false}, {33, 1, 0, false}}; CHECK(dash::ease(two, 2, 20) == 5);
    }
    {   // round them first: seen before the brake would be due, with time to get across; else the brake
        auto one = [](float a, float r, float w, float v) { const pass::Car c{a, r, w, false}; return dash::dodge(&c, 1, v); };
        CHECK(one(60, 0, 0, 20) == 0 && one(70, 0, 0, 20) < 0);                     // standing there, 20 m/s: from 65 m on, the brake from 49
        CHECK(one(40, 0, 0, 20) == 0 && one(38, 0, 0, 20) < 0);                     // under 1.7 s: no time to get across
        CHECK(one(40, 3.6f, 0, 20) < 0 && one(40, 0, -10, 20) < 0 && one(40, 0, 19, 20) < 0 && one(-9, 0, 0, 20) < 0);
        CHECK(one(12, 0, 0, 5) == 0);                                               // slowed down behind them: round them then
        for (float v = 8; v <= 35; v += 1) for (float w = 0; v - w >= 3; w += 1) {  // always looked for before the brake
            float first = 0; for (float a = 150; a > 3 && !first; a -= 0.5f) if (one(a, 0, w, v) == 0) first = a;
            const pass::Car c{first, 0, w, false}; CHECK(first > 0 && dash::ease(&c, 1, v) == 0);
        }
        const pass::Car q[3] = {{30, 0, 0, false}, {24, 0.4f, 3, false}, {38, 0, 0, false}}; CHECK(dash::dodge(q, 3, 15) == 1);  // the nearest
        for (float s = 5; s <= 40; s += 1) {  // always as far on, the same way
            const float to = dash::aim(s), k = dash::reach(to); CHECK(k > 1.f && to * k > 199.f && to * k < 201.f);
        }
        {   // who shuts the lane, and why
            const pass::Car c[] = {{14, 0, 9, false}, {0, -3.6f, 9, false}, {70, 3.6f, -14, false}}; int who = -1, why = 0;
            CHECK(!laneFree(c, 3, 0, -1, 9, 22, &who, &why) && who == 1 && why == 2 && !laneFree(c, 3, 0, 1, 9, 22, &who, &why) && who == 2 && why == 3);
            const pass::Car d[] = {{14, 0, 9, false}, {-20, 3.6f, 22, false}}; CHECK(!laneFree(d, 2, 0, 1, 9, 22, &who, &why) && who == 1 && why == 4);
        }
        {   // on their bumper at their own speed: drops back; far enough: no
            auto ez = [](float a, float w, float v) { const pass::Car c{a, 0, w, false}; return dash::ease(&c, 1, v); };
            CHECK(ez(6, 14, 14) > 11.9f && ez(6, 14, 14) < 12.1f && ez(8, 14, 14.5f) > 0 && ez(12, 14, 14) == 0 && ez(6, 20, 14) == 0 && ez(6, 0, 4) == 0);
        }
        {   // behind them at their speed: past them, with room; not when closing in with no time (the brake's), nor as fast as wanted
            auto bh = [](float a, float w, float v, float want) { const pass::Car c{a, 0, w, false}; return dash::behind(&c, 1, v, want); };
            CHECK(bh(14, 12, 13, 22) == 0 && bh(6, 12, 13, 22) < 0 && bh(14, 5, 13, 22) < 0 && bh(14, 20, 21, 22) < 0);
        }
        CHECK(dash::level(4, 0, 50, 50) && !dash::level(9, 0, 50, 50) && dash::level(-9, -0.1f, 90, 90) && !dash::level(8, -0.1f, 60, 60) && dash::level(6, -0.1f, -60, 60));
        {   // empty and parked: later, and only in the way; a queue at a light as before
            auto e = [](float a, float r, float v, bool empty) { const pass::Car c{a, r, 0, false, empty}; return dash::ease(&c, 1, v); };
            CHECK(e(55, 0, 26, false) > 0 && e(55, 0, 26, true) == 0 && e(40, 0, 26, true) > 0 && e(20, 1.6f, 20, true) == 0 && e(20, 1.6f, 20, false) > 0);
            for (float v = 8; v <= 35; v += 1) { float first = 0; for (float a = 150; a > 3 && !first; a -= 0.5f) { const pass::Car c{a, 0, 0, false, true}; if (dash::dodge(&c, 1, v) == 0) first = a; }
                const pass::Car c{first, 0, 0, false, true}; CHECK(first > 0 && dash::ease(&c, 1, v) == 0); }
        }
        {   // a bend to the right, 100 m round: who's straight on from the nose stands beside the road; who's on it is in the way
            float k = 0; for (int i = 0; i < 20; ++i) k = dash::bendOf(k, -0.02f, 0.1f, 20);  // 0.2 rad/s at 20 m/s
            CHECK(k > 0.0095f && k < 0.0105f && dash::bendOf(k, 0, 1.f, 20) == 0 && dash::bendOf(k, 0, 0.1f, 2) == 0);
            pass::Car c[] = {{40, 0, 0, false}, {40, 8, 0, false}, {-20, 0, 0, false}}; dash::way(c, 3, k);
            CHECK(c[0].right < -7 && c[1].right > -0.5f && c[1].right < 0.5f && c[2].right == 0 && dash::ease(c, 1, 20) == 0 && dash::ease(c + 1, 1, 20) > 0);
        }
        {   // the lane of somebody far off, by the way they stand. A bend of 100 m, them 60 m on: in our lane, and in the one to the right
            const float R = 100, t = 0.6f, sn = __builtin_sinf(t), cs = __builtin_cosf(t);
            auto at = [&](float lane, float v, float k) { pass::Car c{(R - lane) * sn, R - (R - lane) * cs, v * cs, false}; c.side = v * sn; c.axis = dash::axis(sn, cs); dash::way(&c, 1, k); return c.right; };
            CHECK(mag(at(0, 10, 0)) < 0.1f && at(3.6f, 10, 0) > 3.f && at(-3.6f, 10, 0) < -3.f);            // driving: before we turn
            CHECK(mag(at(0, 0, 0.005f)) < 0.1f && at(3.6f, 0, 0.005f) > 3.f && at(-3.6f, 0, 0.005f) < -3.f);  // standing: once we turn that way
            // straight on, them in the next lane, our nose 2 degrees off towards them, 70 m on: seen "in front" before
            const float e = 0.035f; pass::Car c{70, 3.6f - 70 * e, 0, false}; CHECK(mag(c.right) < 1.7f);
            c.axis = dash::axis(-__builtin_sinf(e), __builtin_cosf(e)); dash::way(&c, 1, 0); CHECK(c.right > 1.7f && dash::ease(&c, 1, 34) == 0 && dash::dodge(&c, 1, 34) < 0);
            pass::Car q{70, 0.2f, 0, false}; q.axis = 0; dash::way(&q, 1, 0); CHECK(dash::ease(&q, 1, 34) > 0);  // in ours: as before
            pass::Car f{30, 1.3f, 0, false}; f.axis = 0; f.facing = true; CHECK(dash::ease(&f, 1, 20) == 0); f.right = 0.2f; CHECK(dash::ease(&f, 1, 20) > 0);
            CHECK(dash::axis(0, -1) == 0 && dash::axis(0.5f, -0.866f) < 0 && dash::axis(0.5f, 0.866f) > 0);
            CHECK(!dash::sure(true, 100, 70, 34) && dash::sure(true, 400, 70, 34) && dash::sure(false, 0, 40, 34));
        }
        {   // the brake bit by bit: a car that follows the speed asked with up to 8 m/s2 stays behind them, and isn't told to drop it all at once
            CHECK(dash::soft(29, 5, 4) > 25 && dash::soft(6, 5, 4) == 5 && dash::soft(29, 5, 12) == 5);
            for (float v0 = 10; v0 <= 35; v0 += 1) for (float w = 0; v0 - w >= 4; w += 3) {
                const float shut = v0 - w; float v = v0, x = dash::from(pass::Car{0, 0, w, false}, v0, shut) + 5.5f, asked = v0, least = 99, drop = 0; const float dt = 0.1f;
                for (float t = 0; t < 14; t += dt) {
                    const pass::Car c{x, 0, w, false}; float to = dash::ease(&c, 1, v);
                    if (to > 0) { to = dash::soft(v, to, dash::need(c, v)); if (v - to > drop) drop = v - to; asked = to; }
                    float a = (asked - v) / 0.4f; a = a < -8 ? -8 : a > 3 ? 3 : a; v += a * dt; x -= (v - w) * dt; if (x < least) least = x;
                }
                if (w > dash::kCrawl) CHECK(least > 5.f);  // slower than that: it never goes under kCrawl itself
                CHECK(drop < 7.f);
            }
        }
        {   // somebody across, at a right angle or not quite, from either side: seen each 0.1 s, the speed asked followed with up to 8 m/s2 0.2 s later
            int by[2][3][2] = {}, met = 0, hits = 0, plain = 0, idle = 0, runs = 0;
            for (float v0 = 8; v0 <= 32; v0 += 3) for (float w = 5; w <= 20; w += 3) for (float dir = -1; dir <= 1; dir += 2) for (float tilt = -0.5f; tilt <= 0.5f; tilt += 0.25f) for (float late = -3; late <= 3; late += 0.25f) {
                const float sd = w * dir * __builtin_cosf(tilt), al = w * __builtin_sinf(tilt), tc = 5.f;  // at tc they're on our line; we'd be, "late" s after
                float a = v0 * (tc + late) - al * tc, r = -sd * tc, x = 0, v = v0, asked = v0, was = v0; bool hit = false, would = false, braked = false; int seen = 0;
                const float dt = 0.02f; ++runs;
                for (int k = 0; k < 600; ++k) {
                    const float t = k * dt, ca = a + al * t, cr = r + sd * t;
                    if (k % 5 == 0) {
                        pass::Car c{ca - x, cr, al, false}; c.side = sd; float to = 0; const float need = dash::cross(c, v, 0, to);
                        seen = need > 0 ? seen + 1 : 0; was = asked;
                        if (seen >= 3 || need > 7) { asked = dash::soft(v, to, need); braked = true; } else if (braked && dash::holds(c, v, 0)) asked = v < dash::kCreep ? dash::kCreep : v; else if (!need) asked = v0;
                    }
                    float acc = (was - v) / 0.4f; acc = acc < -8 ? -8 : acc > 3 ? 3 : acc; v += acc * dt; if (v < 0) v = 0; x += v * dt;
                    const float ex = 2.4f + 0.3f, wd = 1.f + 0.1f;
                    if (mag(ca - x) < ex + wd - 0.4f && mag(cr) < ex + wd - 0.4f) hit = true;
                    if (mag(ca - v0 * t) < ex + wd - 0.4f && mag(cr) < ex + wd - 0.4f) would = true;
                }
                if (hit) { ++by[would][v0 < 14 ? 0 : v0 < 23 ? 1 : 2][w < 11 ? 0 : 1]; }
                met += would; hits += would && hit; plain += !would && hit; idle += !would && braked;
            }
            std::printf("across: %d runs, %d would meet, %d still do, %d new, %d braked for nothing\n", runs, met, hits, plain, idle);
            for (int q = 0; q < 2; ++q) std::printf("across %s by our speed: %d+%d %d+%d %d+%d\n", q ? "still" : "new", by[q][0][0], by[q][0][1], by[q][1][0], by[q][1][1], by[q][2][0], by[q][2][1]);
            CHECK(met > 200 && hits * 50 < met && plain * 200 < runs && idle * 4 < runs);
        }
        {   // no crossing: along with us, coming towards us (on a bend as well), standing, behind, gone past
            auto x = [](float a, float r, float al, float sd, float k) { pass::Car c{a, r, al, false}; c.side = sd; float to = 0; return dash::cross(c, 20, k, to); };
            CHECK(x(30, 3, 15, 0.5f, 0) == 0 && x(40, -4, -20, 0, 0) == 0 && x(30, 0, 0, 0, 0) == 0 && x(-20, -10, 0, 10, 0) == 0 && x(25, 8, 0, 10, 0) == 0);
            CHECK(x(25, -12, 0, 10, 0) > 3.5f && x(25, 12, 0, -10, 0) > 3.5f);
            const float R = 60, t = 0.7f; CHECK(x(R * __builtin_sinf(t), R - (R + 3.6f) * __builtin_cosf(t), -15 * __builtin_cosf(t), -15 * __builtin_sinf(t), 1 / R) == 0);
            auto in = [](float a, float r, float al, float sd) { pass::Car c{a, r, al, false}; c.side = sd; return dash::cutsIn(c, 0); };
            CHECK(in(12, 3.4f, 15, -1.8f) && in(12, -3.4f, 15, 1.8f) && !in(12, 3.4f, 15, 1.8f) && !in(12, 3.4f, 15, -0.4f) && !in(60, 3.4f, 15, -1.8f) && !in(12, 3.4f, 2, -8));
        }
        CHECK(!(dash::kPast & 0x01000000u) && !(dash::kPast & 3u) && dash::kPast == 0x30u);  // no taxiing, no stopping for cars, no side of its own
        CHECK(dash::wrongWay(-1, 0, -1.5f) && !dash::wrongWay(-1, 0, 3.5f) && !dash::wrongWay(-1, 0, -1) && dash::wrongWay(1, 0.4f, 1.8f) && !dash::wrongWay(1, 0, -3.5f));
        {   // no lane free: down to their speed, not to a stop, no contact, and ready to go past them from there on
            int runs = 0, slow = 0, met = 0, ready = 0;
            for (float v0 = 14; v0 <= 35; v0 += 1) for (float w = 1.5f; w < v0 - 3 && w < 29; w += 0.5f) {
                float v = v0, ahead = 160, least = 99, nearest = 999; int can = 0, n = 0;
                for (int i = 0; i < 1500; ++i) {
                    const pass::Car c{ahead, 0, w, false};
                    float ask = dash::ease(&c, 1, v); ask = ask > 0 ? dash::soft(v, ask, dash::need(c, v)) : v0;
                    v += ask < v ? (ask - v < -1.0f ? -1.0f : ask - v) : (ask - v > 0.3f ? 0.3f : ask - v);  // 10 and 3 m/s2
                    ahead -= (v - w) * 0.1f;
                    if (v < least) least = v; if (ahead < nearest) nearest = ahead;
                    if (i >= 1000) { ++n; can += dash::behind(&c, 1, v, dash::eagerFor(18, 0)) == 0; }
                }
                ++runs; slow += least < w - 2.5f; met += nearest < 4.6f; ready += can * 2 > n;
            }
            std::printf("follow: %d runs, %d slower than them by far, %d met, %d ready to pass\n", runs, slow, met, ready);
            CHECK(slow == 0); CHECK(met == 0); CHECK(ready == runs);
            CHECK(dash::eagerFor(18, 0) == dash::kTop && dash::eagerFor(18, 0.02f) == 18 && dash::eagerFor(18, -0.02f) == 18);
        }
        {   // out from behind them late, or never: no contact; in time: not given up
            int runs = 0, met = 0, gaveUp = 0, fine = 0;
            for (float v0 = 12; v0 <= 35; v0 += 1) for (float w = 0; w < v0 - 3; w += 2) for (int wait = 0; wait <= 5; ++wait) {
                float v = v0, ahead = 160, y = 0, was = 0, begun = -1, off = -1; bool hit = false;
                for (float t = 0; t < 90 && ahead > -8; t += 0.05f) {
                    pass::Car c{ahead, -y, w, false}; const bool tick = int(t * 20 + 0.5f) % 2 == 0;  // every 0.1 s
                    if (begun < 0 && tick && dash::dodge(&c, 1, v) == 0) begun = t;
                    if (begun >= 0 && off < 0) {  // 3.6 m over, gently at both ends; wait 5: never
                        const float s = wait == 5 ? 0.f : (t - begun - 0.2f * float(wait)) / dash::across(v), k = s < 0 ? 0.f : s > 1 ? 1.f : s;
                        was = y; y = 3.6f * k * k * (3 - 2 * k);
                        if (tick && dash::late(c, v, (y - was) / 0.05f)) off = t;
                    } else if (off >= 0 && t > off + 0.15f) v = v - 8.f * 0.05f > w ? v - 8.f * 0.05f : w;
                    ahead -= (v - w) * 0.05f;
                    if (ahead < 4.6f && ahead > -4.6f && y < 1.8f) { hit = true; break; }
                    if (off >= 0 && v <= w) break;
                }
                ++runs; met += hit; if (wait == 5) gaveUp += off >= 0; if (wait <= 1 && off < 0 && !hit) ++fine;
            }
            std::printf("late: %d runs, %d met, %d of %d gave up, %d of %d passed\n", runs, met, gaveUp, runs / 6, fine, runs / 3);
            CHECK(met == 0); CHECK(gaveUp == runs / 6); CHECK(fine > runs / 3 * 9 / 10);
        }
        {   // a truck standing askew at a crossing, 5.9 m to the side: not in the way. In a queue, straight on or round the bend we're in: it is
            for (int s = -1; s <= 1; s += 2) for (int deg = 0; deg <= 40; deg += 2) for (float d = 12; d <= 45; d += 3) {
                const float a = float(s * deg) * 0.01745f; pass::Car c{d, 5.9f * s, 0, false}; c.axis = dash::axis(__builtin_sinf(a), __builtin_cosf(a));
                dash::way(&c, 1, 0.f); CHECK(dash::ease(&c, 1, 17.8f) == 0.f);
            }
            pass::Car q{28, 0.3f, 0, false}; q.axis = 0.02f; dash::way(&q, 1, 0.f); CHECK(dash::ease(&q, 1, 17.8f) > 0.f);
            for (int s = -1; s <= 1; s += 2) for (float R = 60; R <= 200; R += 20) for (float part = 0.3f; part <= 1.f; part += 0.35f) {  // part: of the bend known as yet
                const float a = 28 / R; pass::Car c{R * __builtin_sinf(a), s * R * (1 - __builtin_cosf(a)), 0, false}; c.axis = dash::axis(s * __builtin_sinf(a), __builtin_cosf(a));
                if (part / R <= 0.003f) continue;
                dash::way(&c, 1, s * part / R); CHECK(dash::ease(&c, 1, 17.8f) > 0.f);
            }
        }
        {   // past somebody standing. It never goes aside, or a little and back again: no contact. It does, up to 0.6 s late: past them, not at a walk
            int runs = 0, met = 0, fine = 0, tried = 0; float worst = 0;
            for (float v0 = 10; v0 <= 34; v0 += 2) for (float x0 = 80; x0 >= 30; x0 -= 5) for (int how = 0; how <= 5; ++how) {  // 0-3: late by 0.2 s each; 4: never; 5: 0.7 m and back
                if (v0 * v0 / 9.f + 0.3f * v0 + 6.5f > x0) continue;  // couldn't be stopped for any more when it began
                float v = v0, x = x0, y = 0, off = -1, was[8], old = 0; for (float& a : was) a = v0; bool hit = false; float least = v0, since = 0;
                for (int k = 0; k < 1200 && x > -8; ++k) {
                    const float t = k * 0.05f, T = dash::across(v0);
                    since = how <= 3 ? (t - 0.2f * how) / T : how == 4 ? 0 : t / 0.8f;
                    old = y; const float q = since < 0 ? 0 : since > 1 ? 1 : since;
                    y = how <= 3 ? 3.6f * q * q * (3 - 2 * q) : how == 4 ? 0 : since < 2 ? 0.7f * std::sin(since * 1.5708f) : 0;
                    pass::Car c{x, -y, 0, false}; const bool hold = y < 0.5f * dash::kMoved;
                    if (off < 0 && dash::late(c, v, hold ? 0.f : (y - old) / 0.05f)) off = t;
                    float ask = off >= 0 ? 0.f : dash::outStanding(dash::outAt(c, v, v0 + 7), c, y, v0);
                    const float now = was[k % 5]; was[k % 5] = ask;
                    v += now < v ? (now - v < -0.275f ? -0.275f : now - v) : (now - v > 0.15f ? 0.15f : now - v); if (v < 0) v = 0;
                    if (v < least) least = v; x -= v * 0.05f;
                    if (x < 5.f && x > -5.f && y < 1.8f) { hit = true; if (v > worst) worst = v; break; }
                    if (off >= 0 && v < 0.1f) break;
                }
                ++runs; met += hit && worst > 0.7f; if (how <= 3) { ++tried; fine += x <= -8 && least > 5; }
            }
            std::printf("standing: %d runs, %d met (m/s %.1f at worst), %d of %d past them\n", runs, met, worst, fine, tried);
            CHECK(met == 0); CHECK(fine * 10 >= tried * 9);
        }
        {   // three questions, driven: from far off up to somebody at w, who then brakes at b m/s2; ours: asked 10 times a second, 0.2 s late, 5.5 m/s2 at most
            int runs = 0, met = 0; float worst = 0;
            for (int way = 0; way <= 2; ++way) for (float v0 = 10; v0 <= 34; v0 += 4) for (float w0 = 0; w0 <= 28; w0 += 4) for (float b = 0; b <= 7; b += 3.5f) {
                if (w0 > v0) continue;
                float v = v0, w = w0, x = 160, ask = v0, was[10]; for (float& a : was) a = v0;
                float near = 999, hit = -1, wBefore = w0, slow = 0; int who, ch;
                for (int k = 0; k < 2000 && hit < 0; ++k) {
                    if (k > 1000 && b > 0) { w -= b * 0.02f; if (w < 0) w = 0; }  // 20 s behind them, then the brake
                    if (k % 5 == 0) {
                        slow = 0.5f * slow + 0.5f * (wBefore - w) / 0.1f; wBefore = w;
                        pass::Car c{x, 0, w, false}; c.slowing = w > 0 && slow > 1 ? slow : 0;
                        const float t = dash::decide(&c, 1, v, v0, [&](int) { return way; }, &who, &ch); ask = t > 0 ? t : v0;
                    }
                    const float now = was[k % 10]; was[k % 10] = ask;
                    float d = now - v; if (d < -0.11f) d = -0.11f; if (d > 0.07f) d = 0.07f;
                    v += d; if (v < 0) v = 0; x -= (v - w) * 0.02f;
                    if (x - 5.5f < near) near = x - 5.5f;
                    if (x < 5.f) hit = v - w;
                }
                ++runs; if (hit > 1.5f) { ++met; if (hit > worst) worst = hit; }
                if (way == 0 && b < 5) CHECK(hit < 1.5f);  // no way round: never more than a nudge (they brake harder than we can: 3 of 41)
                else if (b < 5) CHECK(hit < 3.f);           // held to be free and yet it stays behind them
                if (hit > 1.5f) printf("met: way %d v %.0f w %.0f b %.1f at m/s %.1f\n", way, v0, w0, b, hit);
            }
            CHECK(met <= 21);
            printf("behind them: %d runs, %d met, worst m/s %.1f\n", runs, met, worst);
            pass::Car c[3] = {{30, 0, 5, false}, {30, 3.5f, 5, false}, {60, -3.5f, -15, false}}; int who, ch;
            CHECK(dash::decide(c, 1, 14, 20, [](int) { return 1; }, &who, &ch) > 14.f && ch == dash::GO_PAST && who == 0);
            CHECK(dash::decide(c, 1, 20, 20, [](int) { return 0; }, &who, &ch) < 20.f && ch == dash::SLOW);
            c[0].right = 1.9f; CHECK(dash::decide(c, 1, 20, 20, [](int) { return 0; }, &who, &ch) == 0.f && who == -1); c[0].right = 0;
            CHECK(dash::follow(1.5f + 0.9f * 25, 25, 0.9f, 4.5f) < 26.5f && dash::follow(5, 25, 0.9f, 4.5f) < 18.f);  // 100 km/h: 24 m between the bumpers
            CHECK(!dash::roomBeside(c, 2, 0, 2.4f, 20) && dash::roomBeside(c, 2, 0, -2.4f, 20) && !dash::roomBeside(c, 3, 0, -2.4f, 20));  // a car beside them; free; one coming
            {   // 16 km/h, 13 m behind one doing 3, the next lane free: no faster till it's out from behind; from far off, or one who drives on: as before
                pass::Car s[1] = {{13, 0, 0.83f, false}}; const float a = dash::decide(s, 1, 4.4f, 18, [](int) { return 1; }, &who, &ch); CHECK(a > 3.5f && a < 4.6f && ch == dash::GO_PAST);
                s[0].right = 2.f; CHECK(dash::nearly(s[0], 4.4f) > 100.f); s[0].right = 0; s[0].ahead = 30; CHECK(dash::nearly(s[0], 4.4f) > 100.f);
                CHECK(dash::nearly(pass::Car{13, 0, 6, false}, 4.4f) > 100.f && dash::nearly(pass::Car{13, 0, 0, false}, 0.f) == 3.f);
            }
            // a kick scooter on a pavement of asphalt: not in the way; in the street: it is; a car: by the ground alone
            CHECK(dash::asideOf(false, false, false, true, 0) && dash::asideOf(false, false, false, false, 4) && !dash::asideOf(false, false, false, false, 1));
            CHECK(!dash::asideOf(false, false, true, true, 4) && !dash::asideOf(true, false, false, true, 4) && dash::asideOf(true, true, true, true, 0));
            CHECK(dash::inTime(c[0], 1, 20) && !dash::inTime(pass::Car{12, 0, 5, false}, 1, 20));
        }
        {   // a run-up with the lane free. It never pulls out (the worst case), they brake at any moment of it: ours 0.2 s late, 5.5 m/s2 at most
            int runs = 0, met = 0; float worst = 0, most = 0, least = 99, tight = 99;
            for (float w0 = 4; w0 <= 28; w0 += 4) for (float b = 0; b <= 5; b += 2.5f) for (int when = 600; when <= 1000; when += b > 0 ? 7 : 999) {
                const float want = w0 + 10 > 35 ? 35 : w0 + 10;
                float v = want, w = w0, x = 119, ask = want, was[10]; for (float& a : was) a = want;
                float hit = -1, wBefore = w0, slow = 0, spare = 0; int who, ch; dash::Run r;
                for (int k = 0; k < 1600 && hit < 0; ++k) {
                    if (b > 0 && k > when) { w -= b * 0.02f; if (w < 0) w = 0; }
                    if (k % 5 == 0) {
                        slow = 0.5f * slow + 0.5f * (wBefore - w) / 0.1f; wBefore = w;
                        pass::Car c{x, 0, w, false}; c.slowing = w > 0 && slow > 1 ? slow : 0;
                        const float t = dash::decide(&c, 1, v, want, [&](int) { return w > 2.f && dash::running(r, true, true, 0, x, w, 1000 + k * 20) ? dash::RUN : dash::GO_PAST; }, &who, &ch); ask = t > 0 ? t : want;
                    }
                    const float now = was[k % 10]; was[k % 10] = ask;
                    float d = now - v; if (d < -0.11f) d = -0.11f; if (d > 0.07f) d = 0.07f;
                    v += d; if (v < 0) v = 0; x -= (v - w) * 0.02f;
                    if (k > 600 && b == 0 && v - w > spare) spare = v - w;
                    if (b == 0 && x - 5.5f < tight) tight = x - 5.5f;
                    if (x < 5.f) hit = v - w;
                }
                if (b == 0) printf("  they %.0f km/h: %.0f km/h faster at most\n", w0 * 3.6f, spare * 3.6f);
                ++runs; if (b == 0) { CHECK(hit < 0); if (spare > most) most = spare; if (spare < least) least = spare; }
                if (hit > 1.5f) { ++met; if (hit > worst) worst = hit; }
            }
            CHECK(met <= 95 && worst < 3.6f && least > 2.f && tight > 1.5f);  // near for 2.5 s: when they brake just then, a nudge at 12 km/h at most
            printf("run-up, never pulling out: %d runs, %d met, worst m/s %.1f; faster than them by m/s %.1f to %.1f, never nearer than m %.1f\n", runs, met, worst, least, most, tight);
        }
        {   // when: 3.5 s, then a rest; a single shut reading doesn't end it, a lane shut does; pulled out: goes on; another car: afresh; nobody coming
            auto go = [](dash::Run& r, bool same, bool open, float right, float ahead, unsigned long long now) { return dash::running(r, same, open, right, ahead, 14, now); };
            dash::Run r; CHECK(!go(r, true, false, 0, 18, 1000) && go(r, true, true, 0, 18, 1100) && go(r, true, false, 0, 16, 1300) && go(r, true, true, 0, 9, 4000) && go(r, true, true, 0, 9, 6400));
            CHECK(!go(r, true, true, 0.3f, 9, 6600) && !go(r, true, true, 0, 18, 9500) && go(r, true, true, 0, 18, 9700));  // near and still behind them: a rest
            CHECK(go(r, true, true, 1.f, 8, 12000) && go(r, true, true, 1.5f, 8, 17500) && !go(r, true, false, 1.5f, 8, 17900));  // pulling out: on; the lane shut: over
            CHECK(go(r, true, true, 0, 18, 18000) && !go(r, true, true, 0, 14, 25100) && go(r, false, true, 0, 18, 25200));  // never gets near: over as well
            CHECK(dash::runBend(pass::Car{19, 0, 14, false, false, 0.02f}, 0.012f) && !dash::runBend(pass::Car{19, 0, 14, false, false, 0.06f}, 0.007f));
            const pass::Car c[3] = {{14, 0, 14, false}, {100, -3.4f, -14, false}, {60, 3.6f, 14, false}};
            CHECK(!dash::noneComing(c, 3, -1, 0, 14) && dash::noneComing(c, 3, 1, 0, 14) && dash::noneComing(c, 1, -1, 0, 14));
        }
        {   // from the lane beside into theirs, they're slower. Seen each 0.1 s; the brake 0.2 s late, 8 m/s2 at most. Before: from |right| <= 1.7 on
            int runs = 0, hits[2] = {}, late[2] = {};
            for (float v0 = 14; v0 <= 34; v0 += 4) for (float w = 8; w <= v0 - 4; w += 4) for (float gap0 = 20; gap0 <= 60; gap0 += 5) for (int dir = -1; dir <= 1; dir += 2) for (int now = 0; now < 2; ++now) {
                float v = v0, x = gap0 + 5.5f, r = 3.6f * dir, old = r, ask = v0, was[10]; for (float& a : was) a = v0; int since = -1, who, ch; bool hit = false;
                if (now) ++runs;
                for (int k = 0; k < 400 && !hit; ++k) {
                    const float t = k * 0.02f; r = 3.6f * dir * (t < 0.5f ? 1.f : t > 2.3f ? 0.f : 1.f - (t - 0.5f) / 1.8f);
                    if (k % 5 == 0) {
                        pass::Car c{x, r, w, false};
                        if (now) { if (dash::mergesInto(c, old, 0.1f, v)) { if (since < 0) since = k; } else since = -1; if (since >= 0 && (k - since) * 20 >= int(dash::kMergeMs)) c.right = 0; }
                        old = r; const float s = dash::decide(&c, 1, v, v0, [](int) { return 0; }, &who, &ch); ask = s > 0 ? s : v0;
                    }
                    const float n = was[k % 10]; was[k % 10] = ask; float d = n - v; if (d < -0.16f) d = -0.16f; if (d > 0.07f) d = 0.07f; v += d; x -= (v - w) * 0.02f;
                    if (x < 5.f && pass::mag(r) < 1.9f && x > -5.f) hit = true;
                }
                hits[now] += hit;
            }
            printf("into their lane: %d runs, hit %d before, %d now\n", runs, hits[0], hits[1]);
            CHECK(hits[1] < hits[0]); (void)late;
            CHECK(!dash::mergesInto(pass::Car{20, 3.6f, 15, false}, 3.6f, 0.1f, 30) && !dash::mergesInto(pass::Car{20, 3.6f, 15, false}, 3.3f, 0.1f, 30));  // beside; away from it
            CHECK(!dash::mergesInto(pass::Car{20, 3.4f, 29, false}, 3.6f, 0.1f, 30) && dash::mergesInto(pass::Car{20, 3.f, 15, false}, 3.2f, 0.1f, 30) && dash::mergesInto(pass::Car{20, -3.f, 15, false}, -3.2f, 0.1f, 30));
        }
        {   // weaving on a straight street into an empty car by the road; and past parked ones, on straights and in bends, without a brake. Seen each 0.1 s, the brake 0.2 s late
            struct Out { float at = 0.f; bool hit = false; float least = 99.f; };
            // way(s): our nose, rad to the right of straight on, at s m; road(s): how the road runs there; the car stands along the road, `aside` m to the right of our lane's middle
            auto drive = [](auto nose, auto road, float place, float aside, float v0, bool now) {
                float px = 0, py = 0; for (float s = 0; s < place; s += 0.1f) { px += std::cos(road(s)) * 0.1f; py += std::sin(road(s)) * 0.1f; }
                const float ph = road(place), cx = px - std::sin(ph) * aside, cy = py + std::cos(ph) * aside;
                float x = 0, y = 0, s = 0, v = v0, k = 0, was = nose(0.f), ask = v0, late[10]; for (float& a : late) a = v0; int since = -1; Out o;
                for (int i = 0; i < 1500 && s < place + 8.f; ++i) {
                    const float h = nose(s), dx = cx - x, dy = cy - y, ah = dx * std::cos(h) + dy * std::sin(h), ri = -dx * std::sin(h) + dy * std::cos(h);
                    if (std::fabs(ah) < 5.f && std::fabs(ri) < 1.8f) { o.hit = true; o.at = v; return o; }
                    if (i % 5 == 0) {
                        if (i) k = dash::bendOf(k, was - h, 0.1f, v);
                        was = h;
                        pass::Car c{ah, ri, 0, false}; c.empty = true; c.axis = std::tan((ph - h) / 2);
                        float off = 0; const bool head = now && dash::headsFor(c, k, v, off);
                        dash::way(&c, 1, k);
                        if (head) { if (since < 0) since = i; if ((i - since) * 20 >= int(dash::kMergeMs) && pass::mag(c.right) > dash::ours(c)) c.right = off; } else since = -1;
                        int who, ch; const float t = dash::decide(&c, 1, v, v0, [](int) { return 0; }, &who, &ch); ask = t > 0 ? t : v0;
                    }
                    const float n = late[i % 10]; late[i % 10] = ask; float d = n - v; if (d < -0.16f) d = -0.16f; if (d > 0.07f) d = 0.07f; v += d;
                    if (v < o.least) o.least = v;
                    if (v < 0.4f) break;
                    x += std::cos(h) * v * 0.02f; y += std::sin(h) * v * 0.02f; s += v * 0.02f;
                }
                return o;
            };
            auto straight = [](float) { return 0.f; };
            int runs = 0, hits[2] = {}, hard[2] = {}, town[2] = {}; float sum[2] = {};  // town: up to 43 km/h
            for (float v = 8; v <= 18; v += 2) for (float a1 = 0.10f; a1 <= 0.21f; a1 += 0.05f) for (float turnAt = 4; turnAt <= 16; turnAt += 4) for (float gap = 24; gap <= 40; gap += 4) {
                // to the right, straight again for a moment, right again: as
                auto nose = [&](float s) { return s < 6 ? a1 * s / 6 : s < 6 + turnAt ? a1 : s < 12 + turnAt ? a1 * (1 - (s - 6 - turnAt) / 6) : s < 18 + turnAt ? 0.f : s < 24 + turnAt ? a1 * (s - 18 - turnAt) / 6 : a1; };
                float y = 0; for (float s = 0; s < gap; s += 0.1f) y += std::sin(nose(s)) * 0.1f;
                ++runs; for (int n = 0; n < 2; ++n) { const Out o = drive(nose, straight, gap, y, v, n > 0); hits[n] += o.hit; hard[n] += o.hit && o.at > 3.f; town[n] += o.hit && o.at > 3.f && v <= 12.f; sum[n] += o.hit ? o.at : 0.f; }
            }
            printf("weaving into an empty one: %d runs; before: %d hit, %d of them over 11 km/h, m/s on average %.1f; now: %d hit, %d over 11 km/h, m/s %.1f\n", runs, hits[0], hard[0], hits[0] ? sum[0] / hits[0] : 0.f, hits[1], hard[1], hits[1] ? sum[1] / hits[1] : 0.f);
            // faster than that, much of it is past braking for, seen the moment the nose points at it: 83 of 180 even so
            printf("  of those up to 43 km/h, hit at over 11: %d before, %d now\n", town[0], town[1]);
            CHECK(town[1] * 2 < town[0] && sum[1] < 0.7f * sum[0]);
            int by = 0, slow[2] = {}; float worst = 0.f;  // past them
            for (float v = 8; v <= 26; v += 3) for (float bend : {0.f, 0.006f, 0.012f, 0.02f, -0.006f, -0.012f, -0.02f}) for (float in = 0; in <= 40; in += 10) for (float len : {15.f, 30.f, 200.f}) for (float aside : {-3.f, 2.6f, 3.f, 3.6f}) for (float wob : {0.f, 0.01f}) {
                if (v * v * pass::mag(bend) > 9.f) continue;
                auto road = [&](float s) { return s < in ? 0.f : bend * ((s < in + len ? s : in + len) - in); };
                auto nose = [&](float s) { return road(s) + wob * std::sin(s * 0.3f); };
                ++by; for (int n = 0; n < 2; ++n) { const Out o = drive(nose, road, 45.f, aside, v, n > 0); if (o.least < v - 1.5f) { ++slow[n]; if (n && v - o.least > worst) worst = v - o.least; } }
            }
            printf("past an empty one beside our way: %d runs, slowed down in %d before, %d now (by m/s %.1f at most)\n", by, slow[0], slow[1], worst);
            CHECK(slow[1] <= slow[0] + by / 50);
            pass::Car c{14, 0.9f, 0, false}; c.empty = true; float off = 0;
            c.axis = -0.01f; CHECK(dash::headsFor(c, -0.012f, 10, off) && off < 1.4f);    // the truck: nearly along our nose
            c.axis = -0.085f; CHECK(!dash::headsFor(c, -0.012f, 10, off));                // a real bend to the left, them on the outside of it
            c.axis = -0.01f; c.empty = false; CHECK(!dash::headsFor(c, -0.012f, 10, off)); c.empty = true; c.ahead = 30; CHECK(!dash::headsFor(c, -0.012f, 10, off)); c.ahead = 14; c.axis = 0.4f; CHECK(!dash::headsFor(c, 0, 10, off));
        }
        CHECK(dash::laneOfRoad("rrrrr", 5) && !dash::laneOfRoad("rrprr", 5) && !dash::laneOfRoad("rrrrp", 5) && !dash::laneOfRoad("rr?rr", 5) && !dash::laneOfRoad("rrr", 3));
        CHECK(dash::bentBy(0.006f, 32) > 3.f && dash::bentBy(0.006f, 32) < 3.2f && dash::bentBy(-0.006f, 32) < -3.f && dash::bentBy(0.06f, 30) == 10.f && dash::bentBy(0, 32) == 0.f);
        {   // round the cars out of a jam (8 m/s): somebody standing right ahead is met at a walk at most, not at all with 3.6 m aside in time; the next lane free: full speed
            for (float a0 = 8; a0 <= 40; a0 += 1) {
                float v = 8, x = a0; for (float t = 0; t < 30 && x > 5.f; t += 0.02f) {
                    static float ask; if (int(t * 50 + 0.5f) % 5 == 0) { const pass::Car c{x, 0, 0, false}; ask = dash::creep(&c, 1, v, 8); }
                    v += ask < v ? (ask - v < -0.1f ? -0.1f : ask - v) : (ask - v > 0.06f ? 0.06f : ask - v); x -= v * 0.02f;  // 5 and 3 m/s2
                }
                if (a0 >= 14) CHECK(v < 1.6f);
            }
            pass::Car c{12, 3.4f, 0, false}; CHECK(dash::creep(&c, 1, 8, 8) == 8.f);
            c.right = 0; CHECK(dash::creep(&c, 1, 8, 8) < 5.f && dash::creep(&c, 1, 8, 8) >= dash::kWalk);
            c.along = 6; CHECK(dash::creep(&c, 1, 6, 8) == 8.f); c.along = 0; c.ahead = -8; CHECK(dash::creep(&c, 1, 8, 8) == 8.f);
        }
        {   // from right behind them, at their speed: out without touching them, or (wait 5) never out and never into them either
            int runs = 0, met = 0, gaveUp = 0, past = 0;
            for (float w = 3; w <= 30; w += 1) for (float a0 = 8; a0 <= 20; a0 += 2) for (int wait = 0; wait <= 5; ++wait) for (int dv = -1; dv <= 2; ++dv) {
                float v = w + float(dv), ahead = a0, y = 0, was = 0, off = -1; bool hit = false;
                for (float t = 0; t < 40 && ahead > -8; t += 0.05f) {
                    pass::Car c{ahead, -y, w, false}; const bool tick = int(t * 20 + 0.5f) % 2 == 0;
                    static float ask; if (tick) ask = dash::outAt(c, v, w + 7);
                    if (off < 0) {
                        const float s = wait == 5 ? 0.f : (t - 0.3f * float(wait)) / (dash::across(v) + 0.6f), k = s < 0 ? 0.f : s > 1 ? 1.f : s;
                        was = y; y = 3.6f * k * k * (3 - 2 * k);
                        if (tick && dash::late(c, v, (y - was) / 0.05f)) off = t;
                        const float d = ask - v; v += d > 0.2f ? 0.2f : d < -0.3f ? -0.3f : d;  // 4 and 6 m/s2
                    } else if (t > off + 0.15f) v = v - 0.4f > w ? v - 0.4f : w;
                    ahead -= (v - w) * 0.05f;
                    if (ahead < 4.6f && ahead > -4.6f && y < 1.8f) { hit = true; break; }
                    if (off >= 0 && v <= w) break;
                }
                ++runs; met += hit; if (wait == 5) gaveUp += !hit; else past += ahead <= -8;
            }
            std::printf("out from behind: %d runs, %d met, %d of %d stayed behind, %d of %d passed\n", runs, met, gaveUp, runs / 6, past, runs / 6 * 5);
            CHECK(met == 0); CHECK(gaveUp == runs / 6); CHECK(past > runs / 6 * 5 * 9 / 10);
            CHECK(dash::wontGo(2000, 0.2f) && !dash::wontGo(1900, 0) && !dash::wontGo(5000, 1.2f));
            CHECK(dash::aimBehind(11, 0) == 30.f && dash::aimBehind(11, 5) == dash::aim(11) && dash::aimBehind(35, 0) == dash::aim(35));
            CHECK((dash::kStyle & 0x00100014u) == 0x00100014u && !(dash::kStyle & 0x83u));  // all of the scripts' getaway style
        }
        {   // a bend of 150 m, them 20 m on, somebody 80 m on coming round it in the lane on the left: not seen straight on, seen along the bend
            for (int s = -1; s <= 1; s += 2) {  // to the left, to the right
                const float R = 150, a = 80 / R, b = 20 / R, rl = R + (s < 0 ? -3.6f : 3.6f);  // their lane is inside a bend to the left
                pass::Car c[2] = {{R * __builtin_sinf(b), s * R * (1 - __builtin_cosf(b)), 15, false}, {rl * __builtin_sinf(a), s * (R - rl * __builtin_cosf(a)), -14, false}};
                c[0].axis = dash::axis(s * __builtin_sinf(b), __builtin_cosf(b)); c[1].axis = dash::axis(-s * __builtin_sinf(a), -__builtin_cosf(a)); c[1].facing = true;
                CHECK(dash::inBend(c[0], 0) && dash::inBend(c[0], s / R));
                pass::Car d[2] = {c[0], c[1]}; d[1].right -= d[0].right; d[0].right = 0; CHECK(pass::laneFree(d, 2, 0, -1, 22, 28));
                dash::way(c, 2, s / R); c[1].right -= c[0].right; c[0].right = 0; CHECK(c[1].right < -2.5f && c[1].right > -4.7f); CHECK(!pass::laneFree(c, 2, 0, -1, 22, 28));
            }
            pass::Car e{20, 0, 15, false}; e.axis = 0.01f; CHECK(!dash::inBend(e, 0.001f) && dash::inBend(e, 0.01f) && dash::inBend(e, -0.01f));
        }
        CHECK(!dash::again(300, 0.f, 190.f) && !dash::again(2000, -4.f, 120.f));  // the same lane: the order stands
        CHECK(dash::again(2500, 0.f, 190.f) && dash::again(300, 6.f, 190.f) && dash::again(300, -6.f, 190.f) && dash::again(300, 0.f, 90.f));
        CHECK(dash::firstSide(1) == -1 && dash::firstSide(0) == -1 && dash::firstSide(-1) == 1);
        {   // driving at the point again and again, the nose no quicker than it turns: past them in the time that's left, and gently
            for (float v = 6; v <= 35; v += 1) {
                float side = 0, nose = 0, was = 0, hard = 0, t = 0; const float dt = 0.02f;
                for (; side < 2.2f && t < 5; t += dt) {
                    const float to = (3.6f - side) / dash::aim(v); float d = to - nose; const float most = 5.f / v * dt; d = d > most ? most : d < -most ? -most : d;
                    nose += d; const float a = (nose - was) / dt * v; was = nose; if (mag(a) > hard) hard = mag(a); side += nose * v * dt;
                }
                CHECK(t <= dash::across(v) + 0.3f && hard < 5.1f && 3.6f / dash::aim(v) < (v > 25 ? 0.086f : 0.46f));
            }
        }
    }
    CHECK(dash::pace(true, 45) == 35 && dash::pace(true, 22) == 22 && dash::pace(false, 45) == 45);
    {   // waits in a queue, the lane on the right empty
        dash::Queue q;
        CHECK(dash::leaves(q, true, 10, 0, 1000) && !dash::leaves(q, false, 10, 0, 1000) && !dash::leaves(q, true, 6, 0, 1000) && !dash::leaves(q, true, 10, 3, 1000));
        q.next = 5000; CHECK(!dash::leaves(q, true, 10, 0, 4999) && dash::leaves(q, true, 10, 0, 5000));
        auto car = [](float a, float r, float w, bool facing) { pass::Car c{a, r, w, false}; c.axis = 0.02f; c.facing = facing; return c; };
        const pass::Car photo[5] = {car(10, 0, 0, false), car(20, 0, 0, false), car(41, -12, 0, false), car(26, -11, -9, true), car(45, 11, 0.5f, false)};
        CHECK(dash::goesOurs(photo, 5, 0, 1) && !dash::goesOurs(photo, 5, 0, -1) && pass::laneFree(photo, 5, 0, 1, 0, dash::kOutSpeed));
        const pass::Car left[2] = {car(10, 0, 0, false), car(40, -3.6f, 0, false)}, head[2] = {car(10, 0, 0, false), car(40, -3.6f, -9, true)}, wrong[2] = {car(10, 0, 0, false), car(40, 3.6f, 0, true)};
        CHECK(dash::goesOurs(left, 2, 0, -1) && !dash::goesOurs(head, 2, 0, -1) && !dash::goesOurs(wrong, 2, 0, 1));
        const pass::Car full[2] = {car(10, 0, 0, false), car(14, 3.6f, 0, false)}, comes[2] = {car(10, 0, 0, false), car(-15, 3.6f, 9, false)};
        CHECK(!pass::laneFree(full, 2, 0, 1, 0, dash::kOutSpeed) && !pass::laneFree(comes, 2, 0, 1, 0, dash::kOutSpeed));
        // turning out: a car 5.2 m long, 2 m wide, axles 3 m apart, steers for the point, 6 m circle at the tightest; theirs 5.2 by 2. The corner must clear them
        float wide = 0; auto turn = [&wide](float gap, float lock) {  // the nearest our near front corner gets to their back, m; below 0: into it
            float x = 0, y = 0, a = 0, v = 0, least = 9;  // the back axle; a: to the right
            for (int i = 0; i < 1500; ++i) {
                const float mx = x + 1.5f * std::cos(a), my = y + 1.5f * std::sin(a), aim = dash::outAim(my, v), ask = dash::outYet(my) ? dash::kOutSpeed : dash::kOutTurn;
                const float dx = mx + aim - x, dy = 3.6f + dash::outWide(my) - y, lx = dx * std::cos(a) + dy * std::sin(a), ly = -dx * std::sin(a) + dy * std::cos(a);
                float k = 2 * ly / (lx * lx + ly * ly); if (k > lock) k = lock; if (k < -lock) k = -lock;
                v += v < ask ? 0.05f : -0.05f; x += v * std::cos(a) * 0.02f; y += v * std::sin(a) * 0.02f; a += v * k * 0.02f; const float far = y + 4.1f * std::sin(a) + std::cos(a); if (far > wide) wide = far;
                for (int s = 0; s <= 10; ++s) {  // our left side, front to back
                    const float l = 4.1f - 0.52f * s, px = x + l * std::cos(a) + std::sin(a), py = y + l * std::sin(a) - std::cos(a), back = 1.5f + gap - 2.6f, front = back + 5.2f;
                    if (px > front) continue;
                    const float ox = back - px, oy = py - 1.f, d = ox > oy ? ox : oy; if (d < least) least = d;
                }
            }
            return least;
        };
        printf("out of a queue, room to their corner, m:"); for (float g = 7; g <= 11; g += 0.5f) printf(" %.1f: %.2f/%.2f", g, turn(g, 1 / 6.f), turn(g, 1 / 7.5f)); printf("; our far side %.2f aside\n", wide);
        for (float g = dash::kTurnOut; g <= 12; g += 0.5f) CHECK(turn(g, 1 / 7.5f) > 0.15f);
        CHECK(wide < 5.4f);  // within the lane beside
    }
    {   // a light that doesn't change for them, 7 m behind, the lane on the right empty: a little backwards, then out
        dash::Queue q;
        auto wait = [&q](int from, int to, float w = 0.f, bool somebody = true) { for (int s = from; s <= to; ++s) dash::stillFor(q, somebody, w, 0.f, 1000ull * s); };
        wait(1, 56); CHECK(!dash::backs(q, true, 7, 0, 56000));                       // the longest ordinary wait that night
        wait(57, 61); CHECK(dash::backs(q, true, 7, 0, 61000));
        CHECK(!dash::backs(q, false, 7, 0, 61000) && !dash::backs(q, true, 7, 1, 61000) && !dash::backs(q, true, dash::kTurnOut, 0, 61000) && !dash::backs(q, true, 99, 0, 61000));
        CHECK(dash::leaves(q, true, dash::kTurnOut, 0, 61000));                       // far enough already: straight out
        q.again = 91000; CHECK(!dash::backs(q, true, 7, 0, 90999) && dash::backs(q, true, 7, 0, 91000)); q.again = 0;
        q.back = 61000; CHECK(!dash::backs(q, true, 7, 0, 62000)); q.back = 0;
        wait(62, 62, 1.f); CHECK(!dash::backs(q, true, 7, 0, 62000) && !dash::backs(q, true, 7, 0, 121000) && dash::backs(q, true, 7, 0, 122000));  // they moved: from the start
        wait(130, 130, 0.f, false); CHECK(!dash::backs(q, true, 7, 0, 131000));       // nobody there for a moment
        dash::stillFor(q, true, 0.f, 2.f, 200000); CHECK(!dash::backs(q, true, 7, 0, 210000));  // we moved
        for (float g = 4.6f; g < dash::kTurnOut; g += 0.1f) CHECK(g + dash::backBy(g) >= dash::kTurnOut + 0.5f && dash::backBy(g) <= 5.f);
        CHECK(dash::underneath(5, 0, 3) && dash::underneath(7.9f, -1.7f, 3) && !dash::underneath(9, 0, 3) && !dash::underneath(5, 2.5f, 3) && !dash::underneath(-5, 0, 3));
    }
    {   // out of a queue by the other side of the road, nobody coming
        auto car = [](float a, float r, float w, bool facing) { pass::Car c{a, r, w, false}; c.axis = 0.02f; c.facing = facing; return c; };
        const pass::Car row[4] = {car(10, 0, 0, false), car(18, 0.3f, 0, false), car(27, 0, 0, false), car(50, 0, 0, false)};
        CHECK(dash::rowEnd(row, 4, 0) == 27.f && dash::rowEnd(row, 1, 0) == 10.f);
        auto with = [&](pass::Car x) { const pass::Car c[2] = {row[0], x}; return dash::agFree(c, 2, 0, 10.f); };
        CHECK(dash::agFree(row, 1, 0, 10.f) && dash::agFree(row, 4, 0, 27.f) && !dash::agFree(row, 4, 0, 33.f));
        CHECK(!with(car(60, -3.6f, -12, true)) && !with(car(20, -3.6f, 0, true)) && !with(car(-15, -3.6f, 9, false)) && !with(car(15, -5.5f, 0, true)));  // coming; standing on it; from behind; half on it
        CHECK(with(car(115, -3.6f, -12, true)) && with(car(20, 3.6f, 0, false)) && with(car(30, -7.6f, -12, true)) && with(car(-20, -3.6f, -9, true)));     // far; our side; the lane beyond; gone by
        auto why = [&](pass::Car x) { const pass::Car c[2] = {row[0], x}; return dash::agWhy(c, 2, 0, 10.f); };
        CHECK(why(car(60, -3.6f, -12, true)) == dash::AG_COMES && why(car(20, -3.6f, 0, true)) == dash::AG_ON_IT && why(car(-15, -3.6f, 9, false)) == dash::AG_BEHIND && dash::agWhy(row, 4, 0, 33.f) == dash::AG_LONG);
        pass::Car over = car(20, -20, 0, false); over.side = 9; CHECK(!with(over)); over.ahead = 60; CHECK(with(over));  // crossing right behind the row
        // the whole way, 0.02 s a step: a car 3 m between the axles; who comes doesn't brake (hard) or brakes at 5 m/s2 from 45 m on. near: how far the list of cars reaches
        int runs = 0, hit = 0, softHit = 0, fast = 0, fastSoft = 0, backs = 0, stops = 0; float worst = 0.f, slack = 99.f;
        for (int cars = 1; cars <= 3; ++cars) for (float gap = dash::kTurnOut; gap <= 11.f; gap += 0.5f) for (float w = 6; w <= 20.f; w += 2.f) for (float more = 1.f; more < 90.f; more += 4.f) for (int brakes = 0; brakes < 2; ++brakes) for (float near : {34.f, 120.f}) {
            const float end = gap + 8.f * float(cars - 1);
            if (end > dash::kAgRow) continue;
            float x = 0, y = 0, a = 0, v = 0, ox = dash::agSee(end) + more, ow = w, hold = 0.f, t = 0.f; bool home = false, met = false, halted = false;  // y: to the left; ox: from where we stood
            for (; t < 40.f; t += 0.02f) {
                const float mx = x + 1.5f * std::cos(a), my = y + 1.5f * std::sin(a), left = end + dash::kAgIn - (mx - 1.5f);
                if (!home && mx - 1.5f > end + 8.f) home = true;
                if (home && my < 1.2f) break;
                const pass::Car on{ox - (mx - 1.5f), my - 3.6f, -ow, false};
                if (!home && on.ahead < near && dash::agMeets(&on, 1, my - 3.6f, left, v)) { hold = 0.9f; halted = true; }
                if (dash::agBack(gap - (mx - 1.5f), my) && on.ahead < dash::agSee(end - (mx - 1.5f)) && ow > 0.f) { CHECK(my < 1.7f); ++backs; break; }  // back behind them in time
                float ask = dash::outYet(my) || home ? dash::kAgSpeed : dash::kOutTurn, aim = home ? 9.f : dash::outAim(my, v), to = home ? 0.f : 3.6f + dash::outWide(my);
                if (hold > 0.f) { hold -= 0.02f; ask = 0.f; }
                const float dx = mx + aim - x, dy = to - y, lx = dx * std::cos(a) + dy * std::sin(a), ly = -dx * std::sin(a) + dy * std::cos(a);
                float k = 2 * ly / (lx * lx + ly * ly); if (k > 1 / 7.5f) k = 1 / 7.5f; if (k < -1 / 7.5f) k = -1 / 7.5f;
                v += v < ask ? 0.05f : ask == 0.f ? -0.12f : -0.05f; if (v < 0.f) v = 0.f;
                x += v * std::cos(a) * 0.02f; y += v * std::sin(a) * 0.02f; a += v * k * 0.02f;
                if (brakes && on.ahead < 45.f && on.ahead > 0.f && my > 1.2f) { ow -= 0.1f; if (ow < 0.f) ow = 0.f; }
                ox -= ow * 0.02f;
                if (std::fabs(on.ahead) < 5.2f && my > 1.6f && my < 5.6f) { met = true; break; }
                if (brakes && ow == 0.f && v == 0.f) break;  // face to face, standing
            }
            ++runs; stops += halted; if (home && !halted && t > worst) worst = t;
            if (home && !halted && dash::agTime(end) - t < slack) slack = dash::agTime(end) - t;
            if (met && w <= dash::kAgTheirs) ++(brakes ? softHit : hit);
            if (met && w > dash::kAgTheirs) ++(brakes ? fastSoft : fast);
        }
        printf("by the other side: %d runs, stopped for somebody in %d, longest %.1f s, least time over %.1f s, back in time %d; met up to 50 km/h: %d not braking, %d braking; from 58 to 72 km/h: %d not braking, %d braking\n", runs, stops, worst, slack, backs, hit, softHit, fast, fastSoft);
        CHECK(hit == 0 && softHit == 0 && fastSoft == 0 && slack > -0.5f);
    }
    {   // 23:3x: behind one car, 88 m of that side seen. Who comes is hidden just beyond; until we're out there it goes back for them
        CHECK(dash::agLook(8.5f) == 88.f && dash::agLook(11.5f) == 88.f && dash::agLook(12.f) == dash::agSee(12.f) && dash::agLook(16.5f) == dash::agSee(16.5f) && dash::agLook(5.f, 9.f) == 84.f && dash::agLook(9.f, 16.5f) == dash::agSee(9.f));
        int runs = 0, met[3] = {};  // up to 47 km/h; braking, up to 54; the rest
        for (float gap = dash::kTurnOut; gap <= dash::kAgOne; gap += 0.5f) for (float w = 5; w <= 20; w += 1) for (float more = 0; more < 90; more += 0.5f) for (int brakes = 0; brakes < 2; ++brakes) for (float near : {34.f, 120.f}) {
            float x = 0, y = 0, a = 0, v = 0, ox = dash::agLook(gap) + more, ow = w, hold = 0; bool home = false, hit = false;
            for (float t = 0; t < 40; t += 0.02f) {
                const float mx = x + 1.5f * std::cos(a), my = y + 1.5f * std::sin(a), gone = mx - 1.5f, left = gap + dash::kAgIn - gone;
                if (!home && gone > gap + 8.f) home = true;
                if (home && my < 1.2f) break;
                const pass::Car on{ox - gone, my - 3.6f, -ow, false};
                if (!home && on.ahead < near && dash::agMeets(&on, 1, my - 3.6f, left, v)) hold = 0.9f;
                if (dash::agBack(gap - gone, my) && on.ahead < dash::agLook(gap - gone, gap)) break;
                float ask = dash::outYet(my) || home ? dash::kAgSpeed : dash::kOutTurn, aim = home ? 9.f : dash::outAim(my, v), to = home ? 0.f : 3.6f + dash::outWide(my);
                if (hold > 0) { hold -= 0.02f; ask = 0; }
                const float dx = mx + aim - x, dy = to - y, lx = dx * std::cos(a) + dy * std::sin(a), ly = -dx * std::sin(a) + dy * std::cos(a);
                float k = 2 * ly / (lx * lx + ly * ly); if (k > 1 / 7.5f) k = 1 / 7.5f; if (k < -1 / 7.5f) k = -1 / 7.5f;
                v += v < ask ? 0.05f : ask == 0 ? -0.12f : -0.05f; if (v < 0) v = 0;
                x += v * std::cos(a) * 0.02f; y += v * std::sin(a) * 0.02f; a += v * k * 0.02f;
                if (brakes && on.ahead < 45 && on.ahead > 0 && my > 1.2f) { ow -= 0.1f; if (ow < 0) ow = 0; }
                ox -= ow * 0.02f;
                if (std::fabs(on.ahead) < 5.2f && my > 1.6f && my < 5.6f) { hit = true; break; }
                if (brakes && ow == 0 && v == 0) break;
            }
            ++runs; if (hit) ++met[!brakes && w <= 13 ? 0 : brakes && w <= 15 ? 1 : 2];
        }
        printf("by the other side of one car, 88 m seen: %d runs; met: %d up to 47 km/h not braking, %d up to 54 braking, %d faster than that\n", runs, met[0], met[1], met[2]);
        CHECK(met[0] == 0 && met[1] == 0);
    }
    {   // behind people who stand and wait
        dash::Queue q;
        CHECK(dash::queued(q, false, 6.f, 0.f, 0.f, false, 1000));                                   // 6 m behind them, standing
        CHECK(dash::queued(q, true, 6.f, 0.f, 0.f, false, 12500) && !dash::queued(q, true, 6.f, 0.f, 0.f, false, 13100));  // no light: 12 s
        CHECK(!dash::queued(q, false, 6.f, 0.f, 0.f, true, 20000) && dash::queued(q, false, 6.f, 0.f, 0.f, true, 28200));  // then 15 s to try
        CHECK(dash::queued(q, true, 6.f, 0.f, 0.f, true, 100000) && !dash::queued(q, true, 6.f, 0.f, 0.f, true, 118300));  // at a light: 90 s
        q = dash::Queue{};
        CHECK(dash::queued(q, false, 6.f, 0.f, 0.f, true, 1000) && dash::queued(q, true, 7.f, 2.f, 1.f, false, 40000) == false);  // the light long gone
        q = dash::Queue{};
        CHECK(dash::queued(q, false, 6.f, 0.f, 0.f, true, 1000) && dash::queued(q, true, 8.f, 2.f, 1.f, false, 3000) && !dash::queued(q, true, 9.f, 4.f, 3.f, false, 4000) && q.over == 0);  // they go
        CHECK(!dash::queued(q, false, 6.f, 1.f, 0.f, true, 5000) && !dash::queued(q, false, 99.f, 0.f, 0.f, true, 5000) && !dash::queued(q, false, 10.f, 0.f, 0.f, true, 5000));  // they move; nobody; room to get out yet
        // somebody standing, seen from 120 m on: when is a way round looked for, and with none: how does it come up to them? 0.2 s late, 5.5 m/s2 at most
        for (float v0 = 8.f; v0 <= 34.f; v0 += 2.f) {
            float v = v0, a = 119.f, ask = v0, late[20] = {}, hit = 0.f, looked = 0.f, first = 0.f; for (float& x : late) x = v0; int who, ch; bool near = false;
            for (int k = 0; k < 6000 && !near; ++k) {
                const pass::Car c{a, 0.f, 0.f, false};
                if (k % 10 == 0) {
                    if (!first && dash::dodge(&c, 1, v, true) == 0) first = (a - 5.5f) / v;
                    const float t = dash::decide(&c, 1, v, v0, [](int) { return 0; }, &who, &ch, true); ask = t > 0.f ? t : v0;
                }
                const float now = late[k % 20]; late[k % 20] = ask;
                v += now < v ? (now - v < -0.055f ? -0.055f : now - v) : (now - v > 0.03f ? 0.03f : now - v);
                a -= v * 0.01f; if (a < 5.5f) { hit = v; break; }
                if (v < 3.5f && a > dash::kNear) looked += 0.01f;
                near = a <= dash::kNear;
            }
            if (v0 > 7.f && int(v0) % 6 == 2) printf("standing ahead, km/h %.0f: a way round looked for %.1f s before them, then %.1f s at a walk, km/h %.1f when too near\n", v0 * 3.6f, first, looked, v * 3.6f);
            CHECK(hit == 0.f && near && (v0 > 32.f ? v <= 5.5f : v <= 3.5f && looked > 3.f));  // 122 km/h: 114 m are just enough to stop in
            CHECK(first >= dash::across(v0) + (v0 <= 24.f ? 2.4f : 1.0f));
        }
    }
    std::puts(bad ? "failed" : "overtake: ok");
    return bad != 0;
}
