#include "fork_plugin_host.h"

constexpr uint64_t N_PLAYER = 0x6471F11FF69D8A77ull, N_EXISTS = 0xD1F0E9882BD42914ull, N_IS_PED = 0xD225B15A307E896Eull,
                   N_IN_VEHICLE = 0xE2DA35F466854298ull, N_USING = 0xE5D157829F6B52FEull, N_COMBAT_ATTR = 0xF86A1FE660886B8Cull,
                   N_CLEAR_TASKS = 0xE9500D321E10C3EDull, N_WANTED = 0xF6740262543ACD06ull, N_DELETE = 0x18DF83E9A16B15F6ull,
                   N_COORDS = 0x6C660BB25792A0F9ull, N_COMBAT = 0x9959D871B7A60E03ull;
const Entity me = ent(1), car = ent(2), cop = ent(3), gone = ent(66);
bool g_isGone, g_farAway;
uint64_t g_near[9];
Entity g_carDriver = me;
uint32_t groupOf(uint64_t a) {
    if (a == me.a || a == ent(10).a) return 0x11111111u;
    if (a == cop.a) return 0xA49E591Cu;
    if (a == ent(12).a) return 0x33333333u;
    return 0x22222222u;
}
uint64_t giveEnt(uint64_t* returns, const Entity& e) { returns[1] = e.b; return e.a; }
uint64_t sim(uint64_t id, const uint64_t* a, uint64_t* r) {
    switch (id) {
    case N_PLAYER: return giveEnt(r, me);
    case N_EXISTS: return a[0] != 0 && !(g_isGone && isEnt(a, gone));
    case N_IS_PED: case N_SEAT_FREE: case N_COLL_LOADED: return 1;
    case N_IN_VEHICLE: return isEnt(a, me);
    case N_USING: return giveEnt(r, car);
    case N_SEAT_PED: return int32_t(a[2]) == -1 ? giveEnt(r, g_carDriver) : 0;
    case N_MAX_PASS: return 3;
    case N_GROUP_HASH: return groupOf(a[0]);
    case N_NEARBY_PEDS: *reinterpret_cast<uint64_t*>(a[2]) = g_near[2] ? reinterpret_cast<uint64_t>(g_near) : 0; return 0;
    case N_WANTED: return 2;
    case N_REL_BETWEEN: return 3;
    case N_COORDS: { float x = g_farAway && !isEnt(a, me) && !isEnt(a, car) ? 500.f : 0.f; uint32_t b; memcpy(&b, &x, 4); r[1] = 0; return b; }
    }
    return 0;
}
int callsFor(uint64_t id, const Entity& e, int arg = -1, uint64_t want = 0) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == id && isEnt(g_calls[i].args, e) && (arg < 0 || uint32_t(g_calls[i].args[arg]) == want);
    return n;
}

void calmDown() {
    g_comp[0] = Companion{}; g_comp[0].ped = ent(10); g_comp[0].foe = gone;
    uint64_t from = g_clock;
    runAction("calm_down", ent(10), me, "20");
    CHECK("PLUG-3", !g_comp[0].foe.valid());
    CHECK("PLUG-3", g_comp[0].breakUntil == from + 20000);
    g_callN = 0;
    runAction("calm_down", ent(11), me, "20");
    CHECK("PLUG-3", callsFor(N_CLEAR_TASKS, ent(11)) == 1);
    CHECK("PLUG-3", callsFor(N_BLOCK_EVENTS, ent(11), 2, 1) == 1);
    g_comp[0] = Companion{};
}

