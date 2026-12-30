// (2.3.9, from the pathing and boat pack) Walking somewhere on the game's own routes.
//
// What each walking order really does, read from the game's code (1.0.2.1, build 1794606036):
//   0x1FBF2ED19E1C9F48 TASK_GO_STRAIGHT_TO_COORD_RELATIVE_TO_ENTITY (ViceNet's follow, script task 79): a straight line
//   0xE2890029CD45BC3A / 0x42DF04CF8F2D2B40 (ViceNet's "route planner"): VISE names them TASK_SHARK_CIRCLE_COORD / _PED;
//       they never build the navigation-mesh task: a push toward the spot, into whatever is in between
//   0xCA847381CFB51BD1 TASK_FOLLOW_TO_OFFSET_OF_ENTITY (68) and 0xB1BB46ECEA2C5862 TASK_FOLLOW_NAV_MESH_TO_COORD (64):
//       built on the same navigation-mesh task: these two go round walls and cars
// So: near you with nothing in between, the straight follow (it holds the spot beside you; 68 stays about 2.3 m off).
// Further off, behind something or stuck: 68, which goes on following you by itself. To a spot: 64.
// A route is left alone while it's being walked: asking again makes them stand while the game plans.
// A route that fails twice falls back to the old push for 4 s (never beside a drop or water). plugins\ViceNet\pathing-off.txt: all as in the official
// version (looked for every 5 s, no restart).
//
// This half is plain logic (tests/pathing_test.cpp); the calls to the game are in vicenet.cpp, by pathTo.
#pragma once
#include <cstdint>

enum PathDo { PATH_KEEP, PATH_ROUTE, PATH_RETRY, PATH_PUSH };
struct PathLook {
    bool same = false;      // the same goal (kind and target) as the order they're on, asked for all along
    float moved = 0.f;      // how far the goal is from where that order went
    float left = 0.f;       // how far they are from the goal
    float stop = 1.f;       // the stopping range asked for
    bool pace = false;      // another pace than that order's
    bool running = false;   // the game says the route task is still on
    float speed = 0.f;
    uint32_t age = 0;       // ms since that order
    int fails = 0;          // routes to this goal that ended or stood still short of it
    bool pushing = false;   // on the fallback
    bool noPush = false;    // a drop, water or a boat's side about: never straight at it, only routes
    float gained = 0.f;     // metres nearer since that order
    int gaveUp = 0;         // times in a row the routes and the push both got them nowhere
};
// how far the goal may move before the route is asked for again: far off, a few metres change nothing
inline float pathSlack(float left) { const float s = left * 0.25f; return s < 1.5f ? 1.5f : s > 12.f ? 12.f : s; }
inline PathDo pathDo(const PathLook& l) {
    if (l.same && l.pushing && !l.noPush) return PATH_PUSH;
    if (!l.same) return PATH_ROUTE;
    if (l.age < 700) return PATH_KEEP;
    if (l.moved > pathSlack(l.left)) return PATH_ROUTE;
    if (l.pace && l.age > 1000) return PATH_ROUTE;
    if (l.running && (l.speed >= 0.3f || l.age < 3000)) return PATH_KEEP;
    if (l.gaveUp >= 2 && l.age < 15000) return PATH_KEEP;  // no way there (you're out at sea): not every few seconds
    if (l.noPush && l.left <= l.stop + 2.5f && l.running) return PATH_KEEP;  // 68 stays 2.3 m off: they're there
    if (l.left <= l.stop + 0.8f) return l.noPush ? PATH_KEEP : PATH_PUSH;  // the route's own end; whoever still asks wants them closer
    if (!l.running && l.gained > 2.f) return PATH_ROUTE;  // it was working and something took it away: no failure
    if (l.noPush) return l.age >= (l.fails < 3 ? 1500u : 8000u) ? PATH_RETRY : PATH_KEEP;
    return l.fails >= 1 ? PATH_PUSH : PATH_RETRY;
}

