#include "fork_plugin_host.h"

const Entity me = ent(1), friendA = ent(10), friendB = ent(11), visitor = ent(12), car = ent(2);
bool g_inCar, g_beside;
char g_named[1000][160];
uint8_t g_blipObj[1000][400];

uint64_t sim(uint64_t id, const uint64_t* a, uint64_t* r) {
    static int nextBlip = 100;
    if (g_beside) switch (id) {
    case 0xD1F0E9882BD42914ull: case 0xA03313B33C26950Bull: return 1;
    case 0x6C660BB25792A0F9ull: { float at[2] = {isEnt(a, me) ? 1.5f : 0.f, 0.f}; uint64_t cell; memcpy(&cell, at, 8); r[1] = 0; return cell; }
    case N_SEAT_PED: return 0;
    }
    switch (id) {
    case 0x6471F11FF69D8A77ull: r[1] = me.b; return me.a;
    case 0xD1F0E9882BD42914ull: return a[0] != 0;
    case 0xE2DA35F466854298ull: return g_inCar && isEnt(a, friendB);
    case 0xE5D157829F6B52FEull: r[1] = car.b; return car.a;
    case N_SEAT_PED: if (int32_t(a[2]) != -1) return 0; r[1] = friendB.b; return friendB.a;
    case N_MAX_PASS: return 3;
    case N_BLIP_ADD_COORDS: return uint64_t(nextBlip++);
    }
    return 0;
}
uint64_t blipFromId(uint64_t, uint32_t id) { *reinterpret_cast<uint32_t*>(g_blipObj[id] + 320) = id; return uint64_t(g_blipObj[id]); }
void* blipText(void* name, const char* text, uint8_t) { *static_cast<const char**>(name) = text; return name; }
void blipSetName(uint64_t blip, void* name) { scpy(g_named[*reinterpret_cast<uint32_t*>(blip + 320)], *static_cast<const char**>(name), 160); }
void blipNameFree(void*) {}
void jump(uint32_t at, void* to) {
    uint8_t* p = g_mmBase + at;
    p[0] = 0x48; p[1] = 0xB8; memcpy(p + 2, &to, 8); p[10] = 0xFF; p[11] = 0xE0;
}
void fakeGame() {
    g_mmBase = static_cast<uint8_t*>(mmap(nullptr, 0x0A000000, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0));
    if (g_mmBase == MAP_FAILED) { printf("no memory for the fake game image\n"); __builtin_trap(); }
    jump(0x00C1A850u, reinterpret_cast<void*>(blipFromId));
    jump(0x0375E010u, reinterpret_cast<void*>(blipText));
    jump(0x00C1B770u, reinterpret_cast<void*>(blipSetName));
    jump(0x00C1B950u, reinterpret_cast<void*>(blipNameFree));
    *reinterpret_cast<uint64_t*>(g_mmBase + MM_BLIP_MGR) = uint64_t(g_blipObj);
    g_mmChecked = g_mmBlipName = true;
}
void say(const char* cmd, const Entity& e, const char* name) {
    Out& o = g_out; o.reset(); o.raw(cmd); o.hex(e.a, 16); o.hex(e.b, 16); o.ch('\t'); o.raw(name); o.ch(0);
    char buf[600]; scpy(buf, o.buf, sizeof buf); line(buf);
}
const char* label(int blip) { compBlips(); visBlipTick(); return g_named[blip]; }
bool validUtf8(const char* s) {
    while (*s) {
        uint8_t c = uint8_t(*s++);
        int more = c < 0x80 ? 0 : (c & 0xE0) == 0xC0 ? 1 : (c & 0xF0) == 0xE0 ? 2 : (c & 0xF8) == 0xF0 ? 3 : -1;
        if (more < 0) return false;
        while (more--) if ((uint8_t(*s++) & 0xC0) != 0x80) return false;
    }
    return true;
}
bool cutLabel(const char* got, const char* name, const char* words) {
    size_t n = slen(got), w = slen(words), k = 0;
    while (got[k] && got[k] == name[k]) ++k;
    return validUtf8(got) && n > w && seq(got + n - w, words) && k == n - w && k > 20;
}

