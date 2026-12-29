// Couple dances that go on until the player stops them. Every one begins with the step the game has each dance alone with
// (his and hers, apart, face to face) and stays in it: its variations start and end in the same pose, so they follow each other
// without a seam. After every three of them one of the couple dances of that style comes, and then the step again. The close dance is that step once, then the
// way in to a hold, a loop with four flourishes, two ways out. PAIR starts with the step, like any other pair; its last field says
// which dance this is.
// Where each part fits was measured from the clips (both people's head, feet and hands): "out" is how far into a part the next one may
// begin, "in" how far into it they are left. In the hold the two are 0-6 cm apart; between the step and a couple dance only the hands
// are further (10-30 cm), which the game's blend covers. The game's two loops of a hold (lf, rf) are the same one, shifted.
// The end: in the step, a tap on a movement key. In a couple dance or the hold a tap lets them finish it; held for half a second, or
// tapped again: over at once.
// Only the holds face to face. Included inside vicenet.cpp, right before pairTick.
struct DancePart { const char* dict; const char* clip; float out, in; };  // dict: what follows the dance's own path
struct DanceKind { const char* path; const char* loop; float fwd, side, hdg, in; DancePart fl[4]; DancePart end[2]; };
#define VN_DF "gameplay@locomotion@female_character@lucia@special@dance@"
#define VN_DM "gameplay@locomotion@male_character@jason@special@dance@"
const DanceKind kDances[] = {
    {VN_DF "edm@relationship@with_jason@style_a@", "loop_lf", 0.31f, 0.02f, 180.f, 0.08f,
     {{"flourish@var_a", "flourish_a_lf", 0.08f, 0.17f}, {"flourish@var_a", "flourish_a_rf", 0.92f, 0.17f},
      {"flourish@var_b", "flourish_b_lf", 0.83f, 0.83f}, {"flourish@var_b", "flourish_b_rf", 0.08f, 0.17f}},
     {{"outro", "outro_action_lf", 0.75f, 0.f}, {"outro", "outro_action_rf", 0.92f, 0.f}}},
    {VN_DF "rock@relationship@with_jason@style_a@", "loop_lf", 0.37f, 0.03f, 180.f, 0.f,
     {{"flourish@var_a", "flourish_a_lf", 0.f, 0.83f}, {"flourish@var_a", "flourish_a_rf", 0.12f, 0.83f},
      {"flourish@var_b", "flourish_b_lf", 0.f, 0.83f}, {"flourish@var_b", "flourish_b_rf", 0.83f, 0.f}},
     {{"outro", "outro_action_lf", 0.75f, 0.f}, {"outro", "outro_action_rf", 0.92f, 0.f}}},
    {VN_DM "edm@relationship@with_lucia@style_a@", "loop_lf", 0.29f, 0.02f, 180.f, 0.f,
     {{"flourish@var_a", "flourish_a_lf", 0.f, 0.f}, {"flourish@var_a", "flourish_a_rf", 0.25f, 0.f},
      {"flourish@var_b", "flourish_b_lf", 0.08f, 0.33f}, {"flourish@var_b", "flourish_b_rf", 0.25f, 0.33f}},
     {{"outro", "outro_action_lf", 0.69f, 0.f}, {"outro", "outro_action_rf", 0.25f, 0.f}}},
    {VN_DM "rock@relationship@with_lucia@style_a@", "loop_rf", 0.34f, 0.03f, 180.f, 0.83f,
     {{"flourish@var_a", "flourish_a_lf", 0.83f, 0.f}, {"flourish@var_a", "flourish_a_rf", 0.f, 0.83f},
      {"flourish@var_b", "flourish_b_lf", 0.12f, 0.83f}, {"flourish@var_b", "flourish_b_rf", 0.f, 0.83f}},
     {{"outro", "outro_action_rf", 0.42f, 0.f}, {"outro", "outro_action_rf", 0.08f, 0.f}}},  // its other way out starts 10 cm off
};
// the step: the same length for both; every part starts and ends in the same pose
struct DanceStep { const char* his; const char* hers; const char* hisClip; const char* hersClip; };
const DanceStep kStepEdm[] = {
    {VN_DM "edm@solo@standing@idle@stance_neutral@oneshot", VN_DF "edm@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_a_lf", "idle_oneshot_a_lf"},
    {VN_DM "edm@solo@standing@idle@stance_neutral@oneshot", VN_DF "edm@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_b_lf", "idle_oneshot_b_lf"},
    {VN_DM "edm@solo@standing@idle@stance_neutral@oneshot", VN_DF "edm@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_c_lf", "idle_oneshot_c_lf"},
    {VN_DM "edm@solo@standing@idle@stance_neutral@oneshot", VN_DF "edm@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_d_lf", "idle_oneshot_d_lf"},
};
const DanceStep kStepHip[] = {
    {VN_DM "hiphop@solo@standing@idle@stance_neutral@oneshot", VN_DF "hiphop@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_a_lf", "idle_oneshot_a_lf"},
    {VN_DM "hiphop@solo@standing@idle@stance_neutral@oneshot", VN_DF "hiphop@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_b_lf", "idle_oneshot_b_lf"},
    {VN_DM "hiphop@solo@standing@idle@stance_neutral@oneshot", VN_DF "hiphop@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_c_lf", "idle_oneshot_c_lf"},
    {VN_DM "hiphop@solo@standing@idle@stance_neutral@oneshot", VN_DF "hiphop@solo@standing@idle@stance_neutral@oneshot", "idle_oneshot_d_lf", "idle_oneshot_d_lf"},
};
const DanceStep kStepRock[] = {
    {VN_DM "rock@solo@headbobbing@standing@idle@stance_neutral", VN_DF "rock@paired@standing@idle@stance_neutral", "idle_highvibe", "idle"},
    {VN_DM "rock@solo@headbobbing@standing@idle@stance_neutral@var", VN_DF "rock@paired@standing@idle@stance_neutral", "idle_highvibe_var_a", "idle"},
    {VN_DM "rock@solo@headbobbing@standing@idle@stance_neutral@var", VN_DF "rock@paired@standing@idle@stance_neutral", "idle_highvibe_var_b", "idle"},
};
struct DanceMove { const char* dict; const char* clip; float fwd, side; int outStep; float out; int inStep; float in; };
// as far apart as the clips have it: with 4 and 8 cm more, so that her body stays out of his leg when she drops low, the hands no longer met (seen)
const DanceMove kMoveEdm[] = {
    {VN_DF "edm@relationship@with_jason@var_a", "intro_action", 0.97f, 0.f, 2, 0.17f, 0, 0.89f},
    {VN_DM "edm@relationship@with_lucia@var_a", "intro_action", 1.01f, 0.f, 2, 0.14f, 0, 0.64f},
};
const DanceMove kMoveHip[] = {
    {VN_DF "hiphop@relationship@with_jason@var_a", "intro_action_a", 1.35f, -0.09f, 1, 0.83f, 2, 0.64f},
    {VN_DM "hiphop@relationship@with_lucia@var_a", "intro_action_a", 1.37f, 0.f, 2, 0.89f, 0, 0.78f},
    {VN_DF "hiphop@relationship@with_jason@var_b", "intro_action_b", 1.48f, 0.03f, 1, 0.83f, 2, 0.64f},
    {VN_DM "hiphop@relationship@with_lucia@var_b", "intro_action_b", 1.32f, 0.12f, 0, 0.86f, 0, 0.78f},
};
// two sets: these begin where the two stand at 0.95 m, the others at 1.4 m; in one set they would jump
const DanceMove kMoveRockNear[] = {
    {VN_DM "rock@relationship@with_lucia@var_a", "intro_action_a", 0.93f, 0.f, 0, 0.58f, 1, 0.11f},
    {VN_DM "rock@relationship@with_lucia@var_b", "intro_action_b", 0.93f, 0.f, 1, 0.58f, 0, 0.47f},
    {VN_DM "rock@relationship@with_lucia@var_c", "intro_action_c", 0.93f, 0.f, 0, 0.58f, 1, 0.78f},
    {VN_DM "rock@relationship@with_lucia@var_b", "intro_action", 1.04f, 0.06f, 1, 0.14f, 0, 0.42f},
    {VN_DM "rock@relationship@with_lucia@var_d", "intro_action_d", 0.93f, 0.02f, 0, 0.42f, 1, 0.64f},
};
const DanceMove kMoveRockFar[] = {
    {VN_DF "rock@relationship@with_jason@var_a", "intro_action_a", 1.37f, -0.06f, 0, 0.94f, 1, 0.11f},
    {VN_DF "rock@relationship@with_jason@var_b", "intro_action_b", 1.43f, 0.f, 1, 0.08f, 2, 0.47f},
};
const DanceMove kInEdmF{VN_DF "edm@relationship@with_jason@style_a@intro", "intro_action", 0.67f, 0.02f, 3, 0.94f, 0, 0.f};
const DanceMove kInRockF{VN_DF "rock@relationship@with_jason@style_a@intro", "intro_action", 0.85f, 0.03f, 0, 0.42f, 0, 0.f};
const DanceMove kInEdmM{VN_DM "edm@relationship@with_lucia@style_a@intro", "intro_action", 0.55f, 0.02f, 1, 0.75f, 0, 0.f};
const DanceMove kInRockM{VN_DM "rock@relationship@with_lucia@style_a@intro", "intro_action", 0.69f, 0.f, 0, 0.47f, 0, 0.f};
#undef VN_DF
#undef VN_DM
// fwd: how far apart they do the step. hold: which of kDances the way in leads to, 0 = the couple dances come by turns
struct DanceSet { const DanceStep* step; int steps; const DanceMove* move; int moves; float fwd; int hold; };
#define VN_N(a) a, int(sizeof(a) / sizeof(a[0]))
const DanceSet kDanceSets[] = {  // the numbers PAIR gives, from 1: companion/dance.go
    {VN_N(kStepEdm), VN_N(kMoveEdm), 0.99f, 0},
    {VN_N(kStepHip), VN_N(kMoveHip), 1.38f, 0},
    {VN_N(kStepRock), VN_N(kMoveRockNear), 0.95f, 0},
    {VN_N(kStepRock), VN_N(kMoveRockFar), 1.40f, 0},
    {VN_N(kStepEdm), &kInEdmF, 1, 0.67f, 1},
    {VN_N(kStepRock), &kInRockF, 1, 0.85f, 2},
    {VN_N(kStepEdm), &kInEdmM, 1, 0.55f, 3},
    {VN_N(kStepRock), &kInRockM, 1, 0.69f, 4},
};
#undef VN_N
constexpr int kDanceCount = int(sizeof(kDances) / sizeof(kDances[0])), kDanceSetCount = int(sizeof(kDanceSets) / sizeof(kDanceSets[0]));
constexpr int DN_STEPS = 3;  // whole parts of the step before a couple dance
constexpr uint64_t DN_MAX_MS = 300000, DN_FIRST_MS = 5000, DN_REST_MS = 9000;  // 5 min at most, should the keys not be seen
enum { DN_STEP, DN_MOVE, DN_IN, DN_LOOP, DN_FLOURISH, DN_OUT };
// step: the part of the step that plays; done: how many are through; turn: whose turn it is among the couple dances; go: it begins in this part
struct Dance { int set, kind, part, next, last, step, done, turn; bool ending, go; uint64_t until, flAt, tapAt; float was; uint32_t seed; } g_dance;  // set 0: none

