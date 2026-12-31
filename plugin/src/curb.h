#pragma once
// Where to stop at the curb. The game gives the two edges of the nearest road piece (GET_POSITION_BY_SIDE_OF_ROAD, side 0 and 1); the
// street runs across the line between them. From the car: along the street, against the edge on its right, the first gap with no car in it.
// Metres; the car's middle; sq: a square root (none in the plugin's own library).
struct CurbCar { float x, y; bool parked = false, sure = false, light = false; };  // parked: standing along the street, nobody at the wheel; sure: and the game says parked; light: waiting at a traffic light
// why a place was left out as "by a corner": which probe (metres along from the car), what was off, by how much
enum : int { CURB_MISS_NONE = 0, CURB_MISS_ROAD, CURB_MISS_WAY, CURB_MISS_WIDTH, CURB_MISS_EDGE, CURB_MISS_CROSS, CURB_MISS_KERB, CURB_MISS_LIGHT };
struct CurbMiss { int what; float at, got, want; };
constexpr int kCurbMisses = 8;
struct CurbSpot { bool ok; float x, y, dx, dy; int gap; const char* why; int corner; float kerb; CurbMiss miss[kCurbMisses]; int nmiss; bool loose = false, byCar = false, guided = false; };  // guided: by the kerb, and in line with a car the game calls parked
// loose: only the lanes' edge to go by, so in the lane; byCar: in line with a parked car; kerb: metres from the car out to the kerb, -1 not found  // dx, dy: the way it faces, along the street; corner: gaps left out by a corner
// the street read again at a place: e0, e1 the edges there; 1 read, 0 no road there, -1 not read (the tests' default)
struct CurbAnyRoad { int operator()(float, float, CurbCar&, CurbCar&) const { return -1; } };
// the kerb out to the right of (x, y), rx, ry the way: metres to it, -1 not found (the tests' default). The game's road edge is where the
// lanes end, not the kerb: with a cycle or a parking lane they stopped in the lane, the parked cars 3.5 m further out
struct CurbAnyKerb { float operator()(float, float, float, float) const { return -1.f; } };
constexpr float kKerbGap = 1.2f;  // the car's middle from the kerb: half a wide car (about 1 m) and some air
inline float curbAbs(float v) { return v < 0 ? -v : v; }
// heights of the ground every step metres out from inside the road: the kerb is the first sudden rise (6-50 cm in one step) that stays up; a road's camber
// (2%: under a centimetre a step) or a wall (more) is none
inline float curbKerbAt(const float* z, int n, float step) {
    for (int i = 1; i + 1 < n; ++i) {
        const float up = z[i] - z[i - 1];
        if (up >= 0.06f && up <= 0.5f && z[i + 1] - z[i - 1] >= 0.05f) return (float(i) - 0.5f) * step;
        // a slanting one, up over two steps, from ground that was level; a driveway's ramp goes on before it
        const float two = i >= 2 ? z[i] - z[i - 2] : 0.f;
        if (two >= 0.08f && two <= 0.5f && z[i + 1] - z[i - 2] >= 0.07f && (i < 3 || curbAbs(z[i - 2] - z[i - 3]) < 0.03f)) return float(i - 1) * step;
    }
    return -1.f;
}
// What the ground is made of, as the game tells it (_GET_GROUND_Z_AND_MATERIAL_FOR_3D_COORD): the
// street is a ROAD_ material, the pavement PATH_, a lawn something else again. Every ROAD_ name of data/materials/materials.meta, hashed (joaat; as written and in
// small letters: which of the two the game gives isn't known), sorted.
constexpr unsigned kRoadMaterials[] = {
    0x03A8480Du, 0x04C75C0Fu, 0x10C4BCF0u, 0x13CBABBBu, 0x1611C0B7u, 0x1639FF90u, 0x177B2339u, 0x183CCE40u, 0x1A72A868u, 0x1AB9A384u, 0x1DCCA2FBu, 0x1F7C264Fu,
    0x26DCECBCu, 0x312C846Eu, 0x3147D27Cu, 0x34C0EC66u, 0x35DB53EBu, 0x398A0B40u, 0x3B24D1CAu, 0x3B5CC7B9u, 0x3FBA1FB3u, 0x4534E0B0u, 0x45B463A6u, 0x46A9A341u,
    0x479DF770u, 0x4AB28C2Eu, 0x4DD02728u, 0x4FE52CE7u, 0x50EA559Au, 0x56224E59u, 0x571D32FFu, 0x5801750Cu, 0x594F3AE2u, 0x597A24A0u, 0x5A7EC5C9u, 0x64E97F29u,
    0x6A68434Fu, 0x6D31D849u, 0x6F63B0AAu, 0x72DE304Cu, 0x7A327475u, 0x7B99A412u, 0x837D27F1u, 0x8473691Bu, 0x852961FEu, 0x87391D28u, 0x926D9269u, 0x93A0E045u,
    0x992D4FD9u, 0xA0B2D669u, 0xA46150E9u, 0xA4AC8E96u, 0xA50FE0B2u, 0xA7C162AFu, 0xABED60D8u, 0xAC157A36u, 0xAE6A27D8u, 0xAFE1FA1Cu, 0xB3757376u, 0xB8DEF8CEu,
    0xB941D12Cu, 0xBD922B3Bu, 0xC092EF2Au, 0xCA9A8278u, 0xCAECFFACu, 0xCB311353u, 0xD25148EBu, 0xD290F214u, 0xD8E51A00u, 0xD9216F33u, 0xDB264F17u, 0xDD287772u,
    0xDFA0FC3Au, 0xE19BB6FBu, 0xE99FC5C3u, 0xECCE1B31u, 0xEEB0A73Bu, 0xEF0FF464u, 0xF1F1D301u, 0xF5DB428Fu};