// No metre gained on you: stuck? Walking behind you at your pace gains nothing either, and that counted: the climb
// try that followed stopped them. Now they have to be standing; or you are, and they've been going nowhere for 12 s.
inline bool pathNoGain(bool on, uint64_t ms, float theirSpeed, float yourSpeed) {
    if (yourSpeed >= 2.5f) return false;
    if (!on) return ms > 3000;
    return (theirSpeed < 0.5f && ms > 3000) || (yourSpeed < 0.5f && ms > 12000);
}
// from how far a route takes over from the straight follow, and how near gives it back. spot: how far their place in
// the formation is from you (the fourth of a column walks 8 m behind)
inline float pathFar(bool on, bool blocked, bool sep, float spot) { return !on ? (blocked ? 4.f : 12.f) : sep ? 3.f : blocked ? 4.f : spot + 5.f > 7.f ? spot + 5.f : 7.f; }
inline float pathNear(bool on, bool blocked, bool sep, float spot) { return !on ? (blocked ? 2.5f : 8.f) : sep ? 2.5f : blocked ? 3.f : pathFar(on, blocked, sep, spot) - 3.f; }
// out of sight: your crumbs at once (the old push can't find a door), or only when a route failed and left them standing
inline bool pathRetrace(bool on, bool outOfSight, uint64_t standingMs, int fails) { return outOfSight && (!on || (standingMs > 3000 && fails > 0)); }

// Your crumbs, a stretch at a time. at(seq, x, y, z) gives a crumb, false when there is none.
constexpr uint32_t PATH_AHEAD = 5;  // crumbs (about 10 m)
template <class At> uint32_t pathAim(uint32_t seq, At at) {
    float x, y, z, nx, ny, nz; uint32_t s = seq + 1;
    if (!at(s, x, y, z)) return s;
    while (s < seq + PATH_AHEAD && at(s + 1, nx, ny, nz)) {
        const float dz = nz - z;
        if (dz > 1.2f || dz < -1.2f) break;  // a ladder or a drop: taken by itself
        x = nx; y = ny; z = nz; ++s;
    }
    return s;
}
// the last crumb up to the aim they're at (a corner cut or a crumb missed doesn't hold them back), else seq
template <class At> uint32_t pathPassed(uint32_t seq, uint32_t aim, float px, float py, float pz, At at) {
    float x, y, z;
    for (uint32_t s = aim; s > seq; --s) {
        if (!at(s, x, y, z)) continue;
        const float dx = px - x, dy = py - y, dz = pz - z;
        if (dx * dx + dy * dy < 1.6f * 1.6f && dz < 1.8f && dz > -1.8f) return s;
    }
    return seq;
}

// ---- how fast: walk (1), run (2), sprint (3) ----
// Another pace takes another order, and each order makes them stand while the game plans. So: faster at once, slower
// only after 5 s of wanting it. fixed: the pace setting (0 = yours).
inline int gaitWant(float yourSpeed, float behind, int fixed) {
    const int yours = yourSpeed < 2.2f ? 1 : yourSpeed < 5.5f ? 2 : 3;
    int g = fixed >= 1 && fixed <= 3 ? fixed : yours;
    if (behind > 6.f && yours > g) g = yours;  // set to walk and you run: they run once left behind
    if (behind > 30.f) return 3;
    return behind > 12.f && g < 2 ? 2 : g;
}
struct GaitHold { int g = 0; uint64_t slowAt = 0; };
inline int gaitHold(GaitHold& k, int want, uint64_t now) {
    if (want >= k.g) { k.g = want; k.slowAt = 0; }
    else if (!k.slowAt) k.slowAt = now;
    else if (now - k.slowAt >= 5000) { k.g = want; k.slowAt = 0; }
    return k.g;
}

