// A companion who dies stays on the ground. Letting a dead companion go (releaseComp) marked the body
// "no longer needed", and the game cleared it away within moments (Yadiel, killed by Antoine at Motel La Cascara: the
// body was simply gone). The body is now held, and only handed back to the game once the player is BODY_FAR_M away or
// BODY_KEEP_MS have passed. Pure: the natives are read by the caller.
#include <cstdint>
constexpr uint64_t BODY_KEEP_MS = 600000;
constexpr float BODY_FAR_M = 150.f;
inline bool bodyLetGo(uint64_t keptAt, uint64_t now, float dx, float dy, float dz) {
    return now >= keptAt + BODY_KEEP_MS || dx * dx + dy * dy + dz * dz > BODY_FAR_M * BODY_FAR_M;
}
