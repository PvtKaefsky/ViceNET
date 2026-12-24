// The bag on the back changes hands. "bag_handover take": the player gives theirs to p; "bag_handover give": p gives it back.
// By the game's own hand-over (way 3, at the end of this file). When the game says no, nothing happens and the player is told;
// only a bag made after a reload is then put on the player's back without a clip, so that it is never stuck.
// Replies {"t":"bag","id":p,"dir":"take|give","ok":..,"why":..}. Included inside vicenet.cpp, after handover.h.
constexpr uint64_t N_BAG_RELEASE = 0xE7140EE413B80B9Full, N_BAG_CARRY_TASK = 0x0CA3380A0F4B08A6ull,
                   N_BAG_REQ_CONFIG = 0xB91E61D3008BA4FCull, N_BAG_CONFIG_LOADED = 0x7B5833A6470AD5C0ull;
constexpr uint32_t BAG_CONFIG = 0xF381087Cu, BAG_SLOT = 0x831E3BE5u;
constexpr uint32_t BAG_RECV_DICT = 0x50092F87u;  // receive@...@back@rh
constexpr uint32_t BAG_ENTER = 0xAF031548u, BAG_BASE = 0xBEA50DDFu;            // front_rf_enter, front_rf_base
constexpr uint64_t BAG_CHECK_MS = 1500;
constexpr float BAG_NEAR_M = 4.f;

struct BagJob {
    bool active = false, take = false;
    int phase = 0;  // 10 to 13: bagNativeTick
    Entity npc, giver, recv, obj;
    uint64_t t0 = 0;
    int clip = 0, tries = 0;
};
BagJob g_bag;
const char* bagNativeStart();      // asks for the game's own hand-over; why not, or nullptr
void bagNativeTick(uint64_t now);  // phases 10 to 13
void bagNativeOff();

// What is in the bag. The game keeps neither the bag nor its contents in the save while someone else holds it, so the
// contents are read when the player hands the bag over (the reply's "items") and ViceNet.exe keeps them with that person. When
// they hand it back ("give <hash>:<how many> ..."), whatever of those is not in a bag made after a reload is made in it, by the
// add-item command of the game's own scripts, given an object of the shape they pass.
// A bag's contents sit in slot E2F17C38 under the bag item; the item of a carried bag in 4161789E (picked up) or 2A0DE6F6 (made).
// Other things can be a Stash Bag item in some other slot: those are left alone.
constexpr uint32_t BAG_ITEM = 0x970D49AEu, BAG_CONTENT_SLOT = 0xE2F17C38u, BAG_CARRY_SLOT = 0x4161789Eu, BAG_MADE_SLOT = 0x2A0DE6F6u;
constexpr uint64_t N_SET_ITEM_FOR_ENTITY = 0x9B10D2F10DC7C11Eull, N_CHAR_ROOT_GUID = 0x3A4F8A203A40DC55ull;
uint64_t g_nItemData;
constexpr uint64_t N_INV_ADD_SCRIPT = 0x89A26B655BE4EE2Cull, N_INV_OF_PED = 0x5C09919CEC2DCB5Dull,
                   N_INV_QTY_OF = 0x0368842118780FA2ull, BAG_FILL_MS = 3000;
