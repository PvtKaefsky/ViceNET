// Zombix and Adrenaline from the game's own menu (companion/aidmenu.go asks with AID).
//   Zombix (CONSUMABLE_POCKET_PILLS_001):        somebody who is hurt gets back to full health.
//   Adrenaline (CONSUMABLE_POCKET_BULLSHARK_001): somebody who is down or dead gets up again.
// One of the player's own is used up each time, and only after it worked: if they don't get up, nothing is spent.
//
// Taking one out of the player's inventory needs the game's own code, not a command: the only command that takes part of a
// stack wants a script object the plugin can't make (seen in the decompiled shared script, _INVENTORY_USE_STACKABLE_ITEM).
// The addresses below are those VICEHUSTLING's drug_inv.c (vhpeople-work/plugin) uses for its sales, where they take
// exact amounts out of the player's inventory; build 1.0.2.1 only, and checked against the image's stamp and size first.
// Each attempt is checked by counting again; a failed one is tried with the next reason, never twice the same.

constexpr uint32_t AID_ZOMBIX = 0x2D06662Eu, AID_ADRENALINE = 0x11B52F05u;
constexpr uint32_t AID_IMAGE_SIZE = 184995840u;
constexpr uint64_t AID_RVA_HANDLE_TO_ENTITY = 0x0526e340ull, AID_RVA_PED_INV = 0x050ab0d0ull, AID_RVA_PED_INV_ALT = 0x004dd470ull,
                   AID_RVA_REMOVE_GUID = 0x0114a4c0ull, AID_RVA_BAD_TX = 0x0ab3cd80ull;
constexpr uint32_t AID_REASONS[3] = {0x8f86de4fu, 0xbc9403c8u, 0x066532ddu};  // the reasons drug_inv tries, in its order
constexpr uint64_t N_RESURRECT = 0x74639FCA8E43717Cull, N_REVIVE_INJURED = 0x773266317275327Cull,
                   N_REVIVE_DYING = 0x645D354421E46E97ull, N_NOT_KNOCKED_OUT = 0x604D19A4CFF22B27ull,
                   N_MAX_HEALTH = 0x92E8F3C3EA28A89Full;
constexpr uint32_t AID_KNEEL = 0x0A7E6674u;  // the medic's kneel, a scenario
constexpr float AID_NEAR_M = 3.0f;
constexpr uint64_t AID_ZOMBIX_MS = 1200, AID_KNEEL_MS = 4000, AID_UP_MS = 1500, AID_TAKE_MS = 3000, AID_MAX_MS = 25000;

// ---- reading the game, guarded
bool aidRead(uint64_t a, void* out, size_t n) {
    if (a < 0x10000 || !readable(a, n)) return false;
    __try { memcpy(out, reinterpret_cast<const void*>(a), n); return true; } __except (1) { return false; }
}
uint64_t aidR64(uint64_t a) { uint64_t v = 0; aidRead(a, &v, 8); return v; }
uint32_t aidR32(uint64_t a) { uint32_t v = 0; aidRead(a, &v, 4); return v; }

int g_aidOff = 0;  // 1: this image isn't the known one, 2: a call faulted. Off until the next game start.
uint8_t* aidBase() {
    if (g_aidOff) return nullptr;
    uint8_t* b = vhsGameBase();
    uint32_t lfa = b ? aidR32(uint64_t(b) + 0x3C) : 0;
    if (!b || !lfa || lfa > 0x1000 || aidR32(uint64_t(b) + lfa + 8) != kVhsBuild || aidR32(uint64_t(b) + lfa + 0x50) != AID_IMAGE_SIZE) {
        g_aidOff = 1;
        logLine("ViceNet: aid: not the known game build, Zombix and Adrenaline stay off");
        return nullptr;
    }
    return b;
}
void aidFault(const char* what) {
    g_aidOff = 2;
    char m[160]; scpy(m, "ViceNet: aid: ", sizeof m); appendS(m, sizeof m, what); appendS(m, sizeof m, " faulted, Zombix and Adrenaline off until the game starts again");
    logLine(m);
}

