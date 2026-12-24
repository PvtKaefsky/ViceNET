// A kiss that makes up for the two people's heights. The game's kisses are made for Jason and Lucia; with someone
// shorter or taller, or in heels, the mouth ends on the nose. Both get their clip from ONE origin on the ground (the
// clip itself brings A to B); 0.3 s in, their mouths are measured once, the difference is shared, one up and one down,
// and both start again from the first frame. Nothing is measured or moved after that.
// Included inside vicenet.cpp, after pairPlay's helpers and before pairTick.
constexpr uint64_t N_GROUND_Z = 0x9CE61954D5D63565ull;  // MISC::GET_GROUND_Z_AND_NORMAL_FOR_3D_COORD
constexpr float KISS_MOUTH_BELOW = 0.19f;  // how far the second one's mouth is below the first one's as the clip starts, when the kiss then fits
constexpr float KISS_SHIFT_MAX = 0.30f;    // more than this is a misreading, or a step in the ground: not made up for
constexpr uint64_t KISS_MEASURE_MS = 300;
uint64_t g_nEntGravity, g_nPedGravity, g_nLegIk;
struct KissFit { int stage; Vector3 from; float aZ, bZ, deg, gap, side, near, nearZ; uint64_t nearAt; bool loose; float up; } g_kiss;  // stage: 0 off, 1 to be measured, 2 fitted
bool kissFitReady() {
    static bool looked = false;
    if (!looked) {
        looked = true;
        g_nEntGravity = resolveName("ENTITY::SET_ENTITY_HAS_GRAVITY");
        g_nPedGravity = resolveName("PED::SET_PED_GRAVITY");
        g_nLegIk = resolveName("PED::SET_PED_LEG_IK_MODE");
    }
    return g_nEntGravity && g_nPedGravity && g_nLegIk && nativeOk(N_BONE_BY_NAME) && nativeOk(N_BONE_POS) && nativeOk(N_GROUND_Z);
}
// the height a clip is given only counts with their weight and the placing of their feet off
void kissLoose(const Entity& p, bool on) {
    if (!p.valid() || !ENTITY::DOES_ENTITY_EXIST(p)) return;
    vh::invoke<void>(g_nEntGravity, p, on ? FALSE : TRUE);
    vh::invoke<void>(g_nPedGravity, p, on ? FALSE : TRUE);
    vh::invoke<void>(g_nLegIk, p, on ? 0 : p == PLAYER::PLAYER_PED_ID() ? 2 : 1);
}
float kissGround(float x, float y, float z) {  // z: their middle, about a metre up
    alignas(16) float g[4] = {0, 0, 0, 0}, n[4] = {0, 0, 0, 0};
    if (vh::invoke<bool>(N_GROUND_Z, v3(x, y, z + 0.3f), reinterpret_cast<Any>(g), reinterpret_cast<Any>(n))) {
        float d = g[0] - (z - 1.f);
        if (d < 0.35f && d > -0.35f) return g[0];
    }
    return z - 1.f;
}
void kissPlay(float up, bool loop = false) {
    static AnimBlock blk[2];
    PairJob& g = g_pair; KissFit& k = g_kiss;
    float h = k.deg / RAD2DEG, fx = -fsin(h), fy = fsin(h + 1.5707963f);
    animBlock(blk[0], g.da, g.ca, loop, v3(k.from.x, k.from.y, k.aZ + up / 2.f), k.deg, 0.f);
    animBlock(blk[1], g.db, g.cb, loop, v3(k.from.x + fx * k.gap + fy * k.side, k.from.y + fy * k.gap - fx * k.side, k.bZ - up / 2.f), k.deg, 0.f);
    for (auto& b : blk) { uint64_t fl = loop ? 0xA01 : 0xA02; memcpy(b.b + 0x38, &fl, 8); }  // loop or hold the last frame, no collision, no gravity
    vh::invoke<void>(N_SCRIPTED_ANIM, g.a, reinterpret_cast<Any>(&blk[0]));
    vh::invoke<void>(N_SCRIPTED_ANIM, g.b, reinterpret_cast<Any>(&blk[1]));
}
void kissStart() {
    PairJob& g = g_pair; KissFit& k = g_kiss;
    k.from = ENTITY::GET_ENTITY_COORDS(g.a, FALSE);
    float h = ENTITY::GET_ENTITY_HEADING(g.a);
    k.deg = h * RAD2DEG;
    k.aZ = kissGround(k.from.x, k.from.y, k.from.z);
    k.bZ = kissGround(k.from.x - fsin(h) * 0.5f, k.from.y + fsin(h + 1.5707963f) * 0.5f, k.from.z);  // where the second one stands in it
    k.stage = 1; k.near = 9.f; k.nearZ = 0.f; k.nearAt = 0; k.loose = true; k.up = 0.f;
    kissLoose(g.a, true); kissLoose(g.b, true);
    kissPlay(0.f);
}
// the long kiss: its loop is made round the same origin as its beginning
bool kissGoOn() {
    if (!g_kiss.stage) return false;
    kissPlay(g_kiss.up, true);
    return true;
}
void appendCm(char* m, size_t cap, float metres) {  // "-4 cm"
    float c = metres * 100.f;
    if (c < 0.f) { appendS(m, cap, "-"); c = -c; }
    appendU(m, cap, uint64_t(c + 0.5f)); appendS(m, cap, " cm");
}
bool kissMouths(Vector3& a, Vector3& b) { return bonePos(g_pair.a, "fb_teeth_main_top", a) && bonePos(g_pair.b, "fb_teeth_main_top", b); }
// true: both were just started again (the caller begins its count anew)
bool kissTick(uint64_t now) {
    PairJob& g = g_pair; KissFit& k = g_kiss;
    if (!k.stage) return false;
    Vector3 a, b;
    if (k.stage == 1) {
        if (now - g.startAt < KISS_MEASURE_MS) return false;
        k.stage = 2;
        if (!kissMouths(a, b)) { pairLog("the mouths can't be measured: no height made up for", ""); return false; }
        float up = KISS_MOUTH_BELOW - (a.z - b.z);
        char m[200]; scpy(m, "ViceNet: paired animation: the second mouth is ", sizeof m); appendCm(m, sizeof m, a.z - b.z); appendS(m, sizeof m, " below the first: ");
        bool fits = up <= KISS_SHIFT_MAX && up >= -KISS_SHIFT_MAX;
        if (fits) { appendS(m, sizeof m, "the first "); appendCm(m, sizeof m, up / 2.f); appendS(m, sizeof m, ", the second "); appendCm(m, sizeof m, -up / 2.f); }
        else appendS(m, sizeof m, "too much to make up for");
        logLine(m);
        if (!fits) return false;
        k.up = up;
        kissPlay(up);
        return true;
    }
    static uint64_t next = 0;
    if (now < next) return false;
    next = now + 50;
    if (kissMouths(a, b)) { float d = dist3(a, b); if (d < k.near) { k.near = d; k.nearZ = b.z - a.z; k.nearAt = now - g.startAt; } }
    return false;
}
void kissEnd() {  // on every way out of a pair: their weight and feet as they were
    KissFit& k = g_kiss;
    if (k.loose) { kissLoose(g_pair.a, false); kissLoose(g_pair.b, false); }
    if (k.stage == 2 && k.near < 9.f) {
        char m[160]; scpy(m, "ViceNet: paired animation: mouths as close as ", sizeof m); appendCm(m, sizeof m, k.near); appendS(m, sizeof m, ", the second higher by ");
        appendCm(m, sizeof m, k.nearZ); appendS(m, sizeof m, ", after "); appendU(m, sizeof m, k.nearAt); appendS(m, sizeof m, " ms"); logLine(m);
    }
    k = KissFit{};
}