constexpr unsigned kDefaultA = 0xDFE2DA74u, kDefaultB = 0xE4DF46D5u;  // "DEFAULT": says nothing
enum : char { GROUND_UNKNOWN = '?', GROUND_ROAD = 'r', GROUND_OFF = 'p' };
inline char curbGround(unsigned mat) {
    if (!mat || mat == kDefaultA || mat == kDefaultB) return GROUND_UNKNOWN;
    int lo = 0, hi = int(sizeof kRoadMaterials / sizeof *kRoadMaterials) - 1;
    while (lo <= hi) { const int mid = (lo + hi) / 2; if (kRoadMaterials[mid] == mat) return GROUND_ROAD; if (kRoadMaterials[mid] < mat) lo = mid + 1; else hi = mid - 1; }
    return GROUND_OFF;
}
// where the road ends, by that: two points in a row that aren't road. Only if it begins on road (else the names aren't what we think, or we're not on it): -1
inline float curbRoadEnds(const char* g, int n, float step) {
    if (n < 3 || g[0] != GROUND_ROAD) return -1.f;
    for (int i = 1; i + 1 < n; ++i) if (g[i] == GROUND_OFF && g[i + 1] == GROUND_OFF) return (float(i) - 0.5f) * step;
    return -1.f;
}
// a car, by the game's class: not a motorcycle (8), a cycle (13), a boat, a helicopter, a plane (14-16), a train (21), or one not known (above 22: kick scooters?)
inline bool curbCarClass(int c) { return c >= 0 && c <= 22 && c != 8 && c != 13 && c != 14 && c != 15 && c != 16 && c != 21; }
// the nearer of the two
inline float curbEdgeAt(const float* z, const char* g, int n, float step) {
    const float a = curbKerbAt(z, n, step), b = curbRoadEnds(g, n, step);
    return a < 0.f ? b : b < 0.f || a < b ? a : b;
}
// no kerb found: is it plain road out there? Not if hardly any of it could be read (under 2.8 m), or it goes up steeper than a camber (a ramp, a lawn)
inline bool curbPlain(const float* z, int n) {
    if (n < 9) return false;
    for (int i = 1; i < n; ++i) if (z[i] - z[i - 1] > 0.02f || z[i] - z[0] > 0.16f) return false;
    return true;
}

