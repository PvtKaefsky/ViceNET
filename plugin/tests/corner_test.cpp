// corner_rules.h: how fast towards a corner. The points are the game's own, from vise.log of.
#include <cmath>
#include <cstdio>
#include "../src/corner_rules.h"
using namespace corner;
static int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; std::printf("FAIL line %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    for (float d = 0; d <= 180; d += 5) CHECK(std::fabs(angle(std::cos(d * 0.0174533f)) * 57.29578f - d) < 0.1f);
    // the crash: 59, 42 and 24 m before it, 72 km/h (20 m/s) asked for
    { P w[] = {{1745, 774}, {1746, 781}, {1749, 804}, {1745, 825}, {1769, 826}}; Bend b = ahead({1745.8f, 766.4f}, w, 5); CHECK(b.turn > 1.5f && b.dist > 50 && b.dist < 65 && b.v > 15 && b.v < 19); }
    { P w[] = {{1748, 796}, {1749, 804}, {1745, 825}, {1769, 826}, {1782, 822}}; Bend b = ahead({1748.1f, 783.1f}, w, 5); CHECK(b.v > 13 && b.v < 17); }
    { P w[] = {{1745, 825}, {1745, 825}, {1769, 826}, {1790, 819}, {1806, 815}}; Bend b = ahead({1750.4f, 801.9f}, w, 5); CHECK(b.v > 10 && b.v < 13.5f); }
    // in it: slow
    { P w[] = {{1769, 826}, {1769, 826}, {1790, 819}, {1806, 815}, {1810, 839}}; Bend b = ahead({1756.5f, 822.1f}, w, 5); CHECK(b.v < 13); }
    // the street before it, straight, the points a little to the side: nothing
    { P w[] = {{1739, 732}, {1742, 756}, {1745, 774}, {1746, 781}, {1749, 804}}; CHECK(ahead({1738.7f, 718.8f}, w, 5).turn == 0); }
    { P w[] = {{1734, 703}, {1737, 719}, {1740, 739}, {1742, 756}}; CHECK(ahead({1731.7f, 675.2f}, w, 4).turn == 0); }
    // "Floor it": before the three crashes (heading, speed as driven): slower than it went, by where a harder brake still does it
    auto rush = [](float x, float y, float h, const P* w, int n) { return ahead({x, y}, w, n, kRush, -std::sin(h), std::cos(h)); };
    { P w[] = {{1495, 1608}, {1496, 1603}, {1520, 1606}, {1496, 1581}, {1496, 1581}}; CHECK(rush(1489.f, 1626.3f, 3.57f, w, 5).v < 22.f); }
    { P w[] = {{-757, 1314}, {-753, 1323}, {-744, 1342}, {-735, 1360}, {-725, 1379}}; Bend b = rush(-764, 1303, 0.663f, w, 5); CHECK(b.v < 12 && b.turn > 1); }  // another place to go to, in the crossing
    // on its roof: left, then sharply right. It drove 97, 96 and 77 km/h
    { P w[] = {{-1187, 727}, {-1176, 738}, {-1170, 755}, {-1152, 770}, {-1142, 770}}; CHECK(rush(-1195.1f, 717.4f, 5.41f, w, 5).v < 22.5f); }
    { P w[] = {{-1171, 750}, {-1170, 770}, {-1152, 770}, {-1142, 770}, {-1122, 770}}; CHECK(rush(-1174.4f, 735.7f, 5.53f, w, 5).v < 18.f); }
    // straight on, with a point of the way in another lane: at 94 to 122 km/h no brake; nor for the calm one
    { P w[] = {{194, 1967}, {202, 1974}, {216, 1967}, {236, 1967}, {258, 1967}}; CHECK(rush(188.3f, 1969.1f, 4.71f, w, 5).turn == 0); }
    { P w[] = {{-94, 1968}, {-85, 1975}, {-59, 1968}, {-44, 1967}, {-29, 1967}}; CHECK(rush(-98.8f, 1965.9f, 4.89f, w, 5).turn == 0); }
    { P w[] = {{957, 1956}, {974, 1947}, {987, 1942}, {1006, 1934}, {1025, 1925}}; CHECK(ahead({949.3f, 1953.1f}, w, 5, kCalm, -std::sin(4.58f), std::cos(4.58f)).turn == 0); }
    // a right angle in clear sight from 150 m on: from 125 km/h (35 m/s) down to it in time, 0.3 s late, at 5.5 m/s2
    { float x = 0, v = 35, at = 250, was[6]; for (float& a : was) a = 35; int k = 0;
      while (x < at && k < 2000) { P w[kAsked]; for (int i = 0; i < kAsked; ++i) { const float s = x + kAt[i]; w[i] = s < at ? P{0, s} : P{s - at, at}; }
        Bend b = ahead({0, x}, w, kAsked, kRush, 0, 1); const float ask = was[k % 6]; was[k % 6] = b.v < 35 ? b.v : 35; ++k;
        if (v > ask) v -= 5.5f * 0.05f; else v += 0.1f; x += v * 0.05f; }
      std::printf("into the corner at km/h %.0f\n", v * 3.6f); CHECK(v < 13.5f && v > 8); }
    // no way ahead (the car's own place, six times), or no answer
    { P w[] = {{5, 5}, {5, 5}, {5, 5}, {5, 5}, {5, 5}, {5, 5}}; CHECK(ahead({5, 5}, w, 6).turn == 0 && ahead({5, 5}, w, 0).v > 100); }
    // wide bends: 300 m round is a road to go fast on, 60 m isn't
    auto round = [](float r) { P w[kAsked]; for (int i = 0; i < kAsked; ++i) w[i] = {r - r * std::cos(kAt[i] / r), r * std::sin(kAt[i] / r)}; return ahead({0, 0}, w, kAsked).v; };
    CHECK(round(300) > 30 && round(60) < 18 && round(60) > 11 && round(150) > 20);
    // down at once, up by steps, never over what the ride asks for
    CHECK(ask(20, 20, 12) == 12 && ask(12, 20, 1000) > 12 && ask(12, 20, 1000) < 13 && ask(19.9f, 20, 1000) == 20 && ask(20, 15, 1000) == 15);
    { float v = 8.5f; int n = 0; while (v < 20 && n < 100) { v = ask(v, 20, 1000); ++n; } CHECK(n >= 10 && n <= 20); }  // 2-4 s
    std::printf(bad ? "%d failed\n" : "ok\n", bad);
    return bad != 0;
}
