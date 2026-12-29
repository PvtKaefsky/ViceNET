// (2.4.5) A business's real premises: the part of the game's interior that is its own, floor by floor.
//
// ViceNet.exe captures them (the player stands inside and walks the edge, a floor at a time) and sends them with the
// WORKZONE commands; staff confined to them are kept inside: the right interior, the right floor's heights, inside the
// floor's outline, or on a stair the player walked between two floors. The game's interior ID alone isn't enough:
// two businesses can share one, and one business can span several.
//
// Pure logic (tests/workplace_bounds_test.cpp); the calls to the game are in vicenet.cpp.
#pragma once
#include <cstdint>

namespace wz {

constexpr int MAX_REGIONS = 6, MAX_VERTS = 24, MAX_ANCHORS = 25, MAX_SCEN = 16, MAX_CONNS = 6, MAX_CPTS = 16, MAX_ZONES = 12;

struct P3 { float x = 0, y = 0, z = 0; };
struct Region {
    char id[24] = {0};
    int interior = 0;      // the game's interior (> 0)
    float minZ = 0, maxZ = 0;
    int nv = 0; float vx[MAX_VERTS] = {0}, vy[MAX_VERTS] = {0};
    int na = 0; P3 anc[MAX_ANCHORS];   // checked standing spots, inside
    int ns = 0; P3 scen[MAX_SCEN];     // the game's activity spots seen used inside
    // (2.4.6) an automatic region (from where the game's own staff stood): no outline, just "within radius of one of
    // its spots" on its floor in its interior. Never one big outline joining far-apart spots (that would take in the
    // shop next door, walls, the street).
    float radius = 0.f;
};
struct Conn { int from = -1, to = -1; int np = 0; P3 pts[MAX_CPTS]; };  // a stair the player walked
struct Zone {
    char biz[48] = {0};
    uint32_t rev = 0;
    bool live = false;
    int nr = 0; Region r[MAX_REGIONS];
    int nc = 0; Conn c[MAX_CONNS];
};

inline float sq(float v) { return v * v; }
inline float root(float v) { return v <= 0.f ? 0.f : __builtin_sqrtf(v); }
inline bool finite(float v) { return v == v && v < 1e7f && v > -1e7f; }

// the distance from (x,y) to the segment a-b
inline float segDist(float x, float y, float ax, float ay, float bx, float by) {
    const float dx = bx - ax, dy = by - ay, l2 = dx * dx + dy * dy;
    float t = l2 > 0.f ? ((x - ax) * dx + (y - ay) * dy) / l2 : 0.f;
    t = t < 0.f ? 0.f : (t > 1.f ? 1.f : t);
    return root(sq(x - (ax + t * dx)) + sq(y - (ay + t * dy)));
}
// the distance from (x,y) to the outline's nearest edge
inline float edgeDist(const Region& r, float x, float y) {
    float best = 1e9f;
    for (int i = 0, j = r.nv - 1; i < r.nv; j = i++) {
        const float d = segDist(x, y, r.vx[j], r.vy[j], r.vx[i], r.vy[i]);
        if (d < best) best = d;
    }
    return best;
}
// inside the outline (on an edge counts)
inline bool inPoly(const Region& r, float x, float y) {
    if (r.nv < 3 || !finite(x) || !finite(y)) return false;
    if (edgeDist(r, x, y) < 0.05f) return true;
    bool in = false;
    for (int i = 0, j = r.nv - 1; i < r.nv; j = i++) {
        if ((r.vy[i] > y) != (r.vy[j] > y)) {
            const float cx = (r.vx[j] - r.vx[i]) * (y - r.vy[i]) / (r.vy[j] - r.vy[i]) + r.vx[i];
            if (x < cx) in = !in;
        }
    }
    return in;
}
// in the region: its interior (unknown never counts), its floor's heights, inside its outline, or within tol of
// the outline (someone on the doorstep while walking is still in; a destination must be inside by margin instead)
inline float anchorDist(const Region& r, float x, float y) {
    float best = 1e9f;
    for (int i = 0; i < r.na; ++i) { const float d = root(sq(x - r.anc[i].x) + sq(y - r.anc[i].y)); if (d < best) best = d; }
    return best;
}
inline bool regionHas(const Region& r, const P3& p, int interior, float tol = 0.f) {
    if (interior <= 0 || interior != r.interior || !finite(p.z)) return false;
    if (p.z < r.minZ - tol * 0.5f || p.z > r.maxZ + tol * 0.5f) return false;
    if (r.radius > 0.f) return finite(p.x) && finite(p.y) && anchorDist(r, p.x, p.y) <= r.radius + tol;
    if (inPoly(r, p.x, p.y)) return true;
    return tol > 0.f && edgeDist(r, p.x, p.y) <= tol;
}
// a spot to send someone to: inside the region by `margin` from its edges
inline bool regionDest(const Region& r, const P3& p, int interior, float margin) {
    if (r.radius > 0.f) return regionHas(r, p, interior) && anchorDist(r, p.x, p.y) <= r.radius - margin;
    return regionHas(r, p, interior) && edgeDist(r, p.x, p.y) >= margin;
}
// on one of the stairs the player walked (within rad of a point on it), between regions they may use
inline bool onConn(const Zone& z, const P3& p, int region, float rad = 1.5f) {
    for (int k = 0; k < z.nc; ++k) {
        const Conn& c = z.c[k];
        if (region >= 0 && c.from != region && c.to != region) continue;
        for (int i = 0; i < c.np; ++i)
            if (sq(p.x - c.pts[i].x) + sq(p.y - c.pts[i].y) <= rad * rad && (p.z - c.pts[i].z) * (p.z - c.pts[i].z) <= 2.25f) return true;
    }
    return false;
}
// where they are: the region (index) holding them, -1 outside the premises. region >= 0: that one only (a worker
// kept to one floor); stairs count for a worker who may use every floor.
inline int zoneAt(const Zone& z, const P3& p, int interior, int region, float tol) {
    for (int i = 0; i < z.nr; ++i) {
        if (region >= 0 && i != region) continue;
        if (regionHas(z.r[i], p, interior, tol)) return i;
    }
    if (region < 0 && onConn(z, p, -1)) return z.nr;  // on the stairs
    return -1;
}
// the region a worker may be in (any for -1) whose checked spot is nearest to p: where to walk them back to
inline bool nearestAnchor(const Zone& z, int region, const P3& p, P3& out) {
    float best = 1e18f; bool got = false;
    for (int i = 0; i < z.nr; ++i) {
        if (region >= 0 && i != region) continue;
        const Region& r = z.r[i];
        for (int a = 0; a < r.na; ++a) {
            // the same floor first: a spot on another floor counts as 30 m further
            const float d = sq(p.x - r.anc[a].x) + sq(p.y - r.anc[a].y) + sq(p.z - r.anc[a].z) + ((p.z < r.minZ || p.z > r.maxZ) ? 900.f : 0.f);
            if (d < best) { best = d; out = r.anc[a]; got = true; }
        }
    }
    return got;
}
// the polygon's edges cross each other (a bad outline: refused)
inline bool segsCross(float ax, float ay, float bx, float by, float cx, float cy, float dx, float dy) {
    auto o = [](float px, float py, float qx, float qy, float rx, float ry) { const float v = (qx - px) * (ry - py) - (qy - py) * (rx - px); return v > 1e-6f ? 1 : (v < -1e-6f ? -1 : 0); };
    const int o1 = o(ax, ay, bx, by, cx, cy), o2 = o(ax, ay, bx, by, dx, dy), o3 = o(cx, cy, dx, dy, ax, ay), o4 = o(cx, cy, dx, dy, bx, by);
    return o1 * o2 < 0 && o3 * o4 < 0;
}
inline bool polyOK(const Region& r) {
    if (r.radius > 0.f) return r.interior > 0 && r.maxZ > r.minZ && r.na > 0 && r.radius <= 40.f;  // (2.4.6) automatic
    if (r.nv < 3 || r.interior <= 0 || !(r.maxZ > r.minZ)) return false;
    float area = 0.f;
    for (int i = 0, j = r.nv - 1; i < r.nv; j = i++) {
        if (!finite(r.vx[i]) || !finite(r.vy[i])) return false;
        area += r.vx[j] * r.vy[i] - r.vx[i] * r.vy[j];
    }
    if ((area < 0 ? -area : area) * 0.5f < 1.f) return false;
    for (int i = 0; i < r.nv; ++i) {
        const int i2 = (i + 1) % r.nv;
        for (int j = i + 1; j < r.nv; ++j) {
            const int j2 = (j + 1) % r.nv;
            if (j == i2 || j2 == i) continue;  // neighbours share a corner
            if (segsCross(r.vx[i], r.vy[i], r.vx[i2], r.vy[i2], r.vx[j], r.vy[j], r.vx[j2], r.vy[j2])) return false;
        }
    }
    return true;
}

}  // namespace wz