bool dancing() { return g_dance.set > 0 && g_pair.active; }
// did a part pass this spot between two looks (a loop may have begun again meanwhile)
bool dancePassed(float was, float is, float spot) {
    if (is >= was) return spot > was && spot <= is;
    return was - is > 0.5f && (spot > was || spot <= is);
}
uint32_t danceDict(const DanceKind& k, const char* rest) {
    char b[160]; scpy(b, k.path, sizeof b); appendS(b, sizeof b, rest);
    return joaat(b);
}
uint32_t danceClip(const char* who, const char* clip) {
    char b[64]; scpy(b, who, sizeof b); appendS(b, sizeof b, clip);
    return joaat(b);
}
bool danceLoaded(uint32_t dict) {
    vh::invoke<void>(N_REQ_DICT, dict);
    return vh::invoke<bool>(N_DICT_LOADED, dict);
}
uint32_t danceRoll(uint32_t n) {
    g_dance.seed = g_dance.seed * 1664525u + 1013904223u;
    return (g_dance.seed >> 16) % n;
}
void danceSet(int set) {
    g_dance = Dance{};
    if (set < 1 || set > kDanceSetCount) return;
    g_dance.set = set; g_dance.kind = kDanceSets[set - 1].hold; g_dance.next = g_dance.last = -1; g_dance.seed = uint32_t(nowMs()) | 1u;
    g_dance.turn = int(danceRoll(uint32_t(kDanceSets[set - 1].moves)));
}
// the dictionaries of what follows, asked for while the first part of the step plays
void danceLoad() {
    const DanceSet& t = kDanceSets[g_dance.set - 1];
    for (int i = 0; i < t.steps; ++i) { danceLoaded(joaat(t.step[i].his)); danceLoaded(joaat(t.step[i].hers)); }
    danceLoaded(joaat(t.move[g_dance.turn].dict));
    if (!g_dance.kind) return;
    const DanceKind& k = kDances[g_dance.kind - 1];
    danceLoaded(danceDict(k, "loop")); danceLoaded(danceDict(k, k.end[0].dict));
    danceLoaded(danceDict(k, k.fl[0].dict)); danceLoaded(danceDict(k, k.fl[2].dict));
}
struct DanceClips { uint32_t his, hers, hisClip, hersClip; };
// both on the next part, from where A stands now, B that far ahead and to the side, facing
bool dancePlay(const DanceClips& c, const char* name, float fwd, float side, bool loop, float phase, int part) {
    const bool his = danceLoaded(c.his), hers = danceLoaded(c.hers);
    if (!his || !hers) return false;
    PairJob& g = g_pair;
    g.la = g.pa = ENTITY::GET_ENTITY_COORDS(g.a, FALSE); g.lha = g.ha = ENTITY::GET_ENTITY_HEADING(g.a) * RAD2DEG;
    pairPlaceB(fwd, side, 180.f); g.lb = g.pb; g.lhb = g.hb;
    pairLogGap(name);
    g.da = c.his; g.db = c.hers; g.ca = c.hisClip; g.cb = c.hersClip;
    g.loop = loop; g.holding = true; g.retries = 0; g.seen = 0.f;
    pairPlay(false, phase); pairPlay(true, phase);
    g.checkAt = nowMs() + 400;
    g_dance.part = part; g_dance.was = phase;
    return true;
}
bool danceHold(const char* rest, const char* clip, bool loop, float phase, int part) {
    const DanceKind& k = kDances[g_dance.kind - 1];
    const uint32_t d = danceDict(k, rest);
    return dancePlay({d, d, danceClip("jason_0_", clip), danceClip("lucia_0_", clip)}, clip, k.fwd, k.side, loop, phase, part);
}
bool danceLoop(float phase) {
    if (!danceHold("loop", kDances[g_dance.kind - 1].loop, true, phase, DN_LOOP)) return false;
    g_dance.next = int(danceRoll(4));
    if (g_dance.next == g_dance.last) g_dance.next = (g_dance.next + 1) % 4;  // never the same one twice running
    return true;
}
bool danceStep(int i, float phase) {
    const DanceSet& t = kDanceSets[g_dance.set - 1]; const DanceStep& p = t.step[i];
    if (!dancePlay({joaat(p.his), joaat(p.hers), joaat(p.hisClip), joaat(p.hersClip)}, p.hisClip, t.fwd, 0.f, false, phase, DN_STEP)) return false;
    g_dance.step = i;
    return true;
}
bool danceMove(const DanceMove& m, int part) {
    const uint32_t d = joaat(m.dict);
    return dancePlay({d, d, danceClip("jason_0_", m.clip), danceClip("lucia_0_", m.clip)}, m.clip, m.fwd, m.side, false, 0.f, part);
}
// this part is through: false = the dance is over
bool danceNext(uint64_t now) {
    Dance& d = g_dance; const DanceSet& t = kDanceSets[d.set - 1];
    if (!d.until) {
        d.until = now + DN_MAX_MS; g_pair.stopAt = d.until + 20000;
        emoteHoldSet(g_pair.a, DN_MAX_MS + 20500); emoteHoldSet(g_pair.b, DN_MAX_MS + 20500);
    }
    if (d.part == DN_OUT || (d.ending && (d.part == DN_STEP || d.part == DN_MOVE))) return false;
    if (d.part == DN_IN) { d.flAt = now + DN_FIRST_MS; return danceLoop(kDances[d.kind - 1].in); }
    if (d.part == DN_FLOURISH) { d.flAt = now + DN_REST_MS; return danceLoop(kDances[d.kind - 1].fl[d.last].in); }
    if (d.part == DN_MOVE) {  // the step again, where this one leaves them
        const DanceMove& m = t.move[d.turn];
        d.turn = (d.turn + 1) % t.moves; d.go = false; d.done = 0; danceLoaded(joaat(t.move[d.turn].dict));
        return danceStep(m.inStep, m.in);
    }
    // the step: after three whole parts the next couple dance has its turn (the way in after one), from the part it fits into
    d.go = ++d.done >= (d.kind ? 1 : DN_STEPS);
    if (d.go && danceLoaded(joaat(t.move[d.turn].dict))) return danceStep(t.move[d.turn].outStep, 0.f);
    int i = int(danceRoll(uint32_t(t.steps)));
    if (i == d.step) i = (i + 1) % t.steps;
    return danceStep(i, 0.f);
}
// the movement keys while dancing. true: over at once
bool danceKeys(bool move, uint64_t now) {
    Dance& d = g_dance; PairJob& g = g_pair;
    if (!move) { g.keyAt = 0; return false; }
    if (!g.keyAt) {
        g.keyAt = now;
        if (d.part == DN_STEP || (d.ending && now - d.tapAt > 250)) return true;
        if (!d.ending) { d.ending = true; d.tapAt = now; pairLog("the player ends the dance", ""); }
    }
    return now - g.keyAt > 500;
}
// every frame: a couple dance, a flourish or the way out begins where it fits
void danceTick(uint64_t now) {
    Dance& d = g_dance;
    if (d.until && now >= d.until) d.ending = true;
    if (d.part != DN_LOOP && d.part != DN_STEP) return;
    float was = d.was, is = pairPhase(g_pair.a, g_pair.da, g_pair.ca);
    d.was = is;
    if (d.part == DN_STEP) {
        const DanceMove& m = kDanceSets[d.set - 1].move[d.turn];
        if (d.go && !d.ending && d.step == m.outStep && dancePassed(was, is, m.out)) danceMove(m, d.kind ? DN_IN : DN_MOVE);
        return;
    }
    const DanceKind& k = kDances[d.kind - 1];
    if (d.ending) {
        for (const DancePart& e : k.end)
            if (dancePassed(was, is, e.out) && danceHold(e.dict, e.clip, false, 0.f, DN_OUT)) return;
        return;
    }
    if (now < d.flAt || d.next < 0) return;
    const DancePart& f = k.fl[d.next];
    if (dancePassed(was, is, f.out) && danceHold(f.dict, f.clip, false, 0.f, DN_FLOURISH)) d.last = d.next;
}
