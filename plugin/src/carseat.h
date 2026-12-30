// The place each companion has in your car (companion/carseats.go sends the list). Who sits where: seatsFor, doorseat.h.
struct CarSeat { Entity ped; unsigned char role = 0; };
CarSeat g_carSeats[16];

unsigned char carSeatOf(const Entity& p) {
    for (const auto& c : g_carSeats) if (c.role && c.ped == p) return c.role;
    return SEAT_ANY;
}

// "<ped>:<role>,...": the whole list, each time
void carSeatsSet(char* s) {
    for (auto& c : g_carSeats) c = CarSeat{};
    for (int n = 0; s && *s && n < 16;) {
        char* colon = s;
        while (*colon && *colon != ':' && *colon != ',') ++colon;
        if (*colon != ':') return;
        *colon = 0;
        const char r = colon[1];
        if (r < '1' || r > '3') return;
        Entity p = parseId(s);
        if (p.valid()) { g_carSeats[n].ped = p; g_carSeats[n].role = (unsigned char)(r - '0'); ++n; }
        s = colon + 2;
        if (*s == ',') ++s;
    }
}

// the free seat companion `slot` (their index in g_comp) gets in this car, with the others who are still getting in counted; -3: no room
int seatOfComp(const Entity& veh, int slot) {
    if (scriptRide(veh) || slot < 0) return -3;
    int maxp = nativeOk(N_MAX_PASS) ? vh::invoke<int>(N_MAX_PASS, veh) : 1;
    if (maxp < 1 || maxp > 15) maxp = 1;
    if (!g_outsideSeats && maxp > 3) maxp = 3;
    bool fr[16] = {};
    for (int i = 0; i < maxp; ++i) fr[i] = nativeOk(N_SEAT_FREE) ? vh::invoke<bool>(N_SEAT_FREE, veh, i) : !vh::invoke<Entity>(N_SEAT_PED, veh, i).valid();
    unsigned char role[16]; int out[16], n = 0, mine = -1, i = 0;
    const uint64_t now = nowMs();
    for (auto& c : g_comp) {
        const int me = i++;
        if (n >= 16) break;
        if (me != slot) {  // the same people boardRank counts
            if (!c.ped.valid() || !ENTITY::DOES_ENTITY_EXIST(c.ped) || PED::IS_PED_DEAD_OR_DYING(c.ped, TRUE)) continue;
            if (PED::IS_PED_IN_ANY_VEHICLE(c.ped, FALSE, FALSE, FALSE) && PED::GET_VEHICLE_PED_IS_USING(c.ped, FALSE) == veh) continue;
            if (c.ofCar || c.waiting || (c.busyUntil && now < c.busyUntil) || (c.outUntil && now < c.outUntil) || (c.freeUntil && now < c.freeUntil)) continue;
        } else mine = n;
        role[n++] = carSeatOf(c.ped);
    }
    if (mine < 0) return -3;
    seatsFor(role, n, fr, maxp, out);
    return out[mine];
}