struct BagThing { uint32_t h; int32_t q; uint8_t g[16]; };
BagThing g_bagRead[16], g_bagWant[16];
Entity g_bagMadeObj[8]; int g_bagMadeN;  // bags made after a reload
bool g_bagFromMade;
bool bagWasMade(const Entity& o) { for (int i = 0; i < 8; ++i) if (g_bagMadeObj[i].valid() && g_bagMadeObj[i] == o) return true; return false; }
int g_bagReadN, g_bagWantN;
uint64_t g_nGuidOf, g_nKidsN, g_nKidAt; bool g_bagInvLooked;
bool bagInvNatives() {
    if (!g_bagInvLooked) {
        g_bagInvLooked = true;
        g_nGuidOf = resolveName("INVENTORY::INVENTORY_GET_GUID_FROM_ITEMID");
        g_nKidsN = resolveName("INVENTORY::INVENTORY_GET_CHILDREN_IN_SLOT_COUNT");
        g_nKidAt = resolveName("INVENTORY::_INVENTORY_GET_CHILDREN_IN_SLOT_ITEM");
    }
    return g_nGuidOf && g_nKidsN && g_nKidAt;
}
// The player can own two bag items: the bag they carry, and one left from before a reload, with no bag to be seen. Asked by slot,
// the old one can come first. So both are noted when it starts (bagNote); given away is the one that is gone at the end, given
// back the one that is new.
constexpr int BAG_MAX = 6;
struct BagSeen { bool on; uint8_t g[16]; BagThing in[16]; int n; };
BagSeen g_bagSeen[BAG_MAX];
bool g_bagLinkOn; uint8_t g_bagLink[16];  // the bag item the plugin itself linked to the bag on the player's back
constexpr uint32_t BAG_SLOTS[2] = {BAG_CARRY_SLOT, BAG_MADE_SLOT};
bool bagSameId(const uint8_t* a, const uint8_t* b) { for (int i = 0; i < 16; ++i) if (a[i] != b[i]) return false; return true; }
bool bagReadItem(int inv, const uint8_t* guid);
// every bag item of the player's in those two slots (asked by slot the game names only the first: the others are its neighbours)
int bagAll(int inv, uint8_t (&all)[BAG_MAX][16]) {
    int n = 0;
    auto add = [&](const uint8_t* g) { for (int i = 0; i < n; ++i) if (bagSameId(all[i], g)) return; if (n < BAG_MAX) memcpy(all[n++], g, 16); };
    if (!g_nItemData) g_nItemData = resolveName("INVENTORY::INVENTORY_GET_INVENTORY_ITEM");
    for (uint32_t sl : BAG_SLOTS) {
        alignas(16) uint8_t zero[64] = {}, out[64] = {}, d[256] = {}, up[64] = {};
        if (!vh::invoke<bool>(g_nGuidOf, inv, reinterpret_cast<Any>(zero), BAG_ITEM, sl, reinterpret_cast<Any>(out))) continue;
        add(out);
        if (!g_nItemData || !vh::invoke<bool>(g_nItemData, inv, reinterpret_cast<Any>(out), reinterpret_cast<Any>(d), TRUE)) continue;
        memcpy(up, d + 0x14, 16);  // what it hangs from
        int kids = vh::invoke<int>(g_nKidsN, inv, reinterpret_cast<Any>(up), sl);
        for (int i = 0; i < kids && i < 16; ++i) {
            alignas(16) uint8_t k[128] = {};
            uint32_t h;
            if (!vh::invoke<bool>(g_nKidAt, inv, reinterpret_cast<Any>(up), sl, i, reinterpret_cast<Any>(k))) continue;
            memcpy(&h, k + 16, 4);
            if (h == BAG_ITEM) add(k);
        }
    }
    return n;
}
void bagNote() {
    for (auto& s : g_bagSeen) s = BagSeen{};
    if (!bagInvNatives()) return;
    int inv = vh::invoke<int>(N_INV_OF_PED, PLAYER::PLAYER_PED_ID());
    uint8_t all[BAG_MAX][16]; int had = bagAll(inv, all);
    for (int i = 0; i < had; ++i) {
        BagSeen& s = g_bagSeen[i];
        memcpy(s.g, all[i], 16); s.on = true;
        bagReadItem(inv, s.g);
        s.n = g_bagReadN;
        for (int k = 0; k < s.n; ++k) s.in[k] = g_bagRead[k];
    }
    g_bagReadN = 0;
}
// after the player gave a bag away: what was in it, into g_bagRead
void bagGivenRead() {
    g_bagReadN = 0;
    if (!bagInvNatives()) return;
    int inv = vh::invoke<int>(N_INV_OF_PED, PLAYER::PLAYER_PED_ID());
    uint8_t all[BAG_MAX][16]; int now = bagAll(inv, all);
    int had = 0, gone = 0; const BagSeen* it = nullptr; const BagSeen* one = nullptr;
    for (const BagSeen& s : g_bagSeen) {
        if (!s.on) continue;
        ++had; one = &s;
        bool still = false;
        for (int k = 0; k < now; ++k) if (bagSameId(all[k], s.g)) still = true;
        if (!still) { ++gone; it = &s; }
    }
    if (gone != 1) it = had == 1 ? one : nullptr;
    if (!it && g_bagLinkOn) for (const BagSeen& s : g_bagSeen) if (s.on && bagSameId(s.g, g_bagLink)) it = &s;  // that one stays in the list
    g_bagLinkOn = false;
    char m[160]; scpy(m, "ViceNet: bag: of the player's bag items ", sizeof m); appendU(m, sizeof m, uint64_t(had)); appendS(m, sizeof m, ", gone ");
    appendU(m, sizeof m, uint64_t(gone)); appendS(m, sizeof m, it ? "" : ": no telling what was in it"); logLine(m);
    if (!it) return;
    g_bagReadN = it->n;
    for (int k = 0; k < it->n; ++k) g_bagRead[k] = it->in[k];
}
// the bag item that wasn't there when the hand-over began: the one that came back, or was made for it
bool bagNewItem(int inv, uint8_t* g) {
    uint8_t all[BAG_MAX][16]; int now = bagAll(inv, all);
    for (int k = 0; k < now; ++k) {
        bool known = false;
        for (const BagSeen& s : g_bagSeen) if (s.on && bagSameId(s.g, all[k])) known = true;
        if (!known) { memcpy(g, all[k], 16); return true; }
    }
    return false;
}
// the bag item that came to the player and what is in it (into g_bagRead); false = no such item
bool bagReadPlayer(int* invOut, uint8_t* guidOut) {
    g_bagReadN = 0;
    if (!bagInvNatives()) return false;
    Entity me = PLAYER::PLAYER_PED_ID();
    int inv = vh::invoke<int>(N_INV_OF_PED, me);
    alignas(16) uint8_t g[64] = {};
    if (!bagNewItem(inv, g)) {
        logLine("ViceNet: bag read: no bag item came to the player (older ones left aside)");
        return false;
    }
    if (invOut) *invOut = inv;
    if (guidOut) memcpy(guidOut, g, 16);
    return bagReadItem(inv, g);
}
bool bagReadItem(int inv, const uint8_t* guid) {
    g_bagReadN = 0;
    alignas(16) uint8_t g[64] = {}; memcpy(g, guid, 16);
    int n = vh::invoke<int>(g_nKidsN, inv, reinterpret_cast<Any>(g), BAG_CONTENT_SLOT);
    if (n > 16) n = 16;
    for (int i = 0; i < n; ++i) {
        alignas(16) uint8_t d[128] = {};
        if (!vh::invoke<bool>(g_nKidAt, inv, reinterpret_cast<Any>(g), BAG_CONTENT_SLOT, i, reinterpret_cast<Any>(d))) continue;
        uint32_t h; int32_t q; memcpy(&h, d + 16, 4); memcpy(&q, d + 48, 4);
        if (!h || q <= 0) continue;
        if (g_bagReadN < 16) { BagThing b{h, q, {}}; memcpy(b.g, d, 16); g_bagRead[g_bagReadN++] = b; }  // one per stack
    }
    {
        char m[200]; scpy(m, "ViceNet: bag read: ", sizeof m); appendU(m, sizeof m, uint64_t(n)); appendS(m, sizeof m, " things:");
        for (int k = 0; k < g_bagReadN; ++k) { appendS(m, sizeof m, " "); appendHex(m, sizeof m, g_bagRead[k].h); appendS(m, sizeof m, "x"); appendU(m, sizeof m, uint64_t(g_bagRead[k].q)); }
        logLine(m);
    }
    return true;
}
// the game's add-item command, given an object of the shape its scripts pass: (vtable whose +0x10 is the type
// D21B3990DF027728; at +8: +0 reason (0 is refused), +0x1C item, +0x20 quantity, +0x24 parent GUID, +0x34 slot)
bool bagAddItem(int inv, uint32_t item, int qty, const uint8_t* parent, uint32_t slot) {
    alignas(16) static uint64_t vt[4];
    vt[2] = 0xD21B3990DF027728ull;
    alignas(16) static uint8_t obj[0x80];
    memset(obj, 0, sizeof obj);
    *reinterpret_cast<uint64_t**>(obj) = vt;
    uint8_t* d = obj + 8;
    uint32_t reason = 1;
    memcpy(d + 0x00, &reason, 4); memcpy(d + 0x1C, &item, 4); memcpy(d + 0x20, &qty, 4);
    memcpy(d + 0x24, parent, 16); memcpy(d + 0x34, &slot, 4);
    int tx = 0;
    __try { tx = vh::invoke<int>(N_INV_ADD_SCRIPT, inv, reinterpret_cast<Any>(obj)); } __except (1) { tx = 0; }
    return tx != 0;
}
// a bag that just landed on the player: make what of g_bagWant is missing from it
void bagItemMakeBegin();
void bagFillReport(bool ok);
void bagFill() {
    int inv = 0; alignas(16) uint8_t g[16] = {};
    if (!g_bagWantN && !g_bagFromMade) return;
    if (!bagReadPlayer(&inv, g)) {  // a bag made after a reload brings no bag item: one is made for it first
        bagItemMakeBegin();
        return;
    }
    if (g_bagFromMade) {  // a remade bag: linked to the bag item (left from a reload, or just made)
        Entity c = vh::invoke<Entity>(N_CARRYING, PLAYER::PLAYER_PED_ID());
        alignas(16) uint8_t lg[64] = {}; memcpy(lg, g, 16);
        if (c.valid() && ENTITY::DOES_ENTITY_EXIST(c)) { vh::invoke<void>(N_SET_ITEM_FOR_ENTITY, inv, c, reinterpret_cast<Any>(lg)); logLine("ViceNet: bag fill: the bag on the back is linked to the bag item"); }
    }
    int made = 0;
    for (int i = 0; i < g_bagWantN; ++i) {
        int have = 0;
        for (int k = 0; k < g_bagReadN; ++k) if (g_bagRead[k].h == g_bagWant[i].h) have += g_bagRead[k].q;
        int miss = g_bagWant[i].q - have;
        bool ok = miss > 0 && bagAddItem(inv, g_bagWant[i].h, miss, g, BAG_CONTENT_SLOT);
        if (ok) ++made;
        char m[160]; scpy(m, "ViceNet: bag fill: item ", sizeof m); appendHex(m, sizeof m, g_bagWant[i].h);
        appendS(m, sizeof m, " wanted "); appendU(m, sizeof m, uint64_t(g_bagWant[i].q));
        appendS(m, sizeof m, ", in the bag "); appendU(m, sizeof m, uint64_t(have));
        appendS(m, sizeof m, miss > 0 ? (ok ? ", made the rest" : ", the game refused it") : ", nothing to make");
        logLine(m);
    }
    char m[120]; scpy(m, "ViceNet: the bag is back; kinds of things made in it: ", sizeof m); appendU(m, sizeof m, uint64_t(made));
    logLine(m);
    bagFillReport(true);
}
uint32_t bagHex(const char*& c) {
    uint32_t v = 0;
    for (;; ++c) {
        char ch = *c;
        if (ch >= '0' && ch <= '9') v = v * 16 + uint32_t(ch - '0');
        else if (ch >= 'a' && ch <= 'f') v = v * 16 + uint32_t(ch - 'a' + 10);
        else if (ch >= 'A' && ch <= 'F') v = v * 16 + uint32_t(ch - 'A' + 10);
        else break;
    }
    return v;
}
// "give 961ede90:2 c4068de5:1" -> g_bagWant
void bagParseWant(const char* arg) {
    g_bagWantN = 0;
    const char* c = arg;
    while (*c && *c != ' ') ++c;
    while (*c && g_bagWantN < 16) {
        while (*c == ' ') ++c;
        if (!*c) break;
        uint32_t h = bagHex(c);
        int32_t q = 0;
        if (*c == ':') { ++c; while (*c >= '0' && *c <= '9') q = q * 10 + (*c++ - '0'); }
        if (h && q > 0) g_bagWant[g_bagWantN++] = BagThing{h, q > 9999 ? 9999 : q, {}};
        while (*c && *c != ' ') ++c;
    }
}
// A bag made after a reload lands on the player with no inventory item at all, so its contents have nowhere to go. The bag item
// is made (the add, parent empty; if that does not land, under the character's root), the bag the player carries is linked to it
// (INVENTORY::_SET_ITEM_FOR_ENTITY), and then it is filled. ViceNet.exe forgets what was in it only when this says it worked
// ("bagfill").
struct BagItemMake { bool active = false; int stage = 0; uint64_t t0 = 0; Entity npc; bool report = false; };
BagItemMake g_bim;
void bagFillReport(bool ok) {
    if (!g_bim.report && !g_bag.npc.valid()) return;
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("bagfill"); o.key("id"); o.id(g_bim.report ? g_bim.npc : g_bag.npc); o.kb("ok", ok); o.ch('}');
    sendLine();
    g_bim.report = false;
}
bool bagFindCarried(int inv, uint8_t* g) { return bagNewItem(inv, g); }
bool bagLinkTo(int inv, const uint8_t* g) {
    Entity c = vh::invoke<Entity>(N_CARRYING, PLAYER::PLAYER_PED_ID());
    if (!c.valid() || !ENTITY::DOES_ENTITY_EXIST(c)) return false;
    alignas(16) uint8_t lg[64] = {}; memcpy(lg, g, 16);
    vh::invoke<void>(N_SET_ITEM_FOR_ENTITY, inv, c, reinterpret_cast<Any>(lg));
    memcpy(g_bagLink, g, 16); g_bagLinkOn = true;
    return true;
}
// A reload can put the item of a bag someone holds back into the player's inventory. If one there holds just what they were
// given, it is that bag: linked, and nothing is made a second time.
bool bagSameThings(const BagSeen& s) {
    auto sum = [](const BagThing* t, int n, uint32_t h) { int q = 0; for (int i = 0; i < n; ++i) if (t[i].h == h) q += t[i].q; return q; };
    if (!g_bagWantN || !s.n) return false;
    for (int i = 0; i < g_bagWantN; ++i) if (sum(g_bagWant, g_bagWantN, g_bagWant[i].h) != sum(s.in, s.n, g_bagWant[i].h)) return false;
    for (int i = 0; i < s.n; ++i) if (sum(g_bagWant, g_bagWantN, s.in[i].h) != sum(s.in, s.n, s.in[i].h)) return false;
    return true;
}
void bagItemMakeBegin() {
    if (!bagInvNatives()) { bagFillReport(false); return; }
    Entity me = PLAYER::PLAYER_PED_ID();
    int inv = vh::invoke<int>(N_INV_OF_PED, me);
    for (const BagSeen& s : g_bagSeen) if (s.on && bagSameThings(s) && bagLinkTo(inv, s.g)) {
        logLine("ViceNet: bag item: the very bag was still in the inventory: linked to the one on the player's back");
        g_bagFromMade = false;
        bagFillReport(true);
        return;
    }
    alignas(16) uint8_t zero[16] = {};
    bool sent = bagAddItem(inv, BAG_ITEM, 1, zero, BAG_CARRY_SLOT);
    logLine(sent ? "ViceNet: bag item: asked for one (empty parent, carried slot)" : "ViceNet: bag item: the game refused the first way");
    g_bim.active = true; g_bim.stage = 1; g_bim.t0 = nowMs(); g_bim.npc = g_bag.npc; g_bim.report = true;
}
void bagItemMakeTick(uint64_t now) {
    if (!g_bim.active || now - g_bim.t0 < 2500) return;
    Entity me = PLAYER::PLAYER_PED_ID();
    int inv = vh::invoke<int>(N_INV_OF_PED, me);
    alignas(16) uint8_t g[16] = {};
    if (!bagFindCarried(inv, g)) {
        if (g_bim.stage == 1) {  // the second way: under the character's root
            alignas(16) uint8_t root[64] = {};
            vh::invoke<bool>(N_CHAR_ROOT_GUID, inv, reinterpret_cast<Any>(root));
            bool sent = bagAddItem(inv, BAG_ITEM, 1, root, BAG_CARRY_SLOT);
            logLine(sent ? "ViceNet: bag item: asked for one under the character's root" : "ViceNet: bag item: the game refused the second way");
            g_bim.stage = 2; g_bim.t0 = now;
            return;
        }
        logLine("ViceNet: bag item: none came; the record is kept");
        g_bim.active = false;
        bagFillReport(false);
        return;
    }
    g_bim.active = false;
    if (bagLinkTo(inv, g)) logLine("ViceNet: bag item: made and linked to the bag on the player's back");
    else logLine("ViceNet: bag item: made, but the player carries nothing to link it to");
    g_bagFromMade = false;  // linked already
    bagFill();  // now it finds the item and fills it, then reports
}
void bagReply(bool ok, const char* why) {
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("bag"); o.key("id"); o.id(g_bag.npc); o.key("dir"); o.str(g_bag.take ? "take" : "give");
    o.kb("ok", ok); o.key("why"); o.str(why ? why : "");
    if (g_bag.take && ok) {  // what was in it, for ViceNet.exe's record
        o.key("items"); o.ch('[');
        for (int i = 0; i < g_bagReadN; ++i) {
            if (i) o.ch(',');
            o.ch('{'); o.key("h"); o.ch('"'); o.hex(g_bagRead[i].h, 8); o.ch('"'); o.ki("q", g_bagRead[i].q); o.ch('}');
        }
        o.ch(']');
    }
    o.ch('}');
    sendLine();
    char m[160]; scpy(m, "ViceNet: bag hand-over (", sizeof m); appendS(m, sizeof m, g_bag.take ? "take" : "give");
    appendS(m, sizeof m, "): "); appendS(m, sizeof m, ok ? "done" : "not done: "); if (!ok && why) appendS(m, sizeof m, why);
    logLine(m);
}
void bagPlay(const Entity& ped, uint32_t dict, uint32_t clip) {
    static AnimBlock k;
    memset(k.b, 0, sizeof(k.b));
    auto u32 = [&](int off, uint32_t v) { memcpy(k.b + off, &v, 4); };
    auto f32 = [&](int off, float v) { memcpy(k.b + off, &v, 4); };
    u32(0x08, dict); u32(0x0C, clip); f32(0x14, 1.f); f32(0x18, 1.f);
    u32(0x1C, joaat("bonemask_upperonly"));  // the legs keep standing
    f32(0x20, 0.2f); f32(0x24, 0.2f); f32(0x50, 0.2f);
    u32(0x28, 0xFFFFFFFFu);
    u32(0x38, 2u);  // hold the last frame
    u32(0x40, 1u);
    vh::invoke<void>(N_SCRIPTED_ANIM, ped, reinterpret_cast<Any>(&k));
}
void bagStopClips() {  // the receiver's arm
    const Entity& p = g_bag.recv;
    if (!g_bag.clip || !p.valid() || !ENTITY::DOES_ENTITY_EXIST(p)) return;
    vh::invoke<void>(N_STOP_ANIM, p, BAG_RECV_DICT, BAG_ENTER, 0.25f); vh::invoke<void>(N_STOP_ANIM, p, BAG_RECV_DICT, BAG_BASE, 0.25f);
}
void bagEnd(bool ok, const char* why) {
    bagNativeOff();
    bagStopClips();
    if (ok && g_bag.take) bagGivenRead();
    bagReply(ok, why);
    g_bag.active = false;
}
void bagStart(const Entity& p, const char* arg) {
    g_bag.npc = p; g_bag.take = !sstarts(arg, "give");
    g_bagReadN = 0; g_bagWantN = 0;
    if (!g_bag.take && arg) bagParseWant(arg);
    if (g_bag.active) { bagReply(false, "a bag is already changing hands"); return; }
    static const uint64_t need[] = {N_BAG_RELEASE, N_BAG_CARRY_TASK, N_BAG_REQ_CONFIG, N_BAG_CONFIG_LOADED, N_CARRYING,
                                    N_SCRIPTED_ANIM, N_STOP_ANIM, N_REQ_DICT, N_DICT_LOADED};
    for (uint64_t h : need) if (!nativeOk(h)) { bagReply(false, "the game's carry natives are missing"); return; }
    Entity me = PLAYER::PLAYER_PED_ID();
    if (!p.valid() || !ENTITY::DOES_ENTITY_EXIST(p) || pedProtected(p) || PED::IS_PED_DEAD_OR_DYING(p, TRUE)) { bagReply(false, "they are not here"); return; }
    if (PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE) || PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE)) { bagReply(false, "not on foot"); return; }
    if (g_pair.active) { bagReply(false, "busy with a paired animation"); return; }
    Vector3 a = ENTITY::GET_ENTITY_COORDS(me, FALSE), b = ENTITY::GET_ENTITY_COORDS(p, FALSE);
    float dx = a.x - b.x, dy = a.y - b.y, dz = a.z - b.z;
    if (dx * dx + dy * dy + dz * dz > BAG_NEAR_M * BAG_NEAR_M) { bagReply(false, "too far apart to hand it over"); return; }
    g_bag.giver = g_bag.take ? me : p;
    g_bag.recv = g_bag.take ? p : me;
    Entity o = vh::invoke<Entity>(N_CARRYING, g_bag.giver);
    if (!o.valid() || !ENTITY::DOES_ENTITY_EXIST(o) || ENTITY::IS_ENTITY_A_PED(o)) {
        bagReply(false, g_bag.take ? "the player carries no bag" : "they carry no bag");
        return;
    }
    if (Entity r = vh::invoke<Entity>(N_CARRYING, g_bag.recv); r.valid() && ENTITY::DOES_ENTITY_EXIST(r)) {
        bagReply(false, g_bag.take ? "they already carry something" : "the player already carries something");
        return;
    }
    g_bag.obj = o;
    g_bagFromMade = !g_bag.take && bagWasMade(o);
    bagNote();  // the player's bag items and what is in them, before anything moves
    vh::invoke<void>(N_REQ_DICT, BAG_RECV_DICT);
    vh::invoke<void>(N_BAG_REQ_CONFIG, BAG_CONFIG, g_bag.recv);
    g_bag.clip = g_bag.tries = 0;
    if (const char* no = bagNativeStart()) { bagReply(false, no); return; }
    g_bag.phase = 10; g_bag.t0 = nowMs(); g_bag.active = true;
}
void bagTick(uint64_t now) {
    if (!g_bag.active) return;
    BagJob& g = g_bag;
    auto out = [](const Entity& e) { return !ENTITY::DOES_ENTITY_EXIST(e) || PED::IS_PED_DEAD_OR_DYING(e, TRUE); };
    bool gone = out(g.giver) || out(g.recv);
    if (gone || PED::IS_PED_IN_ANY_VEHICLE(g.giver, FALSE, FALSE, FALSE) || PED::IS_PED_IN_ANY_VEHICLE(g.recv, FALSE, FALSE, FALSE)) {
        Entity c = out(g.recv) ? Entity{} : vh::invoke<Entity>(N_CARRYING, g.recv);
        bool got = c.valid() && c == g.obj;  // they had it already: it did change hands
        bagEnd(got, got ? "" : "stopped: someone left, got in a car or went down");
        return;
    }
    bagNativeTick(now);
}

