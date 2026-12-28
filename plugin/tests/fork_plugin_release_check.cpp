#include "fork_plugin_host.h"

constexpr uint64_t COLLISION_FLAG = 0x12B7F8D164611CE5ull;
const Entity me = ent(1);
bool g_here[64];

uint64_t sim(uint64_t id, const uint64_t* a, uint64_t* r) {
    switch (id) {
    case 0x6471F11FF69D8A77ull: r[1] = me.b; return me.a;
    case 0xD1F0E9882BD42914ull: return (a[0] >> 32) == 0x5A5A0000u && g_here[a[0] & 63];
    case N_COLL_LOADED: return 1;
    }
    return 0;
}
int flags(const Entity& e, uint64_t on) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == COLLISION_FLAG && isEnt(g_calls[i].args, e) && g_calls[i].args[2] == on;
    return n;
}
void collision() {
    g_callN = 0;
    for (int i = 20; i < 29; ++i) { settleSpawned(ent(i), i & 1); frames(500); }
    g_here[24] = false;
    CHECK("PLUG-17", flags(ent(20), 0) == 0);
    frames(3750);
    int off = 0;
    for (int i = 20; i < 29; ++i) off += flags(ent(i), 0);
    CHECK("PLUG-17", flags(ent(20), 0) == 1 && off == 1);
    frames(12000);
    bool once = true;
    for (int i = 20; i < 29; ++i) once = once && flags(ent(i), 1) == 1 && flags(ent(i), 0) == (i == 24 ? 0 : 1);
    CHECK("PLUG-17", once);
    g_here[24] = true;
    g_callN = 0;
    settleSpawned(ent(30), true);
    frames(5000);
    settleSpawned(ent(30), true);
    frames(5000);
    CHECK("PLUG-17", flags(ent(30), 0) == 0);
    frames(5000);
    CHECK("PLUG-17", flags(ent(30), 0) == 1);
}

extern "C" int main() {
    for (auto& h : g_here) h = true;
    hostStart(sim);
    collision();
    return g_failures != 0;
}