// ---- the player's stacks of an item
struct AidStack { uint64_t inv, item; alignas(16) uint8_t guid[16]; int64_t qty; };
constexpr int AID_STACKS = 8;
// The player's inventories: the one of the ped, the other one and its sub-inventory (as drug_inv's collect_inventories).
int aidInvs(uint64_t out[3]) {
    uint8_t* b = aidBase();
    if (!b) return 0;
    Entity me = PLAYER::PLAYER_PED_ID();
    alignas(16) uint64_t h[2]; memcpy(h, &me, sizeof h);
    uint64_t ped = 0, inv = 0;
    __try { ped = reinterpret_cast<uint64_t (*)(const uint64_t*)>(b + AID_RVA_HANDLE_TO_ENTITY)(h); } __except (1) { aidFault("handle to entity"); return 0; }
    uint32_t ent = ped > 0x10000 ? aidR32(ped + 0x9c) : 0;
    if (!ent) return 0;
    int n = 0;
    __try { inv = reinterpret_cast<uint64_t (*)(uint32_t)>(b + AID_RVA_PED_INV)(ent); } __except (1) { aidFault("the ped's inventory"); return 0; }
    if (inv > 0x10000) out[n++] = inv;
    inv = 0;
    __try { inv = reinterpret_cast<uint64_t (*)(uint32_t)>(b + AID_RVA_PED_INV_ALT)(ent); } __except (1) { aidFault("the other inventory"); return 0; }
    if (inv > 0x10000) {
        if (n == 0 || out[0] != inv) out[n++] = inv;
        uint64_t sub = aidR64(inv + 0x198);
        bool dup = false;
        for (int i = 0; i < n; ++i) dup = dup || out[i] == sub;
        if (sub > 0x10000 && !dup && n < 3) out[n++] = sub;
    }
    return n;
}
// One item table: groups of 0x190 bytes, 16 control bytes then 16 slots of (GUID 16 bytes, item pointer).
void aidScan(uint64_t inv, uint32_t groups, uint64_t table, uint32_t want, AidStack* out, int& n) {
    if (!groups || groups > 4096 || table <= 0x10000) return;
    uint8_t grp[0x190];
    for (uint32_t g = 0; g < groups && n < AID_STACKS; ++g) {
        if (!aidRead(table + uint64_t(g) * 0x190, grp, sizeof grp)) return;
        for (int s = 0; s < 16 && n < AID_STACKS; ++s) {
            if (grp[s] & 0x80) continue;  // an empty slot
            const uint8_t* slot = grp + 0x10 + s * 0x18;
            uint64_t item; memcpy(&item, slot + 0x10, 8);
            bool zero = true;
            for (int k = 0; k < 16; ++k) zero = zero && !slot[k];
            if (zero || item <= 0x10000) continue;
            uint64_t def = aidR64(item + 0x38);
            if (def <= 0x10000 || aidR32(def + 0x08) != want) continue;
            bool dup = false;
            for (int k = 0; k < n; ++k) dup = dup || out[k].item == item;  // the same item seen from two tables
            int64_t q = 0;
            if (dup || !aidRead(item + 0x18, &q, 8) || q < 1 || q > 100000) continue;
            AidStack& a = out[n++];
            a.inv = inv; a.item = item; a.qty = q; memcpy(a.guid, slot, 16);
        }
    }
}
// What the player carries, as the game counts it (the item table also holds stacks stored elsewhere: taking
// from one of those leaves the carried count as it was). As VICEHUSTLING's drug_cook.luau quantity(): the larger of both flags.
// -1: the natives aren't there.
constexpr uint64_t AID_N_INV_ID = 0x5C09919CEC2DCB5Dull, AID_N_QTY = 0x0368842118780FA2ull;
int64_t aidCarried(uint32_t want) {
    if (!nativeOk(AID_N_INV_ID) || !nativeOk(AID_N_QTY)) return -1;
    int inv = INVENTORY::_INVENTORY_GET_INVENTORY_ID_FROM_PED(PLAYER::PLAYER_PED_ID());
    if (inv == 0 || inv == -1) return -1;
    int64_t best = 0;
    for (int f = 0; f < 2; ++f) {
        int n = INVENTORY::_INVENTORY_GET_INVENTORY_ITEM_COUNT_WITH_ITEMID(inv, (Hash)want, f ? TRUE : FALSE);
        if (n > best && n < 1000000) best = n;
    }
    return best;
}
// the stacks; first: the carried one (the stack of exactly the carried size, as drug_inv's hint), if there is one
int64_t aidCount(uint32_t want, AidStack* first = nullptr, int64_t carried = -1) {
    uint64_t invs[3]; int ni = aidInvs(invs);
    AidStack st[AID_STACKS]; int n = 0;
    for (int i = 0; i < ni; ++i) {
        uint64_t inner = aidR64(invs[i] + 0x10);
        if (inner > 0x10000) aidScan(invs[i], aidR32(inner + 0x60), aidR64(inner + 0x68), want, st, n);
        aidScan(invs[i], aidR32(invs[i] + 0x10), aidR64(invs[i] + 0x18), want, st, n);
    }
    int64_t t = 0;
    for (int k = 0; k < n; ++k) t += st[k].qty;
    if (first) {
        first->item = 0;
        for (int k = 0; k < n; ++k) if (st[k].qty == carried) { *first = st[k]; break; }
    }
    return t;
}
// one of the item out of the player's inventory; true = the game took the request (the count says whether it happened)
bool aidTakeOne(uint32_t want, int attempt) {
    uint8_t* b = aidBase();
    AidStack s{};
    int64_t c = aidCarried(want);
    if (!b || c < 1) return false;
    aidCount(want, &s, c);
    if (!s.item) { logLine("ViceNet: aid: no stack of the carried size, nothing taken"); return false; }
    alignas(16) uint8_t g[16]; memcpy(g, s.guid, 16);
    uint32_t tx = 0;
    __try { reinterpret_cast<void (*)(uint64_t, uint32_t*, const uint8_t*, int64_t, uint32_t)>(b + AID_RVA_REMOVE_GUID)(s.inv, &tx, g, 1, AID_REASONS[attempt % 3]); }
    __except (1) { aidFault("taking one out"); return false; }
    uint32_t bad = aidR32(uint64_t(b) + AID_RVA_BAD_TX);
    return tx && (!bad || tx != bad);
}

