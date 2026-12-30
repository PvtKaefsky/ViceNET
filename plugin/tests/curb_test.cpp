#include <cmath>
#include <cstdint>
#include <cstdio>
#include "../src/curb.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
float root(float v) { return std::sqrt(v); }
// streets as the game has them: pieces between points; asked at a place, the edges of the nearest one
struct Piece { float ax, ay, bx, by, half; };
struct Streets {
    const Piece* p; int n;
    int operator()(float x, float y, CurbCar& e0, CurbCar& e1) const {
        float best = 1e18f;
        for (int i = 0; i < n; ++i) {
            const float lx = p[i].bx - p[i].ax, ly = p[i].by - p[i].ay, l2 = lx * lx + ly * ly, l = root(l2);
            float t = ((x - p[i].ax) * lx + (y - p[i].ay) * ly) / l2; t = t < 0 ? 0 : t > 1 ? 1 : t;
            const float cx = p[i].ax + lx * t, cy = p[i].ay + ly * t, d = (x - cx) * (x - cx) + (y - cy) * (y - cy);
            if (d < best) { best = d; e0 = CurbCar{cx + ly / l * p[i].half, cy - lx / l * p[i].half}; e1 = CurbCar{cx - ly / l * p[i].half, cy + lx / l * p[i].half}; }
        }
        return 1;
    }
};
int main() {
    // a street at any angle, 12 m wide, its middle through (100, 200); the car on the right lane, 3 m off the middle
    for (int deg = 0; deg < 360; deg += 15) {
        const float h = deg * 0.0174533f, dx = -std::sin(h), dy = std::cos(h), rx = dy, ry = -dx;
        const CurbCar r{100 + rx * 6, 200 + ry * 6}, l{100 - rx * 6, 200 - ry * 6};
        const float px = 100 + rx * 3 - dx * 20, py = 200 + ry * 3 - dy * 20;
        for (int swap = 0; swap < 2; ++swap) {
            CurbSpot s = curbSpot(px, py, dx, dy, 0.f, swap ? r : l, swap ? l : r, nullptr, 0, root);
            CHECK(s.ok && s.gap == 0);
            CHECK(std::fabs(s.dx - dx) < 0.01f && std::fabs(s.dy - dy) < 0.01f);
            const float side = (s.x - 100) * rx + (s.y - 200) * ry, along = (s.x - px) * dx + (s.y - py) * dy;
            CHECK(std::fabs(side - 4.75f) < 0.02f && std::fabs(along - 6.f) < 0.02f);  // inside the edge, ahead
            // faster: further ahead
            CurbSpot f = curbSpot(px, py, dx, dy, 14.f, r, l, nullptr, 0, root);
            CHECK(f.ok && (f.x - px) * dx + (f.y - py) * dy > 25.f);
            // a parked car in the first gap, then all along; one across the street doesn't count
            const CurbCar one[1] = {{s.x, s.y}}, across[1] = {{s.x - rx * 9.5f, s.y - ry * 9.5f}};
            CurbSpot g = curbSpot(px, py, dx, dy, 0.f, r, l, one, 1, root);
            CHECK(g.ok && g.gap > 0 && (g.x - s.x) * dx + (g.y - s.y) * dy >= 6.5f);
            CHECK(curbSpot(px, py, dx, dy, 0.f, r, l, across, 1, root).gap == 0);
            CurbCar row[8];
            for (int i = 0; i < 8; ++i) row[i] = CurbCar{px + dx * (6.f * i + 4) + rx * 1.75f, py + dy * (6.f * i + 4) + ry * 1.75f};
            CHECK(!curbSpot(px, py, dx, dy, 0.f, r, l, row, 8, root).ok);
        }
        CHECK(!curbSpot(px, py, rx, ry, 0.f, r, l, nullptr, 0, root).ok);                                  // across the street
        CHECK(!curbSpot(px + rx * 5, py + ry * 5, dx, dy, 0.f, r, l, nullptr, 0, root).ok);                // on the pavement already
        CHECK(!curbSpot(px - rx * 25, py - ry * 25, dx, dy, 0.f, r, l, nullptr, 0, root).ok);              // another street
    }
    CHECK(!curbSpot(0, 0, 0, 1, 0.f, CurbCar{5, 5}, CurbCar{5, 5}, nullptr, 0, root).ok);
    {   // the street again at the place: a corner at 12 m on (a street across from there), no road, a wider one; straight: as before
        const CurbCar r{6, 0}, l{-6, 0};  // the street runs north (y), 12 m wide; the car at x 3
        auto straight = [](float, float, CurbCar& a, CurbCar& b) { a = CurbCar{6, 0}; b = CurbCar{-6, 0}; return 1; };
        auto cornerAt = [](float, float y, CurbCar& a, CurbCar& b) { if (y > 12.f) { a = CurbCar{0, y + 6}; b = CurbCar{0, y - 6}; } else { a = CurbCar{6, 0}; b = CurbCar{-6, 0}; } return 1; };
        auto none = [](float, float, CurbCar&, CurbCar&) { return 0; };
        auto wide = [](float, float y, CurbCar& a, CurbCar& b) { a = CurbCar{6, 0}; b = CurbCar{y > 20.f ? -6.f : -14.f, 0}; return 1; };
        auto edgeOut = [](float, float y, CurbCar& a, CurbCar& b) { a = CurbCar{y > 20.f ? 6.f : 9.f, 0}; b = CurbCar{-6, 0}; return 1; };
        const CurbSpot base = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root);
        const CurbSpot st = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, straight);
        CHECK(st.ok && st.gap == base.gap && std::fabs(st.y - base.y) < 0.01f && st.corner == 0);
        {   // just round the corner: the crossing is behind the place, up to 2 m on from the car: 21 m clear of it
            auto cornerBehind = [](float, float y, CurbCar& a, CurbCar& b) { if (y < 2.f) { a = CurbCar{0, y + 6}; b = CurbCar{0, y - 6}; } else { a = CurbCar{6, 0}; b = CurbCar{-6, 0}; } return 1; };
            const CurbSpot q = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, cornerBehind);
            CHECK(q.ok && q.y >= 23.f && q.corner > 0 && q.y < 27.f);
        }
        const CurbSpot c = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, cornerAt);
        CHECK(!c.ok && c.corner > 0);  // every gap up to 30 m has the corner within 9 m on
        CHECK(!curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, none).ok);
        const CurbSpot w = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, wide);
        CHECK(w.ok && w.y - 3.f > 20.f && w.corner > 0);  // past where it widens
        const CurbSpot e = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, edgeOut);
        CHECK(e.ok && e.y - 3.f > 20.f && e.corner > 0);  // past where the edge moves out
        // and why each was left out: which probe, what was off, by how much
        CHECK(c.nmiss > 0 && c.nmiss <= kCurbMisses && c.miss[0].what == CURB_MISS_CROSS && c.miss[0].at > 12.f);
        auto bends = [](float, float y, CurbCar& a, CurbCar& b) { a = y > 12.f ? CurbCar{5.2f, y - 3.f} : CurbCar{6, 0}; b = y > 12.f ? CurbCar{-5.2f, y + 3.f} : CurbCar{-6, 0}; return 1; };  // 30 degrees: no crossing
        const CurbSpot bn = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, bends);
        CHECK(!bn.ok && bn.miss[0].what == CURB_MISS_WAY && std::fabs(bn.miss[0].got - 86.6f) < 0.5f && bn.miss[0].want == 96.f);
        const CurbSpot nr = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, none);
        CHECK(nr.nmiss > 0 && nr.miss[0].what == CURB_MISS_ROAD);
        CHECK(w.nmiss > 0 && w.miss[0].what == CURB_MISS_WIDTH && std::fabs(w.miss[0].got - 20.f) < 0.01f && std::fabs(w.miss[0].want - 12.f) < 0.01f);
        CHECK(e.nmiss > 0 && e.miss[0].what == CURB_MISS_EDGE && std::fabs(e.miss[0].got - 6.f) < 0.01f && std::fabs(e.miss[0].want - 3.f) < 0.01f);
        CHECK(st.nmiss == 0 && base.nmiss == 0);
        // looking on, slowly: where there may be a place further on, not where it can't be done
        CHECK(curbLookOn(c.why) && curbLookOn("no gap at the curb") && curbLookOn("the car isn't along the street (a corner)"));
        // the game's park for the last metres: when it begins, when it's done, when it's back to driving straight in
        CHECK(curbGameParkNow(7.5f, false) && !curbGameParkNow(7.5f, true) && !curbGameParkNow(9.f, false) && !curbGameParkNow(1.f, false));
        CHECK(curbGamePark(3.f, 2.5f, 0.2f, 4000, 500, true) == GPARK_DONE);           // the game says parked, a little off the point
        CHECK(curbGamePark(1.2f, 1.2f, 0.f, 5000, 2500, false) == GPARK_STOOD);        // at it and still, no flag
        CHECK(curbGamePark(1.2f, 1.2f, 0.f, 5000, 1000, false) == GPARK_GOING);        // still only a moment (the spline's turn)
        CHECK(curbGamePark(6.f, 6.f, 2.f, 3000, 0, false) == GPARK_GOING);             // backing and turning in: further than best is fine up to 4 m
        CHECK(curbGamePark(9.5f, 5.f, 2.f, 3000, 0, false) == GPARK_AWAY);            // 4.5 m further than it got
        CHECK(curbGamePark(14.5f, 14.f, 2.f, 3000, 0, false) == GPARK_AWAY);          // the 27 Dec case: off along the street
        CHECK(curbGamePark(6.f, 6.f, 0.f, 3000, 0, true) == GPARK_AWAY);              // "parked" but not at the place
        CHECK(curbGamePark(5.f, 5.f, 8.f, 3000, 0, false) == GPARK_FAST);
        CHECK(curbGamePark(5.f, 4.f, 1.f, 9500, 0, false) == GPARK_LONG);
        CHECK(curbGamePark(3.f, 2.5f, 1.f, 9500, 0, false) == GPARK_GOING && curbGamePark(3.f, 2.5f, 0.f, 9500, 2500, false) == GPARK_LONG && curbGamePark(3.f, 2.5f, 1.f, 19500, 0, false) == GPARK_GOING && curbGamePark(3.f, 2.5f, 1.f, 20500, 0, false) == GPARK_LONG);  // nearly in
        CHECK(curbGameParkEnded(GPARK_DONE) && curbGameParkEnded(GPARK_STOOD) && !curbGameParkEnded(GPARK_AWAY) && !curbGameParkEnded(GPARK_LONG));
        CHECK(curbHolds(0.f, false) && curbHolds(3.5f, false) && curbHolds(9.f, true) && !curbHolds(4.f, false) && !curbHolds(12.f, false));
        CHECK(kGameParkTurn > 0.1745f && kGameParkTurn < 0.1746f && kGameParkHow == 0);
        CHECK(!curbLookOn("no road here") && !curbLookOn("switched off in the settings") && !curbLookOn("not a car") && !curbLookOn("no gap at the curb!") && !curbLookOn(""));
    }
    {   // the kerb by the ground's height: a step, the camber, a wall, a bump, nothing
        float flat[20], camber[20], step[20], wall[20], bump[20];
        for (int i = 0; i < 20; ++i) { flat[i] = 5.f; camber[i] = 5.f + 0.007f * i; step[i] = i < 9 ? 5.f + 0.003f * i : 5.17f; wall[i] = i < 9 ? 5.f : 6.2f; bump[i] = i == 9 ? 5.1f : 5.f; }
        CHECK(curbKerbAt(flat, 20, 0.35f) < 0.f && curbKerbAt(camber, 20, 0.35f) < 0.f && curbKerbAt(wall, 20, 0.35f) < 0.f && curbKerbAt(bump, 20, 0.35f) < 0.f);
        CHECK(std::fabs(curbKerbAt(step, 20, 0.35f) - 2.975f) < 0.01f);
        CHECK(curbKerbAt(step, 9, 0.35f) < 0.f);  // the ground not read out that far
        {   // the ground read one point at a time, stopping once the kerb is found: the same answer, fewer points read
            int readN = 0; float got = -1.f;
            for (int m = 0; m < 20; ++m) { readN = m + 1; if (m >= 2 && curbKerbAt(step, m + 1, 0.35f) >= 0.f) { got = curbKerbAt(step, m + 1, 0.35f); break; } }
            CHECK(std::fabs(got - curbKerbAt(step, 20, 0.35f)) < 0.001f && readN == 11);
        }
        {   // a slanting kerb, 5 cm a step twice; a driveway's ramp, 3 cm a step on and on; plain road or not
            float sl[20], ramp[20]; for (int i = 0; i < 20; ++i) { sl[i] = i < 8 ? 0.f : i == 8 ? 0.05f : 0.10f; ramp[i] = 0.03f * float(i); }
            CHECK(std::fabs(curbKerbAt(sl, 20, 0.35f) - 2.8f) < 0.36f && curbKerbAt(ramp, 20, 0.35f) < 0.f);
            CHECK(curbPlain(flat, 20) && curbPlain(camber, 20) && !curbPlain(ramp, 20) && !curbPlain(flat, 5));
        }
        {   // by what the ground is made of: road, then pavement; one odd point is none; not begun on road: no answer; the nearer of the two counts
            const unsigned tarmac = 0x03A8480Du, tarmacBig = 0xA7C162AFu, paving = 0x9A53A7B2u;
            CHECK(curbGround(tarmac) == GROUND_ROAD && curbGround(tarmacBig) == GROUND_ROAD && curbGround(paving) == GROUND_OFF && curbGround(0) == GROUND_UNKNOWN && curbGround(kDefaultA) == GROUND_UNKNOWN);
            CHECK(std::fabs(curbRoadEnds("rrrrrrrrpppp", 12, 0.35f) - 2.625f) < 0.01f);
            CHECK(curbRoadEnds("rrrprrrrrrrr", 12, 0.35f) < 0.f && curbRoadEnds("pppppppppp", 10, 0.35f) < 0.f && curbRoadEnds("????pppp", 8, 0.35f) < 0.f && curbRoadEnds("rrrr", 4, 0.35f) < 0.f);
            CHECK(curbEdgeAt(flat, "rrrrpppprrrrrrrrrrrr", 20, 0.35f) > 1.f && std::fabs(curbEdgeAt(step, "rrrrrrrrrrrrrrrrrrrr", 20, 0.35f) - 2.975f) < 0.01f && curbEdgeAt(flat, "rrrrrrrrrrrrrrrrrrrr", 20, 0.35f) < 0.f);
        }
        {   // no kerb seen: in line with the van parked at x 8.7, 20 m behind; not with one driven, not on ground that isn't plain; then at the lane's edge, and it says so
            const CurbCar rr{6, 0}, ll{-6, 0}; CurbCar van[1] = {{8.7f, -8.f, true}};
            auto none = [](float, float, float, float) { return -1.f; }; auto odd = [](float, float, float, float) { return -2.f; };
            const CurbSpot a = curbSpot(3, 0, 0, 1, 0.f, rr, ll, van, 1, root, CurbAnyRoad{}, none);
            CHECK(a.ok && a.byCar && !a.loose && std::fabs(a.x - 8.7f) < 0.01f);
            const CurbSpot b = curbSpot(3, 0, 0, 1, 0.f, rr, ll, van, 1, root, CurbAnyRoad{}, odd);
            CHECK(b.ok && b.loose && std::fabs(b.x - 4.75f) < 0.01f);
            van[0].parked = false; CHECK(curbSpot(3, 0, 0, 1, 0.f, rr, ll, van, 1, root, CurbAnyRoad{}, none).loose);
            // the kerb seen only from 15 m on: that place, not the nearer one in the lane
            auto later = [](float x, float y, float, float) { return y > 15.f ? 9.5f - x : -2.f; };
            const CurbSpot c = curbSpot(3, 0, 0, 1, 0.f, rr, ll, nullptr, 0, root, CurbAnyRoad{}, later);
            CHECK(c.ok && !c.loose && c.y > 12.f && std::fabs(c.x - 8.3f) < 0.01f);
        }
        // the street runs north, its lanes' edge at x 6, the kerb at x 9.5 (a parking lane); the car at x 3
        const CurbCar r{6, 0}, l{-6, 0};
        auto kerb = [](float x, float, float, float) { return 9.5f - x; };
        const CurbSpot k = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, CurbAnyRoad{}, kerb);
        CHECK(k.ok && std::fabs(k.x - 8.3f) < 0.01f && k.y >= 11.66f && k.y < 12.1f && std::fabs(k.kerb - 6.5f) < 0.01f);
        const CurbCar parked[1] = {{8.3f, 15.f}};  // a car parked at the kerb: no longer beside the place, in it
        const CurbSpot kp = curbSpot(3, 0, 0, 1, 0.f, r, l, parked, 1, root, CurbAnyRoad{}, kerb);
        CHECK(kp.ok && kp.y - 15.f >= 6.5f && std::fabs(kp.x - 8.3f) < 0.01f);
        const CurbSpot old = curbSpot(3, 0, 0, 1, 0.f, r, l, parked, 1, root);  // without the kerb: in the lane, beside it
        CHECK(old.ok && std::fabs(old.x - 4.75f) < 0.01f && old.kerb < 0.f);
        // a corner's kerb coming out 2.5 m on: the nearer one
        {   // refused: the kerb too near, at the nose or at the tail; a car at a light. Better: beside a car the game calls parked
            auto close = [](float x, float, float, float) { return 3.53f - x; };
            const CurbSpot n53 = curbSpot(3, 0, 0, 1, 5, CurbCar{3.5f, 0}, CurbCar{-3.5f, 0}, nullptr, 0, root, CurbAnyRoad{}, close);
            CHECK(!n53.ok); bool said = false; for (int i = 0; i < n53.nmiss; ++i) said |= n53.miss[i].what == CURB_MISS_KERB; CHECK(said);
            auto tail = [](float x, float y, float, float) { return (y < 10.f ? 3.9f : 9.5f) - x; };   // a corner's bulge behind
            const CurbSpot t = curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, nullptr, 0, root, CurbAnyRoad{}, tail);
            CHECK(t.ok && t.y - 2.5f >= 9.9f && std::fabs(t.x - 8.3f) < .05f);
            const CurbSpot open = curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, nullptr, 0, root, CurbAnyRoad{}, kerb); CHECK(open.ok && !open.guided);
            CurbCar queue[1] = {{3, open.y + 8, false, false, true}};
            const CurbSpot q = curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, queue, 1, root, CurbAnyRoad{}, kerb);
            CHECK(!q.ok || std::hypot(q.x - 3, q.y - queue[0].y) >= 18.f); queue[0].light = false;
            CHECK(curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, queue, 1, root, CurbAnyRoad{}, kerb).ok);
            CurbCar guide[1] = {{8.3f, open.y + 22, true, true, false}};
            const CurbSpot g = curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, guide, 1, root, CurbAnyRoad{}, kerb);
            CHECK(g.ok && g.guided && g.y > open.y && std::fabs(g.y - guide[0].y) <= 15.f); guide[0].sure = false;
            const CurbSpot u = curbSpot(3, 0, 0, 1, 5, CurbCar{6, 0}, CurbCar{-6, 0}, guide, 1, root, CurbAnyRoad{}, kerb); CHECK(u.ok && !u.guided && u.y == open.y);
        }
        auto bulge = [](float x, float y, float, float) { return (y > 13.f ? 7.5f : 9.5f) - x; };
        const CurbSpot b = curbSpot(3, 0, 0, 1, 0.f, r, l, nullptr, 0, root, CurbAnyRoad{}, bulge);
        CHECK(b.ok && std::fabs(b.x - 6.3f) < 0.01f);
    }
    {   // on the zebra, 17 m before the middle of a crossing (1892, 145), 13 m after that of another (1933, 318)
        const Piece one[] = {{1830, 144, 1892, 145, 3.8f}, {1892, 145, 1950, 146, 3.8f}, {1892, 145, 1897, 168, 5}, {1897, 168, 1903, 188, 5}, {1892, 145, 1888, 120, 5}};
        const Piece left[] = {{1830, 144, 1892, 145, 3.8f}, {1892, 145, 1950, 146, 3.8f}, {1892, 145, 1897, 168, 5}};  // only to the left
        const Piece two[] = {{1927, 283, 1933, 318, 4}, {1933, 318, 1936, 337, 4}, {1936, 337, 1945, 404, 4}, {1933, 318, 1903, 322, 5}, {1933, 318, 1963, 313, 5}};
        auto kerb5 = [](float, float, float, float) { return 5.f; }; auto none = [](float, float, float, float) { return -2.f; };
        auto run = [&](const Piece* p, int n, float ax, float ay, float bx, float by, float jx, float jy, auto kerb, int& found) {  // along the piece, a look every 2 m
            const float l = std::hypot(bx - ax, by - ay), dx = (bx - ax) / l, dy = (by - ay) / l; const Streets st{p, n}; float near = 1e9f;
            for (float at = 0; at < l; at += 2.f) {
                const float x = ax + dx * at + dy * 1.5f, y = ay + dy * at - dx * 1.5f; CurbCar e0, e1; st(x, y, e0, e1);
                const CurbSpot s = curbSpot(x, y, dx, dy, 4.5f, e0, e1, nullptr, 0, root, st, kerb);
                if (s.ok) { ++found; near = std::fmin(near, std::hypot(s.x - jx, s.y - jy)); }
            }
            return near;
        };
        int f1 = 0, f2 = 0, f3 = 0, f4 = 0, f5 = 0;
        const float n1 = run(one, 5, 1830, 144, 1892, 145, 1892, 145, none, f1), n2 = run(left, 3, 1830, 144, 1892, 145, 1892, 145, none, f2);
        const float n3 = run(two, 5, 1933, 318, 1936, 337, 1933, 318, kerb5, f3), n4 = run(two, 5, 1936, 337, 1945, 404, 1933, 318, kerb5, f4), n5 = run(two, 5, 1927, 283, 1933, 318, 1933, 318, kerb5, f5);
        printf("from the crossing's middle, m: %.1f %.1f %.1f %.1f %.1f; places %d %d %d %d %d\n", n1, n2, n3, n4, n5, f1, f2, f3, f4, f5);
        CHECK(n1 > 21.f && n2 > 21.f && n3 > 21.f && n4 > 21.f && n5 > 21.f && f1 > 0 && f2 > 0 && f3 > 0 && f4 > 10);
        // a street of 100 m between two crossings has places left; the way it bends is none
        const Piece block[] = {{0, 0, 0, 100, 6}, {0, 0, 0, -50, 6}, {0, 100, 0, 150, 6}, {-50, 0, 50, 0, 6}, {-50, 100, 50, 100, 6}};
        int f6 = 0; const float n6 = run(block, 5, 0, 0, 0, 100, 0, 100, kerb5, f6);
        CHECK(n6 > 21.f && f6 > 20);
        const Piece bend[] = {{0, 0, 0, 60, 4}, {0, 60, 6, 120, 4}, {6, 120, 30, 175, 4}};
        int f7 = 0; run(bend, 3, 0, 0, 0, 60, 0, 999, kerb5, f7); CHECK(f7 > 20);
    }
    // a wide street, far from its edge: over there at a slant
    CurbSpot w = curbSpot(0, 0, 0, 1, 0.f, CurbCar{9, 0}, CurbCar{-9, 0}, nullptr, 0, root);
    CHECK(w.ok && w.y > 2.1f * w.x && w.x > 7.5f);
    // on the way there
    CHECK(curbGiveUp("the car isn't along the street (a corner)", 26860, false) && !curbGiveUp("the car isn't along the street (a corner)", 26860, true));
    CHECK(!curbGiveUp("only by a corner or a crossing", 59000, true) && curbGiveUp("only by a corner or a crossing", 60000, true));
    CHECK(curbGiveUp("no gap at the curb", 25000, false) && !curbGiveUp("no gap at the curb", 59000, true));  // on the road: a minute, whatever it was
    // the shop's forecourt: off the road it doesn't push on
    CHECK(curbLookOff(true, 0, 9000, true, true, false) == LOOK_ON && curbLookOff(true, 900, 0, false, false, false) == LOOK_ON && curbLookOff(true, 1000, 0, false, false, false) == LOOK_LEFT);
    CHECK(curbLookOff(true, 2400, 0, false, false, true) == LOOK_ON && curbLookOff(true, 2500, 0, false, false, true) == LOOK_LEFT);
    CHECK(curbLookOff(true, 100, 0, true, false, true) == LOOK_TOUCH && curbLookOff(false, 100, 0, false, true, true) == LOOK_BUMP);
    CHECK(curbLookOff(false, 7000, 0, false, false, false) == LOOK_ON && curbLookOff(false, 8000, 0, false, false, false) == LOOK_LOT && curbLookOff(false, 3000, 2500, false, false, false) == LOOK_LOT);
    {   // lining up: who is in the way, and when it is over
        CurbRoom r; curbRoom(r, -6.5f, 0.3f); curbRoom(r, 9.f, -0.5f); curbRoom(r, -5.4f, 3.f);  // 1.2 m behind, 3.7 ahead, one in the next lane
        CHECK(r.behind > 1.1f && r.behind < 1.3f && r.ahead > 3.6f && r.ahead < 3.8f);
        CHECK(!curbTouches(r, -0.5f) && curbTouches(r, -1.8f) && !curbTouches(r, 2.f) && !curbTouches(r, 0.f));
        for (float v0 = 0.3f; v0 < 3.4f; v0 += 0.1f) for (float gap = 3.f; gap < 5.f; gap += 0.05f) {  // backing up to one behind: looked at every 150 ms, 0.2 s late, 4 m/s2
            float x = gap; bool brake = false; float late = 0.2f, v = v0;
            for (int k = 0; k < 2000 && v > 0.f; ++k) { if (k % 15 == 0 && !brake) { CurbRoom q; q.behind = x; brake = curbTouches(q, -v); } if (brake && (late -= 0.01f) < 0.f) v -= 0.04f; x -= v > 0.f ? v * 0.01f : 0.f; }
            CHECK(x > 0.f);
        }
        CurbAlign a; a.since = 1000;
        CHECK(curbAlign(a, 0.2f, 0.5f, 0.6f, 0.f, false, 1100) == ALIGN_GOING && curbAlign(a, 0.2f, 0.5f, 0.6f, 0.f, false, 3700) == ALIGN_GOING);  // he hasn't begun yet
        CHECK(curbAlign(a, 0.1f, 0.4f, 0.7f, -2.f, false, 3900) == ALIGN_GOING && curbAlign(a, 0.1f, 0.4f, 0.7f, -2.f, true, 4000) == ALIGN_NEAR);
        CHECK(curbAlign(a, 0.02f, 0.1f, 0.4f, 0.1f, false, 5000) == ALIGN_GOING && curbAlign(a, 0.02f, 0.1f, 0.4f, 0.f, false, 5700) == ALIGN_DONE);
        CHECK(curbAlign(a, 0.2f, 0.5f, 0.6f, 1.f, false, 11100) == ALIGN_LONG && curbAlign(a, 0.2f, 0.5f, 0.6f, 4.f, false, 6000) == ALIGN_FAST && curbAlign(a, 0.2f, 0.5f, 4.5f, 1.f, false, 6000) == ALIGN_OFF);
        a = CurbAlign{}; a.since = 1000; curbAlign(a, 0.2f, 0.5f, 0.6f, 0.f, false, 1000);
        CHECK(curbAlign(a, 0.2f, 0.5f, 0.6f, 0.f, false, 4500) == ALIGN_STILL);
    }
    {   // 18 degrees askew, 88 cm off, 5.3 m behind it: once more, and only once; not when it's straight, shut in, or was stopped before somebody
        CurbRoom r; r.behind = 5.31f; CurbRoom shut; shut.behind = 1.2f; shut.ahead = 2.f;
        CHECK(curbAgain(ALIGN_STILL, -0.313f, -0.88f, r, 0) && curbAgain(ALIGN_STILL, -0.313f, -0.88f, r, 1) && !curbAgain(ALIGN_STILL, -0.313f, -0.88f, r, 2) && !curbAgain(ALIGN_STILL, -0.313f, -0.88f, shut, false));
        CHECK(!curbAgain(ALIGN_DONE, -0.003f, 0.f, r, false) && curbAgain(ALIGN_STILL, 0.05f, 0.3f, r, false) && !curbAgain(ALIGN_STILL, 0.04f, 0.3f, r, false) && !curbAgain(ALIGN_NEAR, 0.3f, 0.9f, r, false) && !curbAgain(ALIGN_FAST, 0.3f, 0.9f, r, false));
        CurbAlign a; a.since = 1000;  // backing out 5 m and in again, 9 s as the game takes
        CHECK(curbAlign(a, 0.3f, 1.f, 5.f, -1.5f, false, 3000, true) == ALIGN_GOING && curbAlign(a, 0.3f, 1.f, 5.f, -1.5f, false, 3000) == ALIGN_OFF);
        CHECK(curbAlign(a, 0.3f, 1.f, 5.f, -1.5f, true, 3100, true) == ALIGN_NEAR && curbAlign(a, 0.3f, 1.f, 9.5f, -1.5f, false, 3200, true) == ALIGN_OFF && curbAlign(a, 0.1f, 1.f, 3.f, 1.f, false, 12000, true) == ALIGN_GOING);
        CHECK(curbAlign(a, 0.01f, 0.1f, 0.5f, 0.f, false, 12500, true) == ALIGN_GOING && curbAlign(a, 0.01f, 0.1f, 0.5f, 0.f, false, 13200, true) == ALIGN_DONE && curbAlign(a, 0.1f, 1.f, 3.f, 1.f, false, 15100, true) == ALIGN_LONG);
        CHECK(curbBackIn(ALIGN_NEAR, 5.f, true) && !curbBackIn(ALIGN_NEAR, 5.f, false) && !curbBackIn(ALIGN_DONE, 5.f, true) && !curbBackIn(ALIGN_LONG, 1.f, true));
    }
    CHECK(curbCarClass(0) && curbCarClass(2) && curbCarClass(12) && !curbCarClass(8) && !curbCarClass(13) && !curbCarClass(-1) && !curbCarClass(23));
    {   // the engine off once parked and standing; again if it runs again, 3 times; not without having parked, not after 10 s
        CurbEngine e; CHECK(!curbEngineOff(e, 0, true, 5000));
        e.since = 1000; CHECK(!curbEngineOff(e, 2, true, 1100) && curbEngineOff(e, 0.1f, true, 1500) && !curbEngineOff(e, 0, false, 1600));
        CHECK(curbEngineOff(e, 0, true, 3000) && curbEngineOff(e, 0, true, 4000) && !curbEngineOff(e, 0, true, 5000) && !e.since);
        e.since = 1000; CHECK(!curbEngineOff(e, 0, true, 12000) && !e.since);
        CHECK(curbParked(CURB_THERE) && curbParked(CURB_PAST) && !curbParked(CURB_STANDS) && !curbParked(CURB_AWAY) && !curbParked(CURB_LONG));
    }
    { CurbRun r; int k = 0; float at = 20; uint64_t t = 0; while (!(k = curbRun(r, at, at, 4.5f, t, 1000 + t))) { at -= 0.9f; t += 200; } CHECK(k == CURB_THERE && at < 1.5f && at > 0.f); }
    { CurbRun r; int k = 0; float y = 20; uint64_t t = 0; while (!(k = curbRun(r, std::sqrt(y * y + 9.f), y, 4.5f, t, 1000 + t))) { y -= 0.9f; t += 200; } CHECK(k == CURB_PAST); }  // 3 m beside it
    { CurbRun r; int k = 0; uint64_t t = 0; while (!(k = curbRun(r, 21.7f, 21.f, 0.f, t, 1000 + t))) t += 200; CHECK(k == CURB_STANDS && t >= 3500 && t < 4000); }  //
    {   // 3.6 m from the place, held by our own brake for 1.5 s, then off again: not "something in the way"; standing on and on still is
        auto run = [](uint64_t grace, uint64_t held) { CurbRun r; r.grace = grace; float d = 3.64f; int k = 0; uint64_t t = 0; for (; t < 14000 && !k; t += 150) { const float v = t < held ? 0.f : 1.5f; d -= v * 0.15f; k = curbRun(r, d, d, v, t, 1000 + t); } return k; };
        CHECK(run(1500, 1900) == CURB_STANDS && run(kCurbOffAgain, 1900) == CURB_THERE && run(kCurbOffAgain, 3900) == CURB_THERE && run(kCurbOffAgain, 99999) == CURB_STANDS);
        CHECK(curbLookAgain(CURB_STANDS, 3.64f, true, 0) && curbLookAgain(CURB_AWAY, 12.f, true, 1) && !curbLookAgain(CURB_STANDS, 3.64f, true, 2) && !curbLookAgain(CURB_STANDS, 3.64f, false, 0));
        CHECK(!curbLookAgain(CURB_STANDS, 1.f, true, 0) && !curbLookAgain(CURB_THERE, 0.5f, true, 0) && !curbLookAgain(CURB_PAST, 3.f, true, 0));
        // the street north, the kerb to the east: the scooters 3.8 m that way are on the pavement; the car parked in line, one half up on the kerb, the lane's: not
        CHECK(curbOnPavement(3.82f, 3.8f, 0, 1) && !curbOnPavement(0.3f, 6.f, 0, 1) && !curbOnPavement(1.2f, 6.f, 0, 1) && !curbOnPavement(-3.5f, 0, 0, 1) && curbOnPavement(3.8f, -3.82f, 1, 0));
        CHECK(curbParked(CURB_STANDS, 1.01f) && !curbParked(CURB_STANDS, 3.64f) && !curbParked(CURB_STANDS));
    }
    { CurbRun r; int k = 0; float d = 17; uint64_t t = 0; while (!(k = curbRun(r, d, 17, 11.f, t, 1000 + t))) { d += 2.2f; t += 200; } CHECK(k == CURB_AWAY && t < 1000); }  // 173 m further on
    // the parked car nearest the place, from the place: ahead and towards the kerb are +; the nearer of two wins; none around
    {
        const CurbSpot s{true, 10, 20, 0, 1, 0, ""};  // facing north: the kerb to the east
        const CurbCar two[2] = {{12.4f, 24.f}, {9.f, 40.f}};
        float al = 0, as = 0;
        CHECK(curbNearest(s, two, 2, al, as) && std::fabs(al - 4.f) < 0.01f && std::fabs(as - 2.4f) < 0.01f);
        const CurbCar behind[1] = {{9.f, 17.f}};
        CHECK(curbNearest(s, behind, 1, al, as) && std::fabs(al + 3.f) < 0.01f && std::fabs(as + 1.f) < 0.01f);
        CHECK(!curbNearest(s, nullptr, 0, al, as));
    }
    // stood 2.92 m short of it: one more place; not twice, not when it is there or for another reason
    CHECK(curbTryNext(CURB_STANDS, 2.92f, false));
    CHECK(!curbTryNext(CURB_STANDS, 2.92f, true));
    CHECK(!curbTryNext(CURB_STANDS, 1.2f, false));
    CHECK(!curbTryNext(CURB_LONG, 5.f, false) && !curbTryNext(CURB_AWAY, 9.f, false) && !curbTryNext(CURB_PAST, 3.f, false));
    // the order goes 2.9 m further along the street than the place (15 of 15 stood 2.87-3.01 m short), not to the side
    {
        const CurbCar a = curbAim(10, 20, 0.6f, 0.8f);
        CHECK(std::fabs(a.x - (10 + 0.6f * 2.9f)) < 0.01f && std::fabs(a.y - (20 + 0.8f * 2.9f)) < 0.01f);
        CHECK(std::fabs(std::sqrt((a.x - 10) * (a.x - 10) + (a.y - 20) * (a.y - 20)) - 2.9f) < 0.01f);
    }
    // the place it could not reach counts as taken: the next one is past it
    {
        const CurbCar r{3, 0}, l{-9, 0};  // the kerb 3 m to the east, driving north
        const CurbSpot a = curbSpot(0, 0, 0, 1, 0.f, r, l, nullptr, 0, root);
        const CurbCar missed[1] = {{a.x, a.y}};
        const CurbSpot b = curbSpot(0, 1, 0, 1, 0.f, r, l, missed, 1, root);
        CHECK(a.ok && b.ok && b.y - a.y >= 6.5f);
    }
    printf(bad ? "curb: %d failed\n" : "curb: ok\n", bad);
    return bad != 0;
}
