// What parkmap.h goes by, read from the game: the kerb along the place, how big a car's model is, how it stands. Included by carstop.h.
#include "carsize.h"
#include <xmmintrin.h>
inline float parkRoot(float v) { return _mm_cvtss_f32(_mm_sqrt_ss(_mm_set_ss(v > 0.f ? v : 0.f))); }  // rootOf takes 24 rounds; a move is picked out of a thousand
// plugins\ViceNet\parkmap-off.txt (empty): parked without the map, as before. Looked at once in 5 s at most
bool parkMapOn() {
    static uint64_t next = 0; static bool on = true;
    const uint64_t now = GetTickCount64();
    if (now >= next) {
        next = now + 5000;
        char f[600]; scpy(f, g_dir, sizeof f); appendS(f, sizeof f, "ViceNet\\parkmap-off.txt");
        on = GetFileAttributesA(f) == INVALID_FILE_ATTRIBUTES;
    }
    return on;
}
ParkPose parkFacing(float x, float y, float h) { return ParkPose{x, y, -fsin(h), fsin(h + 1.5707963f)}; }
ParkPose parkPoseOf(const Entity& veh) { const Vector3 c = ENTITY::GET_ENTITY_COORDS(veh, FALSE); return parkFacing(c.x, c.y, ENTITY::GET_ENTITY_HEADING(veh)); }
int g_parkAsked = 0;  // how often the ground was asked for, the last look
// the ground there, looked for from a bit above what it was next to it; false: none, or another level
bool parkGround(float x, float y, float near, float up, float& z) {
    ++g_parkAsked;
    alignas(16) float g[4] = {}, nr[4] = {};
    if (!vh::invoke<bool>(N_GROUND_Z, v3(x, y, near + up), reinterpret_cast<Any>(g), reinterpret_cast<Any>(nr)) || g[0] < near - 3.f || g[0] > near + 3.f) return false;
    z = g[0]; return true;
}
char parkMade(float x, float y, float z) {  // of what: curbGround
    ++g_parkAsked;
    alignas(16) float gz[4] = {}; alignas(16) uint32_t mt[4] = {}, fl[4] = {};
    return vh::invoke<bool>(N_GROUND_MATERIAL, v3(x, y, z + 0.8f), 1u, 0u, reinterpret_cast<Any>(gz), reinterpret_cast<Any>(mt), reinterpret_cast<Any>(fl)) ? curbGround(mt[0]) : char(GROUND_UNKNOWN);
}
// the kerb at kParkReads points along the street, each from 1.5 m inside the place outwards: every 35 cm, then to some 4 cm. f: the place picked; z: the ground there
void parkKerbs(const ParkPose& f, float z0, ParkRead* r) {
    constexpr float kIn = -1.5f, kStep = 0.35f;
    const bool material = getGameVersion() == carhit::kBuild && nativeOk(N_GROUND_MATERIAL);
    g_parkAsked = 0;
    for (int i = 0; i < kParkReads; ++i) {
        r[i] = ParkRead{}; r[i].along = kParkStep * float(i - kParkReads / 2);
        if (!nativeOk(N_GROUND_Z)) continue;
        float z[20]; char g[20]; int n = 0; float e = -1.f;
        auto at = [&](float s, float near, float& to) { const ParkPose p = parkAtOf(f, r[i].along, kIn + s); return parkGround(p.x, p.y, near, 0.8f, to); };
        auto made = [&](float s, float gz) { const ParkPose p = parkAtOf(f, r[i].along, kIn + s); return parkMade(p.x, p.y, gz); };
        for (; n < 20 && e < 0.f; ++n) {
            const float s = kStep * float(n);
            if (!n) { const ParkPose p = parkAtOf(f, r[i].along, kIn); if (!parkGround(p.x, p.y, z0, 2.5f, z[0])) break; }  // a street going up or down: from higher
            else if (!at(s, z[n - 1], z[n])) break;
            if (n >= 2) e = curbKerbAt(z, n + 1, kStep);
        }
        const float step = e;
        // what it is made of: only where no step was found, or the step isn't by the road (a wall behind a lawn)
        if (material && (e < 0.f || made(e, z[0]) == GROUND_OFF)) {
            for (int k = 0; k < n; ++k) g[k] = made(kStep * float(k), z[k]);
            e = curbEdgeAt(z, g, n, kStep);
        }
        if (e < 0.f) continue;
        float lo = e, hi = e + 2.f * kStep, zl, zh;
        if (step == e && at(lo, z[0], zl) && at(hi, zl, zh) && zh - zl > 0.05f) {  // the step's own edge
            for (int k = 0; k < 4; ++k) { const float mid = (lo + hi) * 0.5f; float zm; if (!at(mid, zl, zm)) break; (zm - zl > (zh - zl) * 0.5f ? hi : lo) = mid; }
            e = (lo + hi) * 0.5f;
        } else if (material) {                                            // no step: where it stops being road
            lo = e - 0.2f; hi = e + 0.2f;
            for (int k = 0; k < 3; ++k) { const float mid = (lo + hi) * 0.5f; (made(mid, z[0]) == GROUND_OFF ? hi : lo) = mid; }
            e = (lo + hi) * 0.5f;
        }
        r[i].out = kIn + e; r[i].ok = true;
    }
}
void parkNote(char* m, size_t n, const ParkMap& p) {
    const float k = parkAbs(p.bend);
    if (!p.kerb) appendS(m, n, " | map: no kerb read, by the cars alone");
    else {
        appendS(m, n, " | map: kerb read at "); appendU(m, n, uint64_t(p.used)); appendS(m, n, " of 11 (ground asked "); appendU(m, n, uint64_t(g_parkAsked)); appendS(m, n, " times), ");
        if (k < 0.002f) appendS(m, n, "straight"); else { appendS(m, n, p.bend > 0.f ? "bends right, radius m " : "bends left, radius m "); appendU(m, n, uint64_t(0.5f / k)); }
    }
    appendS(m, n, ", our car cm "); appendU(m, n, uint64_t((p.own.nose + p.own.tail) * 100.f)); appendS(m, n, " x "); appendU(m, n, uint64_t(p.own.half * 200.f));
    appendS(m, n, ", bumper ahead cm "); if (p.front > 98.f) appendS(m, n, "none"); else appendCm(m, n, p.front);
    appendS(m, n, ", behind cm "); if (p.rear < -98.f) appendS(m, n, "none"); else appendCm(m, n, p.rear);
    appendS(m, n, ", place moved cm along "); appendCm(m, n, p.slid); appendS(m, n, ", out "); appendCm(m, n, p.moved);
}
