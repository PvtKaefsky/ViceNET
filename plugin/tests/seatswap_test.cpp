// clang++ -std=c++20 tests/seatswap_test.cpp
#include <cstdio>
#include "../src/seatswap_rules.h"
static int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; std::printf("line %d: %s\n", __LINE__, #x); } } while (0)
using namespace seatswap;
// a car: seat[0] the wheel, 1.. the others; 0 nobody. The game puts nobody into a taken seat; what it does shows `late` steps later. deaf: it takes no order
struct Car { int seat[5]; int n; int late; bool deaf = false; float v = 0; };
static Do drive(Car c, int from, int to, int& ms, Car* end) {
    int mine = 0; for (int i = 1; i < c.n; ++i) if (c.seat[i] == to) mine = i;
    State s; struct { int who, seat, at; } q[64]; int nq = 0; Do last = WAIT;
    for (int k = 0; k < 400; ++k) {
        for (int i = 0; i < nq; ++i) if (q[i].at == k) {
            if (q[i].seat >= 0 && c.seat[q[i].seat]) continue;
            for (int j = 0; j < c.n; ++j) if (c.seat[j] == q[i].who) c.seat[j] = 0;
            if (q[i].seat >= 0) c.seat[q[i].seat] = q[i].who;
        }
        int open = -2; for (int i = 1; i < c.n; ++i) if (!c.seat[i] && i != mine) { open = i; break; }
        const Seen e{c.seat[0] == to, c.seat[0] == from, !c.seat[0], !c.seat[mine], c.seat[mine] == from, open, c.v};
        ms = k * 16; last = step(s, e, 1000 + ms);
        if (last == DONE || last == FAILED) break;
        auto put = [&](int who, int seat) { if (!c.deaf && nq < 64) q[nq++] = {who, seat, k + c.late}; };
        if (last == TO_FREE) put(from, open); if (last == OUT) put(from, -1);
        if (last == TO_WHEEL) put(to, 0); if (last == TO_SEAT) put(from, mine); if (last == BACK) put(from, 0);
    }
    *end = c; return last;
}
int main() {
    int ms; Car e;
    for (int late = 1; late <= 8; ++late) {
        CHECK(drive({{1, 2, 0, 0}, 4, late}, 1, 2, ms, &e) == DONE && e.seat[0] == 2 && e.seat[1] == 1 && ms < 600);           // you beside them, the back empty
        CHECK(drive({{1, 2, 3, 0}, 4, late, false, 20}, 1, 2, ms, &e) == DONE && e.seat[0] == 2 && e.seat[1] == 1 && e.seat[2] == 3);  // at 72 km/h, one more in the back
        CHECK(drive({{1, 3, 2, 0}, 4, late}, 1, 2, ms, &e) == DONE && e.seat[0] == 2 && e.seat[2] == 1 && e.seat[1] == 3);     // you in the back
        CHECK(drive({{1, 2, 3, 4}, 4, late}, 1, 2, ms, &e) == DONE && e.seat[0] == 2 && e.seat[1] == 1);                       // full, standing
        CHECK(drive({{1, 2}, 2, late}, 1, 2, ms, &e) == DONE && e.seat[0] == 2 && e.seat[1] == 1);                             // two seats
    }
    CHECK(drive({{1, 2, 3, 4}, 4, 1, false, 20}, 1, 2, ms, &e) == FAILED && e.seat[0] == 1 && e.seat[1] == 2);  // full and moving: nobody out on the road
    CHECK(drive({{1, 2, 0, 0}, 4, 1, true}, 1, 2, ms, &e) == FAILED && e.seat[0] == 1 && ms > 1400);            // the game does nothing: given up
    {   // the wheel is left, but you can't get there: the driver back to it
        State s; const Seen x{false, false, true, false, false, 2, 10};
        CHECK(step(s, x, 1000) == TO_WHEEL && step(s, x, 1050) == WAIT && step(s, x, 1200) == TO_WHEEL && step(s, x, 2600) == BACK && step(s, x, 2700) == FAILED);
    }
    std::puts(bad ? "failed" : "seatswap: ok"); return bad != 0;
}