// The bag outlives the person who holds it: a person who is let go or removed takes theirs along, contents and all. So before
// that (bagLeave) the bag is let go by the game's own release (the contents go into it), detached, and kept, hidden and still,
// as a mission object. When that person is in the world again (PBAGOF for them, also a new ped of theirs) it is put back on
// them. Of someone ViceNet won't know again it goes to the player. A bag of their own is none of ours. Kept only while the game
// runs: a reload starts from the save.
struct BagPerson { Entity ped; char id[24]; uint64_t until; };
BagPerson g_bagPeople[16];  // who holds the player's bag, said by ViceNet.exe every few seconds
struct BagStash { Entity obj; char id[24]; Entity to; int tries; uint64_t at; bool toPlayer; };
BagStash g_bagStash[8];

void bagHide(const Entity& o, bool hide) {
    ENTITY::SET_ENTITY_VISIBLE(o, hide ? FALSE : TRUE);
    if (hide) { ENTITY::SET_ENTITY_COLLISION(o, FALSE, FALSE, FALSE); ENTITY::FREEZE_ENTITY_POSITION(o, TRUE); }
    else { ENTITY::FREEZE_ENTITY_POSITION(o, FALSE); ENTITY::SET_ENTITY_COLLISION(o, TRUE, TRUE, TRUE); }
}
void bagLeave(const Entity& p) {
    if (!p.valid() || !nativeOk(N_CARRYING) || !nativeOk(N_BAG_RELEASE) || !nativeOk(N_BAG_CARRY_TASK)) return;
    Entity me = PLAYER::PLAYER_PED_ID();
    if (p == me || !ENTITY::DOES_ENTITY_EXIST(p)) return;
    Entity o = vh::invoke<Entity>(N_CARRYING, p);
    if (!o.valid() || !ENTITY::DOES_ENTITY_EXIST(o) || ENTITY::IS_ENTITY_A_PED(o)) return;
    if (g_bag.active && (g_bag.obj == o)) return;  // changing hands right now: that job ends it
    const BagPerson* who = nullptr;
    for (auto& x : g_bagPeople) if (x.ped.valid() && x.ped == p) who = &x;
    if (!who) return;
    BagStash* s = nullptr;
    for (auto& x : g_bagStash) if (!x.obj.valid() || !ENTITY::DOES_ENTITY_EXIST(x.obj)) { s = &x; break; }
    if (!s) { logLine("ViceNet: bag kept: no room for another, left with them"); return; }
    *s = BagStash{};
    scpy(s->id, who->id, sizeof s->id);
    Entity r = o;
    vh::invoke<void>(N_BAG_RELEASE, reinterpret_cast<Any>(&r), FALSE);  // the contents go into the bag
    if (ENTITY::IS_ENTITY_ATTACHED(o)) ENTITY::DETACH_ENTITY(o, FALSE, FALSE);
    ENTITY::SET_ENTITY_AS_MISSION_ENTITY(o, TRUE, TRUE);
    bagHide(o, true);
    s->obj = o;
    if (!s->id[0]) { s->toPlayer = true; s->to = me; vh::invoke<void>(N_BAG_REQ_CONFIG, BAG_CONFIG, me); }
    char m[120]; scpy(m, "ViceNet: bag kept while its holder is away", sizeof m);
    if (s->id[0]) { appendS(m, sizeof m, " ("); appendS(m, sizeof m, s->id); appendS(m, sizeof m, ")"); } else appendS(m, sizeof m, ": it goes to the player");
    logLine(m);
}
// PBAGOF for a person: their kept bag, if any, goes back on them
void bagBackTo(const Entity& p, const char* id, size_t n) {
    for (auto& x : g_bagStash) {
        if (!x.obj.valid() || x.toPlayer || slen(x.id) != n) continue;
        bool same = true;
        for (size_t i = 0; same && i < n; ++i) same = x.id[i] == id[i];
        if (!same || (x.to == p)) continue;
        x.to = p; x.tries = 0; x.at = 0;
        vh::invoke<void>(N_BAG_REQ_CONFIG, BAG_CONFIG, p);
    }
}
void bagStashTick(uint64_t now) {
    Entity me = PLAYER::PLAYER_PED_ID();
    for (auto& x : g_bagStash) {
        if (!x.obj.valid()) continue;
        if (!ENTITY::DOES_ENTITY_EXIST(x.obj)) { logLine("ViceNet: a kept bag is gone"); x = BagStash{}; continue; }
        if (!x.to.valid() || now < x.at) continue;
        if (!ENTITY::DOES_ENTITY_EXIST(x.to) || PED::IS_PED_DEAD_OR_DYING(x.to, TRUE)) { x.to = x.toPlayer ? me : Entity{}; continue; }
        if (PED::IS_PED_IN_ANY_VEHICLE(x.to, FALSE, FALSE, FALSE)) { x.at = now + 1000; continue; }
        Entity c = vh::invoke<Entity>(N_CARRYING, x.to);
        if (c != x.obj && x.tries > 0) bagHide(x.obj, true);  // the last try didn't take: not left lying there
        if (c == x.obj) { logLine("ViceNet: a kept bag is back on its holder"); x = BagStash{}; continue; }
        if (c.valid() && ENTITY::DOES_ENTITY_EXIST(c)) { x.at = now + 3000; continue; }  // their back is taken: later
        if (!vh::invoke<bool>(N_BAG_CONFIG_LOADED, BAG_CONFIG, x.to)) { vh::invoke<void>(N_BAG_REQ_CONFIG, BAG_CONFIG, x.to); x.at = now + 250; continue; }
        if (x.tries >= 6) { x.at = now + 30000; x.tries = 0; continue; }  // the game keeps saying no: try again later
        Vector3 at = ENTITY::GET_ENTITY_COORDS(x.to, FALSE);
        ENTITY::SET_ENTITY_COORDS(x.obj, at, FALSE, FALSE, FALSE, FALSE, 0.f);
        bagHide(x.obj, false);
        vh::invoke<void>(N_BAG_CARRY_TASK, x.obj, BAG_CONFIG, x.to, BAG_SLOT, 0);
        ++x.tries; x.at = now + 1500;
    }
}

