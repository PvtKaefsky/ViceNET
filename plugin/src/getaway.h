// The police vehicles and helicopters around the car while you're wanted, for the one driving it (chasecars.go). Only reads:
// the same list of nearby vehicles as "vehs", and the vehicles of the people ViceNet knows of. Class 15 helicopters, 18 emergency vehicles.
void chaseCars(Out& o, const Entity& me, const Vector3& pc) {
    if (PLAYER::GET_PLAYER_WANTED_LEVEL(me) <= 0 || !nativeOk(N_VEH_CLASS)) return;
    Entity mine = PED::GET_VEHICLE_PED_IS_USING(me, FALSE);
    if (!mine.valid()) return;
    Entity seen[12]; int n = 0;
    o.key("pol"); o.ch('[');
    auto add = [&](const Entity& v) {
        if (n >= 12 || !v.valid() || v == mine || !ENTITY::DOES_ENTITY_EXIST(v)) return;
        for (int i = 0; i < n; ++i) if (seen[i] == v) return;
        Vector3 c = ENTITY::GET_ENTITY_COORDS(v, FALSE);
        if (dist3(c, pc) > 350.f) return;
        int cls = vh::invoke<int>(N_VEH_CLASS, v);
        if (cls != 15 && cls != 18) return;
        if (n) o.ch(',');
        seen[n++] = v;
        o.ch('{'); o.kf("x", c.x); o.kf("y", c.y); o.kf("z", c.z); o.kf("sp", ENTITY::GET_ENTITY_SPEED(v)); o.kb("heli", cls == 15); o.ch('}');
    };
    for (int i = 0; i < g_pedCount; ++i)
        if (ENTITY::DOES_ENTITY_EXIST(g_peds[i]) && PED::IS_PED_IN_ANY_VEHICLE(g_peds[i], FALSE, FALSE, FALSE)) add(PED::GET_VEHICLE_PED_IS_USING(g_peds[i], FALSE));
    if (nativeOk(N_NEARBY_VEHS)) {
        alignas(16) uint64_t vb[8] = {};
        vh::invoke<void>(N_NEARBY_VEHS, me, reinterpret_cast<Any>(vb));
        uint64_t arr = vb[0];
        if (readable(arr, 0x30)) {
            const uint64_t* q = reinterpret_cast<const uint64_t*>(arr);
            uint64_t count = carCount(q);
            if (count <= 256 && readable(arr + 0x28, size_t(count) * 16))
                for (uint64_t k = 0; k < count; ++k) { Entity v; v.a = q[5 + k * 2]; v.b = q[6 + k * 2]; add(v); }
        }
    }
    o.ch(']');
}