void iconWords() {
    g_comp[0].ped = friendA; g_comp[1].ped = friendB; g_comp[1].waiting = true;
    say("COMPNAME\t", friendA, "Ann");
    say("COMPNAME\t", friendB, "Bea");
    say("VBLIP\t0\t", visitor, "Cid");
    label(0);
    int a = g_compBlip[0], b = g_compBlip[1], c = g_visBlip[0];
    CHECK("PLUG-13", seq(label(a), "Ann (with you)") && seq(label(b), "Bea (waiting)") && seq(label(c), "Cid (on the way)"));
    line("PAUSELABEL\tНастройки ViceNet");
    CHECK("PLUG-13", seq(label(a), "Ann (с вами)") && seq(label(b), "Bea (ждёт)") && seq(label(c), "Cid (в пути)"));
    line("PAUSELABEL\tViceNet Settings");
    CHECK("PLUG-13", seq(label(a), "Ann (with you)") && seq(label(b), "Bea (waiting)") && seq(label(c), "Cid (on the way)"));
}
bool startNotice(int launches, const char* want) {
    g_clock += 60000; g_logN = 0; g_launches = launches; g_launchedAt = g_clock;
    HANDLE pipe = g_pipe;
    g_pipe = INVALID_HANDLE_VALUE; g_discSince = 0;
    keyPush(KeyEv{g_menuKey, 1, 0, 0});
    frameTick();
    g_pipe = pipe;
    return logHas(want);
}
bool fullCarNotice(const char* want) {
    g_clock += 60000; g_logN = 0; g_inCar = true; g_hopUntil = 0; g_hopKeyWas = false;
    g_keyDown[0x45] = true;
    hopInNotJack();
    g_keyDown[0x45] = false; g_inCar = false;
    return logHas(want);
}
void notices() {
    g_nextConnect = ~0ull;
    CHECK("PLUG-13", fullCarNotice("No free seat in there\n"));
    CHECK("PLUG-13", startNotice(5, "ViceNet is still connecting... try again in a moment\n"));
    CHECK("PLUG-13", startNotice(0, "ViceNet is starting...\n"));
    line("PAUSELABEL\tНастройки ViceNet");
    CHECK("PLUG-13", startNotice(5, "ViceNet ещё подключается... попробуйте чуть позже\n"));
    CHECK("PLUG-13", startNotice(0, "ViceNet запускается...\n"));
    CHECK("PLUG-13", fullCarNotice("Там нет свободных мест\n"));
    g_callN = 0; g_sentN = 0;
    showNotification("only the log");
    CHECK("PLUG-13", logHas("only the log") && g_callN == 0 && g_sentN == 0);
}
bool passengerNotice(bool full, const char* want) {
    g_clock += 60000; g_logN = 0; g_beside = true;
    g_comp[0].ped = friendA; g_comp[0].waiting = !full; g_comp[1].ped = Entity{};
    g_wheelPed = full ? friendA : Entity{}; g_wheelVeh = car;
    if (full) passengerIn(me, car); else passengerNot(me);
    g_beside = false; g_wheelPed = g_wheelVeh = Entity{};
    return logHas(want);
}
void passengerNotices() {
    line("PAUSELABEL\tНастройки ViceNet");
    CHECK("PLUG-33", passengerNotice(true, "Там нет свободных мест\n"));
    CHECK("PLUG-33", passengerNotice(false, "Никто из спутников сейчас не может сесть за руль\n"));
    line("PAUSELABEL\tViceNet Settings");
    CHECK("PLUG-33", passengerNotice(true, "No free seat in there\n"));
    CHECK("PLUG-33", passengerNotice(false, "Nobody with you is free to drive\n"));
}
void longNames() {
    const char* name = "аАлександра-Екатерина Константинопольская-Преображенская Младшая Вторая и её попугай Иннокентий Первый";
    for (int shift = 0; shift < 2; ++shift) {
        const char* n = shift ? name + 2 : name;
        char odd[400]; scpy(odd, shift ? "J" : "", sizeof odd); scpy(odd + slen(odd), n, sizeof odd - 1);
        say("COMPNAME\t", friendA, odd); say("VBLIP\t0\t", visitor, odd);
        CHECK("PLUG-14", cutLabel(label(g_compBlip[0]), odd, " (с вами)"));
        CHECK("PLUG-14", cutLabel(label(g_visBlip[0]), odd, " (в пути)"));
        Out& o = g_out; o.reset(); o.raw("BLIP\t2\t1,2,3\t"); o.raw(odd); o.ch(0);
        char buf[600]; scpy(buf, o.buf, sizeof buf); line(buf);
        CHECK("PLUG-14", cutLabel(g_named[g_blips[2]], odd, ""));
    }
    const char* exact = "Анна Каренина";
    say("COMPNAME\t", friendA, exact);
    CHECK("PLUG-14", seq(label(g_compBlip[0]), "Анна Каренина (с вами)"));
}

extern "C" int main() {
    hostStart(sim);
    fakeGame();
    iconWords();
    notices();
    longNames();
    passengerNotices();
    return g_failures != 0;
}
