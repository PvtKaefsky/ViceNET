#include <cstdint>
#include <cstdio>
#include "../src/bodykeep.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
int main() {
    CHECK(!bodyLetGo(1000, 2000, 5.f, 3.f, 0.f));          // just died, right here: kept
    CHECK(!bodyLetGo(1000, 1000 + 599999, 100.f, 100.f, 0.f)); // 141 m, under 10 min: kept
    CHECK(bodyLetGo(1000, 1000 + 600000, 0.f, 0.f, 0.f));   // 10 min: let go
    CHECK(bodyLetGo(1000, 2000, 120.f, 100.f, 0.f));        // 156 m away: let go
    printf(bad ? "FAILED\n" : "ok\n"); return bad;
}
