// What is handed over from hand to hand (handover.h) and what becomes of it: a joint indoors, and food and drink.
// Included inside vicenet.cpp, after handover.h.
constexpr uint64_t N_II_RUNNING = 0x0742F4121381B7F0ull, N_II_STATE = 0x390A1492955C235Dull;  // the item interaction: is one on, and its state
constexpr uint64_t N_II_CLEAR = 0x32E3EBB80583BA39ull, N_II_CLEAR2 = 0xB35C06B9018A1F95ull;
constexpr uint64_t N_ITEM_IS_OBJ = 0x5C8A0210F5D85AB9ull, N_ITEM_DELETE = 0x78DD3D9C6CE6EBD9ull;  // IS_ENTITY_AN_OBJECT, DELETE_OBJECT
bool itemRuns(const Entity& p, bool second) { return nativeOk(N_II_RUNNING) && vh::invoke<bool>(N_II_RUNNING, p, second ? TRUE : FALSE); }
void itemGameClear(const Entity& p) {
    if (!p.valid() || !ENTITY::DOES_ENTITY_EXIST(p)) return;
    if (itemRuns(p, true) && nativeOk(N_II_CLEAR2)) vh::invoke<void>(N_II_CLEAR2, p, TRUE, FALSE);
    if (itemRuns(p, false) && nativeOk(N_II_CLEAR)) vh::invoke<void>(N_II_CLEAR, p, FALSE, FALSE, FALSE);
}
void itemDeleteObj(Entity& o) {
    if (o.valid() && nativeOk(N_ITEM_IS_OBJ) && nativeOk(N_ITEM_DELETE) && ENTITY::DOES_ENTITY_EXIST(o) && vh::invoke<bool>(N_ITEM_IS_OBJ, o)) {
        alignas(16) uint64_t ref[2] = {o.a, o.b};
        vh::invoke<void>(N_ITEM_DELETE, reinterpret_cast<Any>(ref));
    }
    o = Entity{};
}
// ---- What was handed to people, known by its item: an opened bag or bottle is another object of the same item. As long as it is in
// their hand, an order to walk or turn mustn't clear their tasks (clearFeet): that ends the holding, and the thing is gone.
struct Given { Entity p; uint32_t item; } g_given[8];
int g_givenNext;
void givenNote(const Entity& p, uint32_t item) {
    if (!item) return;
    for (Given& g : g_given) if (g.p.valid() && g.p == p) { g.item = item; return; }
    g_given[g_givenNext] = Given{p, item}; g_givenNext = (g_givenNext + 1) % 8;
}
bool givenHeld(const Entity& p) {
    for (Given& g : g_given) {
        if (!g.p.valid() || !(g.p == p)) continue;
        Entity t = handReady() && ENTITY::DOES_ENTITY_EXIST(p) ? handThing(p) : Entity{};
        if (t.valid() && ENTITY::DOES_ENTITY_EXIST(t) && vh::invoke<uint32_t>(g_nItemOf, t) == g.item) return true;
        g = Given{};
        return false;
    }
    return false;
}
// ---- a joint indoors. The game bars everyone but the player from it there: a mark in the flags (+0x3C) of the joint's 23 variants in
// the item data (their tag at +0x48). A hand-over asks the same question, so it was refused too. The mark is off only while a joint
// is handed to a companion or smoked by one, and back on after. Data in memory, no code, nothing on disk.
constexpr uint32_t JOINT_TAG = 0x0CC8C6D2u, NOT_INDOORS = 2u;
constexpr uint64_t VARIANTS_RVA = 0xAB72EB8;  // the table (key, pointer), sorted by key; its count, 16 bits, 8 bytes on
constexpr uint32_t JOINT_VARIANTS[] = {
    0x0EE3098Cu, 0x1AF21F22u, 0x2DA4C487u, 0x3E21846Au, 0x5DC4C380u, 0x608AA08Bu, 0x61305CC2u, 0x7559F721u, 0x79EEBF15u, 0x7BB634B9u, 0x80DF4A72u, 0x82595DC5u,
    0x865DCA08u, 0x88C67AC9u, 0x929D0BC7u, 0x95F7693Bu, 0xB7FAB75Eu, 0xB8D0AEEDu, 0xCA0FECDFu, 0xE56E1133u, 0xECFDDD8Eu, 0xF1211C5Du, 0xF7EF070Au};
constexpr int JOINT_VARIANT_N = int(sizeof JOINT_VARIANTS / sizeof *JOINT_VARIANTS);
uint64_t g_indoorsUntil;
bool g_indoorsOpen, g_indoorsWas[JOINT_VARIANT_N];  // whose bit was up before: only those get it back