// ---- drops: a roof's edge, a pier, a stairwell ----
// The straight follow goes to a spot that turns with you, and looks at nothing on the way: it walked people off a roof
// and off a pier. ground(x, y, z, g): the ground below that point, false when there is none.
// Your own ground can't be told (a boat, a mod's floor): false, nothing is known.
template <class G> bool dropAround(G ground, float x, float y, float z, float reach) {
    float g0, g;
    if (!ground(x, y, z, g0) || g0 < z - 2.f) return false;
    static const float d8[8][2] = {{1, 0}, {.7071f, .7071f}, {0, 1}, {-.7071f, .7071f}, {-1, 0}, {-.7071f, -.7071f}, {0, -1}, {.7071f, -.7071f}};
    const float far = reach < 3.f ? 3.f : reach > 4.f ? 4.f : reach;
    const float rs[2] = {1.5f, far};
    for (float r : rs) for (auto& k : d8)  // looked for from higher up further off: stairs going up
        if (!ground(x + k[0] * r, y + k[1] * r, z + 0.8f * r, g) || g < g0 - (1.f + 0.8f * r)) return true;  // steeper than any stairs
    return false;
}
// The game's ground is the map alone: on a deck, a jetty or a platform made of objects it is the sea bed, and the edge rule
// was off there. ray(x, y, z, g) sees map, vehicles and objects (not water, not people); only asked where the ground is
// missing or low, and the higher of the two counts.
template <class G, class R> bool floorOf(G ground, R ray, float x, float y, float z, float& g) {
    float a = 0, b = 0;
    const bool ga = ground(x, y, z, a);
    if (ga && a > z - 2.f) { g = a; return true; }
    const bool gb = ray(x, y, z, b);
    if (!ga && !gb) return false;
    g = !gb ? a : !ga ? b : b > a ? b : a;
    return true;
}
// the same along the way from someone to their spot, metre by metre
template <class G> bool dropBetween(G ground, float x, float y, float z, float tx, float ty) {
    float g, n;
    if (!ground(x, y, z, g) || g < z - 2.f) return false;
    const float dx = tx - x, dy = ty - y, len = __builtin_sqrtf(dx * dx + dy * dy);
    const int steps = len > 14.f ? 14 : int(len + 0.99f);
    for (int k = 1; k <= steps; ++k) {
        const float t = float(k) / float(steps) * (len > 14.f ? 14.f / len : 1.f);
        if (!ground(x + dx * t, y + dy * t, g + 1.f, n) || n < g - 1.8f) return true;
        g = n;
    }
    return false;
}

// ---- the water ----
// how long someone who can't get to you by themselves is waited for, ms; 0: no wait running. In the water with you on a
// boat it counts at any distance (it was within 12 m: the boat moved on, the count began again, they swam for a minute)
// Where to put somebody on the deck you stand on: beside you on its floor, the side towards the boat's middle (tx, ty) first.
// They used to come down on your head (seen: 1.3 m above you, same spot) and were thrown off at 3-4 m/s, some over the side.
// z: your middle, a metre above your feet. gz: the floor there.
template <class R> bool deckSpot(R ray, float x, float y, float z, float tx, float ty, float& ox, float& oy, float& gz) {
    float dx = tx - x, dy = ty - y; const float l = __builtin_sqrtf(dx * dx + dy * dy);
    if (l > 0.3f) { dx /= l; dy /= l; } else { dx = 1.f; dy = 0.f; }
    static const float C[8] = {1.f, 0.7071f, 0.7071f, 0.f, 0.f, -0.7071f, -0.7071f, -1.f}, S[8] = {0.f, 0.7071f, -0.7071f, 1.f, -1.f, 0.7071f, -0.7071f, 0.f};
    for (float r = 1.1f; r > 0.7f; r -= 0.3f) for (int i = 0; i < 8; ++i) {
        const float px = x + (dx * C[i] - dy * S[i]) * r, py = y + (dx * S[i] + dy * C[i]) * r;
        float g = 0;
        if (!ray(px, py, z + 0.8f, g) || g > z - 0.6f || g < z - 1.4f) continue;  // the sea, a cabin, a seat's back
        // the side is not right behind them: floor a step further too
        float g2 = 0; const float fx = x + (px - x) * (r + 0.4f) / r, fy = y + (py - y) * (r + 0.4f) / r;
        if (!ray(fx, fy, z + 0.8f, g2) || g2 < z - 1.4f) continue;
        ox = px; oy = py; gz = g; return true;
    }
    return false;
}
// (your boat under way without them: nobody catches up with that; in game 22:13 they stood 20 s, 54 m behind)
inline uint64_t aboardAfter(bool wet, bool meWet, bool onBoat, bool deck, float across2, float boatSpeed = 0.f) {
    if (onBoat && !deck && boatSpeed > 1.5f) return 4000;
    if (onBoat && wet) return 8000;
    return across2 < 12.f * 12.f && ((wet && !meWet) || (onBoat && !deck)) ? 12000 : 0;
}