// After a reload: a person who holds the player's bag but carries nothing and has none kept for them gets one on their back
// again: an empty one of the same model, made with VISE::_CREATE_OBJECT (no handle: found again at the spot), put on them by the
// code above. Handing it back is the usual "give".
constexpr uint64_t BAG_MODEL = 0xCC8B2EC5037E818Dull, N_BAG_CLOSEST_OBJ = 0xB6C9BC961EBC05DDull;
constexpr uint64_t BAG_MAKE_WAIT_MS = 10000, BAG_MAKE_AGAIN_MS = 60000;
struct BagMake { char id[24]; Entity to; Vector3 at; uint64_t until, next; bool asked; };
BagMake g_bagMake[4];
uint64_t g_nVCreateObj; bool g_bagObjLooked;

bool bagIdIs(const char* have, const char* id, size_t n) {
    if (slen(have) != n) return false;
    for (size_t i = 0; i < n; ++i) if (have[i] != id[i]) return false;
    return true;
}
void bagWant(const Entity& p, const char* id, size_t n) {
    if (!n || n >= 24) return;
    for (auto& x : g_bagStash) if (x.obj.valid() && bagIdIs(x.id, id, n)) return;  // their real one is kept: it comes back
    for (auto& x : g_bagMake) if (x.id[0] && bagIdIs(x.id, id, n)) {
        if (x.asked) x.to = p;
        if (x.asked || nowMs() < x.next) return;
        x.id[0] = 0;  // an old try: start again
    }
    if (g_bag.active && (g_bag.giver == p || g_bag.recv == p)) return;
    if (!nativeOk(N_CARRYING) || !ENTITY::DOES_ENTITY_EXIST(p) || PED::IS_PED_DEAD_OR_DYING(p, TRUE)) return;
    if (PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE)) return;
    if (Entity c = vh::invoke<Entity>(N_CARRYING, p); c.valid() && ENTITY::DOES_ENTITY_EXIST(c)) return;  // they carry one
    if (!g_bagObjLooked) { g_bagObjLooked = true; g_nVCreateObj = resolveName("VISE::_CREATE_OBJECT"); }
    if (!g_nVCreateObj) return;
    BagMake* s = nullptr;
    for (auto& x : g_bagMake) if (!x.id[0]) { s = &x; break; }
    if (!s) return;
    *s = BagMake{};
    memcpy(s->id, id, n); s->id[n] = 0;
    s->to = p;
    s->at = ENTITY::GET_ENTITY_COORDS(p, FALSE); s->at.z += 1.2f;  // a still object hangs where it is made: off the ground
    int r = vh::invoke<int>(g_nVCreateObj, BAG_MODEL, s->at, FALSE);
    uint64_t now = nowMs();
    if (r != 1) { s->next = now + BAG_MAKE_AGAIN_MS; logLine("ViceNet: a bag for someone who holds one: the game didn't take the request"); return; }
    s->asked = true; s->until = now + BAG_MAKE_WAIT_MS;
    char m[120]; scpy(m, "ViceNet: ", sizeof m); appendS(m, sizeof m, s->id); appendS(m, sizeof m, " holds the player's bag: making one for their back"); logLine(m);
}
void bagMakeTick(uint64_t now) {
    for (auto& x : g_bagMake) {
        if (!x.id[0] || !x.asked) continue;
        Entity o = vh::invoke<Entity>(N_BAG_CLOSEST_OBJ, x.at, 0.5f, BAG_MODEL, FALSE, FALSE, FALSE);
        bool taken = false;
        if (o.valid() && ENTITY::DOES_ENTITY_EXIST(o))
            for (auto& k : g_bagStash) if (k.obj == o) taken = true;
        if (o.valid() && ENTITY::DOES_ENTITY_EXIST(o) && !taken) {
            BagStash* k = nullptr;
            for (auto& y : g_bagStash) if (!y.obj.valid()) { k = &y; break; }
            if (!k) { bagHide(o, true); x.asked = false; x.next = now + BAG_MAKE_AGAIN_MS; continue; }
            ENTITY::SET_ENTITY_AS_MISSION_ENTITY(o, TRUE, TRUE);
            bagHide(o, true);
            *k = BagStash{};
            k->obj = o; scpy(k->id, x.id, sizeof k->id); k->to = x.to; k->at = now;
            vh::invoke<void>(N_BAG_REQ_CONFIG, BAG_CONFIG, x.to);
            x.asked = false; x.next = now + BAG_MAKE_AGAIN_MS;
            g_bagMadeObj[g_bagMadeN++ & 7] = o;
            logLine("ViceNet: the bag was made: going on their back");
            continue;
        }
        if (now > x.until) { x.asked = false; x.next = now + BAG_MAKE_AGAIN_MS; logLine("ViceNet: the bag asked for never came"); }
    }
}

