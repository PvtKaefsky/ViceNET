// The name in the game's focus menu. Under Greet / Taunt the game writes its own word for a person it has
// no name for ("DANCER", "LOCALS"); here that word is the name ViceNet knows them by.
// The word is a game text shared by everyone of that kind, so it is only ever changed for one person at a time: whoever the
// game has in focus, or else whoever ViceNet.exe says is in the middle of the screen (so the menu opens with the name already
// in it). It is the game's own again as soon as that is nobody, or somebody without a name here.
// Which text that is depends on who they are (what they do, their gang, "Strangers", "Homeless" ...), and it is reached two ways:
// 1. Whatever their word is: the game lets a script choose the text for one person (N_TELL), and its title function (0x142FF4F50 in
//    1.0.2.1, used by the menu and the panels) takes that before the gang's or the role's. The text has to be one the game has, so
//    it is one of FN_WORDS, with the name already in it. Only for somebody without a word of their own (N_WORD gives 0), so that
//    taking it away (N_UNTELL, which leaves 0) puts back what was there. N_WORD asks that same function, without the gang and the
//    role: it has to give our text back, or this way is off for them.
// 2. The words themselves, for a menu that has its word from elsewhere (0x1401B02C0 looks in two other places first): the name is
//    in FN_WORDS, in the text N_WORD gives, and in the one N_NAME_LABEL gives.
// ViceNet.exe sends who has a name (FNAMES) and who is looked at (FNLOOK); people the story needs are not among them.
// Included inside vicenet.cpp, after companionmenu.h.
constexpr uint64_t N_NAME_LABEL = 0xC4007492FEC69C85ull;  // PLAYER::GET_DISCOVERABLE_NAME_HASH_AND_TYPE_FOR_ENTITY
constexpr uint64_t N_WORD = 0x2DAD857725B788D7ull;        // ENTITY::_GET_ENTITY_LABEL_HASH
constexpr uint64_t N_TELL = 0xB565357909C05D62ull;        // ENTITY::_SET_PROMPT_CHARACTER_HASH_FOR_ENTITY
constexpr uint64_t N_UNTELL = 0x769471CF0B53E802ull;      // ENTITY::_CLEAR_PROMPT_CHARACTER_HASH_FOR_ENTITY
// The game's words for what somebody is (gamedata label_tables/npc_roles.tsv, tables FC671722+80 and 0093A115+160), and four
// more texts with the words "Local", "Locals" and "Dancer". For a gang's people the menu has the gang's name instead (seen in
// game: "M7", "La Polilla Negra"): every text that is just that name (gamedata texts.tsv), as which of them it takes isn't known.
constexpr uint32_t FN_WORDS[] = {
    0xFC671722, 0x70CFBCFB, 0x128077BF, 0x963B7F6F, 0xD82D0E61, 0x39CAD19B, 0xCE2E650D, 0x85D5545C,
    0x2BCC52D0, 0xF384E23E, 0x6523C195, 0xE86F0F0F, 0x4A5452E8, 0x94B71563, 0x450A0055, 0x00204667,
    0xE4CD0FCD, 0xADFD0C25, 0xC670A5A5, 0xBE830227, 0x6D3DAB96, 0xB0EF3304, 0x220631B1, 0xA7A23CEF,
    0x6D84F3A2, 0x52C73DFB, 0x2B1564EA, 0x26AE5C1C, 0xFF5856B7, 0xA8D9A9BB, 0x25C3F014, 0xD29749B0,
    0x0093A115, 0x1855FEFD, 0x1EFA331C, 0xE95DD84E, 0x63B46751, 0x1D145FCF, 0xD6C73C48, 0x75F251A5,
    0xE82E25C1, 0x973E9445, 0x5AB03F23, 0x40EE54E6, 0xE5586277,
    0x1BA4C05F, 0x45590D3B, 0x647E18D2, 0x8039D26B, 0xBC892DF5, 0xCEC82CE4, 0xEFA9E668, 0xF11B37CD,  // Kingfishers
    0x0EA91FDC, 0x159C00CE, 0x2F80D987, 0x607B9DC3, 0xA879B546, 0xDCE040D9, 0xE6AEA634, 0xF2FC2853,  // Kolt and associates
    0x018834FB, 0x3D56A2B6, 0x41E65AA9, 0x62310471, 0x958D4846, 0xC5617284, 0xCA69D446, 0xD4A862B1,  // "Final Chapter" in pt-BR
    0x2E52CD0F, 0x31E09AEB, 0x46846A98, 0x63EFFDDA, 0xAEBE266C, 0xC46A3E1A, 0xCD55CFC8, 0xEB59661C,  // San4San
    0x20E31921, 0x4F95A6B5, 0x6F2B114B, 0x6F3551EE, 0xD4CF8466, 0xE3CE966E, 0xF31B2A2A,  // Guardia brothers
    0x1F2C64F3, 0x43BC2ACA, 0x448ECA8E, 0x8FD33D86, 0x933E505F, 0xBAA58211, 0xD5F4A460, 0xFB5C4028,  // PTT Youngin$
    0x19AA2CE5, 0x2ED935B8, 0x35FE788A, 0x86B62C9F, 0x88C89358, 0x9219A4AF, 0xC2ABCC55, 0xCE78AAC2,  // M7
    0x3F30D1AC, 0x6C3ED830, 0x8653AB9D, 0x8DEB07C4, 0x9DE334F0, 0xB740BD95, 0xC656D99B, 0xD313BF42,  // La Polilla Negra
    0x0595091C, 0x33B40956, 0xC2B6FE61,  // other criminals
    0xC80EA02C, 0x25945B32, 0x24E4B541, 0x2A890094, 0x3F88CBCE, 0x5524A1B5, 0x5598C73D, 0x5F075730, 0x9B16BF27, 0xB849CC12, 0xCE2A2EDE,  // strangers, unknown person
    0x23F5B268, 0x7B54B22B, 0xDCD0A41B, 0xD534A327, 0xEB3CCF1B,  // homeless
};
constexpr int FN_WORDS_N = int(sizeof FN_WORDS / sizeof FN_WORDS[0]);
constexpr int FN_MAX = 32;
constexpr int FN_OWN = 2;
constexpr uint64_t FN_AGAIN_MS = 250;
struct FocusName { Entity e; char name[48]; };
FocusName g_fnFor[FN_MAX]; int g_fnN;
Entity g_fnLook, g_fnFocus;                  // looked at; in the game's focus (until the button is let go)
Entity g_fnOn; char g_fnWord[48]; uint64_t g_fnAt;  // whose name is in place
uint32_t g_fnOwn[FN_OWN]; bool g_fnIn[FN_WORDS_N + FN_OWN];  // in which texts: FN_WORDS, and last the ones N_WORD and N_NAME_LABEL gave
Entity g_fnTold; uint32_t g_fnBy; int g_fnTurn;      // who has a text of ours chosen for them, which, and where in FN_WORDS to look for the next
Entity g_fnNot;                                      // N_WORD didn't give it back for them: not again
uint32_t g_fnSaid[48]; int g_fnSaidN;               // already in the log
Entity g_fnKeepE; uint32_t g_fnKeep[FN_OWN];          // (2.5.13) the last word and name text the game gave for this person

