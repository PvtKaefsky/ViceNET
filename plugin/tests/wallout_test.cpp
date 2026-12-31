// wallout.h: how long they back up, who is in a queue, how long a brake lasts
#include <cstdio>
#include "../src/wallout.h"
static int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; std::printf("FAIL line %d: %s\n", __LINE__, #x); } } while (0)
static int run(float metresPerSec, int startsAt, int blockedAt, float far, int ms, int& took) {
    BackRun b; b.far = far; b.at = 1000; b.until = 1000 + ms;
    for (int t = 0; t <= 20000; t += 50) {
        const float y = t > startsAt ? (t - startsAt) * 0.001f * metresPerSec : 0.f;
        if (const int w = backRun(b, 0.f, -y, t > startsAt ? metresPerSec : 0.f, blockedAt >= 0 && t >= blockedAt, 1000ull + t)) { took = t; return w; }
    }
    return -1;
}
int main() {
    CHECK(pushWay(false, true) == -1 && pushWay(false, false) == -1 && pushWay(true, false) == 1 && pushWay(true, true) == 0);
    // given up at once with somebody right behind: held in as well; not after some way, not twice, not when it's simply done
    CHECK(heldIn(BACK_BEHIND, 0.f, false) && heldIn(BACK_BEHIND, 0.57f, false) && heldIn(BACK_STILL, 0.2f, false));
    CHECK(!heldIn(BACK_BEHIND, 3.f, false) && !heldIn(BACK_BEHIND, 0.f, true) && !heldIn(BACK_FAR, 0.f, false) && !heldIn(BACK_LONG, 0.f, false) && !heldIn(BACK_GO, 0.f, false));
    int t = 0;
    CHECK(run(3.f, 600, -1, 7.f, 6000, t) == BACK_FAR && t > 2800 && t < 3100);
    CHECK(run(1.f, 600, -1, 7.f, 5000, t) == BACK_LONG && t == 5000);
    CHECK(run(3.f, 600, 1500, 7.f, 6000, t) == BACK_BEHIND && t == 1500);
    CHECK(run(3.f, 600, 0, 7.f, 6000, t) == BACK_BEHIND && t < 400);         // no room at all
    CHECK(run(3.f, 30000, -1, 7.f, 6000, t) == BACK_STILL && t < 1700);       // wedged at both ends
    // ahead in your lane, facing your way; not the next lane, not the oncoming one, not behind, not crossing
    CHECK(queueAhead(6.f, 0.3f, 1.f) && queueAhead(30.f, -1.5f, 0.95f)); CHECK(!queueAhead(6.f, 3.5f, 1.f) && !queueAhead(6.f, -3.5f, -1.f));
    CHECK(!queueAhead(-6.f, 0.f, 1.f) && !queueAhead(8.f, 0.f, 0.f) && !queueAhead(60.f, 0.f, 1.f));
    CHECK(queueNear(8.f, 0.f, 1.f) && !queueNear(20.f, 0.f, 1.f) && !queueNear(8.f, 4.f, 1.f));
    // a light: the next lane too, and seen from a car standing askew; not the oncoming lane, not the street across
    CHECK(lightNear(6.f, 3.5f, 1.f) && lightNear(10.f, -5.f, 0.6f)); CHECK(!lightNear(6.f, -3.5f, -1.f) && !lightNear(10.f, 2.f, 0.f) && !lightNear(-8.f, 0.f, 1.f));
    // off the brake before the driver begins to reverse (some 3 s in), standing or slow; long enough from speed (6 m/s2); never past the most
    CHECK(brakeMs(0.f, 4000) < 2000 && brakeMs(5.f, 4000) < 2500 && brakeMs(-1.f, 4000) == brakeMs(0.f, 4000));
    for (float v = 0.f; v <= 25.f; v += 1.f) CHECK(brakeMs(v, 6000) > int(v / 6.f * 1000.f) + 700);
    CHECK(brakeMs(60.f, 4000) == 4000);
    std::puts(bad ? "failed" : "wallout: ok");
    return bad != 0;
}
