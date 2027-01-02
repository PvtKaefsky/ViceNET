// "Companion" beside the game's own Greet / Taunt, on the person the game has in focus (LT, right mouse button). Greet and
// Taunt are the engine's own; a mod can't add to them, but an interaction group on the same person, made the way the game
// makes its Partner Menu, is drawn in one list with them, above the same name. The game says who is in focus, but its
// answer is "yes" only for moments, about once a second, while the button is held: so from then on the option stays while
// the button of Greet and Taunt (input_interact_lockon) is held, or until the focus is on someone else.
// ViceNet.exe says who gets it (PMENU) and what each page holds (PMPAGE); this draws a page and reports the choice.
// Then: holding hands, the game's own "buddy_hand_holding".
// Included inside vicenet.cpp, after handover.h.
constexpr uint32_t FM_KIND = 0xE9046CE3u;                                                                // the Partner Menu's kind of group
constexpr uint32_t FM_SLOT[5] = {0x5F98A8C1u, 0xB001E5EDu, 0xFA7CD27Fu, 0x7C4E820Au, 0xF0D89AC9u};       // top to bottom: Q, F, Shift, Space, R
constexpr uint32_t FM_GROUP_FLAGS[5] = {0xBCDFBCDAu, 0xE84184D0u, 0xFB97E862u, 0x8FC76ABBu, 0x40B009DEu};
constexpr uint32_t FM_OWN_PROMPTS = 0x08DFB354u;                                                         // the game's Greet / Taunt on a person
constexpr uint64_t FM_LOST_MS = 400, FM_FRESH_MS = 350, FM_ANSWER_MS = 1500, FM_REST_MS = 1500, FM_TALK_MS = 1000;
struct FmNat { uint64_t reg, unreg, valid, gflag, add, oflag, grant, own, reset, focusing, target, me, pressed; } g_fmN;
struct FocusMenu {
    Entity on; int group, n; int id[5]; char text[5][40]; char page[24];
    uint64_t at, seenAt, askedAt, restUntil;
    bool calm;  // the page was opened outside a fight
} g_fm;
constexpr int FM_MAX = 16;
Entity g_fmFor[FM_MAX]; bool g_fmOther[FM_MAX], g_fmDown[FM_MAX]; int g_fmForN;  // other: not a companion, "Interact"; down: down or dead, "Revive"
char g_fmWords[3][40];
Entity g_fmTalk; char g_fmTalkText[64]; uint64_t g_fmTalkAt;  // TALK (the same F) steps aside while a page is open
bool fmReady() {
    static bool looked = false, ok = false;
    if (!looked) {
        looked = true;
        FmNat& f = g_fmN;
        f.reg = resolveName("PLAYER::_REGISTER_INTERACTION_GROUP"); f.unreg = resolveName("PLAYER::_UNREGISTER_INTERACTION_GROUP");
        f.valid = resolveName("PLAYER::_IS_INTERACTION_GROUP_VALID"); f.gflag = resolveName("PLAYER::_ADD_INTERACTION_GROUP_FLAG");
        f.add = resolveName("PLAYER::_ADD_INTERACTION_OPTION"); f.oflag = resolveName("PLAYER::_ADD_INTERACTION_OPTION_FLAG");
        f.grant = resolveName("PLAYER::_GRANT_INTERACTION_GROUP"); f.own = resolveName("PLAYER::_MODIFY_PLAYER_UI_PROMPT_FOR_PED");
        f.reset = resolveName("PLAYER::_RESET_PED_UI_PROMPTS_FOR_PLAYER"); f.focusing = resolveName("PLAYER::_IS_PLAYER_INTERACTIVE_FOCUSING");
        f.target = resolveName("PLAYER::GET_PLAYER_INTERACTION_TARGET_ENTITY");
        f.me = resolveName("PLAYER::PLAYER_ID");
        f.pressed = resolveName("PAD::IS_CONTROL_PRESSED");
        ok = f.pressed && f.me && f.reg && f.unreg && f.valid && f.gflag && f.add && f.oflag && f.grant && f.own && f.reset && f.focusing && f.target &&
             g_nPromptText && nativeOk(N_INTERACTION_DONE);
        logLine(ok ? "ViceNet: the Companion option in the focus menu is ready" : "ViceNet: no Companion option: this build lacks one of the commands");
    }
    return ok;
}
int fmPlayer() { return vh::invoke<int>(g_fmN.me); }
bool fmInside() { return g_fm.on.valid() && g_fm.page[0]; }
Entity fmMenuOn() { return g_fm.on; }  // (2.5.13) whoever ViceNet's own menu is open on (a body on the ground, somebody in a car)
bool fmButton() { return !g_capture && !g_phoneOut && vh::invoke<bool>(g_fmN.pressed, 0, joaat("input_interact_lockon")); }
// who the game has in focus: the person its own Greet / Taunt is on
Entity fmFocus() {
    int pl = fmPlayer();
    if (!vh::invoke<bool>(g_fmN.focusing, pl)) return Entity{};
    alignas(16) uint64_t h[2] = {0, 0};
    if (!vh::invoke<bool>(g_fmN.target, pl, reinterpret_cast<Any>(h), FALSE, FALSE)) return Entity{};
    Entity e; memcpy(&e, h, sizeof h);
    return e;
}
// A fight (either of the two): the option stays, with the hand-overs only; no Handhold, no Anims.
bool fmFight(const Entity& p) { return reallyFights(PLAYER::PLAYER_PED_ID()) || reallyFights(p); }
void fmDrop() {  // the group goes; TALK and the game's own two come back
    FocusMenu& f = g_fm;
    if (f.group && vh::invoke<bool>(g_fmN.valid, f.group)) vh::invoke<void>(g_fmN.unreg, f.group);
    if (f.page[0]) {
        if (f.on.valid() && ENTITY::DOES_ENTITY_EXIST(f.on)) vh::invoke<void>(g_fmN.reset, fmPlayer(), f.on);
        g_fmTalkAt = nowMs() + FM_TALK_MS;  // not at once: the press that chose is still down
    }
    uint64_t rest = f.restUntil, seen = f.seenAt;
    f = FocusMenu{}; f.restUntil = rest; f.seenAt = seen;
}
void fmShow(const Entity& p, const char* page, const char* labels) {  // labels: "a|b|c", an empty one leaves its button out
    fmDrop();
    FocusMenu& f = g_fm;
    int g = vh::invoke<int>(g_fmN.reg, FM_KIND, v3(0, 0, 0), p, v3(0, 0, 0), TRUE, FALSE, 0, FALSE, FALSE);
    if (!g) return;
    f.group = g; f.on = p; f.at = nowMs(); f.seenAt = f.at; scpy(f.page, page, sizeof f.page);
    f.calm = !fmFight(p);
    for (uint32_t fl : FM_GROUP_FLAGS) vh::invoke<void>(g_fmN.gflag, g, fl);
    if (page[0]) {
        g_fmTalkAt = 0;
        if (g_promptOn.valid()) { g_fmTalk = g_promptOn; scpy(g_fmTalkText, g_promptText, sizeof g_fmTalkText); promptClear(); }
        vh::invoke<void>(g_fmN.own, fmPlayer(), p, FM_OWN_PROMPTS, 0, TRUE);
    }
    const char* c = labels;
    for (int slot = 0; slot < 5 && *c; ++slot) {
        char t[40]; size_t n = 0;
        for (; *c && *c != '|'; ++c) if (n + 1 < sizeof t) t[n++] = *c;
        t[n] = 0;
        if (*c == '|') ++c;
        if (!n) continue;
        int id = vh::invoke<int>(g_fmN.add, g, FM_SLOT[slot]);
        if (!id) continue;
        scpy(f.text[f.n], t, sizeof f.text[0]);
        vh::invoke<void>(g_nPromptText, id, reinterpret_cast<Any>(f.text[f.n]));
        vh::invoke<void>(g_fmN.oflag, id, 0x0D8BF006u);
        vh::invoke<void>(g_fmN.oflag, id, 0x50066CBAu);
        f.id[f.n++] = id;
    }
    vh::invoke<void>(g_fmN.grant, g);
}
// the TALK prompt asked for while a page is open: kept for when it closes. true: not now
bool fmTalkLater(const Entity& p, const char* text) {
    if (!fmInside() && !g_fmTalkAt) return false;
    g_fmTalk = p; scpy(g_fmTalkText, text, sizeof g_fmTalkText);
    return true;
}
// PMENU <id,~id,...>: who gets the option; ~: somebody who isn't a companion
void fmPeople(char* s) {
    g_fmForN = 0;
    const char* plain[3] = {"Companion...", "Interact...", "Revive..."};
    char* next = s;
    while (*next && *next != '|') ++next;
    for (int k = 0; k < 3; ++k) {
        char* word = *next ? next + 1 : next;
        *next = 0;
        next = word;
        while (*next && *next != '|') ++next;
        char end = *next;
        *next = 0;
        scpy(g_fmWords[k], *word ? word : plain[k], sizeof g_fmWords[k]);
        *next = end;
    }
    while (*s && g_fmForN < FM_MAX) {
        bool other = *s == '~', down = *s == '!';
        if (other || down) ++s;
        char one[40]; size_t n = 0;
        for (; *s && *s != ','; ++s) if (n + 1 < sizeof one) one[n++] = *s;
        one[n] = 0;
        if (*s == ',') ++s;
        Entity e = parseId(one);
        if (e.valid()) { g_fmOther[g_fmForN] = other; g_fmDown[g_fmForN] = down; g_fmFor[g_fmForN++] = e; }
    }
}
const char* fmTitle(const Entity& p) {
    // (2.5.14) each opens ViceNet's own page of options: the dots say so (ViceNet.exe reads the choice without them)
    for (int i = 0; i < g_fmForN; ++i) if (g_fmFor[i] == p && (g_fmOther[i] || g_fmDown[i])) return g_fmWords[g_fmDown[i] ? 2 : 1];
    return g_fmWords[0];
}
// somebody down or dead he aims at with the focus button held (3 m, within 25 degrees of the camera's line), for
// "Revive": with a body on the ground the game shows only its own Pick up / Loot and never focuses on it
Entity fmDownAimed() {
    if (!fmButton()) return Entity{};
    Entity me = PLAYER::PLAYER_PED_ID(), best{};
    Vector3 mc = ENTITY::GET_ENTITY_COORDS(me, FALSE), cc = CAM::GET_FINAL_RENDERED_CAM_COORD(), cr = CAM::GET_FINAL_RENDERED_CAM_ROT(2);  // radians
    float cp = vnCos(cr.x), fx = -vnSin(cr.z) * cp, fy = vnCos(cr.z) * cp, fz = vnSin(cr.x), bc = 0.906f;  // cos 25
    for (int i = 0; i < g_fmForN; ++i) {
        if (!g_fmDown[i] || !ENTITY::DOES_ENTITY_EXIST(g_fmFor[i])) continue;
        Vector3 b = ENTITY::GET_ENTITY_COORDS(g_fmFor[i], FALSE);
        if (dist3(mc, b) > 3.0f) continue;
        float dx = b.x - cc.x, dy = b.y - cc.y, dz = b.z - cc.z, d = dist3(cc, b);
        if (d < 0.1f) continue;
        float c = (dx * fx + dy * fy + dz * fz) / d;
        if (c > bc) { bc = c; best = g_fmFor[i]; }
    }
    return best;
}
// (2.5.7) somebody on the list sitting in a car he aims at with the focus button held (8 m, within 25 degrees of the
// camera's line): the game's own focus doesn't take people inside vehicles, so the menu wouldn't open on them
Entity fmCarAimed() {
    if (!fmButton()) return Entity{};
    Entity me = PLAYER::PLAYER_PED_ID(), best{};
    Vector3 mc = ENTITY::GET_ENTITY_COORDS(me, FALSE), cc = CAM::GET_FINAL_RENDERED_CAM_COORD(), cr = CAM::GET_FINAL_RENDERED_CAM_ROT(2);  // radians
    float cp = vnCos(cr.x), fx = -vnSin(cr.z) * cp, fy = vnCos(cr.z) * cp, fz = vnSin(cr.x), bc = 0.906f;  // cos 25
    for (int i = 0; i < g_fmForN; ++i) {
        const Entity& e = g_fmFor[i];
        if (g_fmDown[i] || !ENTITY::DOES_ENTITY_EXIST(e) || !PED::IS_PED_IN_ANY_VEHICLE(e, FALSE, FALSE, FALSE)) continue;
        Vector3 b = ENTITY::GET_ENTITY_COORDS(e, FALSE);
        if (dist3(mc, b) > 8.0f) continue;
        float dx = b.x - cc.x, dy = b.y - cc.y, dz = b.z - cc.z, d = dist3(cc, b);
        if (d < 0.1f) continue;
        float c = (dx * fx + dy * fy + dz * fz) / d;
        if (c > bc) { bc = c; best = e; }
    }
    return best;
}
bool fmHas(const Entity& p) { for (int i = 0; i < g_fmForN; ++i) if (g_fmFor[i] == p) return true; return false; }
// PMPAGE <id> <page> <a|b|...>: the answer to a choice; no page: it is done, the menu closes
void fmPage(const Entity& p, const char* page, const char* labels) {
    if (!g_fm.on.valid() || !(g_fm.on == p)) return;  // looked away meanwhile
    if (page[0] && labels[0]) { fmShow(p, page, labels); return; }
    fmDrop();
    g_fm.restUntil = nowMs() + FM_REST_MS;
}
void fmStep(uint64_t now) {
    if (g_fmTalkAt && now >= g_fmTalkAt && !fmInside()) {
        g_fmTalkAt = 0;
        Entity e = g_fmTalk; g_fmTalk = Entity{};
        if (e.valid()) promptSet(e, g_fmTalkText);
    }
    FocusMenu& f = g_fm;
    if (!g_fmForN && !f.on.valid()) return;
    if (!fmReady()) return;
    Entity p = g_capture || g_phoneOut ? Entity{} : fmFocus();
    if (p.valid() && !fmHas(p)) p = Entity{};
    if (!p.valid() && !g_capture && !g_phoneOut) p = fmDownAimed();  // a body on the ground: the game's focus doesn't take it
    if (!p.valid() && !g_capture && !g_phoneOut) p = fmCarAimed();   // (2.5.7) nor somebody sitting in a car
    if (p.valid() || (f.on.valid() && fmButton())) f.seenAt = now;
    if (f.on.valid() && (!ENTITY::DOES_ENTITY_EXIST(f.on) || (p.valid() && !(p == f.on)) || now - f.seenAt > FM_LOST_MS)) fmDrop();
    if (f.on.valid() && f.page[0] && f.calm && !f.askedAt && fmFight(f.on)) fmDrop();  // a fight began: back to the option alone
    if (!f.on.valid()) {
        if (p.valid() && now >= f.restUntil && !g_pair.active && !handingOver()) fmShow(p, "", fmTitle(p));
        return;
    }
    if (f.askedAt) {  // chosen, the program's page hasn't come
        if (now - f.askedAt > FM_ANSWER_MS) { fmDrop(); f.restUntil = now + FM_REST_MS; }
        return;
    }
    if (now - f.at < FM_FRESH_MS) return;  // still the press that opened this page
    for (int i = 0; i < f.n; ++i) {
        if (!vh::invoke<bool>(N_INTERACTION_DONE, f.id[i])) continue;
        f.askedAt = now;
        g_prompt2FiredAt = now;  // that press wasn't for TALK
        Out& o = g_out; o.reset();
        o.ch('{'); o.key("t"); o.str("pmenu"); o.key("id"); o.id(f.on); o.key("page"); o.str(f.page); o.key("pick"); o.str(f.text[i]); o.kb("fight", fmFight(f.on)); o.ch('}');
        bool sent = sendLine();
        char m[120]; scpy(m, "ViceNet: menu choice: ", sizeof m); appendS(m, sizeof m, f.page); appendS(m, sizeof m, " > "); appendS(m, sizeof m, f.text[i]);
        if (!sent) appendS(m, sizeof m, " (not sent to ViceNet.exe)");
        logLine(m);  // (2.5.11) every press that reached the menu, for when a choice seems to do nothing
        return;
    }
}
// MANAGE, the older corner option, stands in the same corner on the same keys: ViceNet.exe is told while this one is on
// the screen, and puts MANAGE away for as long.
void focusMenuTick(uint64_t now) {
    static bool told = false; static uint64_t offAt = 0;
    fmStep(now);
    bool on = g_fm.on.valid();
    if (on) offAt = now;
    if (on == told || (!on && now - offAt < 700)) return;  // a page that changes, or the rest after a choice
    told = on;
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("pmenu_on"); o.kb("on", on); o.ch('}');
    sendLine();
}

