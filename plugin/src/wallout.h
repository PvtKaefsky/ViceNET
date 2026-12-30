#pragma once
// Nose against a wall, a post or a low wall: not a traffic jam, so no waiting and no "round the cars". Something solid (not a car) right ahead is
// looked for, and they back up as far as it takes and as far as there is room. Only decisions here; vicenet.cpp asks the game (solidBy, backOutTick).

constexpr float kBumper = 3.4f;   // m from the middle of the car: this near, the nose is on it (half a car is 2 to 2.8)

constexpr float kCarBy = 4.8f;    // m, the same: a car this near is bumper to bumper (a queue leaves 2 m or more)
// Somebody ahead of you in your lane: ahead, right in m from your car; along: how much they face your way (1: just as you)
inline bool queueAhead(float ahead, float right, float along) { return ahead > 2.f && ahead < 45.f && right > -2.f && right < 2.f && along > 0.8f; }

// The same, near and in line: a queue, when somebody sits at its wheel
inline bool queueNear(float ahead, float right, float along) { return ahead < 16.f && queueAhead(ahead, right, along); }
// Whoever waits at a light on your side of the road, a lane or two over too: yours stands askew coming out of a parking place. Not the
// oncoming ones, nor the street across
inline bool lightNear(float ahead, float right, float along) { return ahead > -4.f && ahead < 45.f && right > -8.f && right < 8.f && along > 0.5f; }

// One backing up: over once they've come far enough, something is right behind, they don't move any more, or it takes too long.
struct BackRun { float x = 0, y = 0, far = 0; unsigned long long at = 0, until = 0, moved = 0; };
enum : int { BACK_GO = 0, BACK_FAR, BACK_BEHIND, BACK_STILL, BACK_LONG };
inline int backRun(BackRun& b, float x, float y, float speed, bool behind, unsigned long long now) {
    const float dx = x - b.x, dy = y - b.y;
    if (dx * dx + dy * dy >= b.far * b.far) return BACK_FAR;
    if (now >= b.until) return BACK_LONG;
    if (behind && now - b.at > 300) return BACK_BEHIND;
    if (speed > 0.4f || !b.moved) b.moved = now;
    return now - b.at > 900 && now - b.moved > 700 ? BACK_STILL : BACK_GO;  // the gear first
}
inline const char* backRunWord(int w) { return w == BACK_FAR ? "far enough" : w == BACK_BEHIND ? "something right behind" : w == BACK_STILL ? "it doesn't move" : "took too long"; }

// It doesn't move at all: once per backing up it's pushed free, back if there is room behind, else
// forward if there is room ahead. 0: held in on both ends, no push.
constexpr float kPush = 3.5f;                  // m/s
constexpr unsigned long long kPushMs = 1400;  // 0.9 s: 0.8 to 2.6 m, not clear of the tree
inline int pushWay(bool behind, bool ahead) { return !behind ? -1 : !ahead ? 1 : 0; }
// Somebody right behind from the first moment, 0 cm ten times over, a wall to the right, a car at the left
// corner, room ahead: every try was backwards, given up at once, never "it doesn't move", so never pushed. moved: m come since it began
inline bool heldIn(int over, float moved, bool pushed) { return !pushed && (over == BACK_STILL || (over == BACK_BEHIND && moved < 1.f)); }

// Braking to a stop (temp action 6). Held on for long, the game's driver begins to reverse some 3 s in: "the car still rolled" 2.94 to 3.11 s after nearly
// every brake, each of those braked again, and so on: small jolts backwards, standing. So only as long as stopping takes.
inline int brakeMs(float v, int most) { const int ms = 1200 + int((v > 0.f ? v : 0.f) * 180.f); return ms > most ? most : ms; }

