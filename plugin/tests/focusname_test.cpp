// focusname.h on a stand-in for the game: the name goes in for one person at a time, and the game's own word always comes back.
// clang++ -std=c++17 -D_CRT_SECURE_NO_WARNINGS plugin/tests/focusname_test.cpp -o focusname_test.exe
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <string>
#include <type_traits>
typedef uint64_t Any;
struct Entity { uint64_t a = 0, b = 0; bool valid() const { return a || b; } bool operator==(const Entity& o) const { return a == o.a && b == o.b; } };
constexpr uint64_t SET = 1, CLEAR = 2, N_WORD_ = 0x2DAD857725B788D7ull, TELL_ = 0xB565357909C05D62ull, UNTELL_ = 0x769471CF0B53E802ull;
uint64_t g_nSetLabel = SET, g_nClearLabel = CLEAR;
constexpr uint32_t DANCER = 0x6523C195, LOCALS = 0x75F251A5, TOURIST = 0x70, M7 = 0x35FE788A, LPN = 0xD313BF42, STRANGERS = 0x71, HOMELESS = 0x72;  // four of the known words, two of them gangs; one only the game gives
std::map<uint32_t, std::string> texts; std::map<uint64_t, uint32_t> kind, word, chosen;  // word: their own, before anything a script chooses
bool deaf; int tells, untells; bool there[10], story[10], refuse, noLocals, focusing, button, ready_ = true, haveNative = true; Entity target; int asked, sets, logs;
namespace vh {
template <class R> R invoke(uint64_t n, const Entity& e, Any t) { ++asked; if (t % 16) abort(); *reinterpret_cast<uint32_t*>(t) = 3; (void)n; return R(kind[e.a]); }
template <class R> R invoke(uint64_t, uint32_t l, Any w) { ++sets; if (refuse || (noLocals && l == LOCALS) || !(l == DANCER || l == LOCALS || l == TOURIST || l == M7 || l == LPN || l == STRANGERS || l == HOMELESS || l == 0x73)) return R(0); texts[l] = reinterpret_cast<const char*>(w); return R(1); }
template <class R> R invoke(uint64_t n, const Entity& e, uint32_t l) { if (n != TELL_ || !there[e.a] || !texts.count(l)) abort(); ++tells; if (!deaf) chosen[e.a] = l; }
template <class R> R invoke(uint64_t n, const Entity& e) {
    if (!there[e.a]) abort();
    if constexpr (std::is_void_v<R>) { if (n != UNTELL_) abort(); ++untells; chosen.erase(e.a); }
    else { if (n != N_WORD_) abort(); ++asked; return R(word[e.a] ? word[e.a] : chosen.count(e.a) ? chosen[e.a] : 0); }
}
template <class R> R invoke(uint64_t, uint32_t l) { texts.erase(l); return R(1); }
}
bool nativeOk(uint64_t) { return haveNative; } bool fmReady() { return ready_; } bool fmButton() { return button; } Entity fmFocus() { return focusing ? target : Entity{}; } Entity menuOn; Entity fmMenuOn() { return menuOn; }
bool goneEnt(const Entity&) { return false; } bool pedProtected(const Entity& e) { return story[e.a]; }
namespace ENTITY { bool DOES_ENTITY_EXIST(const Entity& e) { return there[e.a]; } }
Entity parseId(const char* s) { Entity e; e.a = uint64_t(atoi(s)); return e; }
bool streq(const char* a, const char* b) { return !strcmp(a, b); } void scpy(char* d, const char* s, size_t n) { snprintf(d, n, "%s", s); }
void appendS(char* d, size_t n, const char* s) { size_t l = strlen(d); snprintf(d + l, n - l, "%s", s); } void appendHex(char*, size_t, uint64_t, int) {} void appendU(char*, size_t, uint64_t) {}
void logLine(const char*) { ++logs; }
#include "../src/focusname.h"
int bad; uint64_t clk = 5000;
void tick(bool playing = true) { focusNameTick(clk += 16, playing); }
void names(const char* s) { char b[4096]; scpy(b, s, sizeof b); fnPeople(b); }
std::string says(uint32_t l) { return texts.count(l) ? texts[l] : "-"; }
void check(const char* what, bool ok) { if (!ok) ++bad; printf("%s %s\n", ok ? "ok  " : "FAIL", what); }
int main() {
    for (bool& t : there) t = true;
    kind = {{1, DANCER}, {2, DANCER}, {3, TOURIST}, {4, DANCER}, {5, 0}, {8, 0}};
    names("1=Molly Reyes|2=Ana|3=Joe|5=Nokind|=x|6=|7");
    check("only whole pairs are taken", g_fnN == 4);
    tick(); check("nobody looked at: nothing changed", texts.empty() && !logs);
    g_fnLook = parseId("5"); tick(); check("the game gives no text for them: the known words still have the name", says(DANCER) == "Nokind" && says(LOCALS) == "Nokind" && logs == 2);
    g_fnLook = parseId("1"); tick(); check("looked at: the name is ready before the menu opens", says(DANCER) == "Molly Reyes" && says(LOCALS) == "Molly Reyes");
    check("  a gang's name too", says(M7) == "Molly Reyes" && says(LPN) == "Molly Reyes");
    int a = asked, n = sets; for (int i = 0; i < 10; ++i) tick(); check("  and the game isn't asked every frame", asked == a && sets == n);
    g_fnLook = parseId("2"); tick(); check("another person: theirs", says(DANCER) == "Ana" && says(LOCALS) == "Ana");
    g_fnLook = parseId("3"); tick(); check("a text only the game gives: that one too", says(DANCER) == "Joe" && says(TOURIST) == "Joe");
    target = parseId("1"); focusing = button = true; tick(); check("in focus goes before looked at", says(DANCER) == "Molly Reyes" && says(TOURIST) == "-");
    focusing = false; for (int i = 0; i < 60; ++i) tick(); check("  and holds while the button is held", says(DANCER) == "Molly Reyes");
    button = false; tick(); check("  let go: whoever is looked at", says(DANCER) == "Joe" && says(TOURIST) == "Joe");
    int l = logs; target = parseId("4"); focusing = button = true; tick();
    check("someone without a name never gets another's", texts.empty());
    check("  and the log says so, once", logs == l + 1); for (int i = 0; i < 90; ++i) tick(); check("  (once)", logs == l + 1);
    focusing = button = false; g_fnLook = parseId("1"); tick(); check("back", says(DANCER) == "Molly Reyes");
    names("1=Molly R"); tick(); check("a new name", says(DANCER) == "Molly R" && says(LOCALS) == "Molly R");
    kind[1] = TOURIST; clk += 1100; tick(); check("the game changes their text: that one too", says(TOURIST) == "Molly R");
    kind[1] = DANCER; clk += 1100; tick(); check("  and given back", says(TOURIST) == "-" && says(DANCER) == "Molly R");
    story[1] = true; tick(); check("needed by the story: the game's own", texts.empty()); story[1] = false; tick();
    there[1] = false; tick(); check("gone: the game's own", texts.empty()); there[1] = true; tick();
    check("(in place)", says(DANCER) == "Molly R"); tick(false); check("a loading screen or no ViceNet.exe: the game's own", texts.empty()); tick();
    names(""); tick(); check("switched off: the game's own", texts.empty());
    names("1=Molly|2=Ana"); noLocals = true; tick(); check("a text that isn't loaded: the others have it", says(DANCER) == "Molly" && says(LOCALS) == "-");
    noLocals = false; clk += 1100; tick(); check("  loaded later: that one too", says(LOCALS) == "Molly");
    refuse = true; g_fnLook = parseId("2"); tick(); check("the name isn't taken: not the last person's either", texts.empty()); refuse = false;
    clk += 1100; tick(); check("  and tried again", says(DANCER) == "Ana");
    fnForget(); check("a new ViceNet.exe: from nothing", texts.empty() && !g_fnN && !g_fnLook.valid());
    names("1=Molly"); g_fnLook = parseId("1"); haveNative = false; tick(); check("the game has no such command: the known words still work", says(DANCER) == "Molly" && says(LOCALS) == "Molly"); haveNative = true;
    fnClear(); ready_ = false; tick(); check("no focus menu commands: looked at still works", says(DANCER) == "Molly");
    g_nSetLabel = 0; g_fnLook = parseId("2"); fnClear(); tick(); check("VISE can't change texts: nothing", texts.empty()); g_nSetLabel = SET;
    g_nSetLabel = SET; ready_ = true; fnForget(); names("1=Molly|2=Ana|3=Joe"); word = {{1, STRANGERS}, {2, HOMELESS}, {3, TOURIST}}; g_fnLook = parseId("1"); tick();
    check("the word the menu takes for them, whatever it is", says(STRANGERS) == "Molly" && says(HOMELESS) == "-");
    g_fnLook = parseId("2"); tick(); check("  the next person's word, and the last one's given back", says(HOMELESS) == "Ana" && says(STRANGERS) == "-");
    g_fnLook = parseId("3"); tick(); check("  both commands give the same text: in place once", says(TOURIST) == "Joe" && says(HOMELESS) == "-" && !g_fnOwn[1]);
    kind[3] = HOMELESS; clk += 300; tick(); check("  each its own: both", says(TOURIST) == "Joe" && says(HOMELESS) == "Joe");
    word[3] = HOMELESS; kind[3] = TOURIST; clk += 300; tick(); check("  the other way round: still both", says(TOURIST) == "Joe" && says(HOMELESS) == "Joe");
    word[3] = STRANGERS; kind[3] = 0; clk += 300; tick(); check("  their word changes: that one, the others back", says(STRANGERS) == "Joe" && says(TOURIST) == "-" && says(HOMELESS) == "-");
    word[3] = DANCER; clk += 300; tick(); check("  one of the known words: no second place for it", says(DANCER) == "Joe" && says(STRANGERS) == "-" && !g_fnOwn[0]);
    g_fnLook = Entity{}; tick(); check("  nobody: all back", texts.empty());
    // (2.5.13) down, the game gives no word any more while its menu still shows the last one; in a car or on the ground the
    // game's focus doesn't take them, and the menu is ViceNet's own
    g_fnLook = parseId("3"); word[3] = 0x73; kind[3] = 0; clk += 300; tick(); check("down: their word", says(0x73) == "Joe");
    word[3] = 0; clk += 300; tick(); check("  the game gives none now: the name stays in it", says(0x73) == "Joe");
    g_fnLook = Entity{}; tick(); check("  nobody: back", texts.empty());
    menuOn = parseId("3"); tick(); check("ViceNet's own menu on somebody the game's focus doesn't take: their name", says(0x73) == "Joe");
    g_fnLook = parseId("2"); tick(); check("  before whoever is looked at", says(0x73) == "Joe" && says(HOMELESS) == "-");
    menuOn = Entity{}; g_fnLook = Entity{}; tick(); word.erase(3);
    // the text chosen for one person
    auto title = [](uint64_t a) { return chosen.count(a) ? says(chosen[a]) : std::string("-"); };
    fnForget(); kind.clear(); word.clear(); chosen.clear(); tells = untells = 0; names("1=Molly|2=Ana|3=Joe"); g_fnLook = parseId("1"); tick();
    check("a person of any kind: the game's title for them is the name", title(1) == "Molly" && chosen.size() == 1);
    uint32_t first = chosen[1]; for (int i = 0; i < 200; ++i) tick(); check("  once, and it stays", tells == 1 && !untells && chosen[1] == first && title(1) == "Molly");
    names("1=Molly R|2=Ana|3=Joe"); tick(); check("  a new name", title(1) == "Molly R");
    g_fnLook = parseId("2"); tick(); check("  the next person: theirs, in another text, and the last one's own again", title(2) == "Ana" && !chosen.count(1) && chosen[2] != first);
    chosen.erase(2); clk += 300; tick(); check("  something took it away: again", title(2) == "Ana");
    g_fnLook = Entity{}; tick(); check("  nobody: the game chooses again", chosen.empty() && texts.empty());
    g_fnLook = parseId("1"); tick(); story[1] = true; tick(); check("  needed by the story: the same", chosen.empty()); story[1] = false; tick();
    tick(false); check("  a loading screen: the same", chosen.empty()); tick(); names("2=Ana"); tick(); check("  no name any more: the same", chosen.empty());
    names("1=Molly|2=Ana|3=Joe"); tick(); fnForget(); check("  a new ViceNet.exe: the same", chosen.empty());
    names("1=Molly|2=Ana|3=Joe"); g_fnLook = parseId("1"); tick(); there[1] = false; chosen.clear(); g_fnLook = parseId("2"); tick(); check("  gone: they aren't asked about (it would stop here), the next has theirs", title(2) == "Ana"); there[1] = true;
    fnClear(); word[3] = STRANGERS; tells = 0; g_fnLook = parseId("3"); tick(); check("  a word of their own from the game: that text has the name, and nothing is chosen for them", !tells && chosen.empty() && says(STRANGERS) == "Joe");
    word[3] = 0; clk += 300; tick(); check("    until it is gone", title(3) == "Joe");
    word[3] = STRANGERS; untells = 0; clk += 300; tick(); fnClear(); check("    given one after us: not taken from them", !untells && word[3] == STRANGERS && texts.empty()); word.clear(); chosen.clear();
    while (FN_WORDS[g_fnTurn] != LOCALS) g_fnTurn = (g_fnTurn + 1) % FN_WORDS_N;
    g_fnLook = parseId("1"); tick(); check("  (in this one)", chosen[1] == LOCALS); names("1=Molly R|2=Ana|3=Joe"); noLocals = true; tick();
    check("  its text doesn't take a new name: another text that does", title(1) == "Molly R" && chosen[1] != LOCALS); noLocals = false; names("1=Molly|2=Ana|3=Joe");
    fnClear(); refuse = true; tells = 0; tick(); check("  no text takes the name: nothing is chosen", !tells && chosen.empty()); refuse = false;
    fnClear(); deaf = true; tells = untells = 0; tick(); for (int i = 0; i < 100; ++i) tick(); check("  the game doesn't take it: put back, not tried again for them, the known words have it", tells == 1 && untells == 1 && says(DANCER) == "Molly"); deaf = false;
    fnClear(); haveNative = false; tells = 0; tick(); check("  no such command: not used", !tells && says(DANCER) == "Molly"); haveNative = true; fnForget();
    std::string many; for (int i = 0; i < 60; ++i) many += "1=x|"; names(many.c_str()); check("never more than there is room for", g_fnN == FN_MAX);
    names(("1=" + std::string(300, 'n')).c_str()); check("a long name is cut", strlen(g_fnFor[0].name) == sizeof g_fnFor[0].name - 1);
    bool twice = false; for (int i = 0; i < FN_WORDS_N; ++i) for (int j = 0; j < i; ++j) twice |= FN_WORDS[i] == FN_WORDS[j]; check("no word is listed twice", !twice);
    printf(bad ? "%d failed\n" : "all passed\n", bad);
    return bad ? 1 : 0;
}