// Held on a boat under way: until it lies still, or you've been off it for 3 s (running or jumping on it, the game says you
// aren't on it for a moment: let go then, they fell in the sea, 22:14:08). You in the water beside it: they stay on it
inline bool carryKeep(uint64_t& lost, bool youOn, bool youBeside, float boatSpeed, uint64_t now) {
    if (boatSpeed <= 0.6f) { lost = 0; return false; }
    if (youOn) { lost = 0; return true; }
    if (!lost) lost = now;
    if (youBeside || now - lost < 3000) return true;
    lost = 0; return false;
}

// Getting on your boat by themselves: the game's own order (seen: from the dock onto the deck in 2.4 s). Two tries, with the
// boat nearly still and them near it; being put aboard comes after. off: you're on a boat and they aren't; doing: the game
// has them getting on now
struct Board { uint64_t at = 0; int tries = 0; uint32_t walk = 0; };  // walk: ms they get to come up to the boat
enum : int { BOARD_NO = 0, BOARD_ORDER, BOARD_WAIT };
inline int boardStep(Board& b, bool off, bool doing, float across2, float boatSpeed, uint64_t now) {
    if (boatSpeed > 4.f) { b.tries = 2; b.at = now; b.walk = 0; return BOARD_NO; }  // you're leaving: no time for it
    if (b.at && now - b.at < b.walk + (doing ? 8000u : 0u)) return BOARD_WAIT;  // to the end, on deck already or not
    if (!off || (b.at && now - b.at > 30000)) b = Board{};
    if (!off || b.tries >= 2 || boatSpeed > 1.5f || across2 > 15.f * 15.f) return BOARD_NO;
    ++b.tries; b.at = now; b.walk = 3000 + uint32_t(__builtin_sqrtf(across2) * 700.f);  // seen: 4 m in 4.5 s
    return BOARD_ORDER;
}

// ...and off it again once you've left it (there are no routes on a deck: seen standing there 15 s until you were 26 m away).
// aboard: they stand on a boat you aren't on. hold: you're climbing, or swimming close by: they wait on deck. Two tries, then
// OFF_PUT: put by you; at once when the boat is moving. since: how long you've been off it
enum : int { OFF_NO = 0, OFF_ORDER, OFF_WAIT, OFF_PUT };
inline int offStep(Board& b, uint64_t& since, bool aboard, bool hold, bool doing, float boatSpeed, uint64_t now) {
    if (!aboard) {
        if (b.at && now - b.at < (doing ? 8000u : 700u)) return OFF_WAIT;  // in the air between the deck and the dock
        b = Board{}; since = 0; return OFF_NO;
    }
    if (hold) { since = 0; return OFF_WAIT; }
    if (!since) since = now;
    if (now - since < 1500) return OFF_WAIT;  // you may be stepping back on
    if (b.at && now - b.at > 30000) b = Board{};
    if (b.at && now - b.at < b.walk + (doing ? 8000u : 0u)) return OFF_WAIT;
    if (b.tries >= 2 || boatSpeed > 1.5f) return OFF_PUT;
    ++b.tries; b.at = now; b.walk = 6500;
    return OFF_ORDER;
}