const char* fnNameOf(const Entity& e) {
    if (e.valid()) for (int i = 0; i < g_fnN; ++i) if (g_fnFor[i].e == e) return g_fnFor[i].name;
    return nullptr;
}
uint32_t fnText(int i) { return i < FN_WORDS_N ? FN_WORDS[i] : g_fnOwn[i - FN_WORDS_N]; }
bool fnHas(uint32_t text) {
    for (int i = 0; i < FN_WORDS_N + FN_OWN; ++i) if (g_fnIn[i] && fnText(i) == text) return true;
    return false;
}
void fnBack(int i) {
    if (g_fnIn[i] && g_nClearLabel) vh::invoke<bool>(g_nClearLabel, fnText(i));
    g_fnIn[i] = false;
}
bool fnNew(uint32_t key) {  // each thing is in the log once
    for (int i = 0; i < g_fnSaidN; ++i) if (g_fnSaid[i] == key) return false;
    if (g_fnSaidN >= 48) return false;
    g_fnSaid[g_fnSaidN++] = key;
    return true;
}
void fnUntell() {  // the game chooses their text again
    const Entity e = g_fnTold; const uint32_t by = g_fnBy;
    g_fnTold = Entity{}; g_fnBy = 0;
    if (!e.valid() || goneEnt(e) || !ENTITY::DOES_ENTITY_EXIST(e)) return;
    const uint32_t word = vh::invoke<uint32_t>(N_WORD, e);
    if (!word || word == by) vh::invoke<void>(N_UNTELL, e);  // another one: the game's, chosen since; not ours to take away
}
void fnTell(const Entity& e, uint32_t word) {  // word: what N_WORD gave for them just now
    if (g_fnTold.valid() && (!(g_fnTold == e) || !fnHas(g_fnBy))) { const bool ours = g_fnTold == e && word == g_fnBy; fnUntell(); if (ours) word = 0; }
    if (word || g_fnNot == e || !nativeOk(N_WORD) || !nativeOk(N_TELL) || !nativeOk(N_UNTELL)) return;
    if (!g_fnTold.valid()) {
        for (int k = 0; k < FN_WORDS_N && !g_fnBy; ++k) {  // not the last person's: a menu may keep a title until its text is another
            const int i = (g_fnTurn + k) % FN_WORDS_N;
            if (g_fnIn[i]) { g_fnBy = FN_WORDS[i]; g_fnTurn = (i + 1) % FN_WORDS_N; }
        }
        if (!g_fnBy) return;
        g_fnTold = e;
    }
    vh::invoke<void>(N_TELL, e, g_fnBy);
    const bool ok = vh::invoke<uint32_t>(N_WORD, e) == g_fnBy;
    if (!ok) { fnUntell(); g_fnNot = e; }
    if (fnNew(ok ? 5 : 6)) logLine(ok ? "ViceNet: focus name, the game takes the name for one person, whatever their word is"
                                      : "ViceNet: focus name, the game didn't take the name for one person: only the known words have it");
}
void fnClear() {  // the game's own words again
    fnUntell();
    for (int i = 0; i < FN_WORDS_N + FN_OWN; ++i) fnBack(i);
    for (uint32_t& o : g_fnOwn) o = 0;
    g_fnOn = g_fnNot = Entity{}; g_fnWord[0] = 0; g_fnAt = 0;
}
void fnForget() { fnClear(); g_fnN = 0; g_fnLook = g_fnFocus = g_fnKeepE = Entity{}; g_fnKeep[0] = g_fnKeep[1] = 0; }
// FNAMES <id=name|id=name|...>
void fnPeople(char* s) {
    g_fnN = 0;
    while (*s && g_fnN < FN_MAX) {
        char* one = s;
        while (*s && *s != '|') ++s;
        if (*s) *s++ = 0;
        char* name = one;
        while (*name && *name != '=') ++name;
        if (!*name) continue;
        *name++ = 0;
        Entity e = parseId(one);
        if (!e.valid() || !*name) continue;
        g_fnFor[g_fnN].e = e;
        scpy(g_fnFor[g_fnN].name, name, sizeof g_fnFor[0].name);
        ++g_fnN;
    }
}
void fnSay(uint32_t word, uint32_t own, uint32_t type, int in) {  // what the game gave for them, and how many texts took the name
    if (!fnNew(word ? word : own ? own : in ? 1 : 2)) return;
    char m[200]; m[0] = 0;
    appendS(m, sizeof m, "ViceNet: focus name, the menu's word 0x"); appendHex(m, sizeof m, word, 8);
    if (word) appendS(m, sizeof m, fnHas(word) ? " has the name" : " NOT replaced");
    appendS(m, sizeof m, "; name text 0x"); appendHex(m, sizeof m, own, 8);
    appendS(m, sizeof m, " type "); appendU(m, sizeof m, type);
    appendS(m, sizeof m, "; texts with the name: "); appendU(m, sizeof m, uint64_t(in));
    if (own && !fnHas(own)) appendS(m, sizeof m, ", name text NOT replaced");
    logLine(m);
}
void focusNameTick(uint64_t now, bool playing) {
    if (!playing || !g_fnN) { if (g_fnOn.valid()) fnClear(); g_fnFocus = Entity{}; return; }
    if (!g_nSetLabel || !g_nClearLabel) return;
    if (fmReady()) {
        Entity f = fmFocus();
        if (f.valid()) g_fnFocus = f;
        else if (g_fnFocus.valid() && !fmButton()) g_fnFocus = Entity{};
    }
    // (2.5.13) the game's focus never takes a body on the ground or somebody in a car: then ViceNet opens its menu on them
    // itself (companionmenu.h), and the name goes to whoever that menu is on
    const Entity menuOn = fmMenuOn();
    Entity e = g_fnFocus.valid() ? g_fnFocus : menuOn.valid() ? menuOn : g_fnLook;
    const char* name = fnNameOf(e);
    if (!name || goneEnt(e) || !ENTITY::DOES_ENTITY_EXIST(e) || pedProtected(e)) {
        if (g_fnFocus.valid()) {
            if (!name && fnNew(3)) logLine("ViceNet: focus name, somebody in focus has no name from ViceNet.exe");
            if (name && fnNew(4)) logLine("ViceNet: focus name, somebody in focus is gone or needed by the story: the game's own word");
        }
        if (g_fnOn.valid()) fnClear();
        return;
    }
    const bool same = g_fnOn == e && streq(g_fnWord, name);
    if (same && now - g_fnAt < FN_AGAIN_MS) return;
    alignas(16) uint64_t type[8] = {};
    const uint32_t word = nativeOk(N_WORD) ? vh::invoke<uint32_t>(N_WORD, e) : 0;
    const uint32_t gave = nativeOk(N_NAME_LABEL) ? vh::invoke<uint32_t>(N_NAME_LABEL, e, reinterpret_cast<Any>(type)) : 0;
    // (2.5.13) down, the game can stop giving their word while the menu still shows it ("TOURIST"): the last one it gave for
    // this person keeps the name
    uint32_t w0 = word, g0 = gave;
    // (only when it gives neither: a word that changes to another, or a name text that goes, is the game's change to follow)
    if (!(g_fnKeepE == e)) { g_fnKeepE = e; g_fnKeep[0] = g_fnKeep[1] = 0; }
    const uint32_t theirs = g_fnTold == e && word == g_fnBy ? 0 : word;  // the text we chose for them isn't the game's word
    if (theirs || gave) { g_fnKeep[0] = theirs; g_fnKeep[1] = gave; }
    else { if (g_fnKeep[0]) w0 = g_fnKeep[0]; g0 = g_fnKeep[1]; }
    uint32_t own[FN_OWN] = {w0, g0 == w0 ? 0 : g0};
    for (uint32_t w : FN_WORDS) for (uint32_t& o : own) if (w == o) o = 0;  // has its place already
    for (int k = 0; k < FN_OWN; ++k) if (own[k] != g_fnOwn[k]) fnBack(FN_WORDS_N + k);  // both back before either is set
    for (int k = 0; k < FN_OWN; ++k) g_fnOwn[k] = own[k];
    g_fnOn = e; g_fnAt = now; scpy(g_fnWord, name, sizeof g_fnWord);
    int in = 0;
    for (int i = 0; i < FN_WORDS_N + FN_OWN; ++i) {
        if (!fnText(i)) continue;
        if (!(same && g_fnIn[i])) {
            if (vh::invoke<bool>(g_nSetLabel, fnText(i), reinterpret_cast<Any>(g_fnWord))) g_fnIn[i] = true;
            else fnBack(i);  // not the last person's name on this one
        }
        in += g_fnIn[i];
    }
    const bool ours = g_fnTold == e && word == g_fnBy;
    fnTell(e, word);
    fnSay(ours ? 0 : word, gave, uint32_t(type[0]), in);
}
