// clang++ -std=c++17 -o deadwheel_test plugin/tests/deadwheel_test.cpp
#include <cstdio>
#include "../src/deadwheel.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    {   // front passenger: at once, at any speed, one order, and the game's animation runs its course
        DeadWheel d; unsigned long long t = 1000;
        CHECK(deadWheelStep(d, 0, false, false, false, 25.f, t) == DW_SLIDE);
        for (int i = 0; i < 50; ++i) CHECK(deadWheelStep(d, 0, false, false, true, 25.f, t += 200) == DW_NONE);
    }
    {   // the slide does nothing: the other order, then the body is moved, then it's over
        DeadWheel d; unsigned long long t = 1000, forced = 0; int seen[8] = {}, n = 0;
        for (; t < 40000; t += 200) if (int s = deadWheelStep(d, 0, false, false, false, 12.f, t)) { if (n < 8) seen[n] = s; ++n; if (s == DW_FORCE) forced = t; }
        CHECK(n == 4 && seen[0] == DW_SLIDE && seen[1] == DW_ENTER && seen[2] == DW_FORCE && seen[3] == DW_GIVEUP);
        CHECK(forced && forced - 1000 < 9000);
    }
    {   // from the back, the front seat free: over to it, also while the car rolls, and on from there
        DeadWheel d; unsigned long long t = 1000;
        CHECK(deadWheelStep(d, 2, true, false, false, 20.f, t) == DW_FRONT);
        CHECK(deadWheelStep(d, 2, true, false, false, 20.f, t += 200) == DW_NONE);
        CHECK(deadWheelStep(d, 0, false, false, false, 20.f, t += 400) == DW_SLIDE);
    }
    {   // from the back, you in the front seat: once the car stands, out, to the driver's door, pulls the body out
        DeadWheel d; unsigned long long t = 1000;
        for (; t < 6000; t += 200) CHECK(deadWheelStep(d, 2, false, false, false, 15.f, t) == DW_NONE);
        CHECK(deadWheelStep(d, 2, false, false, false, 0.f, t) == DW_OUT);
        CHECK(deadWheelStep(d, 2, false, false, false, 0.f, t += 1000) == DW_NONE);
        CHECK(deadWheelStep(d, -2, false, false, false, 0.f, t += 1000) == DW_WALK);
        CHECK(deadWheelStep(d, -2, false, false, false, 0.f, t += 200) == DW_NONE);
        CHECK(deadWheelStep(d, -2, false, false, false, 0.f, t += 1500) == DW_WALK);
        CHECK(deadWheelStep(d, -2, false, true, false, 0.f, t += 200) == DW_PULL);
        CHECK(deadWheelStep(d, -2, false, true, true, 0.f, t += 5000) == DW_NONE);
        CHECK(deadWheelStep(d, -2, false, true, false, 0.f, t += 8000) == DW_FORCE);
    }
    {   // you in the front seat and the car never stops: given up
        DeadWheel d; unsigned long long t = 1000; int last = 0;
        for (; t < 70000; t += 200) if (int s = deadWheelStep(d, 1, false, false, false, 20.f, t)) { CHECK(!last); last = s; }
        CHECK(last == DW_GIVEUP);
    }
    printf(bad ? "%d failed\n" : "all passed\n", bad);
    return bad != 0;
}
