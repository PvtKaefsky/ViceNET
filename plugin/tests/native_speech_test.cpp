// (2.5.10) native_speech_buffer.h on this machine: the ring (several writers, one reader, full -> dropped), the
// seen table (one start per line, one update when the words appear, a reused object is a new line, end once),
// game strings (inline and heap forms decoded separately), the text clean-up and the subtitle source ranges.
// clang++ -std=c++17 -O1 -pthread plugin/tests/native_speech_test.cpp -o native_speech_test
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <thread>
#include <vector>
#include "../src/native_speech_buffer.h"

static int fails;
#define CHECK(c) do { if (!(c)) { std::printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); ++fails; } } while (0)

static nsr::Ring<1024> ring;
static nsr::Ring<64> fresh;  // zero-filled like the plugin's global: never reset
static nsr::SeenTable<8> seen;

int main() {
    // a zero-filled ring works without reset (2.5.10 dropped every line after the first)
    {
        nsr::Record a{}, b{};
        for (int round = 0; round < 3; ++round) {
            for (uint32_t i = 0; i < 64; ++i) { a.instance = i; CHECK(fresh.push(a)); }
            CHECK(!fresh.push(a));
            for (uint32_t i = 0; i < 64; ++i) { CHECK(fresh.pop(&b)); CHECK(b.instance == i); }
            CHECK(!fresh.pop(&b));
        }
    }
    // ring: 4 writers x 200, one reader; every record arrives once, none torn
    ring.reset();
    std::vector<std::thread> w;
    for (int t = 0; t < 4; ++t)
        w.emplace_back([t] {
            for (int i = 0; i < 200; ++i) {
                nsr::Record r{};
                r.instance = uint32_t(t * 1000 + i);
                r.textKey = r.instance * 7u;
                while (!ring.push(r)) std::this_thread::yield();
            }
        });
    int got = 0;
    std::vector<int> seenIds(4000, 0);
    nsr::Record r;
    while (got < 800) {
        if (ring.pop(&r)) { CHECK(r.textKey == r.instance * 7u); if (r.instance < 4000) ++seenIds[r.instance]; ++got; }
        else std::this_thread::yield();
    }
    for (auto& th : w) th.join();
    for (int t = 0; t < 4; ++t) for (int i = 0; i < 200; ++i) CHECK(seenIds[t * 1000 + i] == 1);
    CHECK(!ring.pop(&r));
    // full: counted as dropped, nothing blocks
    ring.reset();
    uint64_t d0 = ring.dropped;
    nsr::Record z{};
    for (int i = 0; i < 1100; ++i) ring.push(z);
    CHECK(ring.dropped - d0 == 76);
    CHECK(ring.pending() == 1024);

    // seen table
    seen.reset();
    uint32_t a = 0, b = 0;
    CHECK(seen.observe(0x1000, 11, 22, false, 100, &a) == 1);   // start, no words yet
    CHECK(seen.observe(0x1000, 11, 22, false, 120, &b) == 0 && b == a);  // every frame after: nothing
    CHECK(seen.observe(0x1000, 11, 22, true, 140, &b) == 2 && b == a);   // the words appear: one update
    CHECK(seen.observe(0x1000, 11, 22, true, 160, &b) == 0);
    CHECK(seen.observe(0x1000, 11, 23, true, 180, &b) == 1 && b != a);   // reused object, new key: a new line
    uint32_t e = 0;
    CHECK(seen.end(0x1000, &e) && e == b);
    CHECK(!seen.end(0x1000, &e));                                         // end once
    CHECK(seen.observe(0x1000, 11, 23, true, 200, &a) == 1);             // same words again after it ended: a new line (greetings repeat)
    int quiet = 0;
    seen.sweep(5000, 1500, [&](uint32_t, uint64_t) { ++quiet; });
    CHECK(quiet == 1);                                                    // still running but gone quiet: reported once
    CHECK(seen.active() == 0);
    for (int i = 0; i < 8; ++i) CHECK(seen.observe(0x2000 + i, 1, 1, false, 10, &a) == 1);
    CHECK(seen.observe(0x3000, 1, 1, false, 10, &a) == -1);              // full: not tracked, no crash

    // game strings
    uint8_t inl[16] = {'H', 'e', 'y', 0};
    inl[15] = 0x80;
    nsr::GameStr g = nsr::decodeGameString(inl);
    CHECK(g.inl && g.len == 3);
    uint8_t full[16];
    std::memcpy(full, "Fifteen chars!!", 15);
    full[15] = 0x80;                                                      // inline, exactly 15 bytes, no NUL
    g = nsr::decodeGameString(full);
    CHECK(g.inl && g.len == 15);
    static const char heap[] = "What are you looking at?";
    uint8_t h[16] = {0};
    uint64_t p = uint64_t(&heap[0]);
    uint16_t len = 24;
    std::memcpy(h, &p, 8); std::memcpy(h + 8, &len, 2);
    g = nsr::decodeGameString(h);
    CHECK(!g.inl && g.ptr == p && g.len == 24);
    uint8_t bad[16] = {0};
    uint64_t lowp = 0x1234;
    std::memcpy(bad, &lowp, 8); bad[8] = 5;
    g = nsr::decodeGameString(bad);
    CHECK(!g.inl && g.ptr == 0);                                          // not a user-mode address: nothing

    char out[64] = "";
    nsr::appendPiece(out, sizeof out, "Hey", 3);
    nsr::appendPiece(out, sizeof out, "you.", 4);
    CHECK(std::strcmp(out, "Hey you.") == 0);
    char small[8] = "";
    nsr::appendPiece(small, sizeof small, "abcdefghijk", 11);
    CHECK(std::strlen(small) == 7);                                       // bounded

    char t1[] = "~z~You need to ~b~back~s~  up.";
    nsr::cleanText(t1);
    CHECK(std::strcmp(t1, "You need to back up.") == 0);
    char t2[] = "Fuck off, man!";                                         // nothing but formatting goes
    nsr::cleanText(t2);
    CHECK(std::strcmp(t2, "Fuck off, man!") == 0);

    // subtitle sources
    CHECK(nsr::classifyCaller(0x02A91000, true, true) == nsr::CatAmbient);
    CHECK(nsr::classifyCaller(0x04C9EDB0 + 0x40, true, true) == nsr::CatCutscene);
    CHECK(nsr::classifyCaller(0x03A17500, true, false) == nsr::CatMedia);
    CHECK(nsr::classifyCaller(0x03A17500, true, true) == nsr::CatScripted);
    CHECK(nsr::classifyCaller(0, false, true) == nsr::CatViceNet);
    CHECK(nsr::classifyCaller(0x00100000, true, true) == nsr::CatUnknown);
    CHECK(nsr::validRawId(0x00060123) && !nsr::validRawId(0x1FFFF) && !nsr::validRawId(0));

    if (fails) { std::printf("%d failed\n", fails); return 1; }
    std::printf("ok\n");
    return 0;
}
