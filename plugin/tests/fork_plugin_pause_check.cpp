#include "fork_plugin_host.h"

struct Entry { uint32_t flags; char label[64]; vise_status_t answer; };
vn_host_api_v15 g_menuHost;
vise_status_t g_flagAnswer;
Entry g_entries[8]; int g_entryN;
vn_pause_select_fn g_select;
vise_handle_t g_row, g_returned;
vise_tick_fn g_tick;

uint64_t sim(uint64_t, const uint64_t*, uint64_t*) { return 0; }
vise_status_t VISE_CALL capability(void*, vise_str_view_t name, int32_t* present) {
    *present = name.len == 10 && !__builtin_memcmp(name.data, "pause_menu", 10);
    *present |= name.len == 7 && !__builtin_memcmp(name.data, "natives", 7);
    return VISE_OK;
}
vise_status_t VISE_CALL registerTick(void*, vise_tick_fn fn, void*, vise_handle_t*) { g_tick = fn; return VISE_OK; }
vise_status_t VISE_CALL registerEntry(void*, const vn_pause_entry_desc_v1* d, vise_handle_t* out) {
    if (g_entryN == 8) __builtin_trap();
    Entry& e = g_entries[g_entryN++];
    e.flags = d->flags;
    memcpy(e.label, d->label.data, d->label.len); e.label[d->label.len] = 0;
    e.answer = d->flags ? g_flagAnswer : VISE_OK;
    if (e.answer != VISE_OK) return e.answer;
    g_select = d->on_select;
    __builtin_memset(&g_row, g_entryN, sizeof g_row);
    *out = g_row;
    return VISE_OK;
}
vise_status_t VISE_CALL unregisterEntry(void*, vise_handle_t) { __builtin_memset(&g_row, 0, sizeof g_row); return VISE_OK; }
vise_status_t VISE_CALL returnToEntry(void*, vise_handle_t h) { g_returned = h; return VISE_OK; }
void tick() { g_clock += 250; g_tick(nullptr, 0.25); }
bool tried(int at, uint32_t flags, const char* label, vise_status_t answer) {
    const Entry& e = g_entries[at];
    return at < g_entryN && e.flags == flags && seq(e.label, label) && e.answer == answer;
}

void start(vise_status_t flagAnswer) {
    g_flagAnswer = flagAnswer; g_entryN = 0; g_sentN = 0; g_sent[0] = 0;
    g_pauseTried = false; g_pauseLabelWant[0] = 0;
    scpy(g_pauseLabel, "ViceNet Settings", sizeof g_pauseLabel);
    __builtin_memset(&g_returned, 0, sizeof g_returned);
    vise_plugin_init(&g_menuHost.v1, nullptr);
    g_running = true; g_pipe = HANDLE(1);
}
void opensAndReturns() {
    CHECK("PAUSE-5", g_select(nullptr, g_row) == 1);
    tick();
    CHECK("PAUSE-5", sentHas("{\"t\":\"open_settings\"}"));
    line("PAUSEPAGE\t0");
    tick();
    CHECK("PAUSE-5", vise_handle_valid(g_row) && !__builtin_memcmp(&g_returned, &g_row, sizeof g_row));
    vise_plugin_shutdown(&g_menuHost.v1);
}
void ownPlace() {
    start(VISE_OK);
    CHECK("PAUSE-4", g_entryN == 0);
    tick();
    CHECK("PAUSE-4", g_entryN == 1 && tried(0, 1, "ViceNet Settings", VISE_OK));
    line("PAUSELABEL\tНастройки ViceNet");
    tick();
    CHECK("PAUSE-4", g_entryN == 2 && tried(1, 1, "Настройки ViceNet", VISE_OK));
    opensAndReturns();
}
void refused(vise_status_t answer) {
    start(answer);
    CHECK("PAUSE-5", g_entryN == 0);
    tick();
    CHECK("PAUSE-5", g_entryN == 2 && tried(0, 1, "ViceNet Settings", answer) && tried(1, 0, "ViceNet Settings", VISE_OK));
    line("PAUSELABEL\tНастройки ViceNet");
    tick();
    CHECK("PAUSE-5", g_entryN == 4 && tried(2, 1, "Настройки ViceNet", answer) && tried(3, 0, "Настройки ViceNet", VISE_OK));
    opensAndReturns();
}

extern "C" int main() {
    hostStart(sim);
    g_menuHost.v1 = g_api;
    g_menuHost.v1.size = sizeof g_menuHost; g_menuHost.v1.abi_minor = 5;
    g_menuHost.v1.query_capability = capability; g_menuHost.v1.register_tick = registerTick;
    g_menuHost.v1.unregister_tick = [](void*, vise_handle_t) VISE_CALL { return VISE_OK; };
    g_menuHost.register_pause_entry = registerEntry; g_menuHost.unregister_pause_entry = unregisterEntry;
    g_menuHost.return_to_pause_entry = returnToEntry;
    ownPlace();
    refused(VISE_ERR_INVALID_ARG);
    refused(VISE_ERR_OUT_OF_MEMORY);
    return g_failures != 0;
}
