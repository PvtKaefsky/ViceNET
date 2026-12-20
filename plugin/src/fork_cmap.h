#ifndef VICENET_FORK_CMAP_H
#define VICENET_FORK_CMAP_H

#include <stddef.h>
#include <stdint.h>

namespace forkcmap {

inline uint32_t rd16(const uint8_t* p) { return uint32_t(p[0]) << 8 | p[1]; }
inline uint32_t rd32(const uint8_t* p) { return rd16(p) << 16 | rd16(p + 2); }
inline void wr16(uint8_t* p, uint32_t v) { p[0] = uint8_t(v >> 8); p[1] = uint8_t(v); }
inline void wr32(uint8_t* p, uint32_t v) { wr16(p, v >> 16); wr16(p + 2, v); }

inline uint32_t slotOf(uint32_t cp) {
    if (cp == 0x401) return 0xA8;
    if (cp == 0x451) return 0xB8;
    if (cp >= 0x410 && cp <= 0x44F) return 0xC0 + (cp - 0x410);
    return 0;
}

inline uint32_t runEnd(const uint16_t* g, uint32_t cp, bool& sameDelta) {
    uint32_t a = cp;
    sameDelta = true;
    while (cp < 0xFFFF && g[cp]) {
        if (((g[cp] - cp) & 0xFFFF) != ((g[a] - a) & 0xFFFF)) sameDelta = false;
        ++cp;
    }
    return cp;
}

inline bool readFormat4(const uint8_t* f, size_t n, uint16_t* g) {
    if (n < 12) return false;
    uint32_t ver = rd32(f);
    if (ver != 0x00010000u && ver != 0x74727565u) return false;
    uint32_t nt = rd16(f + 4);
    if (!nt || 12 + size_t(nt) * 16 > n) return false;
    const uint8_t* c = nullptr;
    size_t cl = 0;
    for (uint32_t i = 0; i < nt; ++i) {
        const uint8_t* r = f + 12 + i * 16;
        if (rd32(r) != 0x636D6170u) continue;
        size_t o = rd32(r + 8), l = rd32(r + 12);
        if (o > n || l > n - o || l < 4) return false;
        c = f + o;
        cl = l;
    }
    if (!c) return false;
    uint32_t ns = rd16(c + 2);
    if (4 + size_t(ns) * 8 > cl) return false;
    const uint8_t* s = nullptr;
    size_t sl = 0;
    for (uint32_t i = 0; i < ns; ++i) {
        const uint8_t* e = c + 4 + i * 8;
        size_t o = rd32(e + 4);
        if (rd16(e) != 3 || rd16(e + 2) != 1 || o > cl || cl - o < 16 || rd16(c + o) != 4) continue;
        s = c + o;
        sl = rd16(s + 2);
        if (sl > cl - o) sl = cl - o;
    }
    if (!s) return false;
    size_t seg = rd16(s + 6) / 2;
    if (!seg || 16 + seg * 8 > sl) return false;
    const uint8_t* ends = s + 14;
    const uint8_t* starts = ends + seg * 2 + 2;
    const uint8_t* deltas = starts + seg * 2;
    const uint8_t* ranges = deltas + seg * 2;
    for (uint32_t k = 0; k <= 0xFFFF; ++k) g[k] = 0;
    uint32_t budget = 0x20000;
    for (size_t i = 0; i < seg; ++i) {
        uint32_t st = rd16(starts + i * 2), en = rd16(ends + i * 2), d = rd16(deltas + i * 2), ro = rd16(ranges + i * 2);
        if (en >= st && en - st + 1 > budget) return false;
        if (en >= st) budget -= en - st + 1;
        for (uint32_t cp = st; cp <= en && cp < 0xFFFF; ++cp) {
            uint32_t gl = 0;
            if (!ro) {
                gl = (cp + d) & 0xFFFF;
            } else {
                size_t at = size_t(ranges - s) + i * 2 + ro + size_t(cp - st) * 2;
                if (at + 2 <= sl) {
                    gl = rd16(s + at);
                    if (gl) gl = (gl + d) & 0xFFFF;
                }
            }
            if (!g[cp]) g[cp] = uint16_t(gl);
        }
    }
    return true;
}

inline size_t remap(uint8_t* f, size_t n, size_t cap, uint16_t* g) {
    if (n > cap || !readFormat4(f, n, g)) return 0;
    for (uint32_t cp = 0x401; cp <= 0x451; ++cp) {
        uint32_t t = slotOf(cp);
        if (!t) continue;
        if (!g[cp]) return 0;
        g[t] = g[cp];
    }
    uint32_t segs = 1, arr = 0;
    for (uint32_t cp = 0; cp < 0xFFFF;) {
        if (!g[cp]) { ++cp; continue; }
        bool same;
        uint32_t e = runEnd(g, cp, same);
        ++segs;
        if (!same) arr += e - cp;
        cp = e;
    }
    size_t len = 16 + size_t(segs) * 8 + size_t(arr) * 2;
    if (len > 0xFFFF) return 0;
    size_t off = (n + 3) & ~size_t(3), total = 12 + len, padded = (total + 3) & ~size_t(3);
    if (off > cap || padded > cap - off) return 0;
    for (size_t i = n; i < off + padded; ++i) f[i] = 0;
    uint8_t* t = f + off;
    wr16(t, 0); wr16(t + 2, 1); wr16(t + 4, 3); wr16(t + 6, 1); wr32(t + 8, 12);
    uint8_t* u = t + 12;
    uint32_t p = 1, es = 0;
    while (p * 2 <= segs) { p *= 2; ++es; }
    wr16(u, 4); wr16(u + 2, uint32_t(len)); wr16(u + 4, 0); wr16(u + 6, segs * 2);
    wr16(u + 8, p * 2); wr16(u + 10, es); wr16(u + 12, segs * 2 - p * 2);
    uint8_t* E = u + 14;
    uint8_t* S = E + segs * 2 + 2;
    uint8_t* D = S + segs * 2;
    uint8_t* R = D + segs * 2;
    uint8_t* A = R + segs * 2;
    uint32_t i = 0, k = 0;
    for (uint32_t cp = 0; cp < 0xFFFF;) {
        if (!g[cp]) { ++cp; continue; }
        bool same;
        uint32_t e = runEnd(g, cp, same);
        wr16(S + i * 2, cp); wr16(E + i * 2, e - 1);
        if (same) {
            wr16(D + i * 2, (g[cp] - cp) & 0xFFFF); wr16(R + i * 2, 0);
        } else {
            wr16(D + i * 2, 0); wr16(R + i * 2, 2 * (segs - i + k));
            for (uint32_t c = cp; c < e; ++c) wr16(A + 2 * k++, g[c]);
        }
        ++i;
        cp = e;
    }
    wr16(S + i * 2, 0xFFFF); wr16(E + i * 2, 0xFFFF); wr16(D + i * 2, 1); wr16(R + i * 2, 0);
    uint32_t sum = 0;
    for (size_t q = 0; q < padded; q += 4) sum += rd32(t + q);
    uint32_t nt = rd16(f + 4);
    for (uint32_t r = 0; r < nt; ++r) {
        uint8_t* rec = f + 12 + r * 16;
        if (rd32(rec) != 0x636D6170u) continue;
        wr32(rec + 4, sum); wr32(rec + 8, uint32_t(off)); wr32(rec + 12, uint32_t(total));
    }
    return off + padded;
}

}

#endif
