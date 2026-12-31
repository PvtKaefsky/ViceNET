#include "fork_plugin_host.h"

constexpr uint32_t LCTRL = 0xA2, LSHIFT = 0xA0, LWIN = 0x5B, LALT = 0xA4, TAB = 0x09, SPACE = 0x20, CAPS = 0x14;

void drainInjected() {
    for (int i = 0; i < g_injectedN; ++i) {
        KBDLLHOOKSTRUCT k{};
        k.vkCode = g_injected[i].ki.wVk; k.flags = 0x10;
        llKeyProc(0, g_injected[i].ki.dwFlags & 2 ? 0x0101 : 0x0100, reinterpret_cast<intptr_t>(&k));
    }
    g_injectedN = 0;
}
bool key(uint32_t vk, bool down) {
    KBDLLHOOKSTRUCT k{};
    k.vkCode = vk;
    uint32_t before = g_forwarded;
    llKeyProc(0, down ? 0x0100 : 0x0101, reinterpret_cast<intptr_t>(&k));
    if (vk == CAPS && down) g_capsOn = !g_capsOn;
    bool passed = g_forwarded != before;
    drainInjected();
    return passed;
}
bool replayed(uint32_t alt, uint32_t vk) {
    return !key(vk, true) && g_osKeys[alt] && g_osKeys[vk] && g_lastForwarded.vkCode == vk;
}
void tap(uint32_t vk) { key(vk, true); key(vk, false); }
uint32_t typed(uint32_t vk) {
    uint32_t from = g_keyHead;
    tap(vk);
    for (uint32_t i = from; i != g_keyHead; ++i) if (g_keys[i & 255].ch) return g_keys[i & 255].ch;
    return 0;
}
int spaces(uint32_t from) {
    int n = 0;
    for (uint32_t i = from; i != g_keyHead; ++i) n += g_keys[i & 255].ch == ' ';
    return n;
}