// what the snapshot says the player has (counted every 2 s at most; -1: not known)
int64_t g_aidHave[2] = {-1, -1}; uint64_t g_aidHaveAt;
void aidHaveNow(uint64_t now, bool force) {
    if (!force && now - g_aidHaveAt < 2000) return;
    g_aidHaveAt = now;
    if (!aidBase()) { g_aidHave[0] = g_aidHave[1] = -1; return; }
    g_aidHave[0] = aidCarried(AID_ZOMBIX); g_aidHave[1] = aidCarried(AID_ADRENALINE);
    if (g_aidHave[0] < 0 || g_aidHave[1] < 0) g_aidHave[0] = g_aidHave[1] = -1;
    // (2.3.2) what the menu goes by, in the log whenever it changes: the options show only with one carried
    static int64_t said[2] = {-2, -2};
    if (said[0] != g_aidHave[0] || said[1] != g_aidHave[1]) {
        said[0] = g_aidHave[0]; said[1] = g_aidHave[1];
        char m[200];
        if (g_aidHave[0] < 0) {
            scpy(m, "ViceNet: aid: the game's carried-item count isn't available here (", sizeof m);
            appendS(m, sizeof m, !nativeOk(AID_N_INV_ID) ? "inventory id native missing" : (!nativeOk(AID_N_QTY) ? "item count native missing" : "no inventory for the player yet"));
            appendS(m, sizeof m, "): Zombix and Adrenaline aren't offered");
        } else {
            scpy(m, "ViceNet: aid: you carry ", sizeof m); appendU(m, sizeof m, uint64_t(g_aidHave[0]));
            appendS(m, sizeof m, " Zombix and "); appendU(m, sizeof m, uint64_t(g_aidHave[1]));
            appendS(m, sizeof m, " Adrenaline");
        }
        logLine(m);
    }
}
void aidSnapKeys(Out& o) {
    aidHaveNow(nowMs(), false);
    if (g_aidHave[0] >= 0) { o.ki("zbx", g_aidHave[0]); o.ki("adr", g_aidHave[1]); }
}