// still the same straight street there as by the car: it runs the same way (16 degrees), as wide, the right edge as far out. A companion parked
// twice on the crossing at a corner: the street was read only by the car, 6-30 m before the place.
// curbStreetMiss: CURB_MISS_NONE when it is; else what is off, got and want: the way (cos x 100), the width (m), the right edge (m out from the car)
template <class Sq> int curbStreetMiss(float px, float py, float dx, float dy, float w, float edge, const CurbCar& e0, const CurbCar& e1, Sq sq, float& got, float& want) {
    const float ex = e1.x - e0.x, ey = e1.y - e0.y, w2 = sq(ex * ex + ey * ey);
    got = w2; want = w;
    if (!(w2 > 3.f && w2 < 60.f)) return CURB_MISS_WIDTH;
    const float way = curbAbs(-ey / w2 * dx + ex / w2 * dy);
    if (way < 0.96f) { got = way * 100.f; want = 96.f; return CURB_MISS_WAY; }
    if (curbAbs(w2 - w) > (w * 0.25f > 2.5f ? w * 0.25f : 2.5f)) return CURB_MISS_WIDTH;
    const float rx = dy, ry = -dx, a = (e0.x - px) * rx + (e0.y - py) * ry, b = (e1.x - px) * rx + (e1.y - py) * ry;
    got = a > b ? a : b; want = edge;
    return curbAbs(got - edge) < 1.5f ? CURB_MISS_NONE : CURB_MISS_EDGE;
}
template <class Sq> bool curbSameStreet(float px, float py, float dx, float dy, float w, float edge, const CurbCar& e0, const CurbCar& e1, Sq sq) {
    float got, want;
    return curbStreetMiss(px, py, dx, dy, w, edge, e0, e1, sq, got, want) == CURB_MISS_NONE;
}
// The probes below reach
// 9 m. By a crossing the street read is the other one, but only within some 3-5 m of its middle, and the zebra is as far as 19 m out: so the street is read
// every 3 m along both sides of ours, and no place is nearer than this to where another street (45 degrees or more) shows.
constexpr float kCurbCross = 21.f;
constexpr int kCurbCrossN = 7;  // that, in steps of 3 m
inline bool curbOther(float dx, float dy, const CurbCar& e0, const CurbCar& e1) {
    const float ex = e1.x - e0.x, ey = e1.y - e0.y, w2 = ex * ex + ey * ey, c = -ey * dx + ex * dy;
    return w2 > 1.f && c * c < 0.5f * w2;
}
// The kerb was 53 cm out from our own line there, a corner's bulge, and the
// place was put half a metre out all the same: 3 cm from it. So: always kKerbGap from the kerb, read at the nose, the middle and the tail; nearer than this: no place
constexpr float kKerbLeast = 1.f;
constexpr float kCurbLight = 18.f;                       // m: nobody parks this near a car that waits at a traffic light
constexpr float kCurbGuide = 15.f, kCurbInLine = 0.8f;   // m along, aside: a parked car that says people do park here
// px, py: the car; fx, fy: the way it points (length 1); v: its speed; e0, e1: the edges; other: the cars around, not this one
template <class Sq, class Road = CurbAnyRoad, class Kerb = CurbAnyKerb>
CurbSpot curbSpot(float px, float py, float fx, float fy, float v, const CurbCar& e0, const CurbCar& e1, const CurbCar* other, int n, Sq sq, Road road = Road{}, Kerb kerb = Kerb{}) {
    constexpr float kHalf = 1.25f;    // half a wide car, and a hand of air to the kerb
    constexpr float kLong = 6.5f, kWide = 2.3f, kStep = 3.f, kReach = 24.f;
    auto no = [](const char* w) { CurbSpot s{}; s.why = w; s.kerb = -1.f; return s; };
    int corner = 0;
    CurbMiss miss[kCurbMisses]; int nmiss = 0;
    CurbSpot plain{};  // the first place by the kerb: if none beside a parked car comes after it
    CurbSpot loose{};  // the first place at the lanes' edge: only if none out of the lane comes after it
    const float ex = e1.x - e0.x, ey = e1.y - e0.y, w = sq(ex * ex + ey * ey);
    if (!(w > 3.f && w < 60.f)) return no("no street here to park along");
    float dx = -ey / w, dy = ex / w;
    float dot = dx * fx + dy * fy;
    if (dot < 0) { dx = -dx; dy = -dy; dot = -dot; }
    if (dot < 0.86f) return no("the car isn't along the street (a corner)");  // 30 degrees
    const float rx = dy, ry = -dx;  // to its right
    const float a = (e0.x - px) * rx + (e0.y - py) * ry, b = (e1.x - px) * rx + (e1.y - py) * ry;
    const float edge = a > b ? a : b;
    if (edge < 0.3f || edge > 16.f) return no("the edge on its right isn't beside it");
    const float off = edge > kHalf ? edge - kHalf : 0.f;
    float first = 6.f + v * 0.4f + v * v / 12.f;  // room to brake
    if (first < off * 2.2f) first = off * 2.2f;    // and to get over there at a slant, not across the street
    constexpr int kSpots = int(kReach / kStep) + 1, kReads = kSpots + 2 * kCurbCrossN;
    bool cross[kReads] = {};  // [i]: another street shows at first + (i - kCurbCrossN) * 3 m, at our right edge or our left one
    for (int i = 0; i < kReads; ++i) for (int side = 0; side < 2 && !cross[i]; ++side) {
        const float qa = first + float(i - kCurbCrossN) * kStep, aside = side ? (a > b ? b : a) + 1.f : edge - 1.f;
        CurbCar q0{}, q1{};
        cross[i] = road(px + dx * qa + rx * aside, py + dy * qa + ry * aside, q0, q1) == 1 && curbOther(dx, dy, q0, q1);
    }
    for (int k = 0; first + float(k) * kStep <= first + kReach; ++k) {
        const float along = first + float(k) * kStep;
        if (plain.ok) {  // only one beside a parked car is better: the rest isn't read
            bool any = false;
            for (int i = 0; i < n && !any; ++i) any = other[i].sure && curbAbs((other[i].x - px) * dx + (other[i].y - py) * dy - along) <= kCurbGuide;
            if (!any) continue;
        }
        // the kerb there and 2.5 m on (the nose; a corner's kerb comes out), measured from a metre inside the lanes; the nearer one counts
        float kb = -1.f; bool flat = true, seen = false;
        for (int j = -1; j < 2; ++j) {
            const float qa = along + 2.5f * float(j), in = edge - 1.f;
            const float s = kerb(px + dx * qa + rx * in, py + dy * qa + ry * in, rx, ry);
            if (s < -1.5f && j >= 0) flat = false;
            if (s >= 0.f && (!seen || in + s < kb)) { kb = in + s; seen = true; }
        }
        if (seen && kb < kKerbLeast) { if (nmiss < kCurbMisses) miss[nmiss++] = CurbMiss{CURB_MISS_KERB, along, kb, kKerbGap}; continue; }
        // no kerb seen, the ground plain (kerb: -1; -2: not plain, curbPlain): in line with whoever is parked along there: 4 m further in than the lane it stood in
        float line = kb > 0.f ? kb - kKerbGap : off;
        bool byCar = false;
        if (kb <= 0.f && flat) {
            float best = 26.f;
            for (int i = 0; i < n; ++i) {
                if (!other[i].parked) continue;
                const float ox = other[i].x - px, oy = other[i].y - py, a1 = curbAbs(ox * dx + oy * dy - along), r1 = ox * rx + oy * ry;
                if (a1 < best && r1 > off + 0.8f && r1 < edge + 4.5f) { best = a1; line = r1; byCar = true; }
            }
        }
        if (along < line * 2.2f) continue;  // further out than the lanes: still at a slant, not across
        bool taken = false;
        for (int i = 0; i < n && !taken; ++i) {
            const float ox = other[i].x - px, oy = other[i].y - py;
            taken = curbAbs(ox * dx + oy * dy - along) < kLong && curbAbs(ox * rx + oy * ry - line) < kWide;
        }
        if (taken) continue;
        bool light = false;
        for (int i = 0; i < n && !light; ++i) {
            const float ox = other[i].x - px, oy = other[i].y - py, a1 = ox * dx + oy * dy - along, r1 = ox * rx + oy * ry - line;
            light = other[i].light && a1 * a1 + r1 * r1 < kCurbLight * kCurbLight;
        }
        if (light) { ++corner; if (nmiss < kCurbMisses) miss[nmiss++] = CurbMiss{CURB_MISS_LIGHT, along, 0.f, 0.f}; continue; }
        // 3 m before it, 3 m and 9 m on (the crossing and the corner come after the place, in front of the car): the same street
        // and 6 m and 9 m before it: come round the corner, looking on, it stood with its tail in the crossing it had just left
        const float probe[5] = {-3.f, 3.f, 9.f, -6.f, -9.f};
        bool same = true;
        for (int j = 0; j <= 2 * kCurbCrossN && same; ++j) {
            const int i = k + (j % 2 ? kCurbCrossN - (j + 1) / 2 : kCurbCrossN + j / 2);  // the nearest first
            same = !cross[i];
            if (!same && nmiss < kCurbMisses) miss[nmiss++] = CurbMiss{CURB_MISS_CROSS, first + float(i - kCurbCrossN) * kStep, 0.f, 0.f};
        }
        for (int j = 0; j < 5 && same; ++j) {
            CurbCar q0{}, q1{};
            const float qa = along + probe[j];
            const int r = road(px + dx * qa + rx * line, py + dy * qa + ry * line, q0, q1);
            if (r < 0) continue;
            float got = 0, want = 0;
            const int why = r == 0 ? int(CURB_MISS_ROAD) : curbStreetMiss(px, py, dx, dy, w, edge, q0, q1, sq, got, want);
            same = why == CURB_MISS_NONE;
            if (!same && nmiss < kCurbMisses) miss[nmiss++] = CurbMiss{why, qa, got, want};
        }
        if (same) {
            CurbSpot s{true, px + dx * along + rx * line, py + dy * along + ry * line, dx, dy, k, "", corner, kb};
            for (int i = 0; i < nmiss; ++i) s.miss[i] = miss[i];
            s.nmiss = nmiss; s.byCar = byCar; s.loose = kb <= 0.f && !byCar;
            if (!s.loose) {
                for (int i = 0; i < n && !s.guided; ++i) {
                    const float ox = other[i].x - px, oy = other[i].y - py;
                    s.guided = other[i].sure && curbAbs(ox * dx + oy * dy - along) <= kCurbGuide && curbAbs(ox * rx + oy * ry - line) <= kCurbInLine;
                }
                if (s.guided) return s;
                if (!plain.ok) plain = s;
                continue;
            }
            if (!loose.ok) loose = s;
            continue;
        }
        ++corner;
    }
    if (plain.ok) return plain;
    if (loose.ok) return loose;
    CurbSpot s = no(corner ? "only by a corner or a crossing" : "no gap at the curb");
    s.corner = corner;
    for (int i = 0; i < nmiss; ++i) s.miss[i] = miss[i];
    s.nmiss = nmiss;
    return s;
}

