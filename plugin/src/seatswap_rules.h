#pragma once
// Put into a seat somebody sits in, the
// game leaves everybody where they are. So one after another, each step once the seat reads empty: the driver to a free seat, the other to the wheel, the
// driver to the seat that left. No seat free: the driver out of the car for a moment, only while it stands. Only decisions here; carstop.h does it.
namespace seatswap {
enum Do { WAIT, TO_FREE, OUT, TO_WHEEL, TO_SEAT, BACK, DONE, FAILED };
// who sits where, as read now
struct Seen { bool toAtWheel, fromAtWheel, wheelEmpty, seatEmpty, fromInSeat; int open; float speed; };  // open: a free seat besides, -2 none
constexpr unsigned long long kAgain = 150, kLong = 1500;  // ms: the same step once more; giving up
constexpr float kStands = 1.5f;
struct State { int last = WAIT; unsigned long long since = 0, at = 0; };
inline Do step(State& s, const Seen& e, unsigned long long now) {
    if (!s.since) s.since = now;
    Do d;
    if (e.toAtWheel) d = e.fromInSeat ? DONE : e.seatEmpty ? TO_SEAT : WAIT;
    else if (e.wheelEmpty) d = TO_WHEEL;
    else if (e.fromAtWheel) d = e.open != -2 ? TO_FREE : e.speed < kStands ? OUT : FAILED;
    else d = FAILED;  // somebody else took it
    if (d == DONE || d == FAILED) return d;
    if (now - s.since > kLong) return !e.toAtWheel && e.wheelEmpty && s.last != BACK ? (s.last = BACK, BACK) : e.toAtWheel ? DONE : FAILED;  // nobody at the wheel: the driver back
    if (d == WAIT || (d == s.last && now - s.at < kAgain)) return WAIT;
    s.last = d; s.at = now;
    return d;
}
}  // namespace seatswap

// E in the car: changing seats with a companion, at once. can: 1 a companion drives you, 2 you drive with one aboard. E alone takes the wheel (with Shift
// it's the game's own struggle for it, as before); Shift+E gives it (E alone is the horn). was: the key was down already (held, or the E you got in with);
// fresh: the game ticked just now (not paused: there E is the map's). What to do: can, or 0
inline int swapKey(int can, bool shift, bool was, bool typing, bool blocked, bool fresh) {
    if (!can || was || typing || blocked || !fresh) return 0;
    return shift == (can == 2) ? can : 0;
}