// ---- the job: one at a time
struct AidJob {
    char req[24];
    Entity npc;
    uint32_t item;
    int phase;  // 1 the player kneels or reaches out, 2 getting them up, 3 taking one out, 4 its count is looked at
    uint64_t at, step;
    int tries, takes;
    int64_t had;
    bool knelt, wasDead;
    bool car;  // (2.5.13) Zombix given from a seat of the same car
};
AidJob g_aid;
int aidState(const Entity& p) { return nativeOk(N_DEATH_STATE) ? vh::invoke<int>(N_DEATH_STATE, p) : -1; }  // 0 alive, 4 downed, 5 dying, 6 dead
int aidMax(const Entity& p);
// down: dead, dying or downed by the game's own state; or knocked out cold, lying limp with little health left (the game
// leaves that at death state 0, after a gunshot: 10 of 150)
bool aidDown(const Entity& p) {
    int d = aidState(p);
    return PED::IS_PED_DEAD_OR_DYING(p, TRUE) || d >= 4 || (PED::IS_PED_RAGDOLL(p) && ENTITY::GET_ENTITY_HEALTH(p) * 2 < aidMax(p));
}
int aidMax(const Entity& p) { int mx = nativeOk(N_MAX_HEALTH) ? ENTITY::GET_ENTITY_MAX_HEALTH(p, FALSE) : 200; return mx < 150 ? 200 : mx; }
void aidHealth(const Entity& p) { if (nativeOk(N_SET_HEALTH)) vh::invoke<void>(N_SET_HEALTH, p, aidMax(p), Entity{}, FALSE, FALSE); }
void aidReply(bool ok, const char* why, bool taken) {
    AidJob& j = g_aid;
    Out& o = g_out; o.reset();
    o.raw("{\"t\":\"paired\",\"req\":"); o.str(j.req); o.kb("ok", ok); o.key("why"); o.str(why);
    o.kb("dead", j.wasDead); o.kb("taken", taken); o.ch('}');
    sendLine();
    char m[200]; scpy(m, "ViceNet: aid ", sizeof m); appendHex(m, sizeof m, j.item); appendS(m, sizeof m, ok ? ": done" : ": not done, ");
    if (!ok) appendS(m, sizeof m, why);
    if (ok) appendS(m, sizeof m, taken ? ", one taken from the player" : ", but the game didn't take one from the player");
    logLine(m);
    if (j.knelt) {
        Entity me = PLAYER::PLAYER_PED_ID();
        if (nativeOk(N_USING_SCENARIO) && PED::IS_PED_USING_ANY_SCENARIO(me, FALSE)) TASK::CLEAR_PED_TASKS(me, FALSE, FALSE);  // only the kneel this started
    }
    j = AidJob{};
    aidHaveNow(nowMs(), true);
}
// (2.5.13) both sitting in the same vehicle
bool aidSameCar(const Entity& me, const Entity& p) {
    if (!PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) || !PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE)) return false;
    const Entity v = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
    return v.valid() && PED::GET_VEHICLE_PED_IS_USING(p, FALSE) == v;
}
// AID <req> <npc> <zombix|adrenaline>
void aidStart(const char* req, const Entity& p, const char* what) {
    if (g_aid.phase) {  // one is under way: this one is refused, that one goes on
        Out& o = g_out; o.reset();
        o.raw("{\"t\":\"paired\",\"req\":"); o.str(req); o.kb("ok", false); o.key("why"); o.str("busy: another one is under way"); o.ch('}');
        sendLine();
        return;
    }
    AidJob& j = g_aid;
    j = AidJob{}; scpy(j.req, req, sizeof j.req); j.npc = p; j.item = sstarts(what, "adren") ? AID_ADRENALINE : AID_ZOMBIX;
    Entity me = PLAYER::PLAYER_PED_ID();
    bool zbx = j.item == AID_ZOMBIX;
    if (!aidBase()) { aidReply(false, "this game build is not known", false); return; }
    if (!p.valid() || p == me || !ENTITY::DOES_ENTITY_EXIST(p) || pedProtected(p)) { aidReply(false, "they can't", false); return; }
    j.car = zbx && aidSameCar(me, p);  // (2.5.13) Zombix from a seat of the same car: nothing to kneel for or hand over
    if (!j.car && (PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) || PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE))) { aidReply(false, "not in a vehicle", false); return; }
    if (PED::IS_PED_DEAD_OR_DYING(me, TRUE)) { aidReply(false, "the player is down", false); return; }
    if (!j.car && dist3(ENTITY::GET_ENTITY_COORDS(me, TRUE), ENTITY::GET_ENTITY_COORDS(p, FALSE)) > AID_NEAR_M) { aidReply(false, "too far apart", false); return; }
    if (g_hand.phase || g_bag.active || g_pair.active) { aidReply(false, "busy", false); return; }
    j.had = aidCarried(j.item);
    if (j.had < 0) { aidReply(false, "this game build is not known", false); return; }
    if (j.had < 1) { aidReply(false, zbx ? "the player has no Zombix" : "the player has no Adrenaline", false); return; }
    bool down = aidDown(p);
    j.wasDead = PED::IS_PED_DEAD_OR_DYING(p, TRUE) && aidState(p) != 4;
    if (zbx && down) { aidReply(false, "they are down: it takes Adrenaline", false); return; }
    if (zbx && ENTITY::GET_ENTITY_HEALTH(p) >= aidMax(p)) { aidReply(false, "they aren't hurt", false); return; }
    if (!zbx && !down) { aidReply(false, "they aren't down", false); return; }
    j.phase = 1; j.at = j.step = nowMs();
    if (!zbx) {  // he kneels beside them for a moment, the way the paramedics do
        TASK::TASK_START_SCENARIO_IN_PLACE_HASH(me, AID_KNEEL, int(AID_KNEEL_MS), TRUE, 0, -1.0f, FALSE);
        j.knelt = true;
    }
}
// ---- up, but left lying: the game can count them up (death state 0, full health, "standing still") while the body goes on
// lying there for minutes; clearing their tasks gets them on their feet. For 20 s after: lying 4 s on end with nothing going
// on (head this little above the feet), their tasks are cleared, twice at most.
constexpr uint64_t AID_N_GETTING_UP = 0x0D0FF113D58B1E2Aull;  // IS_PED_GETTING_UP
constexpr float AID_LYING = 0.6f;                             // standing: 1.6 m; sitting on the ground: 0.8 m
struct AidStand { Entity p; uint64_t until = 0, lyingAt = 0; int tries = 0; } g_aidStand;
void aidStandWatch(const Entity& p) { g_aidStand = AidStand{}; g_aidStand.p = p; g_aidStand.until = nowMs() + 20000; }
void aidStandTick(uint64_t now) {
    AidStand& w = g_aidStand;
    if (!w.until) return;
    const Entity& p = w.p;
    if (now > w.until || w.tries >= 2 || !ENTITY::DOES_ENTITY_EXIST(p) || pedProtected(p) || !nativeOk(AID_N_GETTING_UP)) { w = AidStand{}; return; }
    const bool can = !PED::IS_PED_DEAD_OR_DYING(p, TRUE) && aidState(p) < 4 && !PED::IS_PED_RAGDOLL(p) &&
                     !vh::invoke<bool>(AID_N_GETTING_UP, p) && !PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE);
    const int head = ENTITY::GET_ENTITY_BONE_INDEX_BY_NAME(p, joaat("SKEL_HEAD")), foot = ENTITY::GET_ENTITY_BONE_INDEX_BY_NAME(p, joaat("SKEL_L_FOOT"));
    if (head < 0 || foot < 0) return;
    const float up = ENTITY::GET_WORLD_POSITION_OF_ENTITY_BONE(p, head).z - ENTITY::GET_WORLD_POSITION_OF_ENTITY_BONE(p, foot).z;
    if (!can || up > AID_LYING) { w.lyingAt = 0; return; }
    if (!w.lyingAt) { w.lyingAt = now; return; }
    if (now - w.lyingAt < 4000) return;
    ++w.tries; w.lyingAt = 0;
    TASK::CLEAR_PED_TASKS_IMMEDIATELY(p, TRUE, FALSE);
    logLine("ViceNet: aid: up again but still lying there: got up");
}