// where the flags of this variant are now (looked up each time: a loaded save can move them); 0 = not what is known here
uint64_t jointFlagsAt(uint64_t tab, uint32_t n, uint32_t key) {
    uint32_t lo = 0, hi = n;
    while (lo < hi) { uint32_t mid = (lo + hi) / 2; if (*reinterpret_cast<uint32_t*>(tab + uint64_t(mid) * 16) < key) lo = mid + 1; else hi = mid; }
    if (lo >= n || *reinterpret_cast<uint32_t*>(tab + uint64_t(lo) * 16) != key) return 0;
    uint64_t v = *reinterpret_cast<uint64_t*>(tab + uint64_t(lo) * 16 + 8);
    return (v & 7) == 0 && readable(v, 0x50) && *reinterpret_cast<uint32_t*>(v + 0x48) == JOINT_TAG ? v + 0x3C : 0;
}
void smokeIndoorsSet(bool open) {
    uint8_t* base = vhsGameBase();
    if (!base || getGameVersion() != kVhsBuild || !readable(uint64_t(base) + VARIANTS_RVA, 16)) return;
    uint64_t tab = *reinterpret_cast<uint64_t*>(base + VARIANTS_RVA);
    uint32_t n = *reinterpret_cast<uint16_t*>(base + VARIANTS_RVA + 8);
    if (!n || !readable(tab, size_t(n) * 16)) return;
    int done = 0;
    for (int i = 0; i < JOINT_VARIANT_N; ++i) {
        uint64_t at = jointFlagsAt(tab, n, JOINT_VARIANTS[i]);
        if (!at) continue;
        auto* f = reinterpret_cast<volatile uint32_t*>(at);
        if (open) { g_indoorsWas[i] = (*f & NOT_INDOORS) != 0; if (g_indoorsWas[i]) { *f = *f & ~NOT_INDOORS; ++done; } }
        else if (g_indoorsWas[i]) { *f = *f | NOT_INDOORS; g_indoorsWas[i] = false; ++done; }
    }
    char m[120]; scpy(m, open ? "ViceNet: a joint may be smoked indoors for now, entries " : "ViceNet: the game's indoor rule for joints is back, entries ", sizeof m);
    appendU(m, sizeof m, uint64_t(done)); logLine(m);
}
void smokeIndoors(uint64_t until) {
    if (until > g_indoorsUntil) g_indoorsUntil = until;
    if (!g_indoorsOpen) { g_indoorsOpen = true; smokeIndoorsSet(true); }
}
void smokeIndoorsTick(uint64_t now) {
    if (g_indoorsOpen && now >= g_indoorsUntil) { g_indoorsOpen = false; smokeIndoorsSet(false); }
}
// ---- food and drink they were given. The game has them bite or sip by itself every few seconds, for ever: it counts one use at
// most, then holds people back (2 of 6 for ten sips of a beer). The used amount lies with the thing (it goes along in a
// hand-over) and the game can set it for anyone: one more for each bite or sip, up to the thing's own number, and it is
// finished. A drink's look doesn't follow the number: its liquid has its own command. Where the game has no such number, EAT_USES bites.
// Food: the bites people take by themselves are for show, nothing goes. The bites that take a piece off are actions of their own,
// by kind of food (item tag) and by how much is gone; the game's script passedouthungover puts another person in them, and EAT_ACTS
// is its table. Seen in game: an empanada or a chocolate bar goes in one action, to the empty hand; a bag of chips takes one for
// each handful, and the game counts only the first.
struct EatActs { uint32_t tag, act[4]; };  // the first use, the second, ...; the last one for all after
constexpr EatActs EAT_ACTS[] = {
    {0xB8DE0169, {0xE3220470, 0xD5B4E996, 0xC7A74D7B, 0}},           // chips
    {0x18C045A9, {0x38C96AFF, 0x6A386012, 0xA779038F, 0}},           // taco, hot dog
    {0xE035C879, {0x38C96AFF, 0x6A386012, 0xA779038F, 0}},
    {0x02EF44A1, {0x17B188B6, 0x9410817E, 0x0478E245, 0}},           // fruit
    {0x208050A0, {0xAA60221A, 0xEBEF2A0A, 0x41DED5EC, 0}},           // bars
    {0x19C81959, {0xDA904D45, 0x23325E90, 0xB6E685F2, 0}},           // empanada, croissant
    {0xC79B41BF, {0x8AE11D4B, 0x40D00926, 0x5182AA8B, 0}},           // donut
    {0xFC770FE7, {0xEC44F2D6, 0xE27DDF48, 0x90C7BBDD, 0}},           // boiled peanuts
    {0xEEE076B4, {0x55F7FEB1, 0xC3E21ACE, 0x10304EDB, 0}},           // pizza
    {0x154D89E3, {0x3A7FD7B9, 0x54310B1B, 0x85FFEEB8, 0xFFA2E200}},  // ice cream
    {0x9432A88B, {0xEB7F58BA, 0xFD2CFC15, 0xB041623F, 0}},           // burger, sandwich
    // a cocktail glass (Vodka Sprunk Fuel, Mojito): people sip a beer or a champagne by themselves, but only hold this one: the
    // player's sips, the same kind of entry as the bites
    {0x285FAF60, {0x88B0F943, 0xA877B8EC, 0xBA2E5C59, 0}},
};
constexpr uint32_t EAT_GLASS = 0x285FAF60;
constexpr uint64_t EAT_SIP_GAP_MS = 12000;
constexpr uint64_t EAT_FIRST_MS = 2500, EAT_GAP_MS = 4000, EAT_ACT_MAX_MS = 20000, EAT_OPEN_MS = 14000;
constexpr int EAT_USES = 5;
constexpr float EAT_NEAR_M = 0.30f;  // the hand to the head in a bite or a sip (20 to 25 cm seen); other gestures stay further off
constexpr uint64_t EAT_LAST_MS = 1500;  // the core or the empty bottle stays in the hand that long
int eatAmount(const Entity& p, bool whole) {  // used so far, or how much there is; -1 not known
    static uint64_t used = resolveName("TASK::_GET_ITEM_INTERACTION_ITEM_COUNT"), all = resolveName("TASK::GET_ITEM_INTERACTION_PROMPT_PROGRESS");
    uint64_t n = whole ? all : used;
    return n ? vh::invoke<int>(n, p, TRUE) : -1;
}
void eatSet(const Entity& p, int amount) {
    static uint64_t n = resolveName("TASK::_OVERRIDE_PED_ITEM_INTERACTION_ITEM_AMOUNT");
    if (n) vh::invoke<void>(n, p, amount);
}
void eatLook(const Entity& thing, int used, int whole) {
    static uint64_t liquid = resolveName("ENTITY::_SET_LIQUID_LEVEL_FOR_ENTITY");
    if (!liquid || whole <= 0 || vh::invoke<int>(N_BONE_BY_NAME, thing, joaat("Bite_01")) > 0) return;
    vh::invoke<void>(liquid, thing, 1.f - float(used) / float(whole), 0.25f);
}
bool eatAtMouth(const Entity& p) {
    Vector3 head, r, l;
    if (!bonePos(p, "skel_head", head)) return false;
    return (bonePos(p, "skel_r_hand", r) && dist3(r, head) < EAT_NEAR_M) || (bonePos(p, "skel_l_hand", l) && dist3(l, head) < EAT_NEAR_M);
}
constexpr uint64_t EAT_MAX_MS = 120000, EAT_USE_MAX_MS = 9000;
struct EatJob { Entity p, thing; int stage, uses; uint32_t hold, st; uint64_t at, stAt, checkAt, doneAt; int before; bool counted; const EatActs* acts; uint32_t act; uint64_t actAt, nextAt; int refused; bool opened; uint32_t item; } g_eat;  // stage: 0 not food (yet), 1 eating, 2 put away
constexpr uint64_t N_EAT_TAG = 0xA52A97A900A04A9Full;  // ITEMDATABASE::_ITEMDATABASE_DOES_ITEM_HAVE_TAG
const EatActs* eatActs(const Entity& thing) {
    if (!g_nItemOf || !nativeOk(N_EAT_TAG)) return nullptr;
    uint32_t item = vh::invoke<uint32_t>(g_nItemOf, thing);
    if (item) for (const EatActs& a : EAT_ACTS) if (vh::invoke<bool>(N_EAT_TAG, item, a.tag, 0)) return &a;
    return nullptr;
}
// One of the game's own bites at a time. True while it, or the pause before the next, is under way.
bool eatAct(EatJob& e, uint32_t st, uint64_t now) {
    static uint64_t set = resolveName("TASK::_SET_ITEM_INTERACTION_STATE");
    if (!e.acts || !set || e.doneAt) return false;
    int n = eatAmount(e.p, false), m = eatAmount(e.p, true);
    if (e.actAt) {
        if (st == e.act && now - e.actAt < EAT_ACT_MAX_MS) { e.counted = true; return true; }  // under way (an empanada leaves the hand in it)
        if (!e.counted && now - e.actAt < 1500) return true;
        e.actAt = 0; e.nextAt = now + (e.acts->tag == EAT_GLASS ? EAT_SIP_GAP_MS : EAT_GAP_MS);
        if (!e.counted) {  // the game wouldn't: after two of those, the old way
            if (++e.refused >= 2) { e.acts = nullptr; logLine("ViceNet: given food: the game takes no bite of its own here"); }
            return true;
        }
        e.refused = 0; ++e.uses;
        if (n <= e.before && m > 0) { eatSet(e.p, n = e.before + 1); if (e.acts->tag == EAT_GLASS) eatLook(e.thing, n, m); }
        if ((m > 0 && n >= m) || (m <= 0 && e.uses >= EAT_USES)) e.doneAt = now;
        return true;
    }
    if (now - e.at > EAT_MAX_MS) return false;
    if (st && st != e.hold && now - e.stAt > EAT_USE_MAX_MS) e.hold = st;  // no bite of theirs lasts that long: another way of holding it
    if (st != e.hold || !st || now < e.nextAt) return true;  // one of their own bites for show: let it end
    if (e.acts == &EAT_ACTS[0] && !n && !e.opened && now - e.at < EAT_OPEN_MS) return true;  // a bag: they open it by themselves first
    int i = n < 0 ? e.uses : n, last = e.acts->act[3] ? 3 : 2;
    if (m > 0 && i >= m) { e.doneAt = now; return true; }
    if (i > last || (m > 0 && i + 1 >= m)) i = last;
    e.act = e.acts->act[i]; e.before = n < 0 ? 0 : n; e.counted = false; e.actAt = now;
    vh::invoke<void>(set, e.p, e.act, 0.25f);
    return true;
}
void eatStart(const Entity& p) { if (g_eat.p == p && g_eat.thing.valid() && !g_eat.stage) { g_eat.stage = 1; g_eat.at = nowMs(); g_eat.nextAt = g_eat.at + EAT_FIRST_MS; g_eat.acts = eatActs(g_eat.thing); g_eat.item = g_nItemOf ? vh::invoke<uint32_t>(g_nItemOf, g_eat.thing) : 0; } }
void eatTick(uint64_t now) {
    EatJob& e = g_eat;
    if (!e.stage || now < e.checkAt) return;
    e.checkAt = now + 100;
    if (!ENTITY::DOES_ENTITY_EXIST(e.p) || PED::IS_PED_DEAD_OR_DYING(e.p, TRUE) || (e.stage == 2 && !ENTITY::DOES_ENTITY_EXIST(e.thing))) { e = EatJob{}; return; }
    if (e.stage == 2) {  // the empty thing, once the game has let go of it
        if (itemRuns(e.p, false) && now - e.at < 2000) return;
        if (now - e.at < 400) return;
        itemDeleteObj(e.thing); e = EatJob{}; return;
    }
    if (!handHas(e.p, e.thing)) {
        Entity t = handThing(e.p);
        if (e.item && t.valid() && itemRuns(e.p, true) && vh::invoke<uint32_t>(g_nItemOf, t) == e.item) {  // the bag or bottle they were given, opened: the game puts another in the hand
            e.thing = t; e.opened = true; e.nextAt = now + EAT_FIRST_MS;
        } else { e = EatJob{}; return; }  // dropped, handed on, put away for a gun: no longer ours
    }
    uint32_t st = itemRuns(e.p, true) ? vh::invoke<uint32_t>(N_II_STATE, e.p) : 0;
    if (st != e.st) { e.st = st; e.stAt = now; if (!e.acts) { e.counted = false; e.before = eatAmount(e.p, false); } }
    if (st && !e.hold) e.hold = st;
    if (eatAct(e, st, now)) return;
    else if (st && st != e.hold && now - e.stAt > EAT_USE_MAX_MS) e.hold = st;  // no bite lasts that long: another way of holding it
    if (st && st != e.hold) {
        if (!e.counted && now - e.stAt >= 1000 && eatAtMouth(e.p)) {  // the game's own count, if it makes one, comes 0.8 to 1.2 s in
            e.counted = true; ++e.uses;
            int n = eatAmount(e.p, false), m = eatAmount(e.p, true);
            if (n >= 0 && m > 0) {
                int to = e.before >= 0 && n > e.before ? n : n + 1;  // counted by the game already: only the look is missing
                if (to > m) to = m;
                if (to > n) eatSet(e.p, to);
                eatLook(e.thing, to, m);
                if (to >= m) e.doneAt = now;
            }
            else if (e.uses >= EAT_USES) e.doneAt = now;
        }
        return;  // never taken away in the middle of one
    }
    if ((e.doneAt && now - e.doneAt > EAT_LAST_MS) || (e.uses && now - e.at > EAT_MAX_MS)) {
        itemGameClear(e.p);
        char m[96]; scpy(m, "ViceNet: given food or drink finished, times: ", sizeof m); appendU(m, sizeof m, uint64_t(e.uses)); logLine(m);
        e.stage = 2; e.at = now;
    } else if (now - e.at > EAT_MAX_MS) e = EatJob{};  // they never touched it: they keep it
}
void eatNote(const Entity& p, const Entity& thing) { g_eat = EatJob{}; g_eat.p = p; g_eat.thing = thing; }  // handover.h: it is in their hand
