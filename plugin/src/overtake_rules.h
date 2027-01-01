#pragma once
// Overtaking in a hurry. In a getaway the driver slowed down a lot behind a truck with the lane beside it empty. The driving style
// brakes for cars again (without that they never braked for one, and hit them), and the game changes lanes when it likes. Now: slowed down behind somebody
// for a moment and a lane beside them free: into it, past them, and on as before. Only decisions here; overtake.h asks the game and gives the orders.
namespace pass {
constexpr float kLane = 3.6f;
// a car as seen from ours: metres ahead and to the right along the road, and how fast it goes our way (below 0: towards us)
struct Car { float ahead, right, along; bool skip; bool empty = false; float axis = 9.f; bool facing = false; float side = 0.f; float slowing = 0.f; };  // empty: standing there with nobody at the wheel
// axis: half the turn from our way to the line they stand or drive along (tangent, above 0 to the right); 9: across it. facing: the other way round. side: how fast it goes to our right
// skip: never overtaken (yours, for those after you), but in the way like any other
inline float mag(float x) { return x < 0 ? -x : x; }
// who holds us up: the nearest one ahead in our lane, slower than we want to be. -1 nobody
inline int blocker(const Car* c, int n, float v, float want) {
    int best = -1;
    const float reach = 14.f + 1.2f * v;
    for (int i = 0; i < n; ++i) {
        if (c[i].ahead < 3.f || c[i].ahead > reach || mag(c[i].right) > 1.7f) continue;
        if (best < 0 || c[i].ahead < c[best].ahead) best = i;
    }
    return best >= 0 && !c[best].skip && c[best].along > -1.f && c[best].along < 0.85f * want ? best : -1;
}
// is the lane on that side (-1 left, 1 right) free for as long as it takes to get past b?
inline bool laneFree(const Car* c, int n, int b, int side, float v, float want, int* who = nullptr, int* why = nullptr) {  // who shuts it; why: 2 beside, 3 up with them, 4 from behind (LaneIs)
    auto shut = [&](int i, int w) { if (who) *who = i; if (why) *why = w; return false; };
    const float mid = kLane * float(side), past = c[b].ahead + 12.f;
    float gain = want - c[b].along; if (gain < 3.f) gain = 3.f;
    float secs = past / gain; if (secs > 6.f) secs = 6.f; if (secs < 2.f) secs = 2.f;
    for (int i = 0; i < n; ++i) {
        if (i == b || mag(c[i].right - mid) > 2.2f) continue;
        const float a = c[i].ahead, w = c[i].along;
        if (a > -7.f && a < past) return shut(i, 2);                                                     // beside us, or beside them
        if (a >= past && w < 0.6f * want && a + w * secs < want * secs + 6.f) return shut(i, 3);         // we'd be up with it, or it with us, by then
        if (a <= -7.f && w > v && a + (w - v) * 3.f > -7.f) return shut(i, 4);                           // coming up from behind
    }
    return true;
}
// slowed down behind somebody, wanting to go a good deal faster
inline bool heldUp(float v, float want) { return want >= 12.f && v < 0.85f * want; }
// how fast to go past
inline float faster(float want, float theirs) { const float f = theirs + 7.f; return f > 42.f ? 42.f : f > want ? f : want; }
enum End { GOING, PAST, SHUT, LONG };
// on the way past: behind: how far they are ahead of us now
inline End over(float ahead, bool open, unsigned long long ms) { return ahead < -8.f ? PAST : ms > 8000 ? LONG : !open && ahead > 6.f ? SHUT : GOING; }
}  // namespace pass
// A getaway in the game's own style. 0x00100014 is what its scripts give whoever gets away (robbergetawaydriver, bankrobberygetaway,
// freewaychase and some 25 more): SteerForCars 4, SteerForPeds 0x10, ChangeLanes 0x100000; no stopping for cars (1), people (2) or lights (0x80). Ours
// (kFlee, kRush) stops for cars, so behind one they waited. 35 m/s at most, bankrobberygetaway's own.
namespace dash {
// 0x14 steers round cars and people only. With SteerForObjects 0x20,
// 0x00100034, as the game's own scripts have it too (cubanintro and others, 8 times)
// 0x8 on top: round the ones standing there too
constexpr unsigned kStyle = 0x0010003Cu;
constexpr float kTop = 35.f;
// aboard: you're in that car; road: no boat, aircraft or train; slower than 12 m/s it's a move out of a tight spot (getaway.go, sidePoint): ours
inline bool use(bool on, bool aboard, bool road, float speed) { return on && aboard && road && speed >= 12.f; }
// To a place, from standing, it doesn't get going in it (7 s at 0.00 m/s, nothing in the way; the same order, given at
// 5 m/s, took it to 100 km/h). So there: off in ours, the game's once it rolls, ours again when it has come to a stop. With no place to go to (wander) it
// does. was: in the game's now; v: m/s
inline bool rolls(bool wander, bool was, float v) { return wander || v >= (was ? 1.f : 5.f); }
inline float pace(bool game, float v) { return game && v > kTop ? kTop : v; }
// The style steers round cars and never brakes for one: with no way round, into the back of them. The speed to ask for: theirs, for
// whoever is right ahead in our way, once there's just room left to slow down to it (6 m/s2, and half a second); 0: nothing of the kind. In the next lane,
// or coming towards us: steering's job. Never below kCrawl: standing there, they'd be caught.
constexpr float kCrawl = 5.f;
constexpr float kSlow = 1.f;  // behind somebody who does move, 5 m/s at the least crept up into their back: their speed, however slow
// As fast as us and 5 m from middle to middle: nobody "slower", so it sat on their bumper. Nearer than this, bumper
// to bumper, it drops back, whatever their speed
inline float least(float v) { const float m = 1.5f + 0.2f * v; return m < 3.f ? 3.f : m; }  // 3: room to pull out from behind them (behind())
// Three times from some 90 km/h down to 18, for somebody standing 35 to 55 m on: parked beside the road, where the road bends. "Ahead" was
// straight on from the nose. So: along the bend it's driving (way), and an empty car, which goes nowhere and is steered round (0x8), counts later, and only
// when it's truly in the way. Ours: half the width that counts; from: bumper to bumper, where the brake begins
// Far off, a degree or two of the nose is a lane: less wide there
inline float ours(const pass::Car& c) {
    const float w = c.facing ? 1.2f : c.empty ? 1.4f : 1.7f, less = (c.ahead - 20.f) * 0.01f;
    return w - (less > 0.5f ? 0.5f : less > 0.f ? less : 0.f);
}
// and whoever is that far off has to stay in the way for a moment. same: the one it was the last time, since then
inline bool sure(bool same, unsigned long long ms, float ahead, float v) { return ahead < 20.f + 0.8f * v || (same && ms >= 350); }
inline float from(const pass::Car& c, float v, float shut) {
    const float stop = c.empty ? shut * shut / 20.f + 0.3f * shut : shut * shut / 12.f + 0.5f * shut;
    return stop > least(v) ? stop : least(v);
}
inline float axis(float side, float on) { const float s = on < 0 ? -side : side, c = on < 0 ? -on : on; return s / (1.f + c); }  // their nose, to our right and our way
// Standing askew, waiting to turn, it was taken for one
// on a bend. Somebody standing askew (over 14 degrees; less is our own nose) tells of a bend only when we're turning that way already
inline bool tells(const pass::Car& c, float k) { return pass::mag(c.along) >= 1.f || pass::mag(c.side) >= 1.f || pass::mag(c.axis) < 0.12f || (pass::mag(k) > 0.003f && k * c.axis > 0.f); }
// k: how the way bends, 1/m, above 0 to the right
inline void way(pass::Car* c, int n, float k) {
    for (int i = 0; i < n; ++i) {
        if (c[i].ahead <= 0.f) continue;
        // somebody driving stands along their lane: ours and theirs, on one and the same bend, turn as much each side of the line between us. That's known
        // before the bend begins, and half of what our nose is off falls out. Empty ones stand as they like
        if (!c[i].empty && pass::mag(c[i].axis) < 0.4f && tells(c[i], k)) { c[i].right -= c[i].ahead * c[i].axis; continue; }
        float off = 0.5f * k * c[i].ahead * c[i].ahead; const float most = 0.5f * c[i].ahead;
        c[i].right -= off > most ? most : off < -most ? -most : off;
    }
}
// turned: the heading's change (rad, to the left above 0) in secs; was: the bend as last known
// how far to the right the road has gone, that far on; a third of the way at most
inline float bentBy(float k, float ahead) { const float o = 0.5f * k * ahead * ahead, m = ahead / 3.f; return o > m ? m : o < -m ? -m : o; }
// A lane by what the ground is made of, where the game's own "is it road" says no:
// g: 9, 20 and 32 m on in the lane, then 9 and 20 m on halfway over to it (a divider); all of them road
inline bool laneOfRoad(const char* g, int n) { for (int i = 0; i < n; ++i) if (g[i] != 'r') return false; return n >= 5; }
inline float bendOf(float was, float turned, float secs, float v) {
    if (v < 5.f || secs < 0.02f || secs > 0.6f) return 0.f;
    float k = -turned / secs / v; if (k > 0.06f) k = 0.06f; if (k < -0.06f) k = -0.06f;
    return was + 0.35f * (k - was);
}
inline float ease(const pass::Car* c, int n, float v, int* who = nullptr) {  // who: which of them
    float to = 0.f;
    for (int i = 0; i < n; ++i) {
        const float shut = v - c[i].along, gap = c[i].ahead - 5.5f;  // bumper to bumper, about
        if (c[i].ahead < 3.f || pass::mag(c[i].right) > ours(c[i]) || c[i].along < -1.5f) continue;
        const bool close = gap < least(v) && shut > -1.5f;
        if (!close && (shut < 3.f || gap > from(c[i], v, shut))) continue;
        const float ask = close ? c[i].along - 2.f : c[i].along + 1.f, w = c[i].along > 1.f ? (ask > kSlow ? ask : kSlow) : ask < kCrawl ? kCrawl : ask;
        if (!to || w < to) { to = w; if (who) *who = i; }
    }
    if (to < v) return to;
    if (who) *who = -1;
    return 0.f;
}
// seconds to get across a lane (why: see dodge)
inline float across(float v) { const float s = 1.2f + (v - 12.f) * 0.06f; return s < 1.2f ? 1.2f : s > 2.2f ? 2.2f : s; }
// Slowing down bit by bit: asked for a little less than it does, more so the harder it has to slow down (need, m/s2), all of it only when that's hard anyway. to: where it has to get to
inline float soft(float v, float to, float need) {
    if (need > 9.f) return to;
    const float ask = v - 1.5f - 0.5f * need;
    return ask > to ? ask : to;
}
constexpr float kClear = 2.1f;  // m aside: past them without touching
// the game's way past somebody given up after
// 0.4 s as "too late", braked, stood behind them; ours fell to 15-19 km/h 3 of 3. So the game does the driving round them, and for whoever is dead ahead
// three questions, in this order: 1 can I get past in time (a lane free)? 2 can I swerve (room beside them)? Then no brake. 3 neither: slower, bit by bit, from
// far enough off. Was it 1 or 2 and it's still dead on at them with a hard brake left (kHard), slower as well
enum Choice { NOBODY = 0, GO_PAST = 1, SWERVE = 2, SLOW = 3, RUN = 4 };  // RUN: GO_PAST with a run-up
constexpr float kHard = 6.f;                  // m/s2: more than this, and it brakes as hard as it can
constexpr float kRoom = 2.4f;                 // m from their middle to ours, swerving round them
// what it takes to be down to their speed when up with them, 0.15 s for the brake to bite
inline float lastNeed(const pass::Car& c, float v) { const float shut = v - c.along, gap = c.ahead - 5.5f - 0.15f * shut; return shut <= 0.f ? 0.f : shut * shut / (2.f * (gap < 0.5f ? 0.5f : gap)); }
// time enough to be clear of them on that side by the time we're up with them?
inline bool inTime(const pass::Car& c, int side, float v) {
    const float shut = v - c.along, go = pass::mag(c.right + kClear * float(side));
    return shut < 0.5f || (c.ahead - 5.5f) / shut >= across(v) * go / 3.6f;
}
// room beside b, mid: our middle then: nobody there while we're up with them, those coming towards us included
inline bool roomBeside(const pass::Car* c, int n, int b, float mid, float v) {
    float shut = v - c[b].along; if (shut < 3.f) shut = 3.f;
    const float t = (c[b].ahead + 6.f) / shut, till = c[b].ahead + c[b].along * t + 6.f;  // up with them, and there
    for (int i = 0; i < n; ++i) {
        if (i == b || pass::mag(c[i].right - mid) > 2.1f) continue;
        const float then = c[i].ahead + c[i].along * t;
        if (c[i].ahead > -6.f && (c[i].ahead < c[b].ahead + 8.f || then < till + 4.f)) return false;
        if (c[i].ahead <= -6.f && c[i].along > v && c[i].ahead + (c[i].along - v) * t > -6.f) return false;
    }
    return true;
}
// Boxed in, it drove 3 to 6 m behind them at 60 to 120 km/h, and between two brakes
// back to full speed (52, 82, 52 km/h): they brake, it hits. And for somebody standing never less than 18 km/h. So the speed goes by the distance, all the time:
// theirs at `apart` seconds behind them, more the further off, as much as brake (m/s2; what it does when told to slow down: 5 to 6) takes away again in time
// slowing: they brake, by so much (m/s2): then where they come to a stand is what counts, and 0.4 s until ours bites
inline float root(float x) { if (!(x > 0.f)) return 0.f; float r = x > 1.f ? x : 1.f; for (int i = 0; i < 14; ++i) r = 0.5f * (r + x / r); return r; }
inline float follow(float gap, float w, float apart, float brake, float slowing = 0.f) {
    const float over = gap - 1.5f - apart * w;
    float s = over < 0.f ? w + 0.6f * over : w + root(2.f * brake * over);
    if (slowing > 1.f) {
        const float late = 0.4f * brake, stop = root(late * late + 2.f * brake * (gap > 1.5f ? gap - 1.5f : 0.f) + w * w * brake / slowing) - late;
        if (stop < s) s = stop;
    }
    return s;
}
constexpr float kApart = 0.9f, kBrake = 4.5f;       // no way round them
constexpr float kApartOut = 0.5f, kBrakeOut = 4.5f; // a way round: nearer, but still in time if it stays behind them
// "Floor it" behind people
// who stand and wait: out to the left from a standstill 6 m behind them, then "wedged", back, and off to a side, into two cars and a man. "Floor it" is
// never to stop: somebody standing is seen early, a way round them looked for before it's too near, and only once it is too near does it wait. With nobody after
// you. So: a way round from dodge()'s early distance on; none: down to a walk kOff behind them (bumper to bumper), still looking; nearer than kNear there's no
// getting out any more: it waits there, at the lights until they go (90 s at most), elsewhere 12 s; then as before for 15 s. Waits only behind somebody at the wheel.
constexpr float kOff = 8.f, kNear = 9.5f, kLook = 0.6f;  // m between the bumpers; m middle to middle; m/s, from kOff to kNear
inline bool stands(const pass::Car& c) { return pass::mag(c.along) < 1.f && pass::mag(c.side) < 1.f; }
struct Queue { unsigned long long since = 0, lit = 0, over = 0, next = 0; bool out = false; unsigned long long still = 0, back = 0, backed = 0, again = 0; };  // the last four: backs
// While it
// waited nothing was looked for. Now: a lane going our way, free past them, is taken, slowly, as long as there's room left to turn out behind them (kTurnOut,
// middle to middle). next: when to try again; out: on the way out now
constexpr float kTurnOut = 8.5f, kOutSpeed = 8.f, kOutTurn = 2.5f;  // m; m/s beside them; m/s until clear of their corner
constexpr unsigned long long kOutAgain = 4000;
inline bool leaves(const Queue& q, bool waiting, float ahead, float v, unsigned long long now) { return waiting && v < 1.f && ahead >= kTurnOut && ahead < 45.f && now >= q.next; }
// is the lane beside b one that goes our way? Somebody in it facing us: no. The right one: yes; the left one: only with somebody in it who goes, or stands, our way
inline bool goesOurs(const pass::Car* c, int n, int b, int side) {
    bool same = false;
    for (int i = 0; i < n; ++i) {
        if (i == b || pass::mag(c[i].right - c[b].right - pass::kLane * float(side)) > 1.8f || pass::mag(c[i].ahead) > 60.f || pass::mag(c[i].axis) > 0.2f) continue;
        if (c[i].facing) return false;
        same = true;
    }
    return side > 0 || same;
}
// No lane going our way free for kAgWait: past them on the side of the oncoming traffic, as
// the last way. Only with all of it so: a row short enough, an end to it with room to come back in, nobody on that side nor coming on it for as long as it takes,
// nobody crossing behind the row, and that side seen (rays, agSee) as far as somebody at kAgTheirs could come from. The game's list of cars near ends at 34 m in
// heavy traffic: not enough by itself
constexpr unsigned long long kAgWait = 3000, kAgSure = 500;
constexpr float kAgSpeed = 10.f, kAgTheirs = 17.f, kAgRow = 32.f, kAgGap = 16.f, kAgIn = 9.f;  // m/s; m/s; m to the last of the row; m from one to the next with room for us between; m past the last, back in
// the last one of the row standing there from b on, m ahead
inline float rowEnd(const pass::Car* c, int n, int b) {
    float end = c[b].ahead;
    for (bool more = true; more;) {
        more = false;
        for (int i = 0; i < n; ++i) if (c[i].ahead > end && c[i].ahead < end + kAgGap && pass::mag(c[i].right - c[b].right) < 1.8f) { end = c[i].ahead; more = true; }
    }
    return end;
}
inline float agTime(float end) { return 4.8f + (end + kAgIn) / kAgSpeed; }   // s, from standing until back in
inline float agSee(float end) { return end + kAgIn + kAgTheirs * agTime(end); }
// Behind a single car it's out there from 2.1 to 5.9 s, and
// up to 2.1 s it still goes back for whoever shows up. So 88 m do: nobody up to 47 km/h gets to us without braking, nobody up to 54 if they brake
// from: the end of the row when it set out, 0: not yet
constexpr float kAgOne = 11.5f, kAgNear = 88.f;
inline float agLook(float end, float from = 0.f) {
    if (from <= 0.f) from = end;
    return from <= kAgOne ? kAgNear - (from > end ? from - end : 0.f) : agSee(end);
}
inline bool agBack(float ahead, float off) { return ahead > 6.f && off < 1.5f; }  // off: how far out from behind them we are. Back behind them still possible
enum AgWhy { AG_FREE, AG_LONG, AG_CROSSES, AG_ON_IT, AG_COMES, AG_BEHIND };
inline int agWhy(const pass::Car* c, int n, int b, float end) {
    if (!(end <= kAgRow)) return AG_LONG;
    const float secs = agTime(end), back = end + kAgIn;
    for (int i = 0; i < n; ++i) {
        if (i == b) continue;
        const float off = c[i].right - c[b].right, a = c[i].ahead, w = c[i].along;
        if (pass::mag(c[i].side) > 2.f && a > end - 4.f && a < back + 12.f && pass::mag(off) < 45.f) return AG_CROSSES;   // crossing where we'd come back in
        if (off > -1.8f || off < -pass::kLane - 2.4f) continue;
        if (a > -7.f && a < back + 6.f) return AG_ON_IT;                       // on it
        if (w < -1.f && a > 0.f && a + w * secs < back + 6.f) return AG_COMES;  // coming
        if (a <= -7.f && w > 1.f && a + w * 4.f > -7.f) return AG_BEHIND;        // from behind us
    }
    return AG_FREE;
}
inline bool agFree(const pass::Car* c, int n, int b, float end) { return agWhy(c, n, b, end) == AG_FREE; }
// on that side now, left: m still to go until back in. Does somebody there get to us first? Then it stops, theirs to go round or wait
inline bool agMeets(const pass::Car* c, int n, float ours, float left, float v) {  // ours: how far to our right the middle of that lane is
    const float slow = v < kAgSpeed ? kAgSpeed - v : 0.f, secs = left / kAgSpeed + slow * slow / (5.f * kAgSpeed) + 1.f;  // picking up at 2.5 m/s2; and off that side again
    for (int i = 0; i < n; ++i) {
        const float a = c[i].ahead, w = c[i].along;
        if (a < 2.f || w > -0.5f || pass::mag(c[i].right - ours) > 2.2f) continue;
        if (a + w * secs < left + 3.f) return true;
    }
    return false;
}
// off: how far aside of them we are. Where to steer for, m ahead on the lane's line, and how fast
inline bool outYet(float off) { return pass::mag(off) > 1.4f; }
constexpr float kAimTurn = 3.f, kAimWide = 3.f, kWideTo = 0.8f;
inline float outAim(float off, float v) { return outYet(off) ? 4.f + v : kAimTurn; }
inline float outWide(float off) { return pass::mag(off) < kWideTo ? kAimWide : 0.f; }  // m past the lane's line, to turn in time
// A light that stays shut for all of them: ordinary waits that night were over by 56 s, the
// others took 136 s and more. They stood 7 m behind the one ahead, too near to turn out (kTurnOut), the lane on the right empty: a little backwards first, once
// a lane is seen free, and only with room behind. still: since when neither we nor the one ahead have moved
constexpr unsigned long long kStuck = 60000, kBackAgain = 30000, kBackThen = 3000;  // ms: the light is stuck; till the next try; to get out once backed up
constexpr float kBackAim = 9.5f;  // m to them, afterwards
inline void stillFor(Queue& q, bool somebody, float w, float v, unsigned long long now) {
    if (!q.still || !somebody || v > 0.7f || w > 0.5f || w < -0.5f) q.still = now;
}
inline bool backs(const Queue& q, bool waiting, float ahead, float v, unsigned long long now) {
    return waiting && !q.back && v < 0.5f && ahead > 3.f && ahead < kTurnOut && q.still && now - q.still >= kStuck && now >= q.again;
}
inline float backBy(float ahead) { const float m = kBackAim - ahead; return m < 1.5f ? 1.5f : m > 5.f ? 5.f : m; }
// somebody on foot where it would back up to: behind and right in m from the middle of the car
inline bool underneath(float behind, float right, float metres) { return behind > 1.5f && behind < 3.f + metres + 2.f && right > -1.8f && right < 1.8f; }
// ahead: the nearest in our lane with a driver, middle to middle, 99 nobody; w: their speed; light: they, or one by us going our way, wait at a light
inline bool queued(Queue& q, bool on, float ahead, float w, float v, bool light, unsigned long long now) {
    if (!on) {
        q.since = q.lit = 0;
        if (now < q.over || ahead < 3.f || ahead > 45.f || w > 0.5f || w < -0.5f) return false;
        if (v > 3.5f || ahead > kNear) return false;
        q.since = now;
    }
    if (light) q.lit = now;
    if (ahead > 45.f || w > 3.5f) return false;  // off they go
    if (now - q.since > (q.lit && now - q.lit < 10000 ? 90000u : 12000u)) { q.over = now + 15000; return false; }
    return true;
}
// Held kApartOut behind them it does their speed, and with none to spare the game has no reason to go round. Asked for more than
// theirs from 8 to 35 m behind, it got past 7 times of 12. So, the lane free: a run-up. As much faster as leaves the time to get across, never more than the
// brake can take away again; kRunMs at most when it doesn't pull out, then back to the usual distance for kRunRest
// The game goes round somebody only when it's near: from 8
// to 13 m behind them it did, 5 of 5 with the lane staying free. So the run-up goes on to kNose, for kRunNear at most when it doesn't pull out there
constexpr float kApartRun = 0.15f, kNose = 8.f;    // kNose: m middle to middle, and kApartRun behind them: near
constexpr float kRunMore = 2.5f, kRunLeast = 1.5f;  // m/s on top of theirs
constexpr unsigned long long kRunMs = 7000, kRunNear = 2500, kRunRest = 3000, kRunGap = 300;  // kRunGap: shut for a moment (a single reading)
inline float runUp(float gap, float w, float v, float slowing) {
    const float over = gap - 1.5f - kApartRun * w, usual = follow(gap, w, kApart, kBrakeOut, slowing), most = follow(gap, w, kApartRun, kBrakeOut, slowing);
    float s = kRunLeast + (over > 0.f ? over / across(v) : 0.f); s = w + (s < kRunMore ? s : kRunMore);
    if (s > most) s = most;
    return s > usual ? s : usual;
}
struct Run { unsigned long long since = 0, near = 0, open = 0, rest = 0; float from = 0.f; };
// open: the way past them is free; same: still the same car; right, ahead: where it is
inline bool running(Run& r, bool same, bool open, float right, float ahead, float w, unsigned long long now) {
    if (!same) { r.since = r.near = 0; r.rest = 0; }
    if (open) r.open = now;
    if (now < r.rest) return false;
    if (!r.since) { if (!open) return false; r.since = now; r.near = 0; r.from = right; }
    if (now - r.open > kRunGap) { r.since = 0; return false; }
    if (!r.near && ahead < kNose + kApartRun * w) r.near = now;
    if ((now - r.since > kRunMs || (r.near && now - r.near > kRunNear)) && pass::mag(right - r.from) < 0.8f) { r.since = 0; r.rest = now + kRunRest; return false; }
    return true;
}
// Only who's in our lane already was braked for.
// Now whoever will be, a second from now, going across as we do. was: how far to the right they were secs ago; since: how long it's been so, ms
inline bool mergesInto(const pass::Car& c, float was, float secs, float v) {
    const float r = c.right, side = pass::mag(r);
    if (c.ahead < 3.f || c.ahead > 60.f || c.empty || side <= ours(c) || side > 5.f || c.along < -1.5f || v - c.along < 3.f || secs < 0.05f || secs > 0.6f) return false;
    const float rate = (r - was) / secs;  // below 0 with them on our right: nearer to our line
    if (r * rate >= 0.f || pass::mag(rate) < 0.8f || pass::mag(rate) > 6.f) return false;
    const float then = r + rate * 1.f;
    return r * then <= 0.f || pass::mag(then) < 1.2f;
}
constexpr unsigned long long kMergeMs = 200;
// Weaving on a straight street, 14 m behind an empty truck and pointing at it, the nose just swinging to
// the left: taken for a bend (way), which put the truck 2 m beside our way. An empty car by the road stands along it, so its own nose tells how far the road does turn
// up to there: no further than that is the bend believed. c: straight on from the nose (before way). off: how far to our right it is then. true: it's in our way
inline bool headsFor(const pass::Car& c, float k, float v, float& off) {
    if (!c.empty || c.ahead < 3.f || c.ahead > 6.f + 1.6f * v || pass::mag(c.axis) > 0.3f) return false;
    const float turn = 2.f * c.axis;  // rad, to the right above 0
    float r = c.right;
    if (turn * k > 0.f) {
        const float over = turn / k;  // m of bend it takes to turn that much; straight on from there
        r -= over < c.ahead ? turn * (c.ahead - 0.5f * over) : 0.5f * k * c.ahead * c.ahead;
    }
    off = r;
    return pass::mag(r) <= ours(c);
}
// a run-up in a bend: only a gentle one (some 120 m)
inline bool runBend(const pass::Car& c, float k) { return pass::mag(k) > 0.0085f || (pass::mag(c.axis) < 0.4f && pass::mag(c.axis) > 0.08f); }
// nobody coming towards us on that side for the 4 s it takes (seen to 120 m)
inline bool noneComing(const pass::Car* c, int n, int side, float base, float v) {
    for (int i = 0; i < n; ++i) if (c[i].along < -2.f && c[i].ahead > 0.f && pass::mag(c[i].right - base - pass::kLane * float(side)) <= 2.2f && c[i].ahead < 4.f * (v + 3.f - c[i].along)) return false;
    return true;
}
// At 16 km/h, 13 m behind somebody doing 3, with the lane beside free, 30 was asked for while it still stood straight behind them, and the lane shut again. Behind somebody who hardly moves: no faster than it goes, till it's out from behind them
inline float nearly(const pass::Car& c, float v) {
    if (c.along >= 3.f || c.ahead > 20.f || pass::mag(c.right) > 1.2f) return 1000.f;
    const float w = (c.along > 0.f ? c.along : 0.f) + 3.f;
    return v > w ? v : w;
}
// The ground there is the street's own. Nobody on it, no car: off the
// road as well where the game says so, if it calls the ground under us road, or it stands well aside
inline bool asideOf(bool car, bool ground, bool gameThere, bool gameHere, float right) { return ground || (!car && !gameThere && (gameHere || pass::mag(right) > 2.5f)); }
// the speed to ask for, 0: as fast as it was told (want); round(i): GO_PAST, SWERVE or NOBODY (no way round car i)
template <class Round> float decide(const pass::Car* c, int n, float v, float want, Round round, int* who, int* choice, bool early = false) {  // early: nobody after you (kOff)
    float to = 0.f; *who = -1; *choice = NOBODY;
    for (int i = 0; i < n; ++i) {
        const float gap = c[i].ahead - 5.5f, w = c[i].along > 0.f ? c[i].along : 0.f;
        if (c[i].ahead < 3.f || pass::mag(c[i].right) > ours(c[i]) || c[i].along < -1.5f) continue;
        if (early && stands(c[i])) {  // passStep looks for the way round; until it has one, down to a walk behind them
            float s = follow(gap - kOff + 1.5f, 0.f, 0.f, 4.f);
            if (s >= want) continue;
            if (s < kLook) s = kLook;
            const float hard = lastNeed(c[i], v);
            if (s < v && hard < kHard) s = soft(v, s, hard);
            if (!(to > 0.f) || s < to) { to = s; *who = i; *choice = SLOW; }
            continue;
        }
        float s = follow(gap, w, kApart, kBrake, c[i].slowing);
        if (s >= want) continue;
        int way = round(i);
        if (way != NOBODY) {
            s = follow(gap, w, way == GO_PAST && w > 2.f ? kApart : kApartOut, kBrakeOut, c[i].slowing);  // free, but not now: from further back, room for the run-up
            if (way == RUN) { way = GO_PAST; s = runUp(gap, w, v, c[i].slowing); }
            if (s > nearly(c[i], v)) s = nearly(c[i], v);
            if (s >= v) { if (!(to > 0.f)) { *who = i; *choice = way; } if (s >= want) continue; }
        }
        const float least = w > 1.f ? kSlow : 1.2f;  // somebody standing: up to them at a walk
        if (s < least) s = least;
        const float hard = lastNeed(c[i], v);
        if (s < v && hard < kHard && c[i].slowing < 2.f) s = soft(v, s, hard);
        if (!(to > 0.f) || s < to) { to = s; if (s < v || way == NOBODY) { *who = i; *choice = SLOW; } }
    }
    return to;
}
// Round them first, braking only with no way round. Who is to be gone
// round now: the nearest right ahead in our way, a bit (0.8 s) before ease() would have to brake for them, and with a second left at least to get across: with
// less it brakes, which makes the time. -1 nobody
// Seconds to get across, more the faster: 3.6 m to the side
// in 1.2 s at 40 km/h, in 2.2 from 105 on. With less left it brakes
inline int dodge(const pass::Car* c, int n, float v, bool early = false) {  // early: somebody standing: 3 s sooner than it takes to get across
    int best = -1;
    for (int i = 0; i < n; ++i) {
        const float shut = v - c[i].along, gap = c[i].ahead - 5.5f;
        if (c[i].ahead < 3.f || pass::mag(c[i].right) > ours(c[i]) || c[i].along < -1.5f || shut < 3.f) continue;
        const float brake = from(c[i], v, shut), way = across(v) * shut;
        if (early && stands(c[i]) ? gap > way + 3.f * shut : gap > (brake > way ? brake : way) + 0.8f * shut) continue;
        if (best < 0 || c[i].ahead < c[best].ahead) best = i;
    }
    return best >= 0 && !c[best].skip && c[best].ahead - 5.5f >= across(v) * (v - c[best].along) ? best : -1;
}
// behind them at their speed by now (it slowed down, no lane was free then), wanting to go a good deal faster: past them as well, with room to pull out
inline int behind(const pass::Car* c, int n, float v, float want) {
    const int b = pass::heldUp(v, want) ? pass::blocker(c, n, v, want) : -1;
    return b >= 0 && v - c[b].along < 3.f && c[b].ahead >= 8.f ? b : -1;
}
// The pace asked for drops to 18 m/s with every brake, and at 65 km/h nobody doing 55 was worth passing. In a getaway anybody slower than its top speed is; in a bend the pace is slow for the bend: as asked
inline float eagerFor(float want, float bend) { return pass::mag(bend) < 0.008f && want < kTop ? kTop : want; }
// Not past anybody in a bend: ours now (k: tighter than some 170 m), or where they are already (c.axis: half of what their nose is off ours). Behind them at their speed until it's straight
inline bool inBend(const pass::Car& c, float k) { return pass::mag(k) > 0.006f || (pass::mag(c.axis) < 0.4f && pass::mag(c.axis) > 0.05f); }
// the same road, higher or lower: on a slope they're that much up or down (slope: metres up for each metre on, off: how far on)
inline bool level(float dz, float slope, float off, float dist) { return pass::mag(dz) <= 5.f || pass::mag(dz - slope * off) <= 3.5f + 0.04f * dist; }
// the side to try first: where less is to be crossed (-1 left)
inline int firstSide(float right) { return right < -0.3f ? 1 : -1; }
// what it takes to be down to their speed when up with them
inline float need(const pass::Car& c, float v) { const float shut = v - c.along, gap = c.ahead - 5.5f; return shut <= 0.f ? 0.f : shut * shut / (2.f * (gap < 1.f ? 1.f : gap)); }
// Out of a jam (kAround, 29 km/h) it goes round cars and never brakes for one, and told to
// stop for them it would stand behind the same one again. So the nearer somebody is right in front, the slower, down to a walk: time to steer, and a nudge at
// worst. want: the speed it was told; 3 m/s2, 1 m left between the bumpers
constexpr float kWalk = 1.2f;
inline float creep(const pass::Car* c, int n, float v, float want) {
    float to = want;
    for (int i = 0; i < n; ++i) {
        if (c[i].ahead < 3.f || c[i].ahead > 30.f || pass::mag(c[i].right) > 2.f) continue;
        const float gap = c[i].ahead - 5.5f - 1.f - 0.3f * v, along = c[i].along > 0.f ? c[i].along : 0.f;
        const float f = along + (gap > 0.f ? __builtin_sqrtf(2.f * 3.f * gap) : 0.f);
        if (f < to) to = f;
    }
    return to < kWalk ? kWalk : to;
}
// Whoever comes across, by where they'll be: along our way (k: how it bends) at our speed, and them straight on at theirs. Would we be there
// while they are, the brake hard enough to come after them, once it takes kCross (m/s2); 0: nothing of the kind. to: the speed for that, to a halt nearly
// (the least: below 1 m/s it's our own style's, that stops for cars). In 13500 crossings made up (tests/overtake_test.cpp) few meet after all, all at a walk
constexpr float kCross = 2.5f, kCreep = 0.5f;
struct Bent { float right, along, side; };
inline Bent bent(const pass::Car& c, float k) {  // against the way as it runs where they are
    float phi = k * c.ahead; phi = phi > 1.f ? 1.f : phi < -1.f ? -1.f : phi;
    const float sn = phi - phi * phi * phi / 6.f, cs = 1.f - phi * phi / 2.f + phi * phi * phi * phi / 24.f;
    return Bent{c.right - 0.5f * phi * c.ahead, c.along * cs + c.side * sn, c.side * cs - c.along * sn};
}
inline float cross(const pass::Car& c, float v, float k, float& to, float from = kCross) {
    if (c.empty || v < 0.3f || c.ahead < 3.f || c.ahead > 4.f * v + 10.f) return 0.f;
    const Bent b = bent(c, k);
    const float s = b.side, half = 3.4f;  // half their length and half our width
    if (pass::mag(s) < 2.f || pass::mag(s) < 1.2f * pass::mag(b.along)) return 0.f;
    float in = ((s > 0 ? -half : half) - b.right) / s; const float out = ((s > 0 ? half : -half) - b.right) / s;
    if (out <= 0.f || in > 4.f) return 0.f;
    if (in < 0.f) in = 0.f;
    const float a1 = c.ahead + b.along * in, a2 = c.ahead + b.along * out, near = (a1 < a2 ? a1 : a2) - 4.4f, far = (a1 > a2 ? a1 : a2) + 4.4f;
    if (far < v * (in - 0.1f) || near > v * (out + 0.3f)) return 0.f;  // past before they come; or they're gone by then
    const float T = out + 0.3f, D = near < 0.5f ? 0.5f : near;
    const float need = 2.f * D < v * T ? v * v / (2.f * D) : 2.f * (v * T - D) / (T * T);
    to = near < 1.f || D / T < kCreep ? kCreep : D / T;
    return need >= from && to < v ? need : 0.f;
}
// slowed down for them already, and any faster we'd meet after all: no faster until they're out of the way
inline bool holds(const pass::Car& c, float v, float k) { float to; return cross(c, v, k, to, 0.1f) > 0.f || cross(c, v + 3.f, k, to, 0.1f) > 0.f || cross(c, v + 7.f, k, to, 0.1f) > 0.f; }
// from the lane beside into ours, right in front: as good as in it already
inline bool cutsIn(const pass::Car& c, float k) {
    if (c.empty || c.ahead < 4.f || c.ahead > 30.f) return false;
    const Bent b = bent(c, k);
    const float r = pass::mag(b.right), s = pass::mag(b.side);
    return r > 1.7f && r < 5.f && b.right * b.side < 0.f && s > 1.f && s < 0.5f * b.along && r - 2.f < 1.2f * s;
}
// On the way past, nobody braked for the one being passed, out from behind them or not. Now:
// braking for them already takes kLate (m/s2) and, going aside as fast as it does, it would still meet their back: late. aside: our own speed to the right
constexpr float kLate = 6.5f;
inline bool late(const pass::Car& c, float v, float aside) {
    const float shut = v - c.along, gap = c.ahead - 5.5f < 0.5f ? 0.5f : c.ahead - 5.5f;
    const float room = gap - 0.3f * shut;  // the brake takes a moment
    if (c.ahead < 3.f || shut < 1.5f || shut * shut < 2.f * kLate * room || pass::mag(c.right) >= kClear) return false;
    return pass::mag(c.right + (c.side - aside) * (gap / shut)) < kClear;
}
// A nose turned a little used to count as getting out in time, and it ran into the back of somebody standing at a light. For somebody standing: no faster than it began until it's out from
// behind them, and able to stop short of them, with room to turn out, until it has gone aside for real (moved: m, since it began)
constexpr float kMoved = 1.f;
inline float outStanding(float ask, const pass::Car& c, float moved, float began) {
    if (pass::mag(c.right) >= kClear || c.ahead < 3.f) return ask;
    const float most = began > kOutSpeed ? began : kOutSpeed;
    if (ask > most) ask = most;
    if (moved >= kMoved) return ask;
    const float s = follow(c.ahead - 5.5f - kOff + 1.5f, 0.f, 0.f, 4.f), least = c.ahead > kTurnOut + 2.f ? kOutTurn : kLook;
    return s < least ? least : s < ask ? s : ask;
}
// how far on to aim, for a turn of the nose of some 4 degrees at speed
inline float aim(float v) { const float to = 0.8f * across(v) * v; return to < 8.f ? 8.f : to; }
// How it goes past: round people (0x10) and things (0x20), and straight to the point by the order's own "straight from that far
// off" (its last number). NOT 0x01000000: a straight line in GTA V, plane taxiing here, at taxi speed: 31 times past somebody, in every version, and
// 11 of over 3.5 s ended at 13 to 20 km/h, from 99 as from standing. Later two held 53 and 60, asked theirs + 25: never quicker, not always that slow. Likely, not proven
// Nor round cars (4, 8): it picks the side itself then. The lane's looked at here, late() brakes
constexpr unsigned kPast = 0x10u | 0x20u;
// it goes the other way all the same: they've moved that much (m) to the wrong side of us. side: ours; from, right: where they were, and are
inline bool wrongWay(int side, float from, float right) { return (right - from) * float(side) > 1.2f; }
// so it was not for the point being near; still, that lies kFar on, along the same line, not to be arrived at: how many times as far
constexpr float kFar = 200.f;
inline float reach(float to) { return kFar / to; }
// The order was given anew every 0.3 s; a drive begun anew may well lift the foot each
// time (not proven). So it stands while it still leads down the same lane: off: m the old point lies beside the new line, that far on; left: m to it
inline bool again(unsigned long long ms, float off, float left) { return ms >= 2500 || off > 5.f || off < -5.f || left < 0.5f * kFar; }
// Without the taxi flag and with the order kept: from over 80 km/h it held its speed, from under 60 it fell to some 15, 5 of 5.
// The slower, the more askew the point (up to 20 degrees). Whoever gets away in the game's own scripts never leaves the route for that: the drive goes on, and
// its style (theirs 0x00100014; kStyle has all of it) goes round cars and changes lanes. So that first, only the speed told; ours (a point in the next lane)
// once it's seen not to get out from behind them. Which of the two did it last is tried first
enum Way { GAME_WAY = 0, OUR_WAY = 1 };
inline bool wontGo(unsigned long long ms, float moved) { return ms >= 2000 && moved < 0.8f; }  // moved: m to the side since it began
// Still behind them: no faster than leaves the time to get across
inline float outAt(const pass::Car& c, float v, float quick) {
    if (pass::mag(c.right) >= kClear || c.ahead < 3.f) return quick;
    const float room = c.ahead - 5.5f - 2.f, f = c.along + (room > 0.f ? room / across(v) : 0.f), to = f > c.along + 1.5f ? f : c.along + 1.5f;
    return to < quick ? to : quick;
}
// ours, from their speed: not so askew, there's time
inline float aimBehind(float v, float shut) { const float to = aim(v); return shut < 3.f && to < 30.f ? 30.f : to; }
// a lane shut by a car: soon. By the road or a thing: when it stays so
constexpr unsigned long long kShutMs = 300, kShutCarMs = 200, kFreeMs = 250;  // kFreeMs: free as long before it starts
}  // namespace dash