int layoutPosts(uint32_t first, uint32_t second) {
    uint32_t from = g_layoutPosts;
    key(first, true); key(second, true); key(second, true); key(second, false); key(first, false);
    return int(g_layoutPosts - from);
}
void layoutSwitch() {
    g_capture = true; g_languageHotkey = "2";
    CHECK("PLUG-5", typed('A') == 'a');
    CHECK("PLUG-5", layoutPosts(LCTRL, LSHIFT) == 1);
    CHECK("PLUG-5", typed('A') == 0x430);
    uint32_t from = g_keyHead;
    CHECK("PLUG-5", layoutPosts(LWIN, SPACE) == 1);
    CHECK("PLUG-5", spaces(from) == 0);
    CHECK("PLUG-5", typed('A') == 'a');
    CHECK("PLUG-5", typed(SPACE) == ' ');
    key(LWIN, true); g_osKeys[LWIN] = false;
    CHECK("PLUG-5", typed(SPACE) == ' ' && !g_osKeys[SPACE]);
    key(LWIN, false);
    g_capture = false;
}
bool sentWith(uint32_t mod, const char* field) {
    forwardKeys(); flushPipe(); g_sentN = 0; g_sent[0] = 0;
    key(mod, true); tap('C'); forwardKeys(); flushPipe();
    bool ok = sentHas(field) && !g_osKeys[mod];
    key(mod, false);
    return ok;
}
void keptFromGame() {
    g_capture = true; g_layoutRu = 0; g_languageHotkey = "3";
    const uint32_t kept[] = {LSHIFT, 0xA1, LCTRL, 0xA3, LALT, 0xA5, SPACE};
    for (uint32_t vk : kept) CHECK("PLUG-25", !key(vk, true) && !key(vk, true) && !key(vk, false) && !g_osKeys[vk]);
    key(LSHIFT, true);
    CHECK("PLUG-25", typed('A') == 'A' && !g_osKeys[LSHIFT]);
    key(LSHIFT, false);
    CHECK("PLUG-25", typed('A') == 'a');
    CHECK("PLUG-25", sentWith(LSHIFT, "\"shift\":true") && sentWith(LCTRL, "\"ctrl\":true") && sentWith(LALT, "\"alt\":true"));
    key(LWIN, true); key(SPACE, true);
    CHECK("PLUG-25", !g_osKeys[SPACE] && g_lastForwarded.vkCode != LWIN);
    key(SPACE, false);
    CHECK("PLUG-25", key(LWIN, false));
    key(LWIN, true); key(LSHIFT, true);
    CHECK("PLUG-25", !g_osKeys[LSHIFT] && g_lastForwarded.vkCode != LWIN);
    key(LSHIFT, false); key(LWIN, false);
    g_capture = false;
    for (uint32_t vk : kept) CHECK("PLUG-25", key(vk, true) && key(vk, false));
}
void configuredHotkey() {
    g_capture = true; g_languageHotkey = "1"; g_hotkey = "2";
    CHECK("PLUG-26", layoutPosts(LALT, LSHIFT) == 1 && layoutPosts(LSHIFT, LALT) == 1);
    CHECK("PLUG-26", layoutPosts(LCTRL, LSHIFT) == 0 && layoutPosts(0xA5, LSHIFT) == 0);
    g_languageHotkey = nullptr;
    CHECK("PLUG-26", layoutPosts(LCTRL, LSHIFT) == 1 && layoutPosts(LALT, LSHIFT) == 0);
    g_hotkey = nullptr;
    CHECK("PLUG-26", layoutPosts(LALT, LSHIFT) == 1 && layoutPosts(LCTRL, LSHIFT) == 0);
    g_languageHotkey = "3";
    CHECK("PLUG-26", layoutPosts(LALT, LSHIFT) == 0 && layoutPosts(LCTRL, LSHIFT) == 0 && layoutPosts(LWIN, SPACE) == 1);
    uint32_t from = g_layoutPosts;
    g_languageHotkey = "1";
    key(LALT, true); key(LSHIFT, true); key(LALT, false);
    CHECK("PLUG-26", g_layoutPosts == from + 1);
    key(LSHIFT, false);
    g_languageHotkey = "2";
    key(LCTRL, true); key(LSHIFT, true); key(LCTRL, false);
    CHECK("PLUG-26", g_layoutPosts == from + 2);
    key(LSHIFT, false);
    CHECK("PLUG-26", g_layoutPosts == from + 2);
    from = g_layoutPosts;
    key(LCTRL, true); key(LSHIFT, true); tap(0x25); key(LSHIFT, false); key(LCTRL, false);
    key(LCTRL, true); key(LSHIFT, true); key(LALT, true); key(LALT, false); key(LSHIFT, false); key(LCTRL, false);
    CHECK("PLUG-26", g_layoutPosts == from);
    g_capture = false;
    CHECK("PLUG-26", layoutPosts(LCTRL, LSHIFT) == 0 && layoutPosts(LWIN, SPACE) == 0);
}
void altTab() {
    g_capture = true;
    key(LALT, true);
    CHECK("PLUG-27", !g_osKeys[LALT] && !key('W', true) && !key('W', false));
    CHECK("PLUG-27", replayed(LALT, TAB) && key(TAB, true));
    CHECK("PLUG-27", key(TAB, false) && key(LALT, false) && !g_osKeys[LALT] && !g_osKeys[TAB]);
    const uint32_t passed[] = {0x1B, 0x70, 0x73, 0x7B};
    for (uint32_t vk : passed) {
        key(LALT, true);
        CHECK("PLUG-27", replayed(LALT, vk) && key(vk, false) && key(LALT, false) && !g_osKeys[LALT] && !g_osKeys[vk]);
    }
    key(0xA5, true);
    CHECK("PLUG-27", replayed(0xA5, TAB) && !g_osKeys[LALT] && key(TAB, false) && key(0xA5, false) && !g_osKeys[0xA5]);
    key(LALT, true);
    CHECK("PLUG-27", replayed(LALT, TAB) && key(LALT, false) && key(TAB, false) && !g_osKeys[LALT] && !g_osKeys[TAB]);
    key(LCTRL, true); key(LALT, true);
    CHECK("PLUG-27", !key(TAB, true) && !key(TAB, false) && !g_osKeys[LALT]);
    key(LALT, false); key(LCTRL, false);
    key(LALT, true); key(TAB, true);
    g_focus = false; key(TAB, false); key(LALT, false);
    CHECK("PLUG-27", !g_osKeys[LALT] && !g_osKeys[TAB]);
    key(LALT, true); g_focus = true;
    CHECK("PLUG-27", key(LALT, false) && !g_osKeys[LALT]);
    g_capture = false;
}
void heldModifier() {
    g_capture = false;
    const uint32_t held[] = {LSHIFT, LCTRL, LALT, SPACE};
    for (uint32_t vk : held) {
        key(vk, true); g_capture = true;
        CHECK("PLUG-6", !key(vk, true) && key(vk, false) && !g_osKeys[vk]);
        key(vk, true); g_capture = false;
        key(vk, false);
        CHECK("PLUG-6", !g_osKeys[vk] && !g_shift && !g_ctrl && !g_alt);
    }
}
void heldKey() {
    g_capture = false;
    CHECK("PLUG-6", key('W', true));
    g_capture = true;
    CHECK("PLUG-6", !key('W', true));
    CHECK("PLUG-6", key('W', false) && g_lastForwarded.vkCode == 'W');
    CHECK("PLUG-6", !key('Q', true) && !key('Q', false));
    CHECK("PLUG-6", !key('W', true) && !key('W', false));
    g_capture = false;
}
void focusLost() {
    g_capture = true; g_layoutRu = 0;
    g_focus = false; tap(CAPS); g_focus = true;
    CHECK("PLUG-7", typed('A') == 'A');
    tap(CAPS);
    CHECK("PLUG-7", typed('A') == 'a');
    g_focus = false; tap('X'); g_focus = true;
    tap(CAPS);
    CHECK("PLUG-7", typed('A') == 'A');
    tap(CAPS);
    key(LSHIFT, true); key(LCTRL, true); key(0xA4, true);
    g_focus = false;
    key(LSHIFT, false); key(LCTRL, false); key(0xA4, false);
    g_focus = true;
    CHECK("PLUG-7", !g_shift && !g_ctrl && !g_alt);
    CHECK("PLUG-7", typed('A') == 'a');
    key(LCTRL, true); key(0xA4, true);
    g_focus = false; g_capsOn = true; g_pauseTried = g_nativesLive = true;
    onTick(nullptr, 0);
    g_focus = true;
    CHECK("PLUG-7", !g_ctrl && !g_alt && typed('A') == 'A');
    g_capture = false;
}

extern "C" int main() {
    hostStart(nullptr);
    layoutSwitch();
    keptFromGame();
    configuredHotkey();
    altTab();
    heldKey();
    heldModifier();
    focusLost();
    return g_failures != 0;
}
