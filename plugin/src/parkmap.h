#pragma once
// What the driver knows of the place while parking: the stretch of kerb there, straight or bent, how big the car is, the rear bumper of
// the one parked ahead and the front bumper of the one behind. From it: where to stand, when to brake, and whether to go on forwards or backwards.
// Until now the kerb was read at two points and forgotten, every car was 5.3 m long, and the others were middle points.
// Pure rules, no game calls (tests/parkmap_test.cpp). Metres. A way is a unit vector. "along": up the street from the place; "out": to the right of it, to the kerb.
// sq: a square root.
struct ParkCar { float half = 1.f, nose = 2.6f, tail = 2.6f; };           // from the game's point of the car to its side, front and rear bumper
struct ParkPose { float x = 0.f, y = 0.f, fx = 0.f, fy = 1.f; };          // f: the way it faces
struct ParkBox { ParkPose at; ParkCar car; };
struct ParkRead { float along = 0.f, out = 0.f; bool ok = false; };       // the kerb read once
constexpr float kParkAir = 0.3f;     // body to kerb
constexpr float kParkGap = 0.6f;     // least room left to either bumper
constexpr float kParkNear = 9.f;     // the kerb is known this far along each way, and not beyond
constexpr int kParkReads = 11;
constexpr float kParkStep = 1.4f;    // 7 m each way
struct ParkMap {
    bool ok = false, kerb = false;                                        // kerb: read; else a line where it would be, by the place
    ParkPose frame, place;                                                // place: where to stand
    float out0 = 0.f, slope = 0.f, bend = 0.f; int used = 0;              // the kerb: out = out0 + slope * along + bend * along^2
    float front = 99.f, rear = -99.f;                                     // along: the bumper ahead, the bumper behind
    float slid = 0.f, moved = 0.f;                                        // the place against the one first picked: along, out
    ParkCar own;
};
inline float parkAbs(float v) { return v < 0.f ? -v : v; }
inline float parkAlong(const ParkPose& f, float x, float y) { return (x - f.x) * f.fx + (y - f.y) * f.fy; }
inline float parkOut(const ParkPose& f, float x, float y) { return (x - f.x) * f.fy - (y - f.y) * f.fx; }
inline ParkPose parkAtOf(const ParkPose& f, float along, float out) { return ParkPose{f.x + f.fx * along + f.fy * out, f.y + f.fy * along - f.fx * out, f.fx, f.fy}; }
// what the game says of a model, lo and hi corner; not believed when no car is like that
inline ParkCar parkCarOf(const float* lo, const float* hi) {
    ParkCar c; const float a = -lo[0], b = hi[0];
    const float half = a > b ? a : b, nose = hi[1], tail = -lo[1];
    if (half > 0.3f && half < 1.8f) c.half = half;
    if (nose > 0.8f && nose < 9.f && tail > 0.8f && tail < 9.f) { c.nose = nose; c.tail = tail; }
    return c;
}
inline float parkKerbAt(const ParkMap& m, float a) { return m.out0 + (m.slope + m.bend * a) * a; }
// the kerb through what was read: a line if one holds nearly all of it, else a bend. A driveway, a missed read, a hole: left out. false: too little to go by
inline bool parkFit(ParkMap& m, const ParkRead* r, int n) {
    constexpr float kOff = 0.2f, kMostSlope = 0.35f, kMostBend = 0.06f;   // a radius of 8 m
    auto holds = [&](float a, float b, float c, float& err) { int k = 0; err = 0.f; for (int i = 0; i < n; ++i) if (r[i].ok) { const float e = parkAbs(r[i].out - (a + (b + c * r[i].along) * r[i].along)); if (e <= kOff) { ++k; err += e; } } return k; };
    struct Best { int k = 0; float err = 1e9f, a = 0.f, b = 0.f, c = 0.f; } line, arc;
    auto tryIt = [&](Best& w, float a, float b, float c) {
        if (parkAbs(b) > kMostSlope || parkAbs(c) > kMostBend) return;
        float e; const int k = holds(a, b, c, e);
        if (k > w.k || (k == w.k && e < w.err)) { w.k = k; w.err = e; w.a = a; w.b = b; w.c = c; }
    };
    for (int i = 0; i < n; ++i) for (int j = i + 1; j < n; ++j) {
        if (!r[i].ok || !r[j].ok) continue;
        const float x0 = r[i].along, x1 = r[j].along, s = (r[j].out - r[i].out) / (x1 - x0);
        tryIt(line, r[i].out - s * x0, s, 0.f);
        for (int k = j + 1; k < n; ++k) {
            if (!r[k].ok) continue;
            const float x2 = r[k].along, c = ((r[k].out - r[i].out) / (x2 - x0) - s) / (x2 - x1), b = s - c * (x0 + x1);
            tryIt(arc, r[i].out - (b + c * x0) * x0, b, c);
        }
    }
    const bool bent = arc.k >= line.k + 2                                 // two reads more, or it's no bend
                      || (arc.k >= 6 && arc.k >= line.k && line.err > 0.06f * float(line.k) && arc.err < 0.4f * line.err);  // or as many, far closer
    const Best& w = bent ? arc : line;
    if (w.k < 5) return false;
    // least squares over those that hold
    float s0 = 0, s1 = 0, s2 = 0, s3 = 0, s4 = 0, t0 = 0, t1 = 0, t2 = 0;
    for (int i = 0; i < n; ++i) if (r[i].ok && parkAbs(r[i].out - (w.a + (w.b + w.c * r[i].along) * r[i].along)) <= kOff) {
        const float x = r[i].along, y = r[i].out, xx = x * x;
        s0 += 1.f; s1 += x; s2 += xx; s3 += xx * x; s4 += xx * xx; t0 += y; t1 += x * y; t2 += xx * y;
    }
    m.out0 = w.a; m.slope = w.b; m.bend = w.c;
    if (!bent) {
        const float d = s0 * s2 - s1 * s1;
        if (d > 1.f) { m.slope = (s0 * t1 - s1 * t0) / d; m.out0 = (t0 - m.slope * s1) / s0; }
    } else {
        const float d = s0 * (s2 * s4 - s3 * s3) - s1 * (s1 * s4 - s3 * s2) + s2 * (s1 * s3 - s2 * s2);
        if (d > 1.f) {
            m.out0 = (t0 * (s2 * s4 - s3 * s3) - s1 * (t1 * s4 - s3 * t2) + s2 * (t1 * s3 - s2 * t2)) / d;
            m.slope = (s0 * (t1 * s4 - s3 * t2) - t0 * (s1 * s4 - s3 * s2) + s2 * (s1 * t2 - t1 * s2)) / d;
            m.bend = (s0 * (s2 * t2 - t1 * s3) - s1 * (s1 * t2 - t1 * s2) + t0 * (s1 * s3 - s2 * s2)) / d;
        }
    }
    m.used = w.k;
    return true;
}
// from the kerb to the nearest part of the car, below 0: over it. wheels: only those, not the bumpers. 99: not known there
inline float parkClear(const ParkMap& m, const ParkPose& p, const ParkCar& c, bool wheels) {
    if (!m.kerb) return 99.f;
    float best = 99.f;
    const float w = wheels ? c.half - 0.05f : c.half, k = wheels ? 0.6f : 1.f, l[3] = {c.nose * k, 0.f, -c.tail * k};
    for (float a : l) for (int s = -1; s <= 1; s += 2) {
        const float x = p.x + p.fx * a + p.fy * w * float(s), y = p.y + p.fy * a - p.fx * w * float(s), at = parkAlong(m.frame, x, y);
        if (at > kParkNear || at < -kParkNear) continue;
        const float d = parkKerbAt(m, at) - parkOut(m.frame, x, y);
        if (d < best) best = d;
    }
    return best;
}
inline void parkCorner(const ParkBox& b, int i, float& x, float& y) {
    const float a = i < 2 ? b.car.nose : -b.car.tail, s = i == 0 || i == 3 ? b.car.half : -b.car.half;
    x = b.at.x + b.at.fx * a + b.at.fy * s; y = b.at.y + b.at.fy * a - b.at.fx * s;
}
// all of it past the kerb: scooters, a car on a forecourt
inline bool parkOffRoad(const ParkMap& m, const ParkBox& b) {
    if (!m.kerb) return false;
    for (int i = 0; i < 4; ++i) { float x, y; parkCorner(b, i, x, y); const float a = parkAlong(m.frame, x, y); if (a > kParkNear || a < -kParkNear || parkOut(m.frame, x, y) < parkKerbAt(m, a) + 0.1f) return false; }
    return true;
}
template <class Sq> inline ParkPose parkStand(const ParkMap& m, float along, Sq sq) {  // the car alongside the kerb there
    const float s = m.slope + 2.f * m.bend * along, n = 1.f / sq(1.f + s * s);
    ParkPose p = parkAtOf(m.frame, along, 0.f);
    p.fx = (m.frame.fx + m.frame.fy * s) * n; p.fy = (m.frame.fy - m.frame.fx * s) * n;
    if (!m.kerb) return p;
    float o = parkKerbAt(m, along) - m.own.half - kParkAir;               // first guess; then by its nearest corner (a bend)
    for (int i = 0; i < 2; ++i) { const ParkPose q = parkAtOf(m.frame, along, o); p.x = q.x; p.y = q.y; o += parkClear(m, p, m.own, false) - kParkAir; }
    const ParkPose q = parkAtOf(m.frame, along, o); p.x = q.x; p.y = q.y;
    return p;
}
// first: the place picked so far and the street's way there. false: no room for this car between those two bumpers, or the kerb is somewhere else altogether
template <class Sq> inline bool parkMake(ParkMap& m, const ParkPose& first, const ParkCar& own, const ParkRead* r, int n, const ParkBox* b, int boxes, Sq sq) {
    m = ParkMap{}; m.frame = first; m.own = own;
    m.kerb = parkFit(m, r, n);
    if (!m.kerb) { m.out0 = own.half + kParkAir; m.slope = m.bend = 0.f; }
    ParkPose p = parkStand(m, 0.f, sq);
    m.moved = parkOut(m.frame, p.x, p.y);
    if (m.moved > 4.f || m.moved < -1.f) return false;
    const float wide = 2.f * own.half + kParkAir + 0.2f;
    for (int i = 0; i < boxes; ++i) {
        float lo = 99.f, hi = -99.f, in = 99.f, far = -99.f;              // along; metres in from the kerb
        for (int k = 0; k < 4; ++k) {
            float x, y; parkCorner(b[i], k, x, y);
            const float a = parkAlong(m.frame, x, y), c = a > kParkNear ? kParkNear : a < -kParkNear ? -kParkNear : a, d = parkKerbAt(m, c) - parkOut(m.frame, x, y);
            lo = a < lo ? a : lo; hi = a > hi ? a : hi; in = d < in ? d : in; far = d > far ? d : far;
        }
        if (far < 0.f || in > wide) continue;                             // on the pavement, or out in the lane
        if (parkAlong(m.frame, b[i].at.x, b[i].at.y) >= 0.f) { if (lo < m.front) m.front = lo; } else if (hi > m.rear) m.rear = hi;
    }
    const float most = m.front - own.nose - kParkGap, least = m.rear + own.tail + kParkGap;
    if (least > most) return false;
    m.slid = 0.f < least ? least : 0.f > most ? most : 0.f;
    if (parkAbs(m.slid) > 3.f) return false;
    if (m.slid != 0.f) p = parkStand(m, m.slid, sq);
    m.moved = parkOut(m.frame, p.x, p.y);
    int over = 0;                                                         // the kerb comes out beside it, though the line through the rest passes by
    for (int i = 0; i < n; ++i) if (r[i].ok && r[i].along < m.slid + own.nose + 0.3f && r[i].along > m.slid - own.tail - 0.3f && r[i].out < parkOut(m.frame, p.x, p.y) + own.half - 0.05f) ++over;
    if (over >= 2) return false;
    m.place = p; m.ok = true;
    return true;
}
struct ParkRoom { float ahead = 99.f, behind = 99.f; };
// from bumper to bumper, straight on and straight back: only the part of the other one that is in our way
inline void parkRoom(ParkRoom& r, const ParkPose& p, const ParkCar& own, const ParkBox& b) {
    const float w = own.half + 0.15f; float a[4], o[4], lo = 99.f, hi = -99.f;
    for (int i = 0; i < 4; ++i) { float x, y; parkCorner(b, i, x, y); a[i] = parkAlong(p, x, y); o[i] = parkOut(p, x, y); }
    for (int i = 0; i < 4; ++i) {
        const int j = (i + 1) & 3; float t0 = 0.f, t1 = 1.f; const float d = o[j] - o[i];
        if (parkAbs(d) < 1e-4f) { if (o[i] > w || o[i] < -w) continue; }
        else { float u = (-w - o[i]) / d, v = (w - o[i]) / d; if (u > v) { const float t = u; u = v; v = t; } if (u > t0) t0 = u; if (v < t1) t1 = v; if (t0 > t1) continue; }
        const float e = a[i] + (a[j] - a[i]) * t0, f = a[i] + (a[j] - a[i]) * t1;
        lo = e < lo ? e : lo; lo = f < lo ? f : lo; hi = e > hi ? e : hi; hi = f > hi ? f : hi;
    }
    if (lo > hi) return;
    if (parkAlong(p, b.at.x, b.at.y) >= 0.f) { const float g = lo - own.nose; if (g < r.ahead) r.ahead = g; }
    else { const float g = -hi - own.tail; if (g < r.behind) r.behind = g; }
}
// the two would overlap, air left round ours
inline bool parkHits(const ParkPose& p, const ParkCar& own, const ParkBox& b, float air) {
    ParkBox q; q.at = p; q.car.half = own.half + air; q.car.nose = own.nose + air; q.car.tail = own.tail + air;
    const ParkBox* two[2] = {&q, &b};
    for (int k = 0; k < 2; ++k) {
        const ParkBox &u = *two[k], &v = *two[1 - k];
        float al = 99.f, ah = -99.f, ol = 99.f, oh = -99.f;
        for (int i = 0; i < 4; ++i) { float x, y; parkCorner(v, i, x, y); const float a = parkAlong(u.at, x, y), o = parkOut(u.at, x, y); al = a < al ? a : al; ah = a > ah ? a : ah; ol = o < ol ? o : ol; oh = o > oh ? o : oh; }
        if (al > u.car.nose || ah < -u.car.tail || ol > u.car.half || oh < -u.car.half) return false;
    }
    return true;
}
// s metres on (below 0: back), turning k radians a metre, to the left
template <class Sq> inline ParkPose parkOn(ParkPose p, float s, float k, Sq sq) {
    const float t = s * k, x = p.fx - p.fy * t * 0.5f, y = p.fy + p.fx * t * 0.5f, n = 1.f / sq(x * x + y * y);
    p.x += x * n * s; p.y += y * n * s;
    const float gx = p.fx - p.fy * t, gy = p.fy + p.fx * t, g = 1.f / sq(gx * gx + gy * gy);
    p.fx = gx * g; p.fy = gy * g;
    return p;
}
enum : int { PSTOP_NO = 0, PSTOP_CAR, PSTOP_KERB };
// brake now? u: speed along the nose, below 0 backwards; k: how it turns. Looked at every 150 ms, and the brake takes a moment
template <class Sq> inline int parkStop(const ParkMap& m, const ParkPose& p, const ParkCar& own, const ParkBox* b, int n, float u, float k, Sq sq) {
    const float v = parkAbs(u); if (v < 0.15f) return PSTOP_NO;
    k = k > 0.25f ? 0.25f : k < -0.25f ? -0.25f : k;
    const float s = 0.3f * v + v * v / 10.f, way = u < 0.f ? -1.f : 1.f;
    const ParkPose q[2] = {parkOn(p, way * s * 0.5f, k, sq), parkOn(p, way * s, k, sq)};
    const float now = parkClear(m, p, own, true);
    int kerb = PSTOP_NO;                                                  // a car further on counts for more
    for (const ParkPose& e : q) {
        for (int i = 0; i < n; ++i) {
            if (parkOffRoad(m, b[i]) || !parkHits(e, own, b[i], 0.25f)) continue;
            if (parkAlong(p, b[i].at.x, b[i].at.y) * way > 0.f) return PSTOP_CAR;  // not one it is leaving
        }
        const float c = parkClear(m, e, own, true);
        if (c < -0.03f && c < now - 0.01f) kerb = PSTOP_KERB;
    }
    return kerb;
}
enum : int { PNEXT_SET = 0, PNEXT_LEAVE, PNEXT_BACK, PNEXT_FORWARD, PNEXT_PARK };
constexpr int kParkMoves = 8;
struct ParkNext { int what = PNEXT_LEAVE; float metres = 0.f, x = 0.f, y = 0.f, x2 = 0.f, y2 = 0.f; };  // the points to steer for: the first half, then the second
inline float parkTurn(const ParkMap& m, const ParkPose& p) { return m.place.fx * p.fy - m.place.fy * p.fx; }  // sine; above 0 to the left, off the kerb
inline float parkAside(const ParkMap& m, const ParkPose& p) { return parkOut(m.place, p.x, p.y); }              // above 0 towards the kerb
// where a car steering for a point comes to stand after s metres (below 0: back). lock: how fast its wheel turns; k: how it stands now; least: the least its wheels
// had to the kerb on the way
template <class Sq> inline ParkPose parkTry(const ParkMap& m, ParkPose p, float s, float x, float y, float lock, float& k, float& least, Sq sq) {
    const int n = int(parkAbs(s) / 0.3f) + 1; const float d = s / float(n); least = 99.f;
    for (int i = 0; i < n; ++i) {
        const float a = parkAlong(p, x, y), o = parkOut(p, x, y), l = a * a + o * o; float want = -2.f * o / (l > 1.f ? l : 1.f);
        want = want > 0.2f ? 0.2f : want < -0.2f ? -0.2f : want;          // full lock: 5 m
        const float t = want - k; k += t > lock ? lock : t < -lock ? -lock : t;  // the wheel takes a moment
        p = parkOn(p, d, k, sq);
        const float c = parkClear(m, p, m.own, true); if (c < least) least = c;
    }
    return p;
}
// how far from standing well: metres aside, and a slant counts as what it puts the nose out by
inline float parkOff(const ParkMap& m, const ParkPose& p);
// The game's own park, left alone, ends some 5 degrees and 25 cm off; our moves after it made that 48 degrees. So it's left so
// when no worse than this (7 degrees, half a metre, no wheel up the kerb), and "parked" is said up to 9 degrees
inline bool parkFine(float turn, float aside, float wheels) { return parkAbs(turn) < 0.122f && parkAbs(aside) < 0.5f && wheels > -0.02f; }
inline bool parkStands(float turn, float aside, float wheels) { return parkAbs(turn) < 0.156f && parkAbs(aside) < 0.8f && wheels > -0.05f; }
constexpr float kParkGain = 0.3f;                                         // a move has to be worth it: this much nearer (parkOff)
inline float parkOff(const ParkMap& m, const ParkPose& p) { const float t = parkAbs(parkTurn(m, p)), a = parkAbs(parkAside(m, p)); return a + 4.f * t; }
// it stands: good as it is, or what next. A move is an S: over to one side for its first half, straight again for its second (one lock all the way there and
// back again ends where it began). Every S the room allows is thought through, the best few with a second one the other way after it, and the best of all is made.
// moves: made so far; again: the game's own park may still be given; straight: it can't steer in reverse; noBack: its reverse swings round: forwards only
template <class Sq> inline ParkNext parkNext(const ParkMap& m, const ParkPose& p, const ParkRoom& r, int moves, bool again, Sq sq, bool straight = false, bool noBack = false) {
    ParkNext g; const float turn = parkTurn(m, p), aside = parkAside(m, p), along = parkAlong(m.place, p.x, p.y), clear = parkClear(m, p, m.own, true);
    if (parkFine(turn, aside, clear)) { g.what = PNEXT_SET; return g; }
    if (moves >= kParkMoves) return g;
    const float fa = r.ahead - 0.35f, fb = noBack ? 0.f : r.behind - 0.35f;
    if (again && (aside < -1.2f || parkAbs(along) > 5.f) && fa > 1.f && fb > 1.f) { g.what = PNEXT_PARK; return g; }
    constexpr float kSide[7] = {0.f, 0.7f, -0.7f, 1.6f, -1.6f, 3.5f, -3.5f}, kAim = 4.f;  // the point: this far past the end of the half, this far off the line
    const float ends[2] = {fa < 5.f ? fa : 5.f, fb < 5.f ? fb : 5.f};
    struct Try { ParkNext g; ParkPose e; float cost = 1e9f; };
    auto each = [&](const ParkPose& from, float s, auto&& got) {
        const float way = s < 0.f ? -1.f : 1.f, a0 = parkAlong(m.place, from.x, from.y), had = parkClear(m, from, m.own, true);
        auto fits = [&](float least) { return least >= 0.08f || least >= had - 0.02f; };  // not up the kerb, nor further up it
        if (straight && way < 0.f) {
            Try t; t.g = ParkNext{PNEXT_BACK, parkAbs(s), 0.f, 0.f, 0.f, 0.f}; float least = 99.f;
            for (int i = 1; i <= 4; ++i) { t.e = parkOn(from, s * 0.25f * float(i), 0.f, sq); const float c = parkClear(m, t.e, m.own, true); if (c < least) least = c; }
            t.cost = parkOff(m, t.e) + 0.05f * parkAbs(parkAlong(m.place, t.e.x, t.e.y));
            if (fits(least)) got(t);
            return;
        }
        for (float one : kSide) for (float two : kSide) {
            const ParkPose a = parkAtOf(m.place, a0 + s * 0.5f + way * kAim, one), b = parkAtOf(m.place, a0 + s + way * kAim, two);
            Try t; t.g = ParkNext{s < 0.f ? PNEXT_BACK : PNEXT_FORWARD, parkAbs(s), a.x, a.y, b.x, b.y}; t.cost = 0.f; bool ok = true;
            for (int slow = 0; slow < 2 && ok; ++slow) {                  // how the game's driver steers isn't known to the inch: good for a quick hand and a slow one
                float k = 0.f, l1, l2; const float lock = slow ? 0.06f : 0.2f, len = slow ? 0.45f : 0.5f;
                const ParkPose e = parkTry(m, parkTry(m, from, s * len, a.x, a.y, lock, k, l1, sq), s * len, b.x, b.y, lock, k, l2, sq);
                ok = fits(l1) && fits(l2);
                const float c = parkOff(m, e) + 0.05f * parkAbs(parkAlong(m.place, e.x, e.y));
                if (c > t.cost) t.cost = c;
                t.e = e;
            }
            if (ok) got(t);
        }
    };
    constexpr int kFew = 4;
    float best = parkOff(m, p) - kParkGain;                                  // no better than it is: left so
    for (int w = 0; w < 2; ++w) {
        Try few[kFew];
        for (int part = 1; part <= 3; ++part) {
            const float s = ends[w] * float(part) / 3.f; if (s < 0.7f) continue;
            each(p, w ? -s : s, [&](const Try& t) {
                if (t.cost < best) { best = t.cost; g = t.g; }
                int at = 0; for (int i = 1; i < kFew; ++i) if (few[i].cost > few[at].cost) at = i;
                if (t.cost < few[at].cost) few[at] = t;
            });
        }
        for (const Try& f : few) if (f.cost < 1e8f) {
            const float t = f.g.metres + ends[1 - w], s = t < 5.f ? t : 5.f; if (s < 0.7f) continue;
            each(f.e, w ? s : -s, [&](const Try& u) { if (u.cost + 0.1f < best) { best = u.cost + 0.1f; g = f.g; } });
        }
    }
    return g;
}
inline const char* parkNextWord(int w) { return w == PNEXT_SET ? "stands well" : w == PNEXT_BACK ? "back" : w == PNEXT_FORWARD ? "forwards" : w == PNEXT_PARK ? "the game's park" : "left so"; }
// one move under way: over when far enough, about to touch, standing, or too long
enum : int { PMOVE_ON = 0, PMOVE_FAR, PMOVE_TOUCH, PMOVE_KERB, PMOVE_STANDS, PMOVE_LONG };
// back: the straight one, brake first and then reverse: slow to begin
inline int parkMove(float gone, float metres, float v, int stop, unsigned long long ms, unsigned long long stillMs, bool back = false) {
    if (stop == PSTOP_CAR) return PMOVE_TOUCH;
    if (stop == PSTOP_KERB) return PMOVE_KERB;
    if (gone + 0.2f * v + v * v / 10.f >= metres) return PMOVE_FAR;
    if (ms > 1500 && stillMs > (back && gone < 0.1f ? 4000u : 1200u)) return PMOVE_STANDS;
    return ms > (back ? 10000u : 7000u) ? PMOVE_LONG : PMOVE_ON;
}
inline const char* parkMoveWord(int w) { return w == PMOVE_FAR ? "far enough" : w == PMOVE_TOUCH ? "about to touch a car" : w == PMOVE_KERB ? "about to climb the kerb" : w == PMOVE_STANDS ? "doesn't move" : "took too long"; }
