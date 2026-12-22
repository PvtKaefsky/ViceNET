// A handed-over gun keeps its parts and colours. Build 1.0.2.1 only; read from the game's own code 2026-12-19.
// Inventory: gun > kit (WEAPONKIT_*) > parts (WEAPONMOD_* and WEAPONDECO_*), one fitted per slot (flag bit 0).
// The player's gun is only read. On the receiver's gun every part is asked for with the game's own requests: an
// add-item request with "fit it" set, and the fit/unfit function behind _INVENTORY_EQUIP_ITEM_WITH_GUID.
// Nothing is written by hand. Each step looks at what the gun really has before it asks for anything more.
// (What VISE's notes call CreateInvItem only FINDS an item that is already there, so it can't add a part.)
namespace gunparts {
constexpr uint32_t kInvVtable = 0x06393B60u, kReason = 0x066532DDu /* LoadOut */, kNoSlot = 0xA1212100u;
constexpr int kMax = 64;
const NhSite kInvOf = {"INVENTORY_OF_PED", 0x004DD470u, {0x48, 0x83, 0xec, 0x28, 0xe8, 0x17, 0x00, 0x00, 0x00, 0x48, 0x85, 0xc0, 0x74, 0x09, 0x48, 0x8b}, 16};
const NhSite kMake = {"ADD_ITEM_REQUEST", 0x02EBA520u, {0x41, 0x57, 0x41, 0x56, 0x56, 0x57, 0x55, 0x53, 0x48, 0x81, 0xec, 0x48, 0x01, 0x00, 0x00, 0x44}, 16};
const NhSite kSend = {"ADD_ITEM_SUBMIT", 0x01B111B0u, {0x41, 0x56, 0x56, 0x57, 0x53, 0x48, 0x81, 0xec, 0x18, 0x02, 0x00, 0x00, 0x4c, 0x8d, 0x74, 0x24}, 16};
const NhSite kDrop = {"ADD_ITEM_REQUEST_END", 0x00BFE920u, {0x41, 0x57, 0x41, 0x56, 0x56, 0x57, 0x53, 0x48, 0x83, 0xec, 0x20, 0x48, 0x8d, 0x05, 0xae, 0xb8}, 16};
const NhSite kFit = {"FIT_ITEM", 0x03EABAB0u, {0x41, 0x57, 0x41, 0x56, 0x56, 0x57, 0x53, 0x48, 0x83, 0xec, 0x40, 0x49, 0x89, 0xd6, 0x89, 0xca}, 16};
int g_s[5] = {-1, -1, -1, -1, -1};
bool g_off = false;  // a fault: not tried again until the game is started anew

// An item's id. Scripts (and every native) see each half with its two 32-bit words swapped.
struct Guid { uint64_t a, b; bool ok() const { return a || b; } bool operator==(const Guid& o) const { return a == o.a && b == o.b; } };
Guid swapped(const Guid& g) { return Guid{(g.a << 32) | (g.a >> 32), (g.b << 32) | (g.b >> 32)}; }
struct Part { uint32_t slot, hash; };
struct List { Part kit; Part p[kMax]; int n; };
struct Item { uint64_t at; uint32_t hash, slot; bool on; };

template <class T> T rd(uint64_t a) { return *reinterpret_cast<const T*>(a); }
bool itemAt(uint64_t a, Item& o) {
    if (!a || !readable(a, 0x48)) return false;
    uint64_t info = rd<uint64_t>(a + 0x38);
    if (!info || !readable(info, 0x10)) return false;
    o.at = a; o.hash = rd<uint32_t>(info + 8); o.slot = rd<uint32_t>(a + 0x40); o.on = rd<uint8_t>(a + 0x44) & 1;
    return true;
}
int kids(uint64_t a, uint64_t& arr) {
    arr = rd<uint64_t>(a + 8);
    int n = rd<uint16_t>(a + 0x10);
    return arr && n && n <= 4096 && readable(arr, size_t(n) * 8) ? n : 0;
}
Guid idOf(uint64_t item) { return Guid{rd<uint64_t>(item + 0x20), rd<uint64_t>(item + 0x28)}; }
// the gun h in this ped's inventory: root > container > gun (or root > gun). at = 0: not there
uint64_t inventoryOf(const Entity& ped) {
    if (!siteOnce(g_s[0], kInvOf)) return 0;
    uint64_t e = entPtr(ped);
    if (!e) return 0;
    uint64_t inv = reinterpret_cast<uint64_t (*)(uint32_t)>(vhsGameBase() + kInvOf.rva)(rd<uint32_t>(e + 0x9C));
    return inv && readable(inv, 0x1A0) && rd<uint64_t>(inv) == uint64_t(vhsGameBase()) + kInvVtable ? inv : 0;
}
constexpr int kGuns = 16;
struct Guns { uint64_t at[kGuns]; Guid id[kGuns]; int n; };  // every gun h they have (the same one is listed twice by the game)
void allGuns(uint64_t inv, uint32_t h, Guns& o) {
    o.n = 0;
    auto take = [&](const Item& it) {
        if (it.hash != h || o.n >= kGuns) return;
        Guid g = idOf(it.at);
        for (int i = 0; i < o.n; ++i) if (o.id[i] == g) return;
        o.at[o.n] = it.at; o.id[o.n++] = g;
    };
    for (int r = 0; r < 13; ++r) {
        uint64_t root = rd<uint64_t>(inv + 0x70 + r * 8), a1 = 0, a2 = 0;
        Item it;
        if (!itemAt(root, it)) continue;
        take(it);
        int n1 = kids(root, a1);
        for (int i = 0; i < n1; ++i) {
            uint64_t c = rd<uint64_t>(a1 + i * 8);
            if (!itemAt(c, it)) continue;
            take(it);
            int n2 = kids(c, a2);
            for (int j = 0; j < n2; ++j) {
                uint64_t g = rd<uint64_t>(a2 + j * 8);
                if (itemAt(g, it)) take(it);
            }
        }
    }
}
uint64_t findGun(uint64_t inv, uint32_t h, const Guid& id = Guid{}) {  // that very gun, or the first h when no id is given
    Guns g; allGuns(inv, h, g);
    for (int i = 0; i < g.n; ++i) if (!id.ok() || g.id[i] == id) return g.at[i];
    return 0;
}
// the id of the gun h they hold; with none in hand, of the first h they have. Not ok(): not found
Guid gunId(const Entity& ped, uint32_t h) {
    if (g_off) return Guid{};
    alignas(16) Guid held{};
    if (nativeOk(N_CUR_WEAPON_GUID)) vh::invoke<bool>(N_CUR_WEAPON_GUID, ped, reinterpret_cast<Any>(&held));
    held = swapped(held);
    __try {
        uint64_t inv = inventoryOf(ped);
        if (!inv) return Guid{};
        if (held.ok() && findGun(inv, h, held)) return held;
        uint64_t g = findGun(inv, h);
        return g ? idOf(g) : Guid{};
    } __except (1) { g_off = true; return Guid{}; }
}
// what's fitted on the gun: its kit, then every fitted part of that kit
bool readList(const Entity& ped, uint32_t h, List& o, const Guid& id = Guid{}) {
    o = List{};
    if (g_off) return false;
    bool ok = false;
    __try {
        uint64_t inv = inventoryOf(ped), gun = inv ? findGun(inv, h, id) : 0, a = 0, b = 0;
        int n = gun ? kids(gun, a) : 0;
        for (int i = 0; i < n && !ok; ++i) {
            Item k;
            if (!itemAt(rd<uint64_t>(a + i * 8), k) || !k.on) continue;
            o.kit = Part{k.slot, k.hash}; ok = true;
            int m = kids(k.at, b);
            for (int j = 0; j < m && o.n < kMax; ++j) {
                Item p;
                if (itemAt(rd<uint64_t>(b + j * 8), p) && p.on && p.slot && p.slot != kNoSlot) o.p[o.n++] = Part{p.slot, p.hash};
            }
        }
    } __except (1) { g_off = true; ok = false; logLine("ViceNet: reading a gun's parts failed: off until the next game start"); }
    return ok;
}
void hex8(Out& o, uint32_t v) { for (int i = 28; i >= 0; i -= 4) o.ch("0123456789abcdef"[(v >> i) & 15]); }
// "slot.hash,slot.hash,...", the kit first
void writeList(Out& o, const List& l) {
    o.ch('"');
    if (l.kit.hash) {
        hex8(o, l.kit.slot); o.ch('.'); hex8(o, l.kit.hash);
        for (int i = 0; i < l.n; ++i) { o.ch(','); hex8(o, l.p[i].slot); o.ch('.'); hex8(o, l.p[i].hash); }
    }
    o.ch('"');
}
bool parseList(const char* s, List& l) {
    l = List{};
    for (bool first = true; s && *s; first = false) {
        int n = 0;
        while (s[n] && s[n] != ',') ++n;
        if (n != 17 || s[8] != '.') return false;
        Part p{uint32_t(parseHex(s, 8)), uint32_t(parseHex(s + 9, 8))};
        if (!p.slot || !p.hash) return false;
        if (first) l.kit = p;
        else if (l.n < kMax) l.p[l.n++] = p;
        s += n; if (*s == ',') ++s;
    }
    return l.kit.hash != 0;
}

struct Try { uint8_t kind, asks, wait; };  // the request last made for an item, how often, and steps since
struct Job { Entity p; uint32_t gun; List want; Try tries[kMax + 1]; uint64_t next, until; bool active, mine; Guid id; };  // mine: the player's own gun
Job g_jobs[6];

void reply(Job& j, const char* why) {
    List have{}; readList(j.p, j.gun, have, j.id);
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("gunparts"); o.key("id"); if (j.mine) o.str("player"); else o.id(j.p); o.ki("hash", int64_t(j.gun));
    o.key("parts"); writeList(o, have); if (j.mine) { o.key("want"); writeList(o, j.want); } o.key("why"); o.str(why); o.ch('}');
    sendLine();
    j.active = false;
}
void queueList(const Entity& p, uint32_t gun, const List& l, const Guid& id = Guid{}, bool mine = false) {
    Job* f = nullptr;
    for (auto& j : g_jobs) { if (j.active && j.p == p && j.gun == gun) { f = &j; break; } if (!j.active && !f) f = &j; }
    if (!f) return;
    *f = Job{}; f->p = p; f->gun = gun; f->active = true;
    f->next = nowMs() + 300; f->until = nowMs() + 45000;
    f->want = l; f->id = id; f->mine = mine;
}
void queue(const Entity& p, uint32_t gun, const char* list) { static List l; if (parseList(list, l)) queueList(p, gun, l); }
bool sitesOk() { return siteOnce(g_s[1], kMake) && siteOnce(g_s[2], kSend) && siteOnce(g_s[3], kDrop) && siteOnce(g_s[4], kFit); }

void add(uint64_t inv, uint64_t parent, const Part& p) {
    alignas(16) uint8_t req[0x280]; memset(req, 0, sizeof(req));
    alignas(16) uint64_t own[2] = {0, 0}, guid[2] = {rd<uint64_t>(parent + 0x20), rd<uint64_t>(parent + 0x28)};
    uint32_t tx = 0;
    uint8_t* b = vhsGameBase();
    reinterpret_cast<void* (*)(void*, uint32_t, int64_t, const void*, uint32_t, uint8_t, uint32_t, const void*, void*, uint8_t)>(b + kMake.rva)(
        req, p.hash, 1, guid, p.slot, 1, kReason, own, nullptr, 1);
    reinterpret_cast<void (*)(uint64_t, uint32_t*, void*, uint8_t)>(b + kSend.rva)(inv, &tx, req, 0);
    reinterpret_cast<void (*)(void*)>(b + kDrop.rva)(req);
}
void fit(uint64_t inv, uint64_t item, bool on) {
    alignas(16) Guid guid = swapped(idOf(item));  // this one reads the id as scripts write it
    reinterpret_cast<int32_t (*)(uint32_t, const void*, uint8_t, uint32_t)>(vhsGameBase() + kFit.rva)(rd<uint32_t>(inv + 8), &guid, on ? 1 : 0, kReason);
}
// One wanted item under its parent. 0: fitted; 1: asked for, wait; 2: given up. The game answers a request some
// frames later, so the same request is repeated only after 3 s, and only once (never two copies of a part by haste).
int want(uint64_t inv, uint64_t parent, const Part& p, Try& t) {
    uint64_t arr = 0, mine = 0, other = 0;
    int n = kids(parent, arr);
    bool on = false;
    for (int i = 0; i < n; ++i) {
        Item it;
        if (!itemAt(rd<uint64_t>(arr + i * 8), it) || it.slot != p.slot) continue;
        if (it.hash == p.hash) { if (!on) { mine = it.at; on = it.on; } }
        else if (it.on) other = it.at;
    }
    if (on && !other) return 0;
    uint8_t kind = on ? 1 : mine ? 2 : 3;  // the old part out of the slot; fit it; add it
    if (t.kind == kind) {
        if (++t.wait < 6) return 1;
        if (t.asks >= 2) return on ? 0 : 2;
    } else t = Try{kind, 0, 0};
    ++t.asks; t.wait = 0;
    if (kind == 1) fit(inv, other, false);
    else if (kind == 2) fit(inv, mine, true);
    else add(inv, parent, p);
    return 1;
}
void step() {
    uint64_t now = nowMs();
    for (auto& j : g_jobs) {
        if (!j.active || now < j.next) continue;
        j.next = now + 500;
        if (g_off) { reply(j, "switched off after a fault"); continue; }
        if (!ENTITY::DOES_ENTITY_EXIST(j.p) || PED::IS_PED_DEAD_OR_DYING(j.p, TRUE)) { reply(j, "they're gone or dead"); continue; }
        if (!sitesOk()) { reply(j, "not this game build"); continue; }
        const char* done = nullptr;
        __try {
            uint64_t inv = inventoryOf(j.p), gun = inv ? findGun(inv, j.gun, j.id) : 0;
            if (!gun) { if (now > j.until) done = "the gun isn't in their inventory"; }
            else {
                int r = want(inv, gun, j.want.kit, j.tries[kMax]);
                if (r == 2) done = "the game refused the gun's model";
                else if (r == 0) {
                    uint64_t arr = 0, kit = 0;
                    int n = kids(gun, arr);
                    for (int i = 0; i < n; ++i) { Item it; if (itemAt(rd<uint64_t>(arr + i * 8), it) && it.on && it.hash == j.want.kit.hash) kit = it.at; }
                    int asked = 0, refused = 0;  // at most 4 requests a step: the game's request pool is small
                    for (int i = 0; kit && i < j.want.n && asked < 4; ++i) {
                        int q = want(inv, kit, j.want.p[i], j.tries[i]);
                        asked += q == 1; refused += q == 2;
                    }
                    if (!asked) done = refused ? "the game refused some of them" : "";
                }
                if (!done && now > j.until) done = "not finished after 45 s";
            }
        } __except (1) { g_off = true; done = "a fault: off until the next game start"; }
        if (done) reply(j, done);
    }
}

// ---- An NPC hands the player their gun: straight into the player's inventory, with its parts and colours.
// (A gun dropped at the player's feet couldn't be picked up, and was lost.) The gun is given to the player first, with
// the game's give-item task in its "store" mode, and if none shows up, carried in hand, if there's room
// (a second gun of a kind they own): nothing of the player's is swapped out. Only once a new one is really
// in the player's inventory does the NPC lose theirs. If it doesn't show up in 8 s, the NPC keeps it.
constexpr uint32_t kDropped = 0x8C646009u;  // "dropped": the reason the game gives for a gun leaving someone's inventory
struct Take { Entity p, me; uint32_t gun; List parts; Guid theirs, got; Guns before; uint64_t next, until, done; int phase; uint8_t how; const char* refused; } g_take;  // how: 1 store, 2 carry; done: when the game finished that give
void removeGun(const Entity& p, const Guid& id) {
    alignas(16) Guid s = swapped(id);
    vh::invoke<int>(N_REMOVE_WEAPON_GUID, p, reinterpret_cast<Any>(&s), kDropped);
}
void takeReply(const char* why) {
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("weapon"); o.key("from"); o.id(g_take.p); o.key("to"); o.str("player"); o.ki("hash", int64_t(g_take.gun));
    o.kb("ok", !*why); o.kb("direct", true); o.key("why"); o.str(why); o.ch('}');
    sendLine();
}
bool takeStart(const Entity& p, const Entity& me, uint32_t gun) {  // false: not possible here (the old way then)
    if (g_off || g_take.phase || !gun || !sitesOk() || !nativeOk(N_REMOVE_WEAPON_GUID) || !nativeOk(N_SET_CUR_WEAPON)) return false;
    Take t{}; t.p = p; t.me = me; t.gun = gun; t.theirs = gunId(p, gun);
    if (!t.theirs.ok()) return false;
    readList(p, gun, t.parts, t.theirs);
    bool ok = false;
    __try { if (uint64_t inv = inventoryOf(me)) { allGuns(inv, gun, t.before); ok = t.before.n < kGuns; } } __except (1) { g_off = true; }
    if (!ok) return false;
    t.phase = 1; t.next = nowMs() + 200; t.until = nowMs() + 8000; t.how = 1;
    g_take = t;
    giveStore(me, gun, 1);
    return true;
}
void takeDone(const char* why) { if (g_take.phase == 1) { g_take.done = nowMs(); g_take.refused = *why ? why : nullptr; } }
void takeStep() {
    uint64_t now = nowMs();
    Take& t = g_take;
    if (!t.phase || now < t.next) return;
    t.next = now + 200;
    if (t.phase == 1) {
        __try {
            Guns g{}; uint64_t inv = inventoryOf(t.me);
            if (inv) allGuns(inv, t.gun, g);
            for (int i = 0; i < g.n && !t.got.ok(); ++i) {
                bool old = false;
                for (int k = 0; k < t.before.n; ++k) old |= t.before.id[k] == g.id[i];
                if (!old) t.got = g.id[i];
            }
        } __except (1) { g_off = true; t.refused = "a fault: off until the next game start"; }
        if (t.got.ok()) {
            if (t.parts.kit.hash) queueList(t.me, t.gun, t.parts, t.got, true);
            if (ENTITY::DOES_ENTITY_EXIST(t.p)) vh::invoke<void>(N_SET_CUR_WEAPON, t.p, uint32_t(W_UNARMED), TRUE, 0, FALSE, FALSE, 4);  // out of their hands first
            takeReply("");
            t.phase = 2; t.next = now + 800; t.until = now + 8000;
        } else if (!g_off && t.how == 1 && t.done && (t.refused || now > t.done + 1200)) {  // the first give is over, and no gun
            t.how = 2; t.done = 0; t.refused = nullptr;
            giveStore(t.me, t.gun, 2);
        } else if (t.refused || now > t.until) { takeReply(t.refused ? t.refused : "it never reached your inventory"); t.phase = 0; }
    } else if (t.phase == 2) {  // now it leaves the NPC's inventory
        if (ENTITY::DOES_ENTITY_EXIST(t.p)) removeGun(t.p, t.theirs);
        t.phase = 3;
    } else {  // its parts are on: into the player's hand, on foot
        bool busy = false;
        for (auto& j : g_jobs) busy |= j.active && j.mine;
        if (busy && now < t.until) return;
        if (nativeOk(N_SET_WEAPON_GUID) && !PED::GET_VEHICLE_PED_IS_USING(t.me, FALSE).valid() && !PED::IS_PED_DEAD_OR_DYING(t.me, TRUE)) {
            alignas(16) Guid s = swapped(t.got);
            vh::invoke<void>(N_SET_WEAPON_GUID, t.me, reinterpret_cast<Any>(&s), TRUE, 0, FALSE, FALSE, 4);
        }
        t.phase = 0;
    }
}
}  // namespace gunparts