extern "C" char __data_start, _end;
int holders(const Entity& e, bool print) {
    int n = 0;
    for (char* p = &__data_start; p + 16 <= &_end; p += 8) {
        if (p >= reinterpret_cast<char*>(g_calls) && p < reinterpret_cast<char*>(g_calls + 20000)) continue;
        if (p >= reinterpret_cast<char*>(g_gone) && p < reinterpret_cast<char*>(g_gone + 64)) continue;
        if (p == reinterpret_cast<char*>(const_cast<Entity*>(&gone))) continue;
        if (__builtin_memcmp(p, &e, 16)) continue;
        ++n;
        if (print) printf("PLUG-4 held at _end - 0x%zx\n", size_t(&_end - p));
    }
    return n;
}
void removedPerson() {
    Entity* single[] = {&g_facePend.p, &g_reshow, &g_sampling, &g_pendRm.ped, &g_pendDrop.ped, &g_lookEnt, &g_covFor, &g_guardDriver,
                        &g_boardDriver, &g_paxDriver, &g_pendingFollow.ped, &g_promptOn, &g_prompt2On, &g_pair.a, &g_vsPed[1], &g_ours[3],
                        &g_muteIds[2], &g_speaking[1], &g_calmed[1], &g_compBlipOn[1], &g_compNameFor[1], &g_visEnt[1], &g_engaged[1], &g_peds[1],
                        &g_staff[1].ped, &g_warped[1].p, &g_emoteHold[1].ped, &g_eoc[1].e, &g_eoc[0].comp, &g_track[1].ped, &g_chase[1].ped, &g_inside[1].ped,
                        &g_loco[1].p, &g_loco[0].t, &g_pkg[1].ped, &g_pkg[0].target, &g_settle[1].e, &g_aims[0].aimer, &g_aims[1].target, &g_pendHolster[1].ped,
                        &g_lists[0].anchor[2], &g_lists[1].anchor[3], &g_comp[2].foe, &g_givenGun[4].ped, &g_lstart[5].ped, &g_cov[6].e,
                        &g_vhsJobs[1].before[2], &g_giveJobs[1].p, &g_giveJobs[2].p, &g_cloth[1].p, &g_jaw[1].p,
                        &gunparts::g_take.p, &gunparts::g_jobs[1].p, &backgun::g_people[1].ped};
    for (Entity* e : single) *e = gone;
    g_comp[2].ped = ent(12);
    g_prompt = 41; g_prompt2 = 42;
    g_pair.b = me; g_pair.active = g_pair.started = g_pair.sure = true; g_pair.stopAt = g_clock + 60000;
    g_giveJobs[1].active = g_giveJobs[2].active = g_giveJobs[2].pinned = true; g_cloth[1].active = true; g_cloth[1].stage = 1; scpy(g_cloth[1].req, "c7", 24);
    gunparts::g_take.phase = 1; gunparts::g_take.me = me; gunparts::g_take.until = g_clock + 3000; gunparts::g_jobs[1].active = true;
    g_giveJobs[3] = GiveJob{}; g_giveJobs[3].p = me; g_giveJobs[3].store = 1; g_giveJobs[3].active = g_giveJobs[3].pinned = true;
    g_jaw[1].on = true; g_paxVeh = car;
    g_facePend.until = g_pendRm.at = g_pendDrop.at = g_reshowUntil = g_guardUntil = g_boardUntil = g_pendingFollow.until = g_clock + 4000;
    g_sentN = 0;
    runAction("despawn", gone, me, "");
    __builtin_memset(&g_nc, 0, sizeof g_nc);
    CHECK("PLUG-4", callsFor(N_DELETE, gone) == 1);
    CHECK("PLUG-4", holders(gone, true) == 0);
    CHECK("PLUG-4", sentHas("\"givewpn\""));
    CHECK("PLUG-4", !g_paxVeh.valid());
    g_isGone = true; g_callN = 0;
    frames(5000);
    CHECK("PLUG-4", ready && g_callN < 20000);
    int touched = 0;
    for (int i = 0; i < g_callN; ++i) for (uint32_t k = 0; k + 1 < g_calls[i].n; ++k) touched += isEnt(g_calls[i].args + k, gone);
    CHECK("PLUG-4", touched == 0);
    CHECK("PLUG-4", !g_pair.active);
    CHECK("PLUG-4", !g_giveJobs[1].active && g_giveJobs[2].active && g_giveJobs[2].frames > 0);
    CHECK("PLUG-4", sentHas("\"req\":\"c7\",") && !g_cloth[1].active);
    CHECK("PLUG-4", g_giveJobs[3].active && g_giveJobs[3].frames > 0 && !gunparts::g_jobs[1].active);
    CHECK("PLUG-4", !gunparts::g_take.phase && sentHas("\"direct\":true"));
    g_giveJobs[3] = GiveJob{};
    g_giveJobs[2].frames = 300; g_sentN = 0;
    giveStep();
    CHECK("PLUG-4", !g_giveJobs[2].active && !sentHas("\"givewpn\""));
    g_isGone = false; g_comp[2] = Companion{};
}