// ---- holding hands -------------------------------------------------------------------------------------------------
// The game's mode for it on them, in the player's group, walking and talking with the player. Works standing; when the
// player walks off they mostly let go and come back when the player stops.
constexpr uint32_t HOLD_MODE = 0x81038CCAu;
constexpr int HOLD_THEIR_FLAG = 745, HOLD_MY_FLAG_OFF = 836, HOLD_MY_FLAG_ON = 927;
constexpr float HOLD_AGAIN_M = 4.f, HOLD_LOST_M = 12.f, HOLD_WRISTS_M = 0.25f;
struct HoldJob { Entity npc; uint64_t at, taskAt, checkAt, apartAt; } g_hold;
uint64_t g_nCfgFlag, g_nKeepPartner, g_nConverse, g_nIdleAnims;
bool holdReady() {
    static bool looked = false;
    if (!looked) {
        looked = true;
        g_nCfgFlag = resolveName("PED::SET_PED_CONFIG_FLAG"); g_nKeepPartner = resolveName("PED::_SET_PED_KEEP_PARTNER_MOTION");
        g_nConverse = resolveName("TASK::TASK_FOLLOW_AND_CONVERSE_WITH_PED");
        g_nIdleAnims = resolveName("PED::SET_PED_CAN_PLAY_AMBIENT_ANIMS");  // may be missing: then the idles stay
    }
    return handReady() && g_nCfgFlag && g_nKeepPartner && g_nConverse;
}
// Standing about, people look at their nails and the like, and the hand lets go: none of that while they hold hands.
// The breathing pose is another command and stays. The game's own scripts do it the same way.
void holdIdles(const Entity& p, bool on) { if (g_nIdleAnims && ENTITY::DOES_ENTITY_EXIST(p)) vh::invoke<void>(g_nIdleAnims, p, on ? TRUE : FALSE); }
bool handHeld(const Entity& p) { return g_hold.npc.valid() && g_hold.npc == p; }
void holdTell(const Entity& p, bool on, const char* why) {
    Out& o = g_out; o.reset();
    o.ch('{'); o.key("t"); o.str("handhold"); o.key("id"); o.id(p); o.kb("on", on); o.key("why"); o.str(why); o.ch('}');
    sendLine();
    char m[160]; scpy(m, on ? "ViceNet: holding hands" : "ViceNet: not holding hands", sizeof m);
    if (why[0]) { appendS(m, sizeof m, ": "); appendS(m, sizeof m, why); }
    logLine(m);
}
void holdTask(uint64_t now) {
    vh::invoke<void>(g_nConverse, g_hold.npc, PLAYER::PLAYER_PED_ID(), 0, 0, -1.f, 0.25f, uint64_t(0x680), 0.f, 0.f, 1.5f, 2.f, 4, Entity{});
    PED::SET_PED_KEEP_TASK(g_hold.npc, TRUE);
    g_hold.taskAt = now;
}
void holdAgain(uint64_t now) {  // Fix Follow while hand in hand
    if (!g_hold.npc.valid()) return;
    g_hold.apartAt = 0;
    holdTask(now);
    logLine("ViceNet: holding hands: Fix Follow, asked again");
}
void holdEnd(const char* why) {
    Entity p = g_hold.npc, me = PLAYER::PLAYER_PED_ID();
    if (!p.valid()) return;
    g_hold = HoldJob{};
    vh::invoke<void>(g_nCfgFlag, me, HOLD_MY_FLAG_ON, FALSE);
    if (ENTITY::DOES_ENTITY_EXIST(p)) {
        holdIdles(p, true);
        vh::invoke<void>(g_nMoodOff, p, HOLD_MODE);
        vh::invoke<void>(g_nKeepPartner, p, FALSE);
        vh::invoke<void>(g_nCfgFlag, p, HOLD_THEIR_FLAG, FALSE);
        if (nativeOk(N_BLOCK_EVENTS)) PED::SET_BLOCKING_OF_NON_TEMPORARY_EVENTS(p, FALSE);
        if (!PED::IS_PED_IN_COMBAT(p, Entity{}) && !PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE)) clearFeet(p);
    }
    if (Companion* c = findComp(p)) c->busyUntil = nowMs();  // over: the companion loop has them follow again
    holdTell(p, false, why);
}
// HHOLD <npc> <on|off>
void holdCmd(const Entity& p, bool on) {
    if (!on) { if (handHeld(p)) holdEnd(""); return; }
    if (g_hold.npc.valid()) holdEnd("someone else's turn");
    Entity me = PLAYER::PLAYER_PED_ID();
    if (!holdReady()) { holdTell(p, false, "this game build lacks the command"); return; }
    if (!p.valid() || p == me || !ENTITY::DOES_ENTITY_EXIST(p) || PED::IS_PED_DEAD_OR_DYING(p, TRUE) || pedProtected(p)) { holdTell(p, false, "they can't"); return; }
    if (const char* no = notAdult(p)) { holdTell(p, false, no); return; }
    Companion* c = findComp(p);
    if (!c) { holdTell(p, false, "they aren't with you"); return; }
    if (PED::IS_PED_IN_ANY_VEHICLE(me, FALSE, FALSE, FALSE) || PED::IS_PED_IN_ANY_VEHICLE(p, FALSE, FALSE, FALSE)) { holdTell(p, false, "not in a vehicle"); return; }
    if (reallyFights(p) || reallyFights(me)) { holdTell(p, false, "a fight"); return; }
    if (g_pair.active || handingOver()) { holdTell(p, false, "they are busy"); return; }
    uint64_t now = nowMs();
    g_hold.npc = p; g_hold.at = now;
    c->busyUntil = now + 10000; c->leash = 1000.f;
    vh::invoke<void>(g_nMoodOn, p, HOLD_MODE);
    vh::invoke<void>(g_nCfgFlag, p, HOLD_THEIR_FLAG, TRUE);
    vh::invoke<void>(g_nKeepPartner, p, TRUE);
    vh::invoke<void>(g_nCfgFlag, me, HOLD_MY_FLAG_OFF, FALSE);
    vh::invoke<void>(g_nCfgFlag, me, HOLD_MY_FLAG_ON, TRUE);
    Entity group = PED::GET_PED_GROUP_INDEX(me);
    if (group.valid()) PED::SET_PED_AS_GROUP_MEMBER(p, group);
    if (nativeOk(N_BLOCK_EVENTS)) PED::SET_BLOCKING_OF_NON_TEMPORARY_EVENTS(p, TRUE);
    holdIdles(p, false);
    holdTask(now);
    holdTell(p, true, "");
}
bool holdJoined(const Entity& me, const Entity& p) {
    if (!nativeOk(N_BONE_BY_NAME) || !nativeOk(N_BONE_POS)) return true;  // can't tell
    auto wrist = [](const Entity& e, uint32_t b) { return ENTITY::GET_WORLD_POSITION_OF_ENTITY_BONE(e, ENTITY::GET_ENTITY_BONE_INDEX_BY_NAME(e, b)); };
    const uint32_t L = joaat("skel_l_hand"), R = joaat("skel_r_hand");
    return dist3(wrist(me, R), wrist(p, L)) < HOLD_WRISTS_M || dist3(wrist(me, L), wrist(p, R)) < HOLD_WRISTS_M;
}
void holdTick(uint64_t now) {
    HoldJob& h = g_hold;
    if (!h.npc.valid() || now < h.checkAt) return;
    h.checkAt = now + 250;
    Entity me = PLAYER::PLAYER_PED_ID();
    if (!ENTITY::DOES_ENTITY_EXIST(h.npc) || PED::IS_PED_DEAD_OR_DYING(h.npc, TRUE)) { holdEnd("they are gone"); return; }
    Companion* c = findComp(h.npc);
    if (!c || c->waiting) { holdEnd("told to do something else"); return; }
    if (PED::IS_PED_DEAD_OR_DYING(me, TRUE) || reallyFights(h.npc) || reallyFights(me)) { holdEnd("a fight"); return; }
    if (PED::GET_VEHICLE_PED_IS_USING(me, FALSE).valid() || PED::GET_VEHICLE_PED_IS_USING(h.npc, FALSE).valid()) { holdEnd("a vehicle"); return; }
    if (now - h.at > 1000 && (!c->busyUntil || pairing(h.npc) || handingOver())) { holdEnd("something else began"); return; }
    c->busyUntil = now + 10000;
    float d = dist3(ENTITY::GET_ENTITY_COORDS(me, FALSE), ENTITY::GET_ENTITY_COORDS(h.npc, FALSE));
    if (d > HOLD_LOST_M) { holdEnd("too far apart"); return; }
    // the hands came apart and stay so (after the game was paused, say): asked again after 2 s. Joined, the wrists are 6 to
    // 10 cm apart.
    if (d > HOLD_AGAIN_M || !holdJoined(me, h.npc)) { if (!h.apartAt) h.apartAt = now; } else h.apartAt = 0;
    if (h.apartAt && now - h.apartAt > 2000 && now - h.taskAt > 4000) { holdTask(now); logLine("ViceNet: holding hands: apart, asked again"); }
}
// Someone hand in hand is told to do something by one of ViceNet's other commands. What only looks, talks, gives or sets
// something goes on beside it. What the hold does already (follow, come closer) or would let go of the hand for nothing (a
// standing emote) is left out. Everything else (wait, go, drive, attack, surrender...) lets go first, so that the hold never
// works against it. false: leave it out.
bool holdMakesWay(const char* name, const Entity&) {
    static const char* const without[] = {"follow", "approach", "scenario", "stop_emote"};
    static const char* const beside[] = {"face", "stand_face", "givewpn", "gunparts", "wpnammo", "drop_weapon", "add_money", "heal_full", "tint",
        "clear_wanted", "raise_wanted", "unblock", "comp_fix", "combat_style", "keep", "unbusy"};
    for (auto* n : without) if (seq(name, n)) return false;
    for (auto* n : beside) if (seq(name, n)) return true;
    holdEnd("told to do something else");
    return true;
}
