#include "fork_plugin_host.h"

const Entity kyle = ent(10), ray = ent(11), stranger = ent(12);
const char* const kNames[] = {
    "PLAYER::_REGISTER_INTERACTION_GROUP", "PLAYER::_UNREGISTER_INTERACTION_GROUP", "PLAYER::_IS_INTERACTION_GROUP_VALID",
    "PLAYER::_ADD_INTERACTION_GROUP_FLAG", "PLAYER::_ADD_INTERACTION_OPTION", "PLAYER::_ADD_INTERACTION_OPTION_FLAG",
    "PLAYER::_GRANT_INTERACTION_GROUP", "PLAYER::_MODIFY_PLAYER_UI_PROMPT_FOR_PED", "PLAYER::_RESET_PED_UI_PROMPTS_FOR_PLAYER",
    "PLAYER::_IS_PLAYER_INTERACTIVE_FOCUSING", "PLAYER::GET_PLAYER_INTERACTION_TARGET_ENTITY", "PLAYER::PLAYER_ID",
    "PAD::IS_CONTROL_PRESSED", "VISE::_SET_INTERACTION_PROMPT_TEXT"};
Entity g_target;
char g_shown[64];

vise_status_t VISE_CALL menuName(void*, vise_str_view_t name, uint64_t* out) {
    *out = 0;
    for (size_t i = 0; i < sizeof kNames / sizeof *kNames; ++i)
        if (slen(kNames[i]) == name.len && !__builtin_memcmp(kNames[i], name.data, name.len)) *out = 0xF100 + i;
    return *out ? VISE_OK : VISE_ERR_NOT_FOUND;
}
uint64_t sim(uint64_t id, const uint64_t* a, uint64_t*) {
    if (id == 0xD1F0E9882BD42914ull) return a[0] != 0;
    if (id == g_fmN.reg || id == g_fmN.valid || id == g_fmN.add) return 1;
    if (id == g_fmN.focusing) return g_target.valid();
    if (id == g_fmN.target) { memcpy(reinterpret_cast<void*>(a[1]), &g_target, sizeof g_target); return 1; }
    if (id == g_nPromptText) scpy(g_shown, reinterpret_cast<const char*>(a[1]), sizeof g_shown);
    return 0;
}
void people(const Entity* who, int n, const char* word, const char* kind = "") {
    Out& o = g_out; o.reset(); o.raw("PMENU\t");
    for (int i = 0; i < n; ++i) { if (i) o.ch(','); o.raw(kind); o.hex(who[i].a, 16); o.hex(who[i].b, 16); }
    o.raw(word); o.ch(0);
    char buf[600]; scpy(buf, o.buf, sizeof buf); line(buf);
}
void look(const Entity& p) { g_target = p; g_clock += 5000; focusMenuTick(g_clock); }
bool offered(const Entity& p, const char* word) {
    look(Entity{}); g_shown[0] = 0;
    look(p);
    return g_fm.on == p && g_fm.n == 1 && seq(g_shown, word);
}
bool nothing(const Entity& p) {
    look(Entity{}); g_shown[0] = 0;
    look(p);
    return !g_fm.on.valid() && !g_shown[0];
}

extern "C" int main() {
    hostStart(sim);
    g_api.resolve_native_name = menuName;
    lookNames();
    const Entity both[] = {kyle, ray};
    people(both, 2, "|Компаньон");
    CHECK("MENU-8", offered(kyle, "Компаньон"));
    CHECK("MENU-8", offered(ray, "Компаньон"));
    CHECK("MENU-8", nothing(stranger));
    people(both, 2, "");
    CHECK("MENU-8", offered(kyle, "Companion..."));
    CHECK("MENU-8", offered(ray, "Companion..."));
    CHECK("MENU-8", nothing(stranger));
    people(&ray, 1, "|Напарник");
    CHECK("MENU-8", offered(ray, "Напарник"));
    CHECK("MENU-8", nothing(kyle));
    people(&ray, 1, "|Напарник", "~");
    CHECK("MENU-8", offered(ray, "Interact..."));
    people(&ray, 1, "|Компаньон...|Взаимодействие...|Реанимировать...", "~");
    CHECK("MENU-8", offered(ray, "Взаимодействие..."));
    people(&ray, 1, "|Компаньон...|Взаимодействие...|Реанимировать...", "!");
    CHECK("MENU-8", offered(ray, "Реанимировать..."));
    people(&ray, 1, "|Компаньон|Взаимодействие|Реанимировать");
    CHECK("MENU-8", offered(ray, "Компаньон"));
    people(&ray, 1, "", "!");
    CHECK("MENU-8", offered(ray, "Revive..."));
    return g_failures != 0;
}
