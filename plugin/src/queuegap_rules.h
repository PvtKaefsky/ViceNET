#pragma once
// Room kept to the one ahead in a queue, with you aboard and nobody in a hurry. Without it: stopped right behind a car while the
// driver in the next lane had left a good deal more, "with more distance there'd be more room to manoeuvre". The game has no setting for it (natives.h: only a
// driver's ability, aggressiveness and speed), so it's done by the speed asked for. 4 m bumper to bumper is what a getaway backs up to before it turns out
// (dash::kBackAim, middle to middle). Only decisions here; corner.h asks the game and gives the one speed, the slower of this and the corner's.
namespace qgap {
constexpr float kGap = 4.f;        // m, bumper to bumper
constexpr float kBrake = 2.5f;     // m/s2
constexpr float kLag = 0.35f;      // s till the car does as asked
constexpr float kRoll = 0.5f;      // s more behind them while they roll: they may brake at any moment
constexpr float kEase = 1.2f;      // s: the last metres, slower and slower, no jolt at the end
constexpr float kMoving = 6.f;     // m/s: from there on they're traffic, not a queue: the game's own driver keeps the distance, and goes past
constexpr float kReach = 85.f;     // m, middle to middle: 20 m/s takes it
constexpr float kAgain = 1.2f;     // m more than kGap, once standing, before it closes up behind somebody who stands too
constexpr float kNone = 1000.f;    // nothing to slow down for
constexpr unsigned long long kLight = 90000, kNoLight = 20000, kLitFor = 10000;  // ms held behind somebody who doesn't move, then as before
// in our lane and our way, a driver in it. facing: how much they face our way (1: just as we do). Empty ones are parked: the game goes round them
inline bool inQueue(float ahead, float right, float facing, bool empty) { return !empty && ahead > 2.f && ahead < kReach && right > -1.7f && right < 1.7f && facing > 0.8f; }
struct Held { unsigned long long since = 0, lit = 0; bool over = false; };
// the most to drive at. same: still the same car ahead; gap: bumper to bumper; w: their speed our way; v: ours; light: they, or we, wait at one or in a longer queue
// how fast with that much room left, to brake at kBrake and then ease up to it
inline float into(float room) {
    constexpr float soft = kBrake * kEase * kEase;
    return room <= 0.f ? 0.f : room < soft ? room / kEase : __builtin_sqrtf(2.f * kBrake * (room - 0.5f * soft));
}
inline float most(Held& q, bool same, float gap, float w, float v, bool light, unsigned long long now) {
    if (!same || w > 0.7f) q = Held{};
    if (w > kMoving || q.over) return kNone;
    if (w < 0.f) w = 0.f;
    if (light) q.lit = now;
    const float room = gap - kGap - kRoll * w - (v > w ? kLag * (v - w) : 0.f);
    if (v < 0.5f && w < 0.5f && room < kAgain) {
        if (!q.since) q.since = now;
        if (now - q.since > (q.lit && now - q.lit < kLitFor ? kLight : kNoLight)) { q.over = true; return kNone; }
        return 0.f;
    }
    const float s = room > 0.f ? w + into(room) : 0.7f * w;
    return s < 0.3f ? 0.f : s;
}
}  // namespace qgap