// On the way to that place, looked at every 150-200 ms. d: metres to it; ahead: metres still to go along the street; v: speed; t: ms since the order.
// grace: ms before standing still counts. After the game's park was stopped with the brake (1.5 s of it), "something in the way" came at
// 1594 ms: our own brake, the car just off again; the same, at 1594 ms as well. So then it has a while to get going
constexpr uint64_t kCurbOffAgain = 4500;
struct CurbRun { float best = 1e9f; uint64_t slow = 0, grace = 1500; };
enum : int { CURB_GO = 0, CURB_THERE, CURB_PAST, CURB_STANDS, CURB_AWAY, CURB_LONG };
inline int curbRun(CurbRun& r, float d, float ahead, float v, uint64_t t, uint64_t now) {
    if (d < r.best) r.best = d;
    if (v > 0.4f) r.slow = 0; else if (!r.slow) r.slow = now;
    if (d < 0.8f) return CURB_THERE;  // else level with it, below
    if (ahead < 0.5f) return CURB_PAST;
    if (t > r.grace && r.slow && now - r.slow > (d < 4.f ? 700u : 3500u)) return CURB_STANDS;  // further off: maybe letting somebody pass
    if (d > r.best + 6.f) return CURB_AWAY;  // 173 m further on with the order to park
    return t > 15000 ? CURB_LONG : CURB_GO;
}
// The parked car nearest that place, from the place: along the street (+ ahead) and aside (+ towards the kerb). false: none around.
// the place was taken as free and the car stood 2.9 m short of it, beside a parked one; the log could not say if that one was seen.
inline bool curbNearest(const CurbSpot& s, const CurbCar* other, int n, float& along, float& aside) {
    float best = 1e18f;
    for (int i = 0; i < n; ++i) {
        const float ox = other[i].x - s.x, oy = other[i].y - s.y, q = ox * ox + oy * oy;
        if (q < best) { best = q; along = ox * s.dx + oy * s.dy; aside = ox * s.dy - oy * s.dx; }
    }
    return best < 1e17f;
}
// The game's drive to a point stands the car's middle this far short of it: all 15 "park"s in walk.log stopped
// 2.87-3.01 m off, none got there; and short of it, at a slant, the car is still out in the lane. So it is told a point this
// much further along the street, and the place itself is still what counts as there.
constexpr float kCurbShort = 2.9f;
inline CurbCar curbAim(float x, float y, float dx, float dy) { return CurbCar{x + dx * kCurbShort, y + dy * kCurbShort}; }
// Stood still short of the place: once, the next place on from where it stands (the one it could not reach counts as taken); after that it brakes there.
inline bool curbTryNext(int w, float d, bool tried) { return w == CURB_STANDS && d > 1.5f && !tried; }
// no place here, but maybe further on: drive on slowly, looking as a person would. Not when it can't
// be done at all here (switched off, not a car, no road, the game lacks it)
inline bool curbLookOn(const char* why) {
    const char* const on[] = {"only by a corner or a crossing", "no gap at the curb", "the car isn't along the street (a corner)", "the edge on its right isn't beside it", "no street here to park along", "no place out of the lane"};
    for (const char* o : on) {
        const char *a = why, *b = o;
        while (*a && *a == *b) { ++a; ++b; }
        if (!*a && !*b) return true;
    }
    return false;
}
// looking on: how often, and for how long at most (each look reads the street and the ground: some hundred calls into the game, once)
constexpr unsigned long long kCurbLookEvery = 2000, kCurbLookFor = 25000;  // off the road
// The 25 s over at a corner or a crossing: on, still looking, until it's away from it; a minute in all. Not off the road (in
// a yard it had been sent to): there it stays, no leaving it for a street to park in
constexpr unsigned long long kCurbLookMost = 60000;
inline bool curbCorner(const char* why) {
    const char* const at[] = {"only by a corner or a crossing", "no gap at the curb", "no place out of the lane", "the edge on its right isn't beside it", "the car isn't along the street (a corner)", "no street here to park along"};
    for (const char* o : at) { const char *a = why, *b = o; while (*a && *a == *b) { ++a; ++b; } if (!*a && !*b) return true; }
    return false;
}
inline bool curbGiveUp(const char* why, unsigned long long ms, bool onRoad) { return ms >= kCurbLookMost || (ms >= kCurbLookFor && !(onRoad && curbCorner(why))); }
// Looking for a place it left the road for the shop's forecourt, where the drive it had was to end, and
// pushed on there for 22 s: a car, a pillar, a car. Off the road it stops: a second after it left it, at once with somebody or something in front or a bump; come
// from off the road, it has 8 s to get to one while it moves
enum : int { LOOK_ON = 0, LOOK_LEFT, LOOK_TOUCH, LOOK_BUMP, LOOK_LOT };
// asphalt: the ground is the street's all the same (a forecourt, or a lane the game doesn't call road): longer then
inline int curbLookOff(bool wasOn, unsigned long long offMs, unsigned long long stoodMs, bool touches, bool bumped, bool asphalt) {
    if (!offMs) return LOOK_ON;
    if (touches) return LOOK_TOUCH;
    if (bumped) return LOOK_BUMP;
    if (wasOn) return offMs >= (asphalt ? 2500u : 1000u) ? LOOK_LEFT : LOOK_ON;
    return offMs >= 8000 || stoodMs >= 2500 ? LOOK_LOT : LOOK_ON;
}
inline const char* curbLookOffWord(int w) { return w == LOOK_LEFT ? "left the road" : w == LOOK_TOUCH ? "about to touch something off the road" : w == LOOK_BUMP ? "bumped into something off the road" : "no road reached"; }
constexpr unsigned long long kCurbTight = 45000;  // so long only a place out of the lane will do; then one at the lane's edge as well
constexpr float kCurbLookSpeed = 5.f;  // m/s, 18 km/h
// The last metres by the game's own parking, given as its scripts give it (decompiled: atvspeedersstunt4x4, moneypartyhard,
// robbergetawaydriver, ganginitiation, dealersyntheticscook): TASK_VEHICLE_PARK(driver, car, the place, its heading in radians, how 0, 10 degrees in
// radians, engine). Those always drive near a known place first, then park; done is _GET_IS_VEHICLE_PARKED. The 26-27 Dec tries (3 of 3 failed) gave it
// "how" 3 from 6-30 m off, to the lanes' edge, with 60 there. Ours: from kGameParkFrom on, to the place curbSpot found; back to driving straight in
// (parkAt) as soon as it doesn't come.
constexpr float kGameParkFrom = 8.f;          // m to the place
constexpr float kGameParkTurn = 0.17453292f;  // rad, 10 degrees, as the scripts pass it (0x3E32B8C7)
constexpr int kGameParkHow = 0;               // the one most of the scripts give, the getaway driver's too
constexpr unsigned long long kGameParkFor = 9000;
enum : int { GPARK_GOING = 0, GPARK_DONE, GPARK_STOOD, GPARK_AWAY, GPARK_LONG, GPARK_FAST };
inline bool curbGameParkNow(float d, bool tried) { return !tried && d <= kGameParkFrom && d > 1.5f; }
// one look while the game parks. d: m to the place; best: the nearest yet; v: speed; ms: since it began; stillMs: standing that long; parked: the game says so
inline int curbGamePark(float d, float best, float v, unsigned long long ms, unsigned long long stillMs, bool parked) {
    if (parked && d <= 3.5f) return GPARK_DONE;           // its spline may end a little off the point
    if (d <= 2.f && stillMs >= 2000) return GPARK_STOOD;   // at it and still, the flag or not
    if (d > best + 4.f || d > kGameParkFrom + 6.f || (parked && d > 3.5f)) return GPARK_AWAY;
    if (v > 7.f) return GPARK_FAST;                         // 25 km/h: that's no parking
    if (ms > kGameParkFor && d <= 4.f && stillMs < 2000 && ms <= kGameParkFor + 11000) return GPARK_GOING;  // nearly in and still at it: let finish
    return ms > kGameParkFor ? GPARK_LONG : GPARK_GOING;
}
// a car seen around holds a place at the curb only if it stays there: the game says parked (_GET_IS_VEHICLE_PARKED, as its
// scripts read it), or it's about still. One going by at 15 km/h or more is gone by the time we get there; it no longer fills a gap.
constexpr float kCurbGoingBy = 4.f;  // m/s
inline bool curbHolds(float v, bool parked) { return parked || v < kCurbGoingBy; }
inline bool curbGameParkEnded(int w) { return w == GPARK_DONE || w == GPARK_STOOD; }
inline const char* curbGameParkWord(int w) {
    return w == GPARK_DONE ? "parked" : w == GPARK_STOOD ? "stands at the place" : w == GPARK_AWAY ? "going away from it" : w == GPARK_FAST ? "too fast" : "took too long";
}
inline const char* curbMissWord(int w) { return w == CURB_MISS_ROAD ? "no road" : w == CURB_MISS_CROSS ? "a crossing" : w == CURB_MISS_KERB ? "kerb too near" : w == CURB_MISS_LIGHT ? "a car waiting at a light" : w == CURB_MISS_WAY ? "turns, cos x100" : w == CURB_MISS_WIDTH ? "width" : "edge"; }
// parked, so the engine goes off: got to the place. Not where they only braked: no place, something in the way
// d: metres from it; standing no more than 1.5 m off is parked as well
inline bool curbParked(int w, float d = 99.f) { return w == CURB_THERE || w == CURB_PAST || (w == CURB_STANDS && d <= 1.5f); }
// the place didn't work out and there's no other just there: on, looking, as after "no place here", twice at most; it was left braked
// in the street, 3.6 m from the place. Not off the road
inline bool curbLookAgain(int w, float d, bool onRoad, int times) { return !curbParked(w, d) && onRoad && times < 2; }
// Stopped at the place, the game's driver goes on lining up, to and fro. They may finish, 10 s at most, and
// are stopped before they touch anybody; the engine goes off after that.
// ahead, right: the other car's middle from ours, m. between the bumpers: some 5.3 m less (a big car and a usual one)
struct CurbRoom { float ahead = 99.f, behind = 99.f; };
inline void curbRoom(CurbRoom& r, float ahead, float right) {
    if (right > 1.8f || right < -1.8f) return;
    const float gap = (ahead < 0.f ? -ahead : ahead) - 5.3f;
    float& g = ahead < 0.f ? r.behind : r.ahead;
    if (gap < g) g = gap;
}
// the "somebody ahead" the game's park was stopped for stood on the pavement (kick scooters), in line with the car
// only while that stood at a slant. sx, sy: from the place to them; dx, dy: the street's way. The place is kKerbGap from the kerb: a middle this far on is up there
constexpr float kOnPavement = 2.2f;
inline bool curbOnPavement(float sx, float sy, float dx, float dy) { return sx * dy - sy * dx > kOnPavement; }
// u: our speed, below 0 backwards. Looked at every 150 ms, and the brake takes a moment
inline bool curbTouches(const CurbRoom& r, float u) {
    const float v = u < 0.f ? -u : u;
    return v > 0.15f && (u < 0.f ? r.behind : r.ahead) < 0.4f + 0.5f * v + v * v / 6.f;
}
struct CurbAlign { unsigned long long since = 0, still = 0; float x = 0.f, y = 0.f; unsigned long long at = 0; };
enum : int { ALIGN_GOING = 0, ALIGN_DONE, ALIGN_STILL, ALIGN_NEAR, ALIGN_FAST, ALIGN_OFF, ALIGN_LONG };
// turn: off the street's way, rad; aside: off the place, across the street; d: from the place
// again: the game's own park once more (curbAgain): it backs out some metres first
inline int curbAlign(CurbAlign& a, float turn, float aside, float d, float u, bool touches, unsigned long long now, bool again = false) {
    const float v = u < 0.f ? -u : u, t = turn < 0.f ? -turn : turn, s = aside < 0.f ? -aside : aside;
    if (v > 0.3f) a.still = 0; else if (!a.still) a.still = now;
    if (touches) return ALIGN_NEAR;
    if (now - a.since > 1500 && v > 3.5f) return ALIGN_FAST;  // driving off
    if (d > (again ? 9.f : 4.f)) return ALIGN_OFF;
    const unsigned long long stood = a.still ? now - a.still : 0;
    if (stood >= 600 && t < 0.045f && s < 0.35f) return ALIGN_DONE;
    if (stood >= 3500) return ALIGN_STILL;  // he goes on 2.5 to 3.1 s after the stop
    return now - a.since > (again ? 14000 : 10000) ? ALIGN_LONG : ALIGN_GOING;
}
// The game's park, let finish, stands it straight; it can be
// stopped after 2 s, backing towards a car that came up behind, and the rest was driven straight in, at a slant, with nothing to line it up after that. So: standing
// askew (5 degrees, or half a metre off), with room on one side to move, the game's park once more from there.
// By the same measure as "lined up", and twice at most
inline bool curbAgain(int w, float turn, float aside, const CurbRoom& r, int did) {
    const float t = turn < 0.f ? -turn : turn, s = aside < 0.f ? -aside : aside;
    return did < 2 && (w == ALIGN_STILL || w == ALIGN_LONG) && (t >= 0.045f || s >= 0.35f) && (r.ahead > 2.5f || r.behind > 2.5f);
}
// and if that one ended out of the place: straight in, as before
inline bool curbBackIn(int w, float d, bool again) { return again && w != ALIGN_DONE && d > 1.5f; }
inline const char* curbAlignWord(int w) {
    return w == ALIGN_DONE ? "lined up" : w == ALIGN_STILL ? "he leaves it so" : w == ALIGN_NEAR ? "about to touch somebody: stopped" : w == ALIGN_FAST ? "driving off: stopped" : w == ALIGN_OFF ? "going away from it: stopped" : "long enough: stopped";
}
// off once it stands; seen running again within 10 s (the driver's own doing), off again, 3 times in all
struct CurbEngine { unsigned long long since = 0; int offs = 0; };
inline bool curbEngineOff(CurbEngine& e, float v, bool running, unsigned long long now) {
    if (!e.since || now < e.since) return false;
    if (now - e.since > 10000 || e.offs >= 3) { e = CurbEngine{}; return false; }
    if (!running || v > 0.3f) return false;
    ++e.offs;
    return true;
}
inline const char* curbRunWord(int w) {
    return w == CURB_THERE ? "there" : w == CURB_PAST ? "level with it" : w == CURB_STANDS ? "something in the way" : w == CURB_AWAY ? "getting further off" : "took too long";
}
