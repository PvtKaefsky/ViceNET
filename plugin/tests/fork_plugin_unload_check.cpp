#include "fork_plugin_host.h"

constexpr size_t kImage = 0x0AC00000, kPart = 0x4B * 0x150, kTable = 0x8000;
constexpr uint64_t kSomeoneElse = 0x123456789ull;
alignas(8) uint8_t g_rules[0x48], g_sets[2 * 72 + 0x18];
uint8_t* g_table;
uint64_t g_atUnregister;
int g_unregistered;

uint64_t sim(uint64_t id, const uint64_t*, uint64_t* returns) {
    if (id == 0x6471F11FF69D8A77ull) { returns[1] = ent(1).b; return ent(1).a; }
    return id == 0xD1F0E9882BD42914ull;
}
template <class T> void put(uint8_t* at, T value) { memcpy(at, &value, sizeof value); }
uint64_t entry() { uint64_t v; memcpy(&v, g_table + kPart + 0x50, 8); return v; }
uint64_t games() { return uint64_t(g_vhsBase) + backgun::kNeeded.rva; }
uint64_t ours() { return reinterpret_cast<uint64_t>(&backgun::neededOurs); }

vise_status_t VISE_CALL unregisterTick(void*, vise_handle_t) {
    ++g_unregistered;
    g_atUnregister = g_table ? entry() : 0;
    return VISE_OK;
}
void game() {
    g_vhsBase = static_cast<uint8_t*>(mmap(nullptr, kImage, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0));
    g_vhsBaseLooked = true;
    memcpy(g_vhsBase + backgun::kNeeded.rva, backgun::kNeeded.b, backgun::kNeeded.n);
    memcpy(g_vhsBase + backgun::kNeededBody.rva, backgun::kNeededBody.b, backgun::kNeededBody.n);
    g_table = static_cast<uint8_t*>(mmap(nullptr, kTable, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0));
    put(g_vhsBase + backgun::kRules, &g_rules);
    put(g_rules + 0x40, &g_sets);
    put(g_sets + 2 * 72 + 0x10, g_table);
    put(g_table + kPart + 0x40, uint64_t(g_vhsBase) + backgun::kRuleOnRemove);
    put(g_table + kPart + 0x50, games());
}
void loaded(bool guns) {
    g_running = true; g_pipe = HANDLE(1); g_unregistered = 0;
    line(guns ? "BACKGUN\t1" : "BACKGUN\t0");
    frames(3000);
}
bool shutDown() {
    vise_plugin_shutdown(&g_api);
    return g_unregistered == 1 && g_pipe == INVALID_HANDLE_VALUE;
}

void neverWritten() {
    loaded(false);
    CHECK("PLUG-30", entry() == games());
    CHECK("PLUG-30", shutDown());
    CHECK("PLUG-30", entry() == games());
}
void restored() {
    loaded(true);
    CHECK("PLUG-29", entry() == ours());
    CHECK("PLUG-29", shutDown());
    CHECK("PLUG-29", g_atUnregister == ours());
    CHECK("PLUG-29", entry() == games());
}
void copiedTable() {
    loaded(true);
    uint8_t* old = g_table;
    g_table = static_cast<uint8_t*>(mmap(nullptr, kTable, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0));
    memcpy(g_table, old, kTable);
    munmap(old, kTable);
    put(g_sets + 2 * 72 + 0x10, g_table);
    frames(3000);
    CHECK("PLUG-29", entry() == ours());
    CHECK("PLUG-29", shutDown());
    CHECK("PLUG-29", entry() == games());
}
void someoneElse() {
    loaded(true);
    CHECK("PLUG-30", entry() == ours());
    put(g_table + kPart + 0x50, kSomeoneElse);
    CHECK("PLUG-30", shutDown());
    CHECK("PLUG-30", entry() == kSomeoneElse);
    put(g_table + kPart + 0x50, games());
}
void unreadable() {
    loaded(true);
    CHECK("PLUG-30", entry() == ours());
    munmap(g_table, kTable);
    g_table = nullptr;
    CHECK("PLUG-30", shutDown());
}

extern "C" int main() {
    hostStart(sim);
    g_api.unregister_tick = unregisterTick;
    __builtin_memset(&g_tickHandle, 1, sizeof g_tickHandle);
    game();
    neverWritten();
    restored();
    copiedTable();
    someoneElse();
    unreadable();
    return g_failures != 0;
}
