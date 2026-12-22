#include "fork_plugin_host.h"

constexpr uint64_t REMOVE_DICT = 0xAC5CC2B9B89CEBAFull, MODEL_GONE = 0xF004, COLLISION_FLAG = 0x12B7F8D164611CE5ull;
const Entity me = ent(1);
bool g_here[64];
int g_modelLoaded, g_createSays, g_dictLoaded = 1;

uint64_t sim(uint64_t id, const uint64_t* a, uint64_t* r) {
    switch (id) {
    case 0x6471F11FF69D8A77ull: r[1] = me.b; return me.a;
    case 0xD1F0E9882BD42914ull: return (a[0] >> 32) == 0x5A5A0000u && g_here[a[0] & 63];
    case N_DICT_LOADED: return uint64_t(g_dictLoaded);
    case N_COLL_LOADED: return 1;
    case 0xF003: return uint64_t(g_modelLoaded);
    case 0xF001: return uint64_t(int64_t(g_createSays));
    }
    return 0;
}
int released(uint64_t id, uint64_t value) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == id && uint32_t(g_calls[i].args[0]) == uint32_t(value);
    return n;
}
int played(uint32_t dict) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == N_PLAY_FACIAL && uint32_t(g_calls[i].args[3]) == dict;
    return n;
}
void face(const Entity& p, uint32_t dict) {
    Out& o = g_out; o.reset(); o.raw("FACE\t"); o.hex(p.a, 16); o.hex(p.b, 16); o.raw("\t7\t"); o.u64(dict); o.raw("\t0"); o.ch(0);
    char buf[200]; scpy(buf, o.buf, sizeof buf); line(buf);
}

void faces() {
    g_callN = 0;
    face(ent(10), 100); face(ent(11), 100);
    frames(10000);
    CHECK("PLUG-15", released(REMOVE_DICT, 100) == 0);
    face(ent(10), 200);
    frames(4000);
    CHECK("PLUG-15", released(REMOVE_DICT, 100) == 0);
    g_here[11] = false;
    frames(4000);
    CHECK("PLUG-15", released(REMOVE_DICT, 100) == 1);
    CHECK("PLUG-15", released(REMOVE_DICT, 200) == 0);
    g_here[10] = false;
    frames(4000);
    CHECK("PLUG-15", released(REMOVE_DICT, 100) == 1 && released(REMOVE_DICT, 200) == 1);
    g_here[10] = g_here[11] = true;
}
void lateFace() {
    g_callN = 0;
    g_dictLoaded = 0;
    face(ent(14), 600);
    g_dictLoaded = 1;
    face(ent(14), 700);
    frames(1000);
    CHECK("PLUG-15", played(600) == 0 && played(700) == 1);
}
void pairs() {
    g_callN = 0;
    face(ent(12), 300);
    g_pair = PairJob{};
    g_pair.a = ent(10); g_pair.b = ent(11); g_pair.da = 300; g_pair.db = 400; g_pair.face = 1; g_pair.active = true; g_pair.until = g_clock + 1000;
    frames(500);
    CHECK("PLUG-15", released(N_REQ_DICT, 300) > 0 && released(N_REQ_DICT, 400) > 0);
    CHECK("PLUG-15", released(REMOVE_DICT, 400) == 0);
    frames(8000);
    CHECK("PLUG-15", !g_pair.active);
    CHECK("PLUG-15", released(REMOVE_DICT, 300) == 0 && released(REMOVE_DICT, 400) == 1);
    CHECK("PLUG-15", released(REMOVE_DICT, joaat(kKissDict[0])) == 1 && released(REMOVE_DICT, joaat(kKissDict[1])) == 1);
    g_here[12] = false;
    frames(4000);
    CHECK("PLUG-15", released(REMOVE_DICT, 300) == 1);
    g_here[12] = true;
}

VhsJob& carJob(int i, uint64_t key) {
    VhsJob& j = g_vhsJobs[i];
    j = VhsJob{}; j.veh = true; j.active = true; j.key = key;
    viseSpawnBegin(j);
    return j;
}
void models() {
    g_modelLoaded = 1;
    const struct { int says; uint64_t ms; } cases[] = {{-1, 1000}, {0, 12000}, {1, 20000}};
    for (auto& c : cases) {
        g_callN = 0; g_createSays = c.says;
        VhsJob& j = carJob(0, 0x77);
        frames(c.ms);
        CHECK("PLUG-16", !j.active && released(MODEL_GONE, 0x77) == 1);
    }
    g_callN = 0; g_createSays = 0;
    VhsJob& first = carJob(0, 0x88);
    frames(5000);
    VhsJob& second = carJob(1, 0x88);
    carJob(2, 0x99);
    frames(6000);
    CHECK("PLUG-16", !first.active && second.active && released(MODEL_GONE, 0x88) == 0);
    frames(8000);
    CHECK("PLUG-16", !second.active && released(MODEL_GONE, 0x88) == 1 && released(MODEL_GONE, 0x99) == 1);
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

void removed() {
    g_callN = 0;
    face(ent(13), 500);
    purgeEnt(ent(13));
    frames(1000);
    CHECK("PLUG-15", released(REMOVE_DICT, 500) == 1);
}

extern "C" int main() {
    for (auto& h : g_here) h = true;
    hostStart(sim);
    faces();
    lateFace();
    pairs();
    models();
    collision();
    removed();
    return g_failures != 0;
}