void stillListed() {
    g_near[2] = 2; g_near[5] = gone.a; g_near[6] = gone.b; g_near[7] = ent(20).a; g_near[8] = ent(20).b;
    Entity got[4];
    CHECK("PLUG-4", pedsOfModelAt(modelKey(ent(20)), v3(0, 0, 0), 4.f, got, 4) == 1 && got[0] == ent(20));
    g_near[2] = 0;
}

void outfitGone() {
    g_cloth[0] = ClothJob{};
    ClothJob& j = g_cloth[0];
    j.active = true; j.p = gone; j.stage = 1; j.coll = 9; scpy(j.req, "c8", 24);
    g_isGone = true; g_callN = 0; g_sentN = 0;
    clothStep();
    CHECK("PLUG-8", sentHas("\"req\":\"c8\",") && sentHas("\"ok\":false") && !j.active);
    CHECK("PLUG-8", calls(N_OC_REL) == 0);
    g_isGone = false;
}

int seatOf(const Entity& e) {
    for (int i = 0; i < g_callN; ++i) if (g_calls[i].id == N_INTO_VEH && isEnt(g_calls[i].args, e)) return int(int32_t(g_calls[i].args[4]));
    return -9;
}
void boarding() {
    for (auto& c : g_comp) c = Companion{};
    g_comp[1].ped = ent(11); g_comp[2].ped = ent(12);
    g_callN = 0;
    boardTick();
    CHECK("PLUG-9", seatOf(ent(11)) == 0 && seatOf(ent(12)) == 1);
    for (auto& c : g_comp) c = Companion{};
    g_comp[1].ped = ent(11); g_comp[2].ped = ent(12);
    g_callN = 0; g_farAway = true; g_clock += 60000;
    maintainComps();
    CHECK("PLUG-9", seatOf(ent(11)) == 0 && seatOf(ent(12)) == 1);
    g_farAway = false;
    for (auto& c : g_comp) c = Companion{};
}

int hostile(uint32_t group) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == N_REL_GROUPS && g_calls[i].args[0] == 5 && (uint32_t(g_calls[i].args[1]) == group || uint32_t(g_calls[i].args[2]) == group);
    return n;
}
void wantedGroups() {
    g_copsTargetComps = true; g_peds[0] = cop; g_pedCount = 1; g_partnerRel = 0x33333333u;
    g_comp[0].ped = ent(10); g_comp[1].ped = ent(11); g_comp[2].ped = ent(12);
    g_callN = 0;
    wantedRelTick(me);
    CHECK("PLUG-10", hostile(0x22222222u) == 0);
    CHECK("PLUG-10", hostile(0x11111111u) == 2);
    CHECK("PLUG-10", hostile(0x33333333u) == 2);
    for (auto& c : g_comp) c = Companion{};
}

void released() {
    for (int guard = 0; guard < 2; ++guard) {
        g_comp[0] = Companion{}; g_comp[0].ped = ent(11); g_comp[0].guard = guard;
        g_callN = 0;
        releaseComp(ent(11));
        int fight = 0, flee = 0;
        for (int i = 0; i < g_callN; ++i) if (g_calls[i].id == N_COMBAT_ATTR && !g_calls[i].args[3]) { fight += g_calls[i].args[2] == CF_ALWAYS_FIGHT; flee += g_calls[i].args[2] == CF_NO_FLEE_FROM_COMBAT; }
        CHECK("PLUG-11", fight == 1 && flee == 1);
        CHECK("PLUG-11", callsFor(N_BLOCK_EVENTS, ent(11), 2, 0) == 1);
    }
}

extern "C" int main() {
    hostStart(sim);
    calmDown();
    removedPerson();
    stillListed();
    outfitGone();
    boarding();
    wantedGroups();
    released();
    return g_failures != 0;
}