// ---- a boat's deck as a place ----
// The game has no routes on a deck. Where you walked on it, in the boat's own measures (right, ahead, up), so it moves along
// with the boat: they walk the same way, around the cabin and never where you haven't been.
struct DeckTrail {
    static constexpr int N = 96;
    float x[N], y[N], z[N]; int n = 0;
    static float d2(float a, float b, float c) { return a * a + b * b + c * c; }
    void add(float px, float py, float pz) {
        if (n && d2(px - x[n - 1], py - y[n - 1], pz - z[n - 1]) < 0.36f) return;
        if (n == N) { for (int i = 1; i < N; ++i) { x[i - 1] = x[i]; y[i - 1] = y[i]; z[i - 1] = z[i]; } --n; }
        x[n] = px; y[n] = py; z[n] = pz; ++n;
    }
    // the last spot of yours within r of them, on their level; -1: none
    int near(float px, float py, float pz, float r) const {
        for (int i = n - 1; i >= 0; --i) if (d2(px - x[i], py - y[i], 0) < r * r && pz - z[i] < 1.f && z[i] - pz < 1.f) return i;
        return -1;
    }
    // where they walk next; -1: they're not on your way
    int next(float px, float py, float pz) const { const int i = near(px, py, pz, 0.9f); return i < 0 ? -1 : i + 1 < n ? i + 1 : i; }
};

// ---- a fence you climbed ----
// The navigation mesh has no way over it, so they walked all the way round. Where you were before and after the climb;
// someone still on the first side whose route is much longer than the straight line goes there and climbs too.
struct Hop { float fx = 0, fy = 0, fz = 0, tx = 0, ty = 0, tz = 0, h = 0; uint32_t seq = 0; uint64_t at = 0; };
// The game says "climbing" while you still run at it: 2 to 2.8 m before the wall in three climbs measured in game, so they
// stopped there and climbed the air. The wall is where you begin to rise; the way over it is where you face going up.
struct ClimbTrack {
    float low = 0, last = 0, top = 0; bool foot = false, wall = false;  // foot: 20 cm up; wall: 40 cm, no mere skip on the way to it
    void start(Hop& h, float x, float y, float z, float head) { *this = ClimbTrack{}; low = last = top = z; h.fx = x; h.fy = y; h.fz = z; h.h = head; }
    void step(Hop& h, float x, float y, float z, float head) {
        if (z > top) top = z;
        if (!wall && z < top - 0.1f) { foot = false; low = top = z; }
        if (!foot) {
            if (z < low) low = z;
            h.fx = x; h.fy = y; h.fz = low; h.h = head;
            foot = z > low + 0.2f;
        }
        if (foot && z > low + 0.4f) wall = true;
        if (!foot) {} else if (z > last + 0.02f) h.h = head;
        last = z;
    }
};
inline bool hopGood(const Hop& h) {
    const float dx = h.tx - h.fx, dy = h.ty - h.fy, dz = h.tz - h.fz, l2 = dx * dx + dy * dy;
    return l2 > 0.5f * 0.5f && l2 < 7.f * 7.f && dz < 1.5f && dz > -1.5f;  // over it, not up onto something
}
// 0 at the first side, 1 at the second
inline float hopSide(const Hop& h, float x, float y) {
    const float dx = h.tx - h.fx, dy = h.ty - h.fy, l2 = dx * dx + dy * dy;
    return l2 < 0.01f ? 0.f : ((x - h.fx) * dx + (y - h.fy) * dy) / l2;
}
inline bool hopFits(const Hop& h, float px, float py, float pz, float yx, float yy, uint64_t now) {
    if (!h.seq || now - h.at > 90000) return false;
    const float dx = px - h.fx, dy = py - h.fy, dz = pz - h.fz;
    return dx * dx + dy * dy < 15.f * 15.f && dz < 1.5f && dz > -1.5f && hopSide(h, px, py) < 0.4f && hopSide(h, yx, yy) > 0.6f;
}
inline bool hopWorth(float route, float straight) { return route > 2.f * straight + 12.f; }

