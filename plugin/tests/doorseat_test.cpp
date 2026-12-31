#include <cstdio>
#include <initializer_list>
#include "../src/doorseat.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    const bool all[3] = {true, true, true}, noFront[3] = {false, true, true}, noRight[3] = {true, true, false}, noBack[3] = {true, false, false}, none[3] = {};
    for (float drv : {0.4f, 0.f, -0.3f}) {  // a big SUV, a sedan, a coupe
        CHECK(doorSeat(1.5f, drv, drv, all) == 0);
        CHECK(doorSeat(1.5f, drv - 1.f, drv, all) == 2);
        CHECK(doorSeat(-1.5f, drv - 1.f, drv, all) == 1);
        CHECK(doorSeat(-1.5f, drv, drv, all) == 0);        // the driver's door
        CHECK(doorSeat(0.2f, drv + 4.f, drv, all) == 0);   // in front of the car
        CHECK(doorSeat(0.5f, drv - 5.f, drv, all) == 2);   // behind it, to the right
        CHECK(doorSeat(-0.5f, drv - 5.f, drv, all) == 1);
        CHECK(doorSeat(1.5f, drv, drv, noFront) == 2);     // taken: the nearest free one
        CHECK(doorSeat(-1.5f, drv, drv, noFront) == 1);
        CHECK(doorSeat(1.5f, drv - 1.f, drv, noRight) == 0);
        CHECK(doorSeat(-1.5f, drv - 1.f, drv, noBack) == 0);
        CHECK(doorSeat(1.5f, drv, drv, none) == -3);
    }
    CHECK(besideDoors(1.3f, 0.3f)); CHECK(besideDoors(1.3f, -1.2f)); CHECK(!besideDoors(0.3f, -2.6f)); CHECK(!besideDoors(1.f, -2.6f)); CHECK(!besideDoors(0.2f, 2.8f)); CHECK(!besideDoors(4.f, 0.f));
    CHECK(besideCar(-1.5f, 0.f, 0.f, 1.f)); CHECK(besideCar(-3.5f, 0.f, 1.f, 0.f)); CHECK(besideCar(3.5f, 1.8f, -0.9f, -0.3f));
    CHECK(!besideCar(-3.5f, 0.f, -1.f, 0.f)); CHECK(!besideCar(3.5f, 0.f, 0.f, 1.f)); CHECK(!besideCar(6.f, 0.f, -1.f, 0.f));
    CHECK(!besideCar(0.7f, -2.5f, 0.f, 1.f)); CHECK(!besideCar(-1.f, -2.5f, 0.f, 1.f)); CHECK(!besideCar(0.f, 3.f, 0.f, -1.f));
    // who gets which seat: A drives, B in front, C in the back, X without a place
    auto seats = [&](std::initializer_list<int> roles, bool f, bool l, bool r, std::initializer_list<int> want) {
        unsigned char role[8]; int out[8], n = 0; bool fr[3] = {f, l, r};
        for (int x : roles) role[n++] = (unsigned char)x;
        seatsFor(role, n, fr, 3, out);
        int i = 0; bool ok = true;
        for (int w : want) ok = ok && out[i++] == w;
        return ok;
    };
    CHECK(seats({2, 3}, true, false, true, {0, 2}));              // you behind the driver's seat, the driver busy with the wheel
    CHECK(seats({3, 2}, true, false, true, {2, 0}));              // whoever comes first
    CHECK(seats({0, 2, 3}, true, true, true, {2, 0, 1}));         // without a place: what's left, also when first
    CHECK(seats({2, 3, 1}, true, true, true, {0, 1, 2}));         // you drive (F): the driver rides along
    CHECK(seats({2, 3}, false, true, true, {2, 1}));              // you took the front: they sit in the back
    CHECK(seats({3, 3, 3}, true, true, true, {1, 2, 0}));
    CHECK(seats({0, 1, 2, 3}, true, true, true, {-3, 2, 0, 1}));  // no room: the one without a place stays out
    CHECK(seats({0, 0}, true, true, true, {0, 1}));               // nobody has a place: as before
    CHECK(seats({3}, true, false, false, {0}));                   // a two-seater
    printf(bad ? "%d failed\n" : "all passed\n", bad);
    return bad != 0;
}
