#pragma once
// How big a car is, read from its model: for parking (parkread.h) and for the room left in a queue (corner.h)
#include "parkmap.h"
constexpr uint64_t N_MODEL_DIMS = 0x2FAB58182347222Aull;  // GET_MODEL_DIMENSIONS (model, out: lowest corner, highest corner; 16 bytes each, aligned)
ParkCar parkCar(const Entity& veh) {
    if (!nativeOk(N_MODEL_DIMS)) return ParkCar{};
    alignas(16) float lo[4] = {}, hi[4] = {};
    vh::invoke<void>(N_MODEL_DIMS, modelKey(veh), reinterpret_cast<Any>(lo), reinterpret_cast<Any>(hi));
    return parkCarOf(lo, hi);
}
