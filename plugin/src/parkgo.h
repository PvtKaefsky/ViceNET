// Lining up by the map (parkmap.h): short moves forwards and back, one at a time, each stopped before a bumper or the kerb. Included by carstop.h.
constexpr float kParkGoSpeed = 1.8f;               // m/s
// Back only straight (TASK_VEHICLE_TEMP_ACTION): the driving style that steers in reverse (1024) swung it 53 degrees round on the spot
constexpr unsigned long long kParkGoFor = 45000;   // all the moves together
void parkGoStart(uint64_t now, const char* why) {
    logLine(why);
    brakeStop(g_stop.ped, g_stop.veh, 1500);
    const ParkGo was = g_stop.go;
    g_stop.go = ParkGo{}; g_stop.go.on = true; g_stop.go.since = was.since ? was.since : now; g_stop.go.moves = was.moves; g_stop.go.stuck = was.stuck; g_stop.go.worse = was.worse; g_stop.go.noBack = was.noBack;
    g_stop.go.at = now; g_stop.go.still = 0;
    g_stop.gamePark = false; g_stop.parking = true; g_stop.align = CurbAlign{};
}
void parkGoDrive(float x, float y) {
    const uint32_t how = kStraightIn & ~(g_stop.go.stuck ? 1u : 0u);  // it wouldn't move, for the car it stands by: our own look at them does
    vh::invoke<void>(N_DRIVE_TO_COORD, g_stop.ped, g_stop.veh, v3(x, y, g_stop.to.z), kParkGoSpeed, 1, 0u, int(how), 1.f, 100.f);
    PED::SET_PED_KEEP_TASK(g_stop.ped, TRUE);
}
void parkSays(char* m, size_t n, const ParkPose& at) {
    curbCm(m, n, ", turned deg x100 ", parkTurn(g_stop.map, at) * 57.29578f); curbCm(m, n, ", aside cm ", parkAside(g_stop.map, at));
    if (g_stop.map.kerb) { curbCm(m, n, ", wheels to the kerb cm ", parkClear(g_stop.map, at, g_stop.map.own, true)); }
}
// true: under way
bool parkGoTick(const Entity& p, const Entity& veh, uint64_t now, float v) {
    ParkGo& g = g_stop.go;
    if (!g.on) return false;
    CurbRoom room; const float u = curbMoves(g_stop.align, veh, now, room);
    const ParkPose at = parkPoseOf(veh);
    if (g.what == PNEXT_BACK || g.what == PNEXT_FORWARD) {                // a move
        const float way = g.what == PNEXT_BACK ? -1.f : 1.f, gone = parkAlong(g.from, at.x, at.y) * way;
        if (v > 0.2f) g.still = 0; else if (!g.still) g.still = now;
        // leaning over far enough, or the kerb near: the half that straightens it up begins now. Stopped there it would stand askew. The kerb stops it only once near
        const float lean = parkAbs(parkTurn(g_stop.map, at)), room0 = parkClear(g_stop.map, at, g_stop.map.own, true);
        const bool near = g_stop.halt == PSTOP_KERB && way > 0.f;
        if (way > 0.f && !g.second && gone > 0.3f && (near || (lean > 0.12f && lean > parkAbs(parkTurn(g_stop.map, g.from))))) { g.second = true; parkGoDrive(g.x2, g.y2); }
        const int w = parkMove(gone, g.metres, v, near && room0 > 0.3f ? PSTOP_NO : g_stop.halt, now - g.at, g.still ? now - g.still : 0, way < 0.f);
        const float t0 = parkTurn(g_stop.map, g.from), t1 = parkTurn(g_stop.map, at), swung = parkAbs(t1 - t0);
        const bool swings = parkAbs(t1) > parkAbs(t0) + 0.05f && swung > (way < 0.f ? 0.07f : 0.55f);  // back is straight; forwards an S leans over halfway, no more than that
        const bool wrong = gone < -0.15f || swings || (w != PMOVE_ON && way * u < -0.1f);  // it stood before; or about to touch what is on that side
        if (!wrong && w == PMOVE_ON) {
            if (!g.second && !g.temp && gone >= g.metres * 0.5f) { g.second = true; parkGoDrive(g.x2, g.y2); }
            return true;
        }
        if (parkOff(g_stop.map, at) > parkOff(g_stop.map, g.from) + 0.15f) ++g.worse;
        if (swings && way < 0.f) g.noBack = true;
        if (w == PMOVE_STANDS || wrong) ++g.stuck;
        char m[260] = "parking: move over: "; appendS(m, sizeof m, swings ? "swings round" : wrong ? "went the other way" : parkMoveWord(w)); curbCm(m, sizeof m, ", cm gone ", gone); appendS(m, sizeof m, " of "); appendU(m, sizeof m, uint64_t(g.metres * 100.f));
        parkSays(m, sizeof m, at); logLine(m);
        brakeStop(p, veh, 1500);
        g.what = PNEXT_SET; g.at = now; g.still = 0;
        return true;
    }
    if (v > 0.15f && now - g.at < 2500) return true;                      // to a stop first
    if (now - g.at < 300) return true;
    ParkRoom r; r.ahead = room.ahead; r.behind = room.behind;
    const bool gamePark = g_stop.again < 1 && nativeOk(N_VEH_PARK) && gameParkOn();
    ParkNext n = parkNext(g_stop.map, at, r, g.moves, gamePark, parkRoot, true, g.noBack);
    if (n.what != PNEXT_SET && (now - g.since > kParkGoFor || g.stuck > 2 || g.worse > 1 || (n.what == PNEXT_BACK && !nativeOk(N_TEMP_ACTION)))) n.what = PNEXT_LEAVE;
    char m[340] = "parking: next: "; appendS(m, sizeof m, parkNextWord(n.what));
    if (n.what == PNEXT_BACK || n.what == PNEXT_FORWARD) { appendS(m, sizeof m, " cm "); appendU(m, sizeof m, uint64_t(n.metres * 100.f)); }
    parkSays(m, sizeof m, at); curbCm(m, sizeof m, ", room ahead cm ", room.ahead); curbCm(m, sizeof m, ", behind cm ", room.behind);
    appendS(m, sizeof m, ", moves made "); appendU(m, sizeof m, uint64_t(g.moves)); logLine(m);
    if (n.what == PNEXT_PARK) {
        ++g_stop.again; ++g.moves; g.on = false;
        const float dx = g_stop.to.x - at.x, dy = g_stop.to.y - at.y;
        g_stop.gamePark = true; g_stop.gameTried = true; g_stop.gameAt = now; g_stop.gameBest = parkRoot(dx * dx + dy * dy); g_stop.stillSince = 0;
        vh::invoke<void>(N_VEH_PARK, p, veh, g_stop.to, g_stop.h, kGameParkHow, kGameParkTurn, TRUE);
        PED::SET_PED_KEEP_TASK(p, TRUE);
        return true;
    }
    if (n.what == PNEXT_SET || n.what == PNEXT_LEAVE) {
        const float aside = parkAside(g_stop.map, at);
        g.on = false; g.over = true;
        if (n.what == PNEXT_LEAVE && aside < -1.5f && parkLookOn(p, now)) { logLine("parking: not in the place: on slowly, looking again"); return true; }
        stopHard(now);
        g_stop.engine.since = now; g_stop.stands = parkStands(parkTurn(g_stop.map, at), aside, parkClear(g_stop.map, at, g_stop.map.own, true));
        if (g_stop.waitCar) { g_stop.waitCar = false; waitInCar(p); logLine("parking: parked, now waits in the car"); }
        return true;
    }
    ++g.moves;
    g.what = n.what; g.metres = n.metres; g.x2 = n.x2; g.y2 = n.y2; g.second = false; g.from = at; g.at = now; g.still = 0;
    g.temp = n.what == PNEXT_BACK;
    TASK::CLEAR_PED_TASKS(p, FALSE, FALSE);
    if (g.temp) vh::invoke<void>(N_TEMP_ACTION, p, veh, 3, 9000);         // straight back; stopped by the metres
    else parkGoDrive(n.x, n.y);
    return true;
}
