#include "fork_plugin_host.h"

constexpr uint64_t N_PLAYER = 0x6471F11FF69D8A77ull, N_EXISTS = 0xD1F0E9882BD42914ull, N_IN_VEHICLE = 0xE2DA35F466854298ull,
                   N_ARMED = 0xF5C1568E3496F097ull, N_DEAD = 0x7736AFC7CCE82124ull;
const Entity me = ent(1), kyle = ent(10), other = ent(11), foe = ent(20);
constexpr uint32_t GUN = 0x5EA6E528u;
bool g_myGun, g_fight, g_inCar, g_dead;

uint64_t sim(uint64_t id, const uint64_t* a, uint64_t* r) {
    switch (id) {
    case N_PLAYER: r[1] = me.b; return me.a;
    case N_EXISTS: return a[0] != 0;
    case N_ARMED: return isEnt(a, me) && g_myGun;
    case N_IN_COMBAT_WITH: return isEnt(a, kyle) && g_fight;
    case N_IN_VEHICLE: return isEnt(a, kyle) && g_inCar;
    case N_DEAD: return isEnt(a, kyle) && g_dead;
    case N_BEST_WEAPON: return GUN;
    case N_HAS_WEAPON: return isEnt(a, kyle) && uint32_t(a[2]) == GUN;
    }
    return 0;
}
int given(const Entity& p, uint32_t weapon) {
    int n = 0;
    for (int i = 0; i < g_callN; ++i) n += g_calls[i].id == N_SET_CUR_WEAPON && isEnt(g_calls[i].args, p) && uint32_t(g_calls[i].args[2]) == weapon;
    return n;
}
int holstered(const Entity& p = kyle) { return given(p, W_UNARMED); }
void ticks(int n = 5) { for (int i = 0; i < n; ++i) { g_clock += 300; drawWithMeTick(); } }
void start(bool myGun) {
    for (auto& c : g_comp) c = Companion{};
    for (auto& a : g_aims) a = AimState{};
    g_fight = g_inCar = g_dead = false; g_myGun = false; g_meDrawn = false;
    g_comp[0].ped = kyle;
    g_myGun = myGun; ticks(); g_callN = 0;
}
bool forbidden() {
    for (int i = 0; i < g_callN; ++i) for (uint64_t b : kNeverCall) if (g_calls[i].id == b) return true;
    return false;
}

void afterFight() {
    start(false);
    g_myGun = true; ticks();
    CHECK("GUN-1", given(kyle, GUN) == 1);
    g_fight = true; ticks();
    g_myGun = false; ticks();
    CHECK("GUN-1", holstered() == 0);
    g_fight = false; ticks();
    CHECK("GUN-1", holstered() == 1);
    CHECK("GUN-1", !forbidden());
}
void foughtAlone() {
    start(false);
    CHECK("GUN-2", holstered() == 0);
    g_fight = true; ticks();
    CHECK("GUN-2", holstered() == 0);
    g_fight = false; ticks();
    CHECK("GUN-2", holstered() == 1);
}
void drawnAgain() {
    start(true);
    g_fight = true; ticks();
    g_myGun = false; ticks();
    g_myGun = true; ticks();
    g_fight = false; ticks();
    CHECK("GUN-3", holstered() == 0);
    g_myGun = false; ticks();
    CHECK("GUN-3", holstered() == 1);
}
void told() {
    for (int myGun = 0; myGun < 2; ++myGun) {
        start(myGun);
        g_aims[0].aimer = kyle; g_aims[0].target = foe;
        runAction("calm_down", kyle, me, "20");
        CHECK("GUN-4", holstered() == 1);
        CHECK("GUN-4", !aimingNow(kyle));
        CHECK("GUN-4", !forbidden());
        g_myGun = false; ticks(); g_callN = 0;
        g_myGun = true; ticks();
        CHECK("GUN-4", given(kyle, GUN) == 1);
    }
}
void somebodyElse() {
    start(false);
    runAction("calm_down", other, me, "20");
    CHECK("GUN-5", calls(N_BLOCK_EVENTS) == 1);
    CHECK("GUN-5", holstered(other) == 0);
}
void notNow() {
    start(false);
    g_inCar = true;
    runAction("calm_down", kyle, me, "20");
    ticks();
    CHECK("GUN-6", holstered() == 0);
    g_inCar = false; ticks();
    CHECK("GUN-6", holstered() == 1);

    start(false);
    g_fight = true; ticks();
    g_aims[0].aimer = kyle; g_aims[0].target = foe;
    g_fight = false; ticks();
    CHECK("GUN-6", holstered() == 0);
    g_aims[0] = AimState{}; ticks();
    CHECK("GUN-6", holstered() == 1);

    start(false);
    g_fight = true; ticks();
    g_fight = false; g_dead = true; ticks();
    runAction("calm_down", kyle, me, "20");
    CHECK("GUN-6", holstered() == 0);

    start(false);
    g_fight = true; ticks();
    releaseComp(kyle);
    g_fight = false; ticks();
    CHECK("GUN-6", holstered() == 0);
    CHECK("GUN-6", !g_comp[0].holsterDue);
}
void putAway() {
    start(true);
    g_myGun = false; ticks();
    CHECK("GUN-8", holstered() == 1);

    start(true);
    g_inCar = true; g_myGun = false; ticks();
    CHECK("GUN-8", holstered() == 0);
    g_inCar = false; ticks();
    CHECK("GUN-8", holstered() == 1);

    start(true);
    g_comp[0] = Companion{};
    g_myGun = false; ticks();
    g_comp[0].ped = kyle; ticks();
    CHECK("GUN-8", holstered() == 0);
}

extern "C" int main() {
    hostStart(sim);
    afterFight();
    foughtAlone();
    drawnAgain();
    told();
    somebodyElse();
    notNow();
    putAway();
    return g_failures != 0;
}
