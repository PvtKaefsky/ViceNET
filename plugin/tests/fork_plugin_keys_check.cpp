#include "fork_plugin_host.h"

constexpr uint32_t LCTRL = 0xA2, LSHIFT = 0xA0, LWIN = 0x5B, SPACE = 0x20, CAPS = 0x14;

bool key(uint32_t vk, bool down) {
    KBDLLHOOKSTRUCT k{};
    k.vkCode = vk;
    uint32_t before = g_forwarded;
    llKeyProc(0, down ? 0x0100 : 0x0101, reinterpret_cast<intptr_t>(&k));
    if (vk == CAPS && down) g_capsOn = !g_capsOn;
    return g_forwarded != before;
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

void layoutSwitch() {
    g_capture = true;
    CHECK("PLUG-5", typed('A') == 'a');
    key(LCTRL, true); key(LSHIFT, true); key(LSHIFT, false); key(LCTRL, false);
    CHECK("PLUG-5", typed('A') == 0x430);
    uint32_t from = g_keyHead;
    key(LWIN, true); key(SPACE, true); key(SPACE, false); key(LWIN, false);
    CHECK("PLUG-5", spaces(from) == 0);
    CHECK("PLUG-5", typed('A') == 'a');
    CHECK("PLUG-5", typed(SPACE) == ' ');
    key(LWIN, true); g_held[LWIN] = false;
    CHECK("PLUG-5", typed(SPACE) == ' ' && !g_held[SPACE]);
    key(LWIN, false);
    g_capture = false;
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
    heldKey();
    focusLost();
    return g_failures != 0;
}