void aidTick(uint64_t now) {
    aidStandTick(now);
    AidJob& j = g_aid;
    if (!j.phase) return;
    Entity me = PLAYER::PLAYER_PED_ID();
    if (now - j.at > AID_MAX_MS) { aidReply(false, "it took too long", j.phase >= 3); return; }
    if (j.phase <= 2) {  // nothing spent yet: anything in the way ends it
        if (!ENTITY::DOES_ENTITY_EXIST(j.npc)) { aidReply(false, "they are gone", false); return; }
        if (j.car) {  // (2.5.13) still in that car together
            if (!aidSameCar(me, j.npc) || PED::IS_PED_DEAD_OR_DYING(me, TRUE)) { aidReply(false, "the player moved away", false); return; }
        } else {
            if (PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) || PED::IS_PED_DEAD_OR_DYING(me, TRUE)) { aidReply(false, "the player moved away", false); return; }
            if (dist3(ENTITY::GET_ENTITY_COORDS(me, TRUE), ENTITY::GET_ENTITY_COORDS(j.npc, FALSE)) > AID_NEAR_M + 1.0f) { aidReply(false, "too far apart", false); return; }
        }
    }
    switch (j.phase) {
    case 1:
        if (now - j.step < (j.item == AID_ZOMBIX ? AID_ZOMBIX_MS : AID_KNEEL_MS)) return;
        if (j.item == AID_ZOMBIX) {
            if (aidDown(j.npc)) { aidReply(false, "they are down: it takes Adrenaline", false); return; }
            aidHealth(j.npc);
            j.phase = 3; j.step = now;
            return;
        }
        j.phase = 2; j.step = 0;
        // fall through: the first try at once
    case 2:
        if (j.step && now - j.step < AID_UP_MS) return;
        if (j.step && !aidDown(j.npc) && !PED::IS_PED_RAGDOLL(j.npc) && ENTITY::GET_ENTITY_HEALTH(j.npc) > 100) {
            logLine("ViceNet: aid: they are up again");
            aidStandWatch(j.npc);
            j.phase = 3; j.step = now;
            return;
        }
        if (j.tries >= 3) { aidReply(false, "the game doesn't get them up", false); return; }
        {
            Entity p = j.npc;
            int ds = aidState(p);
            char line[] = "ViceNet: aid: getting them up, try 0 (death state 0)";
            line[35] = char('1' + j.tries); line[51] = ds >= 0 && ds <= 9 ? char('0' + ds) : '?';
            logLine(line);
            if (PED::IS_PED_DEAD_OR_DYING(p, TRUE) && ds != 4 && nativeOk(N_RESURRECT)) vh::invoke<void>(N_RESURRECT, p);
            aidHealth(p);
            if (nativeOk(N_REVIVE_INJURED)) vh::invoke<void>(N_REVIVE_INJURED, p);
            if (j.tries >= 1) {
                if (nativeOk(N_REVIVE_DYING)) vh::invoke<void>(N_REVIVE_DYING, p);
                if (nativeOk(N_NOT_KNOCKED_OUT)) vh::invoke<void>(N_NOT_KNOCKED_OUT, p);
                aidHealth(p);
            }
            if (j.tries >= 2) TASK::CLEAR_PED_TASKS_IMMEDIATELY(p, FALSE, FALSE);
            ++j.tries; j.step = now;
        }
        return;
    case 3:  // it worked: now one is used up
        if (!aidTakeOne(j.item, j.takes)) logLine("ViceNet: aid: the game refused taking one out");
        ++j.takes; j.phase = 4; j.step = now;
        return;
    case 4:
        if (aidCarried(j.item) < j.had) { aidReply(true, "", true); return; }
        if (now - j.step < AID_TAKE_MS) return;
        if (j.takes < 3 && !g_aidOff) { j.phase = 3; return; }  // nothing happened: the next reason
        aidReply(true, "", false);
        return;
    }
}