// The game's own hand-over: it moves the giver and the bag, in about 1.3 s; the receiver hardly moves and keeps it in the hand. So
// a companion also holds an arm out (the game's receiving clip), and once the game is through (any sooner than 3.5 s after the
// call it goes back to the hand) the bag goes on their back. The same bag comes back with its contents, so nothing is made in
// it, it is only looked at; one made after a reload is filled (bagFill).
// phase: 10 asked, 11 under way, 12 looked at after it went on the back, 13 its contents looked at
constexpr int BAG_WAY = 3;
constexpr uint64_t BAG_REACH_MS = 600, BAG_REACH_BASE_MS = 1300, BAG_STOW_MS = 3800;
uint64_t g_nAtSlot;
void bagSay(const char* what, uint64_t ms) {
    char m[200]; scpy(m, "ViceNet: bag, the game's own hand-over: ", sizeof m); appendS(m, sizeof m, what);
    if (ms) { appendS(m, sizeof m, ", "); appendU(m, sizeof m, ms); appendS(m, sizeof m, " ms"); }
    logLine(m);
}
bool bagOnBack(const Entity& p) {
    if (!g_nAtSlot) g_nAtSlot = resolveName("ENTITY::_QUERY_ENTITY_ATTACHED_AT_SLOT");
    alignas(16) uint8_t out[64] = {};
    return g_nAtSlot && vh::invoke<bool>(g_nAtSlot, p, BAG_SLOT, reinterpret_cast<Any>(out));
}
void bagNativeOff() { if (g_bag.recv.valid() && ENTITY::DOES_ENTITY_EXIST(g_bag.recv)) vh::invoke<void>(g_nMoodOff, g_bag.recv, HAND_MODE); }
const char* bagNativeStart() {
    if (!handReady()) return "this game build has no hand-over command";
    if (g_hand.phase) return "busy: another hand-over is under way";
    vh::invoke<void>(g_nMoodOn, g_bag.recv, HAND_MODE);
    return nullptr;
}
void bagNativeBack() {  // it went wrong and nobody has it: back to the giver, never left on the ground
    Entity c = vh::invoke<Entity>(N_CARRYING, g_bag.giver);
    if (!(c.valid() && ENTITY::DOES_ENTITY_EXIST(c)) && ENTITY::DOES_ENTITY_EXIST(g_bag.obj))
        vh::invoke<void>(N_BAG_CARRY_TASK, g_bag.obj, BAG_CONFIG, g_bag.giver, BAG_SLOT, 0);
}
void bagNativeTick(uint64_t now) {
    BagJob& g = g_bag;
    uint64_t t = now - g.t0;
    bool toThem = g.recv == g.npc;
    if (g.phase == 10) {
        if (t < HAND_ASK_MS) return;
        if (!ENTITY::DOES_ENTITY_EXIST(g.obj)) { bagEnd(false, "the bag is gone"); return; }
        if (!vh::invoke<bool>(g_nHandCan, g.giver, g.recv) || !vh::invoke<bool>(g_nHandHas, g.giver, g.recv, BAG_WAY)) {
            if (!g_bagFromMade) { bagEnd(false, "the game says it can't be done now"); return; }
            bagSay("the game says no to a bag made after a reload: straight on the player's back", 0);
            bagNativeOff();
            Entity o = g.obj;
            vh::invoke<void>(N_BAG_RELEASE, reinterpret_cast<Any>(&o), FALSE);
            vh::invoke<void>(N_BAG_CARRY_TASK, g.obj, BAG_CONFIG, g.recv, BAG_SLOT, 0);
            g.phase = 12; g.t0 = now;
            return;
        }
        vh::invoke<void>(g_nHandDo, g.giver, g.recv, BAG_WAY);
        g.phase = 11; g.t0 = now;
        return;
    }
    Entity c = vh::invoke<Entity>(N_CARRYING, g.recv);
    bool has = c.valid() && ENTITY::DOES_ENTITY_EXIST(c) && !ENTITY::IS_ENTITY_A_PED(c);
    if (g.phase == 11) {
        if (toThem && g.clip == 0 && t >= BAG_REACH_MS) {
            g.clip = 1;
            if (vh::invoke<bool>(N_DICT_LOADED, BAG_RECV_DICT)) { g.clip = 2; bagPlay(g.recv, BAG_RECV_DICT, BAG_ENTER); }
        } else if (g.clip == 2 && t >= BAG_REACH_BASE_MS) { g.clip = 3; bagPlay(g.recv, BAG_RECV_DICT, BAG_BASE); }
        if (has && !g.tries) { g.tries = 1; g.obj = c; bagSay("they have it", t); }
        if (!has && t > HAND_MAX_MS) { bagNativeBack(); bagEnd(false, "it didn't change hands"); return; }
        if (!has || t < BAG_STOW_MS) return;
        bagStopClips();
        bagNativeOff();
        if (toThem && !bagOnBack(g.recv)) vh::invoke<void>(N_BAG_CARRY_TASK, g.obj, BAG_CONFIG, g.recv, BAG_SLOT, 0);
        g.phase = 12; g.t0 = now;
        return;
    }
    if (g.phase == 12) {
        if (t < BAG_CHECK_MS) return;
        if (!has) { bagNativeBack(); bagReply(false, "it was dropped; it went back"); g.active = false; return; }
        if (toThem && !bagOnBack(g.recv) && g.tries < 3) {  // the game put it back in the hand: once more
            ++g.tries;
            vh::invoke<void>(N_BAG_CARRY_TASK, c, BAG_CONFIG, g.recv, BAG_SLOT, 0);
            g.t0 = now;
            return;
        }
        bagSay(bagOnBack(g.recv) ? "on the back" : "kept in the hand", 0);
        if (toThem) bagGivenRead();
        bagReply(true, "");
        if (toThem || (!g_bagWantN && !g_bagFromMade)) { g.active = false; return; }
        g.phase = 13; g.t0 = now;
        return;
    }
    if (t < BAG_FILL_MS) return;
    if (g_bagFromMade) { bagFill(); g.active = false; return; }
    bool all = bagReadPlayer(nullptr, nullptr);
    for (int i = 0; all && i < g_bagWantN; ++i) {
        int have = 0;
        for (int k = 0; k < g_bagReadN; ++k) if (g_bagRead[k].h == g_bagWant[i].h) have += g_bagRead[k].q;
        all = have >= g_bagWant[i].q;
    }
    bagSay(all ? "all that was in it is there" : "not all of it could be read; nothing is made, the record is kept", 0);
    bagFillReport(all);
    g.active = false;
}
bool bagMoving() { return g_bag.active; }
// PBAGOF <npc> <id>: they hold the player's bag. id: empty for someone who won't be known again.
void bagHolder(const Entity& p, const char* id) {
    if (!p.valid()) return;
    uint64_t now = nowMs(); BagPerson* w = nullptr;
    for (auto& x : g_bagPeople) if (x.ped.valid() && x.ped == p) { w = &x; break; }
    if (!w) for (auto& x : g_bagPeople) if (x.until < now) { w = &x; break; }
    if (w) { w->ped = p; w->until = now + 30000; scpy(w->id, id, sizeof w->id); }
    if (!id[0]) return;
    bagBackTo(p, id, slen(id));
    bagWant(p, id, slen(id));
}
