#include <cmath>
#include <cstdint>
#include <cstdio>
#include <vector>
#include "../src/pathing.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
struct P { float x, y, z; };
std::vector<P> crumbs;  // seq 1 is crumbs[0]
bool at(uint32_t s, float& x, float& y, float& z) { if (!s || s > crumbs.size()) return false; x = crumbs[s - 1].x; y = crumbs[s - 1].y; z = crumbs[s - 1].z; return true; }

// orders given while someone walks to a player who moves away at `you` m/s for `secs`, asked every 0.4 s, from `gap` m
// old: the rule of our build of 25 Dec 00:00, a new route for every 3 m
int orders(bool old, float you, float them, float gap, int secs, float* stood) {
    float goal = gap, pos = 0, sent = 0; int n = 0; uint32_t age = 0; bool have = false; float plan = 0; *stood = 0;
    for (int k = 0; k < secs * 10; ++k) {
        goal += you * 0.1f; age += 100;
        if (plan > 0) { plan -= 0.1f; *stood += 0.1f; } else if (pos < sent) pos += them * 0.1f;
        if (k % 4) continue;
        PathLook l; l.same = have; l.moved = goal - sent; l.left = goal - pos; l.running = have && pos < sent; l.speed = plan > 0 ? 0 : them; l.age = age;
        const PathDo d = old ? (!have || l.moved > 3.f ? PATH_ROUTE : PATH_KEEP) : pathDo(l);
        if (d != PATH_KEEP) { ++n; sent = goal; age = 0; have = true; plan = 0.3f; }  // 0.3 s standing while the game plans
    }
    return n;
}
// a world for the drops: a roof 20 m up from x 0 to 10, stairs down (35 degrees) from y 10 on
bool roof(float x, float y, float z, float& g) {
    g = 0; if (x >= 0 && x <= 10 && y >= -30) g = y <= 10 ? 20 : 20 - (y - 10) * 0.7f;
    if (g > z) g = 0;
    return true;
}
bool pier(float x, float, float z, float& g) { if (x < 0 || x > 4 || z < 2) return false; g = 2; return true; }  // nothing under the water
bool nothing(float, float, float, float&) { return false; }
int main() {
    // walk, run, sprint: faster at once, slower after 5 s
    CHECK(gaitWant(1.4f, 2, 0) == 1 && gaitWant(3.5f, 2, 0) == 2 && gaitWant(6, 2, 0) == 3 && gaitWant(0, 15, 0) == 2 && gaitWant(0, 40, 0) == 3);
    CHECK(gaitWant(3.5f, 3, 1) == 1 && gaitWant(3.5f, 8, 1) == 2 && gaitWant(1, 2, 3) == 3);
    { GaitHold k; CHECK(gaitHold(k, 1, 100) == 1 && gaitHold(k, 3, 200) == 3 && gaitHold(k, 1, 300) == 3 && gaitHold(k, 1, 5200) == 3 && gaitHold(k, 1, 5300) == 1); }
    {   // your speed going back and forth over the limit
        GaitHold k; int n = 0, raw = 0, last = 0, lastRaw = 0;
        for (int t = 0; t < 60000; t += 400) { const int w = gaitWant(2.2f + ((t / 800) % 2 ? .3f : -.3f), 4, 0), g = gaitHold(k, w, 1000 + t); n += g != last; raw += w != lastRaw; last = g; lastRaw = w; }
        printf("speed around the limit, 60 s: %d changes of pace (without the wait: %d)\n", n, raw); CHECK(n <= 2 && raw > 50);
    }
    // drops
    CHECK(dropAround(roof, 1, 0, 21, 2)); CHECK(dropAround(roof, 7.5f, 0, 21, 2)); CHECK(!dropAround(roof, 5, 0, 21, 2)); CHECK(!dropAround(roof, 5, 10, 21, 2));
    CHECK(!dropAround(roof, 5, 14, 18.2f, 2)); CHECK(dropAround(pier, 2, 0, 3, 2)); CHECK(!dropAround(nothing, 0, 0, 0, 2)); CHECK(!dropAround(roof, 50, 0, 1, 2));
    CHECK(!dropBetween(roof, 2, 0, 21, 8, 0)); CHECK(dropBetween(roof, 8, 0, 21, 12, 0)); CHECK(!dropBetween(roof, 5, 5, 21, 5, 20)); CHECK(dropBetween(pier, 2, 0, 3, 6, 0));
    CHECK(!dropBetween(roof, 5, 0, 21, 5, 0));
    {   // a jetty made of objects, 6 m wide, over a sea bed 15 m down: the game's ground sees only the bed
        auto bed = [](float, float, float, float& g) { g = -15; return true; };
        auto ray = [](float x, float, float z, float& g) { if (x < -3 || x > 3 || z < 1) return false; g = 1; return true; };
        auto fl = [&](float x, float y, float z, float& g) { return floorOf(bed, ray, x, y, z, g); };
        float g; CHECK(fl(0, 0, 2, g) && g == 1); CHECK(fl(5, 0, 2, g) && g == -15);
        CHECK(!dropAround(bed, 2, 0, 2, 2)); CHECK(dropAround(fl, 2, 0, 2, 2)); CHECK(dropBetween(fl, 2, 0, 2, 3.6f, 0)); CHECK(!dropBetween(fl, 0, 0, 2, 0, 9));
        // the one Rafael fell off: a shipping container, 2.4 m by 12 m and 2.6 m high, an object too; the quay on one side, water on the other
        auto quay = [](float x, float, float z, float& g) { if (z < 0) return false; g = x > 1.5f ? -15.f : 0.f; return true; };
        auto box = [](float x, float y, float z, float& g) { if (x < -1.2f || x > 1.2f || y < -6 || y > 6 || z < 2.6f) return false; g = 2.6f; return true; };
        auto top = [&](float x, float y, float z, float& g) { return floorOf(quay, box, x, y, z, g); };
        CHECK(!dropAround(quay, 0, 0, 3.6f, 2)); CHECK(dropAround(top, 0, 0, 3.6f, 2));  // before, now
        CHECK(dropBetween(top, 0, 0, 3.6f, -2, 0)); CHECK(dropBetween(top, 0, 0, 3.6f, 2, 0)); CHECK(!dropBetween(top, 0, -5, 3.6f, 0, 5));
        auto none = [](float, float, float, float&) { return false; };
        CHECK(!floorOf(none, none, 0, 0, 0, g)); CHECK(floorOf(none, ray, 0, 0, 2, g) && g == 1);
    }
    // a fence: from x 0 to x 2
    Hop h; h.tx = 2; h.seq = 1; h.at = 1000; CHECK(hopGood(h)); CHECK(hopFits(h, -5, 1, 0, 9, 0, 2000)); CHECK(!hopFits(h, 5, 0, 0, 9, 0, 2000));
    CHECK(!hopFits(h, -5, 0, 0, -3, 0, 2000)); CHECK(!hopFits(h, -20, 0, 0, 9, 0, 2000)); CHECK(!hopFits(h, -5, 0, 4, 9, 0, 2000)); CHECK(!hopFits(h, -5, 0, 0, 9, 0, 99000));
    CHECK(hopWorth(100, 14) && !hopWorth(20, 14)); h.tz = 3; CHECK(!hopGood(h)); h.tz = 0; h.tx = 0.3f; CHECK(!hopGood(h)); h.tx = 0.7f; CHECK(hopGood(h));
    // three climbs measured in game (along the line, sideways, height, facing): the wall, not where "climbing" began
    { const float run[][4] = {{.67f,-.14f,0,.19f},{1.31f,-.22f,0,.19f},{1.87f,-.28f,.10f,.23f},{2.19f,-.35f,.26f,.14f},{2.29f,-.39f,.37f,.02f},{2.45f,-.42f,.72f,-.35f},{2.57f,-.44f,1.31f,-.73f},{2.58f,-.43f,1.65f,-.73f},{3.07f,0,1.70f,-.73f},{3.4f,0,.2f,.5f}};
      const float slow[][4] = {{.26f,.01f,.18f,.14f},{.43f,.04f,.42f,.24f},{.60f,.08f,1.15f,.24f},{.97f,0,1.31f,.31f}};
      const float jump[][4] = {{.63f,0,.02f,0},{1.32f,.01f,-.16f,0},{2.67f,.02f,-1.18f,0},{2.83f,.03f,-1.37f,.02f},{2.82f,.05f,-1.23f,.05f},{2.82f,.05f,-1.05f,.05f},{3.6f,0,.8f,.05f}};
      ClimbTrack t; Hop w; t.start(w, 0, 0, 0, .23f); for (auto& p : run) t.step(w, p[0], p[1], p[2], p[3]);
      CHECK(t.wall && w.fx == 2.19f && w.fz == 0 && w.h == -.73f);  // coming down the other side doesn't turn it
      t.start(w, 0, 0, 0, -.16f); for (auto& p : slow) t.step(w, p[0], p[1], p[2], p[3]); CHECK(t.wall && w.fx == .43f && w.h == .31f);
      t.start(w, 0, 0, 0, 0); for (auto& p : jump) t.step(w, p[0], p[1], p[2], p[3]); CHECK(t.wall && w.fx == 2.82f && w.fz == -1.37f);
      const float skip[][4] = {{.68f,.03f,.24f,0},{1.35f,.05f,.26f,0},{2.07f,.08f,.02f,0},{2.47f,.13f,-.34f,.1f},{2.49f,.21f,-.33f,.35f},{2.48f,.22f,-.12f,.4f},{2.48f,.22f,.19f,.4f},{2.52f,.21f,.6f,.4f},{3.02f,0,.59f,.4f}};
      t.start(w, 0, 0, 0, 0); for (auto& p : skip) t.step(w, p[0], p[1], p[2], p[3]); CHECK(t.wall && w.fx == 2.48f && w.fz == -.34f && w.h == .4f);
      t.start(w, 0, 0, 0, 0); t.step(w, 1, 0, 0, 0); CHECK(!t.wall); t.step(w, 2, 0, .3f, 0); t.step(w, 3, 0, 0, 0); CHECK(!t.wall); }  // no wall at all
    CHECK(aboardAfter(true, false, true, false, 50 * 50) == 8000 && aboardAfter(true, false, false, false, 50 * 50) == 0 && aboardAfter(true, false, false, false, 9) == 12000);
    CHECK(aboardAfter(false, false, true, false, 9) == 12000 && aboardAfter(false, false, true, false, 50 * 50) == 0 && aboardAfter(false, false, true, true, 9) == 0 && aboardAfter(true, true, false, false, 9) == 0);
    {   // put aboard: beside you on the deck, never on you nor over the side. A deck 3 m wide, 8 m long, its floor at 1, sea bed at -9
        auto deck = [](float x, float y, float, float& g) { g = x > -1.5f && x < 1.5f && y > -4.f && y < 4.f ? 1.f : -9.f; return true; };
        for (float px = -1.4f; px < 1.5f; px += 0.2f) for (float py = -3.8f; py < 4.f; py += 0.4f) {
            float x = 0, y = 0, g = 0; CHECK(deckSpot(deck, px, py, 2.f, 0.f, 0.f, x, y, g));
            const float a = std::sqrt((x - px) * (x - px) + (y - py) * (y - py));
            CHECK(a > 0.7f && a < 1.2f && x > -1.5f && x < 1.5f && y > -4.f && y < 4.f && g == 1.f);
        }
        auto none = [](float, float, float, float&) { return false; }; float x, y, g; CHECK(!deckSpot(none, 0.f, 0.f, 2.f, 1.f, 0.f, x, y, g));
        auto cabin = [](float x2, float, float, float& g2) { g2 = x2 > 0.5f ? 2.6f : 1.f; return true; };  // a cabin on the middle's side: the other one
        CHECK(deckSpot(cabin, 0.f, 0.f, 2.f, 3.f, 0.f, x, y, g) && x < 0.5f && g == 1.f);
    }
    {   // held on a boat under way: a jump of yours doesn't let them go; it lying still does, and you gone for 3 s; not while you swim beside it
        uint64_t lost = 0;
        CHECK(carryKeep(lost, true, false, 8.f, 1000) && carryKeep(lost, false, false, 8.f, 1400) && carryKeep(lost, false, false, 8.f, 4300));
        CHECK(carryKeep(lost, true, false, 8.f, 4400) && carryKeep(lost, false, false, 8.f, 4800) && carryKeep(lost, false, false, 8.f, 7700) && !carryKeep(lost, false, false, 8.f, 7900));
        CHECK(!carryKeep(lost, true, false, 0.3f, 9000) && carryKeep(lost, false, true, 8.f, 9000) && carryKeep(lost, false, true, 8.f, 19000));
        CHECK(aboardAfter(false, false, true, false, 50 * 50, 6.f) == 4000 && aboardAfter(true, false, true, false, 9, 6.f) == 4000 && aboardAfter(false, false, true, true, 9, 6.f) == 0);
    }
    {   // a deck as a place: you walk round a cabin (2 x 4 m in the middle) and they come after you the same way, never through it
        DeckTrail t; CHECK(t.next(0, 0, 0) == -1);
        const float way[5][2] = {{0, -5}, {2, -4}, {2, 4}, {0, 5}, {-2, 3}};
        for (int k2 = 0; k2 < 4; ++k2) for (int i = 0; i <= 20; ++i) t.add(way[k2][0] + (way[k2 + 1][0] - way[k2][0]) * i / 20.f, way[k2][1] + (way[k2 + 1][1] - way[k2][1]) * i / 20.f, 1.f);
        float x = 0.3f, y = -5.2f; int looks = 0;
        for (; looks < 200; ++looks) {
            const int to = t.next(x, y, 1.f); CHECK(to >= 0);
            const float dx = t.x[to] - x, dy = t.y[to] - y, l = std::sqrt(dx * dx + dy * dy);
            if (l < 0.05f) break;
            const float go = l < 0.6f ? l : 0.6f; x += dx / l * go; y += dy / l * go;  // 1.5 m/s, a look every 0.4 s
            CHECK(!(x > -1.f && x < 1.f && y > -2.f && y < 2.f));
        }
        CHECK(looks < 60 && std::fabs(x + 2) < 0.3f && std::fabs(y - 3) < 0.3f);
        CHECK(t.next(0, -5, 3.5f) == -1 && t.near(4.f, 0.f, 1.f, 3.5f) >= 0 && t.next(6, 0, 1.f) == -1);  // another deck; beside the way; far off it
        for (int i = 0; i < 500; ++i) t.add(float(i), 0, 0);
        CHECK(t.n == DeckTrail::N && t.x[t.n - 1] == 499.f);
    }
    {   // off the boat after you: a second and a half, then the order; done on the dock; two tries, then put by you
        Board b; uint64_t t = 0;
        CHECK(offStep(b, t, true, false, false, 0, 1000) == OFF_WAIT && offStep(b, t, true, false, false, 0, 2600) == OFF_ORDER);
        CHECK(offStep(b, t, true, false, true, 0, 4000) == OFF_WAIT && offStep(b, t, false, false, true, 0, 4400) == OFF_WAIT);
        CHECK(offStep(b, t, false, false, false, 0, 4800) == OFF_NO && b.tries == 0 && t == 0);
        CHECK(offStep(b, t, true, false, false, 0, 10000) == OFF_WAIT && offStep(b, t, true, false, false, 0, 11500) == OFF_ORDER);
        CHECK(offStep(b, t, true, false, false, 0, 17900) == OFF_WAIT && offStep(b, t, true, false, false, 0, 18000) == OFF_ORDER);
        CHECK(offStep(b, t, true, false, false, 0, 24500) == OFF_PUT && offStep(b, t, true, false, false, 0, 48100) == OFF_ORDER);
        Board c; t = 0;  // you swim beside it or climb back on: they wait on deck, however long
        for (uint64_t n = 1000; n < 60000; n += 400) CHECK(offStep(c, t, true, true, false, 0, n) == OFF_WAIT && c.tries == 0);
        Board m; t = 0; CHECK(offStep(m, t, true, false, false, 6, 1000) == OFF_WAIT && offStep(m, t, true, false, false, 6, 2600) == OFF_PUT);
        Board n; t = 0; CHECK(offStep(n, t, false, false, false, 0, 1000) == OFF_NO);
    }
    {   // two tries at getting on, each with the time to walk up (3 m: 5.1 s) and to finish; then no more until aboard (or half a minute later)
        Board b; CHECK(boardStep(b, true, false, 9, 0, 1000) == BOARD_ORDER && boardStep(b, true, false, 9, 0, 6000) == BOARD_WAIT);
        CHECK(boardStep(b, true, true, 9, 0, 9000) == BOARD_WAIT && boardStep(b, false, true, 9, 0, 9400) == BOARD_WAIT && b.tries == 1);
        CHECK(boardStep(b, false, false, 1, 0, 9800) == BOARD_NO && b.tries == 0);
        CHECK(boardStep(b, true, false, 9, 0, 10000) == BOARD_ORDER && boardStep(b, true, false, 9, 0, 15200) == BOARD_ORDER && boardStep(b, true, false, 9, 0, 20400) == BOARD_NO);
        CHECK(boardStep(b, true, false, 9, 0, 46000) == BOARD_ORDER);
        Board f; CHECK(boardStep(f, true, false, 100, 0, 1000) == BOARD_ORDER && boardStep(f, true, false, 60, 0, 10500) == BOARD_WAIT);
        Board g; CHECK(boardStep(g, true, false, 9, 0, 1000) == BOARD_ORDER && boardStep(g, true, true, 9, 1, 3000) == BOARD_WAIT && boardStep(g, true, true, 9, 6, 3400) == BOARD_NO && boardStep(g, true, false, 9, 0, 5000) == BOARD_NO);
        Board m; CHECK(boardStep(m, true, false, 9, 3, 1000) == BOARD_NO && boardStep(m, true, false, 400, 0, 1000) == BOARD_NO && boardStep(m, false, false, 9, 0, 1000) == BOARD_NO);
    }
    CHECK(talkReach(true) == 15 && talkReach(false) == 50);
    CHECK(pathInsteadOfWalk(12, 0) && pathInsteadOfWalk(3, 7000) && !pathInsteadOfWalk(5, 3000));
    // stuck: seven people running behind a runner were "stuck"
    { Stay a, b; uint64_t m = 0, q = 0; for (int t = 0; t <= 30000; t += 400) { m = stayFor(a, t * 0.004f, 0, 0, 1000 + t); q = stayFor(b, (t / 400) % 2 * 1.f, 0, 0, 1000 + t); }
      CHECK(m < 2000 && q == 30000); CHECK(stayFor(b, 0, 0, 0, 40000) == 0); }  // not looked at for a while (standing with you): from the start
    CHECK(stayStuck(21000, 9, 0) && !stayStuck(19000, 9, 0) && !stayStuck(60000, 4, 0) && stayStuck(11000, 3, 2.5f) && !stayStuck(9000, 3, 2.5f));

    // a route being walked is left alone, however often it's asked for (your parked car's door, every 2 s)
    PathLook l; l.left = 60; CHECK(pathDo(l) == PATH_ROUTE);
    l.same = l.running = true; l.speed = 1.4f;
    for (uint32_t t : {100u, 2000u, 5000u, 60000u}) { l.age = t; CHECK(pathDo(l) == PATH_KEEP); }
    l.age = 5000; l.pace = true; CHECK(pathDo(l) == PATH_ROUTE); l.pace = false;
    // the goal moved: a few metres count close by, not far off
    l.moved = 3; CHECK(pathDo(l) == PATH_KEEP); l.left = 8; CHECK(pathDo(l) == PATH_ROUTE); l.moved = 0;
    // standing on a route: time to plan first, then once more, then straight at it, and 4 s of that
    l.left = 60; l.speed = 0; l.age = 2000; CHECK(pathDo(l) == PATH_KEEP);
    l.age = 3000; CHECK(pathDo(l) == PATH_RETRY); l.fails = 1; CHECK(pathDo(l) == PATH_PUSH);
    l.pushing = true; l.age = 100; l.speed = 1.4f; CHECK(pathDo(l) == PATH_PUSH); l.pushing = false; l.fails = 0;
    // a route that ended or was taken over by something else (a climb, a gesture)
    l.running = false; l.age = 800; CHECK(pathDo(l) == PATH_RETRY); l.age = 300; CHECK(pathDo(l) == PATH_KEEP);
    l.age = 800; l.left = 1.2f; CHECK(pathDo(l) == PATH_PUSH);  // at its end already
    l.pushing = true; l.same = false; CHECK(pathDo(l) == PATH_ROUTE);  // another goal: a route again
    // taken away by a fight while it was working: asked again, no failure
    l = PathLook{}; l.same = true; l.left = 20; l.age = 5000; l.fails = 1; l.gained = 6; CHECK(pathDo(l) == PATH_ROUTE); l.gained = 0; CHECK(pathDo(l) == PATH_PUSH);
    // no way there at all: a try every 15 s, not every few
    l.gaveUp = 2; l.age = 5000; CHECK(pathDo(l) == PATH_KEEP); l.age = 15000; CHECK(pathDo(l) != PATH_KEEP); l.gaveUp = 1; l.age = 5000; CHECK(pathDo(l) != PATH_KEEP);
    { PathLook w; w.same = w.noPush = true; w.left = 300; w.fails = 3; w.age = 4000; CHECK(pathDo(w) == PATH_KEEP); w.age = 8000; CHECK(pathDo(w) == PATH_RETRY); }
    l.same = false; CHECK(pathDo(l) == PATH_ROUTE);
    // beside a drop or in the water: whatever happens, never the push
    for (int run = 0; run < 2; ++run) for (int f = 0; f < 4; ++f) for (int pu = 0; pu < 2; ++pu) for (float left : {0.5f, 1.7f, 2.4f, 9.f, 60.f}) for (uint32_t a : {100u, 1600u, 4000u}) {
        PathLook w; w.same = w.noPush = true; w.running = run; w.fails = f; w.pushing = pu; w.left = left; w.age = a; const PathDo x = pathDo(w);
        CHECK(x != PATH_PUSH); if (run && left < 3.f) CHECK(x == PATH_KEEP); if (left > 5.f && a == 4000 && f < 3) CHECK(x == PATH_RETRY);
    }

    // 25 Dec: a player sprinting off had them stop twice a second
    float stood, was; const int n = orders(false, 6.5f, 6.0f, 25, 20, &stood), o = orders(true, 6.5f, 6.0f, 25, 20, &was);
    printf("sprinting player, 20 s: %d orders, %.1f s standing (3 m rule: %d, %.1f s)\n", n, stood, o, was); CHECK(n * 2 <= o && stood * 2 < was);

    // Rafael: walking behind at your pace isn't stuck; it was, every 3 s
    CHECK(pathNoGain(false, 3100, 1.4f, 1.4f)); CHECK(!pathNoGain(true, 60000, 1.4f, 1.4f));
    CHECK(pathNoGain(true, 3100, 0.1f, 1.4f)); CHECK(!pathNoGain(true, 2900, 0.1f, 1.4f));
    CHECK(pathNoGain(true, 12100, 1.4f, 0.f)); CHECK(!pathNoGain(true, 9000, 1.4f, 0.f)); CHECK(!pathNoGain(true, 60000, 0.f, 3.f));

    // no flapping between the two; and with the switch off, the official numbers
    for (int b = 0; b < 2; ++b) for (int s = 0; s < 2; ++s) for (float q : {1.3f, 8.f, 16.f}) {
        CHECK(pathNear(true, b, s, q) < pathFar(true, b, s, q)); CHECK(pathNear(true, b, s, q) > 2.3f);
        if (!b && !s) CHECK(pathNear(true, b, s, q) > q);  // in their place in a long column: the straight follow keeps them
    }
    CHECK(pathFar(false, false, true, 9) == 12.f && pathNear(false, false, true, 9) == 8.f && pathFar(false, true, true, 9) == 4.f && pathNear(false, true, true, 9) == 2.5f);
    CHECK(pathRetrace(false, true, 0, 0)); CHECK(!pathRetrace(true, true, 1000, 1)); CHECK(!pathRetrace(true, true, 9000, 0)); CHECK(pathRetrace(true, true, 3100, 1)); CHECK(!pathRetrace(true, false, 9000, 2));

    // the shop, 26 December: 3.7 to 4.4 m from the person behind the counter, at v=0 for 90 s
    CHECK(walkAcross(1.6f, 4.4f, 0.1f, 0.f, 4100)); CHECK(walkAcross(2.f, 3.7f, -0.2f, 0.f, 6000));
    CHECK(!walkAcross(1.6f, 4.4f, 0.1f, 0.f, 3000));   // someone in the way for a moment
    CHECK(!walkAcross(1.6f, 4.4f, 0.1f, 1.2f, 9000));  // still walking
    CHECK(!walkAcross(1.6f, 6.f, 0.f, 0.f, 9000)); CHECK(!walkAcross(1.6f, 2.f, 3.f, 0.f, 9000)); CHECK(!walkAcross(1.6f, 2.f, -3.f, 0.f, 9000));  // too far; another floor
    CHECK(!walkAcross(0.8f, 3.f, 0.f, 0.f, 9000));     // a kiss, a hug: right up to them

    // an ordered walk: the last metres by a route too, the straight push only in the open or with the routes off
    CHECK(walkBy(true, true, 3.f, 4.f, 0, true, false) == WALK_ROUTE_SPOT); CHECK(walkBy(true, true, 3.f, 4.f, 3, true, true) == WALK_ROUTE_SPOT);
    CHECK(walkBy(true, true, 0.6f, 2.f, 0, true, true) == WALK_OLD_SPOT);   // a step
    CHECK(walkBy(true, false, 0, 4.f, 2, true, false) == WALK_ROUTE);       // the spot didn't work, a wall between: round it, to the person
    CHECK(walkBy(true, false, 0, 4.f, 2, true, true) == WALK_OLD);          // nothing between them
    CHECK(walkBy(true, false, 0, 30.f, 0, false, true) == WALK_ROUTE); CHECK(walkBy(true, false, 0, 30.f, 2, false, true) == WALK_OLD);  // further off: as before
    CHECK(walkBy(true, false, 0, 2.f, 0, true, true) == WALK_OLD);
    CHECK(walkBy(false, true, 3.f, 4.f, 0, true, false) == WALK_OLD_SPOT); CHECK(walkBy(false, false, 0, 30.f, 0, false, false) == WALK_OLD);

    // crumbs: 10 m ahead; a corner cut, a missed crumb and the last one
    for (int i = 0; i < 6; ++i) crumbs.push_back({i * 2.f, 0, 0});
    for (int i = 1; i < 6; ++i) crumbs.push_back({10, i * 2.f, 0});
    CHECK(pathAim(1, at) == 6); CHECK(pathAim(8, at) == 11); CHECK(pathAim(10, at) == 11);
    CHECK(pathPassed(1, 6, 4.2f, 0.5f, 0, at) == 3);
    CHECK(pathPassed(4, 9, 9, 3, 0, at) == 8);             // the corner cut: crumbs 5 to 7 passed without touching them
    CHECK(pathPassed(1, 6, 4, 3, 0, at) == 1); CHECK(pathPassed(1, 6, 4, 0, 4, at) == 1);  // beside the path; a floor up
    crumbs = {{0,0,0},{2,0,0},{4,0,0},{4,0.5f,2},{4,0.5f,4},{6,0,4}};
    CHECK(pathAim(1, at) == 3); CHECK(pathAim(3, at) == 4);  // stops at the foot of a ladder
    // a whole walk: every stretch is asked for before the last one ends
    crumbs.clear(); for (int i = 0; i < 40; ++i) crumbs.push_back({i * 2.f, 0, 0});
    float x = 0; uint32_t seq = 1, aim = 0; int stops = 0, sent = 0;
    for (int k = 0; k < 400 && seq < 40; ++k) {
        if (aim > seq) seq = pathPassed(seq, aim, x, 0, 0, at);
        if (seq >= 40) break;
        bool next = aim <= seq; float ax = 0, ay, az;
        if (!next) { at(aim, ax, ay, az); next = std::fabs(ax - x) < 3 && pathAim(seq, at) > aim; }
        if (next) { aim = pathAim(seq, at); ++sent; }
        at(aim, ax, ay, az);
        if (ax - x > 0.6f) x += 0.8f; else ++stops;
    }
    printf("78 m along the crumbs: %d orders, %d stops\n", sent, stops); CHECK(seq == 40 && stops == 0 && sent <= 12);
    printf(bad ? "FAILED\n" : "ok\n"); return bad;
}
