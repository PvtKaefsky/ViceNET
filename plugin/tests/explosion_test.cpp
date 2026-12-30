#include <cstdio>
#include <initializer_list>
#include "../src/explosion.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    CHECK(!blastTag(10)); CHECK(!blastTag(63));  // the hydrant
    for (int t : {8, 9, 13, 14, 16, 20, 37, 46, 47, 48, 52}) CHECK(!blastTag(t));
    // grenade, sticky bomb, molotov, car, plane, petrol pump, boat, gas canister, dynamite, motorbike, rocket, tanker, truck,
    // flashbang, helicopter, breaching charge, electric car
    for (int t : {0, 1, 2, 5, 6, 7, 11, 15, 25, 35, 38, 39, 45, 53, 56, 58, 61}) CHECK(blastTag(t));
    for (int t : {49, 50, 51, 59, 60, 62, 64, 65, 66, 67}) CHECK(blastTag(t));  // no name known: counts, as before
    CHECK(!blastTag(-1)); CHECK(!blastTag(68));
    printf(bad ? "FAILED\n" : "ok\n"); return bad;
}
