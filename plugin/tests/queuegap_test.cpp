// queuegap_rules.h: the distance to the one ahead in a queue, driven through step by step
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <initializer_list>
#include "../src/queuegap_rules.h"
#include "../src/corner_rules.h"
using namespace qgap;
static int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; std::printf("FAIL line %d: %s\n", __LINE__, #x); } } while (0)
struct Out { float least = 99, end = 0, v = 0, hardest = 0; int starts = 0; };
// theirs(t): the speed of the one ahead at t s. The rule 5 times a second, the car behind what's asked by lag s, at most 8 m/s2 of brake and 2.5 of throttle
template <class F> Out drive(float gap, float v, float want, F theirs, float secs, bool light, float lag = 0.3f) {
    Held q; Out o; float asked = v, hist[64]; for (float& x : hist) x = v;
    const float dt = 0.02f; int late = int(lag / dt); bool stood = false;
    for (int k = 0; k < int(secs / dt); ++k) {
        const float w = theirs(k * dt);
        if (k % 10 == 0) { const float to = corner::ask(asked, want, most(q, k > 0, gap, w, v, light, 1000 + (unsigned long long)(k * 20)));
            if (!(to == asked || (std::fabs(to - asked) < 0.4f && to != want && to > 0.f))) asked = to; }
        hist[k % 64] = asked;
        float a = (hist[(k - late + 64) % 64] - v) / 0.25f; if (a > 2.5f) a = 2.5f; if (a < -8.f) a = -8.f;
        if (-a > o.hardest) o.hardest = -a;
        v += a * dt; if (v < 0.f) v = 0.f;
        if (v < 0.05f) stood = true; else if (stood && v > 0.5f) { ++o.starts; stood = false; }
        gap += (w - v) * dt; if (gap < o.least) o.least = gap;
        if (std::getenv("TRACE") && k % 25 == 0) std::printf("  t %.1f gap %.2f v %.2f w %.2f asked %.2f\n", k * dt, gap, v, w, asked);
    }
    o.end = gap; o.v = v; return o;
}
int main() {
    auto still = [](float) { return 0.f; };
    // up to a car standing at a light, from every speed driven calmly: about 4 m, no sharp brake, and it stays put
    for (float v : {3.f, 6.f, 10.f, 15.f, 20.f}) for (float lag : {0.1f, 0.3f, 0.5f}) {
        const Out o = drive(85.f, v, v, still, 60, true, lag);
        std::printf("standing car, km/h %2.0f, lag %.1f: %.2f m, brake %.1f, starts %d\n", v * 3.6f, lag, o.end, o.hardest, o.starts);
        CHECK(o.end > 3.2f && o.end < 5.6f); CHECK(o.v < 0.05f); CHECK(o.starts == 0); CHECK(o.hardest < 5.5f);
    }
    // seen only from 45 m: the same
    { const Out o = drive(45.f, 15.f, 15.f, still, 40, true); CHECK(o.end > 3.2f && o.end < 5.6f); }
    // green: they go, it goes after them at once and doesn't fall far behind; they stop again: 4 m again
    { Held q; CHECK(most(q, true, 4.f, 0.f, 0.f, true, 1000) == 0.f); CHECK(most(q, true, 4.3f, 1.2f, 0.f, true, 1200) > 0.7f); }
    { auto g = [](float t) { return t < 10 ? 0.f : t < 16 ? (t - 10) * 1.f : t < 22 ? 6.f : t < 24 ? 6.f - (t - 22) * 3.f : 0.f; };
      const Out o = drive(4.2f, 0.f, 15.f, g, 50, true); std::printf("green, then stops: least %.2f, end %.2f, starts %d\n", o.least, o.end, o.starts); CHECK(o.least > 2.8f && o.end > 3.2f && o.end < 5.6f && o.starts == 1); }
    // a queue that rolls at 2 m/s: along with it, 4 m and a little
    { const Out o = drive(20.f, 10.f, 15.f, [](float) { return 2.f; }, 60, false); std::printf("rolling queue: %.2f m, m/s %.2f\n", o.end, o.v); CHECK(o.end > 3.2f && o.end < 6.5f && std::fabs(o.v - 2.f) < 0.4f); }
    // stop and go
    { const Out o = drive(20.f, 10.f, 15.f, [](float t) { return std::fmod(t, 12.f) < 6.f ? 0.f : 3.f; }, 90, true); std::printf("stop and go: least %.2f\n", o.least); CHECK(o.least > 2.5f); }
    // traffic that moves isn't a queue: the game keeps the distance, and overtakes
    { Held q; for (float w : {6.5f, 10.f, 20.f}) for (float gap : {3.f, 10.f, 30.f}) CHECK(most(q, true, gap, w, 15.f, false, 1000) == kNone); }
    // nobody to wait for (a taxi, a delivery): let go after 20 s, 90 s at a light, and not held by the same one again until it has moved; another one: anew
    { Held q; unsigned long long t = 1000; for (; t <= 21000; t += 200) CHECK(most(q, true, 4.f, 0.f, 0.f, false, t) == 0.f);
      CHECK(most(q, true, 4.f, 0.f, 0.f, false, t) == kNone); CHECK(most(q, true, 2.f, 0.f, 1.f, false, t + 5000) == kNone);
      CHECK(most(q, true, 2.f, 1.f, 0.f, false, t + 6000) < 2.f); CHECK(most(q, true, 2.f, 0.f, 0.f, false, t + 6200) == 0.f);
      q.over = true; CHECK(most(q, false, 4.f, 0.f, 0.f, false, t + 9000) == 0.f); }
    { Held q; unsigned long long t = 1000; for (; t <= 91000; t += 200) CHECK(most(q, true, 4.f, 0.f, 0.f, true, t) == 0.f); CHECK(most(q, true, 4.f, 0.f, 0.f, true, t) == kNone); }
    // cut in on: slower than them until there's room, never backwards
    { Held q; const float s = most(q, false, 1.f, 3.f, 5.f, false, 1000); CHECK(s >= 0.f && s < 3.f); CHECK(most(q, false, -1.f, -2.f, 0.f, false, 1000) == 0.f); }
    // who counts: our lane, our way, a driver in it
    CHECK(inQueue(8, 0.5f, 1, false)); CHECK(!inQueue(8, 3.2f, 1, false)); CHECK(!inQueue(8, 0, -1, false)); CHECK(!inQueue(8, 0, 0.1f, false)); CHECK(!inQueue(8, 0, 1, true));
    CHECK(!inQueue(-8, 0, 1, false)); CHECK(!inQueue(90, 0, 1, false));
    std::printf(bad ? "%d FAILED\n" : "all right\n", bad); return bad != 0;
}
