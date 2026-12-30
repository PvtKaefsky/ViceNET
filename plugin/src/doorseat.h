// E beside a car one of ViceNet's people drives: the seat of the door you're standing at, not always the front one. Seats as
// everywhere here: 0 front passenger, 1 rear left, 2 rear right. x, y: where you stand from the car's middle, x to its right, y to its front (m).
// drv: the driver's own y, sitting there: the front doors are beside it, the back seats about 0.95 m behind, in a short car as in a long one.
// Their own door, the front left, is the front seat. A taken seat: the nearest free one. -3: none of the three.
inline int doorSeat(float x, float y, float drv, const bool (&freeSeat)[3]) {
    const float kSide = 0.95f, kRow = 0.95f;
    const struct { float x, y; int seat; } door[4] = {{kSide, drv, 0}, {-kSide, drv, 0}, {-kSide, drv - kRow, 1}, {kSide, drv - kRow, 2}};
    int best = -3; float bd = 0.f;
    for (const auto& d : door) {
        if (!freeSeat[d.seat]) continue;
        const float dx = x - d.x, dy = y - d.y, q = dx * dx + dy * dy;
        if (best == -3 || q < bd) { best = d.seat; bd = q; }
    }
    return best;
}
// besideDoors: x as a distance to either side. Beside the car, from the front doors to the back ones: not in front, not behind (the trunk).
inline bool besideDoors(float x, float y) { return x > 0.6f && x < 2.4f && y > -1.8f && y < 1.4f; }
// besideCar: the same, or up to about 3.5 m off its side and looking at it.
// fx, fy: which way you look, in the car's own directions as x and y. Behind it, looking at the trunk: no.
inline bool besideCar(float x, float y, float fx, float fy) {
    const float ax = x < 0 ? -x : x;
    if (besideDoors(ax, y)) return true;
    if (ax < 1.3f || ax > 4.5f || y < -2.6f || y > 2.2f) return false;
    const float dx = (x < 0 ? -1.f : 1.f) - x, dy = (y < -1.2f ? -1.2f : y > 1.f ? 1.f : y) - y, dot = dx * fx + dy * fy;
    return dot > 0 && dot * dot > 0.36f * (dx * dx + dy * dy);  // within about 53 degrees
}

// The places you gave your companions in your car ("you drive from now on", "you ride up front", "you're in the back with me").
enum : unsigned char { SEAT_ANY = 0, SEAT_DRIVER = 1, SEAT_FRONT = 2, SEAT_BACK = 3 };
// seatsFor: who gets which free passenger seat, for everyone still getting in, in their order. role[i]: their place; freeSeat[s]: seat s (0 front,
// 1 and 2 the back, more on the outside) is free; out[i]: the seat, -3 none left. First whoever has a place gets it; then the ones whose place is taken
// (and the driver, when you drive yourself) any other; then everybody else what's left.
inline void seatsFor(const unsigned char* role, int n, bool* freeSeat, int seats, int* out) {
    auto take = [&](int from, int to) { for (int s = from; s < to && s < seats; ++s) if (freeSeat[s]) { freeSeat[s] = false; return s; } return -3; };
    for (int i = 0; i < n; ++i) out[i] = role[i] == SEAT_FRONT ? take(0, 1) : role[i] == SEAT_BACK ? take(1, 3) : -3;
    for (int pass = 0; pass < 2; ++pass)
        for (int i = 0; i < n; ++i)
            if (out[i] == -3 && (role[i] != SEAT_ANY) == (pass == 0)) out[i] = take(0, seats);
}