// a companion walking over to you: from here on following does it
inline bool pathInsteadOfWalk(float d, uint64_t ms) { return d > 8.f || ms > 6000; }
// a companion's walk over to someone that stands still short of them, on the same floor, with them in sight (the caller looks):
// there's a counter between, so that's where they talk from. Not for a kiss or a hug (stop under 1.5 m): those need to be close
inline bool walkAcross(float stop, float flat, float dz, float speed, uint64_t stood) {
    return stop >= 1.5f && flat < 5.f && dz < 1.5f && dz > -1.5f && speed < 0.3f && stood > 4000;
}
// How an ordered walk to someone goes (locoIssue). The old commands push straight at the place: within 8 m of the person, where they
// were always used, people walked on the spot against garden walls (Molly Moore, 26 December). near: within those 8 m;
// seen: a clear line to them, or not known. Stage 2: a route left them standing.
enum WalkBy { WALK_ROUTE, WALK_ROUTE_SPOT, WALK_OLD, WALK_OLD_SPOT };
inline WalkBy walkBy(bool on, bool toSpot, float leftSpot, float left, int stage, bool near, bool seen) {
    if (!on) return toSpot ? WALK_OLD_SPOT : WALK_OLD;
    if (toSpot) return leftSpot > 1.f ? WALK_ROUTE_SPOT : WALK_OLD_SPOT;
    if (near && !seen) return WALK_ROUTE;
    return stage != 2 && left > 3.f ? WALK_ROUTE : WALK_OLD;
}
// a companion talking to someone else: over once you've gone this far from where you stood when it began (it was 50 m: one
// stood talking for a minute, 40 m behind), and none begins with them already that far from you
inline float talkReach(bool on) { return on ? 15.f : 50.f; }

// ---- really stuck ----
// Not "no nearer to you" (whoever runs behind a runner never is): within 3 m of one place all that time.
struct Stay { float x = 0, y = 0, z = 0; uint64_t at = 0, seen = 0; };
inline uint64_t stayFor(Stay& s, float x, float y, float z, uint64_t now) {
    const float dx = x - s.x, dy = y - s.y, dz = z - s.z;
    if (!s.at || now - s.seen > 1500 || dx * dx + dy * dy + dz * dz > 9.f) { s.x = x; s.y = y; s.z = z; s.at = now; }
    s.seen = now;
    return now - s.at;
}
// a floor below or above you (under a pier, down a wall) nobody finds a way in 10 s; else 20 s, more than 6 m off
inline bool stayStuck(uint64_t ms, float d, float level) { return level > 2.f ? ms > 10000 : d > 6.f && ms > 20000; }

// ---- on the ground (from walklog_local.h) ----
// Wounded or knocked out: no orders until it's over. Falling or tumbling: the same, 12 s at most. Afterwards 0.7 s to get up.
struct FloorWatch { unsigned long long since = 0, last = 0; };
constexpr unsigned long long FLOOR_LIMP = 12000, FLOOR_UP = 700;
inline bool floorHold(FloorWatch& w, bool limp, bool wounded, unsigned long long now) {
    if (!limp && !wounded) {
        w.since = 0;
        if (w.last && now - w.last < FLOOR_UP) return true;
        w.last = 0;
        return false;
    }
    if (wounded) { w.since = 0; w.last = now; return true; }
    if (!w.since) w.since = now;
    if (now - w.since > FLOOR_LIMP) { w.last = 0; return false; }
    w.last = now;
    return true;
}
