#pragma once
// Slower before a corner, not in it. The companion's roadSpeed can put 54 km/h up to 72 on a clear street 60 m before a 98 degree corner. The game's driver, who takes such corners at some 30 km/h when 54 is asked for, went into it at 70 and over the
// pavement. bendNow (companion/getaway.go) only sees a corner once the car turns. The game knows the way ahead (six points of
// it here), and that way had the corner in it all along. Only the reckoning here; corner.h asks the game and gives the speed.
namespace corner {
struct P { float x, y; };
constexpr float kAt[] = {10.f, 20.f, 40.f, 60.f, 80.f, 110.f, 150.f};  // metres ahead asked for
constexpr int kAsked = 7;
constexpr float kTurn = 0.52f;    // 30 degrees: less is the game's points jumping from lane to lane (18 seen on a straight street)
constexpr float kSide = 3.5f;     // m/s2 sideways
constexpr float kBrake = 2.5f;    // m/s2, a calm brake
constexpr float kSlow = 8.5f;     // m/s, never slower than this: what the game itself takes a right angle at
constexpr float kBefore = 8.f;    // metres before the corner to be down to it
struct How { float side, brake, slow, before; };
constexpr How kCalm{kSide, kBrake, kSlow, kBefore};
// "Floor it" and a getaway: onto the pavement and into a pole or a car, 57 to 82 km/h into a right angle that was
// in the way ahead 45 to 56 m before. Later and harder than the calm one, and faster round: some 38 km/h for a right angle
constexpr How kRush{5.5f, 4.5f, 10.5f, 6.f};
constexpr float kJog = 9.f;       // m sideways: the way ahead jumping to another lane and on as before is no corner
constexpr float kBendOne = 0.4f, kBendTwo = 0.79f, kBendNet = 0.6f, kBendApart = 48.f;  // rad, m: one way and then the other; kBendNet: the way goes on elsewhere, or it is only over to another lane (39 times in 1247 readings)
struct Bend { float v = 1000.f, turn = 0.f, dist = 0.f; };  // v: the most to go now; turn in radians, 0: nothing ahead
inline float far(float x) { return x < 0.f ? -x : x; }
inline float angle(float cosine) {  // acos, good to 0.0001; there is no C runtime in the plugin
    const float x = cosine < 0.f ? -cosine : cosine, c = x > 1.f ? 1.f : x;
    const float a = __builtin_sqrtf(1.f - c) * (1.5707288f + c * (-0.2121144f + c * (0.0742610f - 0.0187293f * c)));
    return cosine < 0.f ? 3.1415927f - a : a;
}
// me: where the car is; w: the way ahead, nearest first
// hx, hy: where its nose points, 0 0: not told
inline Bend ahead(P me, const P* w, int n, const How& how = kCalm, float hx = 0.f, float hy = 0.f) {
    P p[kAsked + 1]; int k = 1; p[0] = me;
    for (int i = 0; i < n && k <= kAsked; ++i) {  // the same point twice, or nearly: once
        const float dx = w[i].x - p[k - 1].x, dy = w[i].y - p[k - 1].y;
        if (dx * dx + dy * dy >= 25.f) p[k++] = w[i];
    }
    const bool nose = hx * hx + hy * hy > 0.5f;
    float rx[kAsked], ry[kAsked], rl[kAsked]; const int rn = k;  // the stretches as given: below, a bend 8 m aside is taken for another lane
    for (int i = 0; i + 1 < k; ++i) { rx[i] = p[i + 1].x - p[i].x; ry[i] = p[i + 1].y - p[i].y; rl[i] = __builtin_sqrtf(rx[i] * rx[i] + ry[i] * ry[i]); rx[i] /= rl[i]; ry[i] /= rl[i]; }
    for (int m = nose ? 1 : 2; m + 1 < k; ++m) {  // one point aside of the way (8 m, a lane further over), the ones before and after it in line: left out
        float bx = m > 1 ? p[m - 1].x - p[m - 2].x : hx, by = m > 1 ? p[m - 1].y - p[m - 2].y : hy, bl = __builtin_sqrtf(bx * bx + by * by);
        if (nose && m == 2 && bl < 12.f) { bx = hx; by = hy; bl = 1.f; }  // so short a stretch tells less than the nose
        const float qx = p[m].x - p[m - 1].x, qy = p[m].y - p[m - 1].y, ql = __builtin_sqrtf(qx * qx + qy * qy);
        const float cx = p[m + 1].x - p[m - 1].x, cy = p[m + 1].y - p[m - 1].y, cl = __builtin_sqrtf(cx * cx + cy * cy);
        if (cl < 5.f || bl < 0.1f) continue;
        const float off = (cx * qy - cy * qx) / cl;
        if (far(off) > (m == 1 ? 13.f : kJog) || angle((bx * cx + by * cy) / (bl * cl)) > 0.35f || angle((bx * qx + by * qy) / (bl * ql)) < 0.2f) continue;
        for (int i = m; i + 1 < k; ++i) p[i] = p[i + 1];
        --k; --m;
    }
    float ux[kAsked], uy[kAsked], len[kAsked];
    for (int i = 0; i + 1 < k; ++i) {
        ux[i] = p[i + 1].x - p[i].x; uy[i] = p[i + 1].y - p[i].y; len[i] = __builtin_sqrtf(ux[i] * ux[i] + uy[i] * uy[i]);
        ux[i] /= len[i]; uy[i] /= len[i];
    }
    for (int i = nose ? 0 : 1; i + 2 < k; ++i) {  // before it, and after it, the same way: only over to another lane
        const float ax = i ? ux[i - 1] : hx, ay = i ? uy[i - 1] : hy, over = len[i] * (ax * uy[i] - ay * ux[i]), back = ux[i] * uy[i + 1] - uy[i] * ux[i + 1];
        if (angle(ax * ux[i + 1] + ay * uy[i + 1]) < 0.35f && over < kJog && over > -kJog && over * back < 0.f) { ux[i] = ux[i + 1]; uy[i] = uy[i + 1]; }
    }
    Bend b; float to = 0.f;
    // One way, then sharply the other: 45 degrees left, 30 m on 90 right. Braking for the second only is too late for the first. Down before the first to what still gets it slow for the second, with half the brake in between. Over to another lane and on as before is none
    {
        float sx[kAsked + 1], sy[kAsked + 1], at[kAsked + 1]; int s = 0; float d = 0.f;  // the stretches, our nose the first; at: where each begins
        if (nose) { sx[s] = hx; sy[s] = hy; at[s++] = 0.f; }
        for (int i = 0; i + 1 < rn; ++i) { sx[s] = rx[i]; sy[s] = ry[i]; at[s++] = d; d += rl[i]; }
        auto turn = [&](int i, int j) { const float t = angle(sx[i] * sx[j] + sy[i] * sy[j]); return sx[i] * sy[j] - sy[i] * sx[j] < 0.f ? -t : t; };  // above 0: to the left
        for (int i = 0; i + 2 < s; ++i) for (int m = i + 1; m + 1 < s && m <= i + 2; ++m) {
            const float one = turn(i, m), sign = one < 0.f ? -1.f : 1.f;
            if (one * sign < kBendOne || turn(i, i + 1) * sign <= 0.05f || turn(m - 1, m) * sign <= 0.05f || turn(m, m + 1) * sign >= -0.2f) continue;
            for (int j = m + 1; j < s && j <= m + 2; ++j) {
                const float two = -turn(m, j) * sign, apart = at[m + 1] - at[i + 1];
                if (two < kBendTwo || two - one * sign < kBendNet || apart > kBendApart || apart < 5.f) continue;
                if (j + 1 < s && angle(sx[i] * sx[j + 1] + sy[i] * sy[j + 1]) < 0.45f) continue;  // and back to the way it had
                float in = __builtin_sqrtf(how.side * 24.f / two); if (in < how.slow) in = how.slow;
                const float mid2 = in * in + how.brake * apart, room = at[i + 1] > how.before ? at[i + 1] - how.before : 0.f, v = __builtin_sqrtf(mid2 + 2.f * how.brake * room);
                if (v < b.v) { b.v = v; b.turn = two; b.dist = at[i + 1]; }
            }
        }
    }
    if (nose && k > 2) {  // the way turns off right here
        const float t = angle(hx * ux[0] + hy * uy[0]), u = angle(hx * ux[1] + hy * uy[1]);
        if (t >= kTurn && u >= kTurn && (hx * uy[0] - hy * ux[0]) * (hx * uy[1] - hy * ux[1]) > 0.f) {
            const float in = __builtin_sqrtf(how.side * (5.f + len[0] * 0.5f) / t); b.v = in > how.slow ? in : how.slow; b.turn = t;
        }
    }
    for (int i = 0; i + 2 < k; ++i) {
        to += len[i];
        float along = len[i] * 0.5f;
        float most = 0.f;  // the sharpest single turn after the first: a corner further on is that one's own, not a long bend from here
        const float first = angle(ux[i] * ux[i + 1] + uy[i] * uy[i + 1]);  // a long bend has begun here only if it turns here already
        for (int j = i + 1; j + 1 < k; ++j) {
            along += j == i + 1 ? len[j] * 0.5f : (len[j - 1] + len[j]) * 0.5f;  // from the middle of one stretch to the middle of the other
            const float t = angle(ux[i] * ux[j] + uy[i] * uy[j]);
            if (j > i + 1) { const float s = angle(ux[j - 1] * ux[j] + uy[j - 1] * uy[j]); if (s > most) most = s; }
            if (t < kTurn || most > 0.6f * t || first * float(j - i) < t * 0.5f) continue;
            float in = __builtin_sqrtf(how.side * along / t); if (in < how.slow) in = how.slow;
            const float room = to > how.before ? to - how.before : 0.f, v = __builtin_sqrtf(in * in + 2.f * how.brake * room);
            if (v < b.v) { b.v = v; b.turn = t; b.dist = to; }
        }
    }
    return b;
}
// the speed to ask for: down at once, up again by steps (the corner's points go as the car turns into it, and it isn't through yet)
inline float ask(float was, float want, float most) {
    const float to = most < want ? most : want;
    return to <= was ? to : (was + 0.8f < to ? was + 0.8f : to);
}
}  // namespace corner
