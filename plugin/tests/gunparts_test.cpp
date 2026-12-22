// Offline test of gunparts.h on a fake inventory: the game's functions are stand-ins, answered a few steps late.
#include <windows.h>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>
#include <functional>
#define CHECK(c) do { if (!(c)) { printf("FAILED line %d: %s\n", __LINE__, #c); return 1; } } while (0)
struct Entity { uint64_t a = 0, b = 0; bool valid() const { return a || b; } bool operator==(const Entity& o) const { return a == o.a && b == o.b; } };
struct NhSite { const char* name; uint32_t rva; uint8_t b[24]; int n; };
struct Out { std::string s; void reset() { s.clear(); } void ch(char c) { s += c; } void key(const char* k) { if (s.back() != '{') s += ','; str(k); s += ':'; }
    void str(const char* t) { s += '"'; s += t; s += '"'; } void id(const Entity&) { str("ped"); } void kb(const char* k, bool v) { key(k); s += v ? "true" : "false"; } void ki(const char* k, int64_t v) { key(k); s += std::to_string(v); } } g_out;
#define TRUE 1
#define FALSE 0
typedef uint64_t Any;
#undef TRUE
#define TRUE 1
constexpr uint64_t N_CUR_WEAPON_GUID = 1, N_REMOVE_WEAPON_GUID = 2, N_SET_CUR_WEAPON = 3, N_SET_WEAPON_GUID = 4; constexpr uint32_t W_UNARMED = 9;
bool nativeOk(uint64_t) { return true; }
struct ScriptGuid { uint32_t w[4]; };  // how natives see an id: the high word of each half first
uint64_t lo(const ScriptGuid* s) { return uint64_t(s->w[0]) << 32 | s->w[1]; }
uint64_t g_held[3], g_removed, g_drawn, g_unarmed;
void giveStore(const struct Entity&, uint32_t, uint8_t);
namespace ENTITY { bool DOES_ENTITY_EXIST(const Entity& e) { return e.valid(); } }
namespace PED { bool IS_PED_DEAD_OR_DYING(const Entity&, int) { return false; } Entity GET_VEHICLE_PED_IS_USING(const Entity&, int) { return {}; } }
uint8_t* g_base; uint64_t g_now; std::vector<std::string> g_sent; uint8_t g_entity[3][0x100]; bool g_site = true;
uint8_t* vhsGameBase() { return g_base; }
bool siteOnce(int&, const NhSite&) { return g_site; }
uint64_t entPtr(const Entity& e) { *(uint32_t*)(g_entity[e.a] + 0x9C) = uint32_t(e.a); return uint64_t(g_entity[e.a]); }
namespace vh { template <class R, class... A> R invoke(uint64_t id, const Entity& p, A... a) { uint64_t v[] = {uint64_t(a)...};
    auto* s = reinterpret_cast<ScriptGuid*>(v[0]);
    if (id == N_CUR_WEAPON_GUID) { s->w[0] = uint32_t(g_held[p.a] >> 32); s->w[1] = uint32_t(g_held[p.a]); s->w[2] = s->w[3] = 0; }
    if (id == N_REMOVE_WEAPON_GUID) g_removed = lo(s);
    if (id == N_SET_CUR_WEAPON) g_unarmed = p.a;
    if (id == N_SET_WEAPON_GUID) g_drawn = lo(s);
    return R(); } }
uint64_t nowMs() { return g_now; }
void logLine(const char*) {}
void sendLine() { g_sent.push_back(g_out.s); }
bool readable(uint64_t p, size_t) { return p >= 0x10000; }
uint64_t parseHex(const char* s, int n) { return std::stoull(std::string(s, n), nullptr, 16); }
#include "../src/gunparts.h"

struct Info { uint64_t x; uint32_t hash, y; };
struct Node {  // the game's item layout
    uint64_t vt; uint64_t* arr; uint16_t count, pad[7]; uint64_t guid[2]; uint64_t parent; Info* info; uint32_t slot; uint8_t flags, pad2[3];
    std::vector<uint64_t>* kids;
};
static_assert(offsetof(Node, guid) == 0x20 && offsetof(Node, info) == 0x38 && offsetof(Node, slot) == 0x40 && offsetof(Node, flags) == 0x44, "layout");
std::vector<Node*> g_all; uint64_t g_guid = 1;
Node* node(Node* parent, uint32_t slot, uint32_t hash, bool on) {
    Node* n = new Node{}; n->kids = new std::vector<uint64_t>; n->guid[0] = g_guid++; n->info = new Info{0, hash, 0}; n->slot = slot; n->flags = on;
    if (parent) { parent->kids->push_back(uint64_t(n)); parent->arr = parent->kids->data(); parent->count = uint16_t(parent->kids->size()); }
    g_all.push_back(n); return n;
}
uint64_t g_invs[3][0x40]; uint64_t* g_inv = g_invs[1]; int g_adds, g_fits; bool g_refuse; int g_delay = 3;
std::vector<std::pair<int, std::function<void()>>> g_queue;
struct Req { uint32_t hash, slot; uint64_t parent; uint8_t fit; };
void* make(Req* r, uint32_t h, int64_t q, const uint64_t* par, uint32_t slot, uint8_t f, uint32_t, const uint64_t* own, void* x, uint8_t one) {
    if (q != 1 || own[0] || x || one != 1) abort();
    *r = Req{h, slot, par[0], f}; return r;
}
void submit(uint64_t inv, uint32_t* tx, Req* r, uint8_t) {
    *tx = 7; ++g_adds; Req c = *r;
    if (!g_refuse) g_queue.push_back({g_delay, [c] { for (auto* n : g_all) if (n->guid[0] == c.parent) { node(n, c.slot, c.hash, c.fit); return; } }});
}
void drop(Req*) {}
int32_t fitItem(uint32_t, const ScriptGuid* g, uint8_t on, uint32_t) { ++g_fits; uint64_t id = lo(g); g_queue.push_back({g_delay, [=] { for (auto* n : g_all) if (n->guid[0] == id) n->flags = on; }}); return 1; }
uint64_t invOf(uint32_t ped) { return uint64_t(g_invs[ped]); }
void hook(uint32_t rva, void* f) { uint8_t* p = g_base + rva; VirtualAlloc(p, 16, MEM_COMMIT, PAGE_EXECUTE_READWRITE); p[0] = 0x48; p[1] = 0xB8; memcpy(p + 2, &f, 8); p[10] = 0xFF; p[11] = 0xE0; }
void run(int steps) { for (int i = 0; i < steps; ++i) { g_now += 500; gunparts::step(); gunparts::takeStep(); for (size_t k = 0; k < g_queue.size();) if (--g_queue[k].first <= 0) { auto f = g_queue[k].second; g_queue.erase(g_queue.begin() + k); f(); } else ++k; } }
Node* g_bag;
Node* world(uint32_t gun) { memset(g_inv, 0, sizeof g_invs[0]); g_inv[0] = uint64_t(g_base) + gunparts::kInvVtable; Node* root = node(nullptr, 0, 1, true); g_inv[0x70 / 8 + 2] = uint64_t(root); g_bag = node(root, 5, 0x7A2BBA25, true); g_inv[0x70 / 8 + 3] = uint64_t(root); return node(g_bag, 6, gun, true); }
int g_stored; size_t g_storedAt;
int g_gives; bool g_instant;
void giveStore(const Entity&, uint32_t h, uint8_t how) { ++g_gives; if (!g_stored) { if (g_instant) gunparts::takeDone("no"); else g_queue.push_back({1, [] { gunparts::takeDone(""); }}); }
    else if (how != g_stored) g_queue.push_back({1, [] { gunparts::takeDone(""); }}); else g_queue.push_back({2, [h] { g_storedAt = g_all.size(); node(g_bag, 6, h, false); }}); }

int main() {
    using namespace gunparts;
    g_base = static_cast<uint8_t*>(VirtualAlloc(nullptr, 0x6000000, MEM_RESERVE, PAGE_EXECUTE_READWRITE));
    hook(kInvOf.rva, (void*)invOf); hook(kMake.rva, (void*)make); hook(kSend.rva, (void*)submit); hook(kDrop.rva, (void*)drop); hook(kFit.rva, (void*)fitItem);
    Entity ped{1, 1}; List l;
    // the player's gun: only the active kit's fitted parts are listed
    Node* g = world(100); node(g, 20, 200, false); Node* k = node(g, 20, 201, true);
    node(k, 30, 300, false); node(k, 30, 301, true); node(k, 31, 310, true); node(k, 32, 320, false);
    CHECK(readList(ped, 100, l) && l.kit.hash == 201 && l.n == 2 && l.p[0].hash == 301 && l.p[1].hash == 310);
    CHECK(!readList(ped, 999, l) && l.n == 0);
    readList(ped, 100, l); g_out.reset(); writeList(g_out, l);
    std::string s = g_out.s.substr(1, g_out.s.size() - 2); CHECK(s == "00000014.000000c9,0000001e.0000012d,0000001f.00000136");
    List back; CHECK(parseList(s.c_str(), back) && back.n == 2 && back.kit.hash == 201 && back.p[1].slot == 31);
    CHECK(!parseList("", back) && !parseList("zz", back) && !parseList("00000014.000000c9,12", back));
    // the NPC's gun: another kit, the wanted kit isn't there
    g = world(100); Node* old = node(g, 20, 200, true);
    queue(ped, 100, s.c_str()); run(40);
    CHECK(g_sent.size() == 1 && g_sent[0].find(s) != std::string::npos && g_sent[0].find("\"why\":\"\"") != std::string::npos);
    CHECK(g_adds == 3 && !old->flags && g_fits == 1);  // kit and two parts, each asked for once; the old kit out
    // same kit: a part is there unfitted, another is in its slot, the third is missing
    g_sent.clear(); g_adds = g_fits = 0; g = world(100); k = node(g, 20, 201, true);
    Node* a = node(k, 30, 300, true); Node* b = node(k, 30, 301, false);
    queue(ped, 100, s.c_str()); run(40);
    CHECK(g_sent.size() == 1 && g_adds == 1 && g_fits == 2 && b->flags && !a->flags && g_sent[0].find(s) != std::string::npos);
    // already right: nothing is asked for
    g_sent.clear(); g_adds = g_fits = 0; queue(ped, 100, s.c_str()); run(5); CHECK(g_sent.size() == 1 && !g_adds && !g_fits);
    // the game refuses: two tries a part, then the reply says what's really there
    g_sent.clear(); g_refuse = true; g = world(100); node(g, 20, 201, true); queue(ped, 100, s.c_str()); run(60);
    CHECK(g_sent.size() == 1 && g_adds == 4 && g_sent[0].find("refused some") != std::string::npos && g_sent[0].find("00000014.000000c9\"") != std::string::npos);
    // no such gun, and another game build
    g_sent.clear(); queue(ped, 555, s.c_str()); run(100); CHECK(g_sent.size() == 1 && g_sent[0].find("isn't in their inventory") != std::string::npos);
    g_sent.clear(); g_site = false; queue(ped, 100, s.c_str()); run(3); CHECK(g_sent.size() == 1 && g_sent[0].find("not this game build") != std::string::npos);
    g_site = true;
    // many parts: never more than 4 waiting at once
    g_refuse = false; g_delay = 1; g_sent.clear(); std::string big = "00000014.000000c9"; char t[32];
    for (int i = 0; i < 40; ++i) { sprintf(t, ",%08x.%08x", 50 + i, 500 + i); big += t; }
    g = world(100); node(g, 20, 201, true); queue(ped, 100, big.c_str()); run(60); CHECK(g_sent.size() == 1 && g_sent[0].find(big) != std::string::npos);
    // ---- an NPC (ped 1) hands the player (ped 2) a gun; the player already has one of the same kind, with other parts
    Entity me{2, 2}; g_inv = g_invs[2]; Node* mineOld = world(100); node(node(mineOld, 20, 201, true), 30, 999, true); Node* bag = g_bag;
    g_inv = g_invs[1]; Node* his = world(100); node(node(his, 20, 201, true), 30, 301, true); node(node(node(g_bag, 6, 100, true), 20, 201, true), 30, 777, true);
    g_held[1] = his->guid[0]; g_bag = bag; g_sent.clear(); g_stored = 1;
    CHECK(takeStart(ped, me, 100)); CHECK(!takeStart(ped, me, 100)); run(30);
    Node* newGun = g_all[g_storedAt]; readList(me, 100, l, idOf(uint64_t(newGun)));
    CHECK(l.n == 1 && l.p[0].hash == 301 && l.kit.hash == 201);          // his parts on the new one
    readList(me, 100, l, idOf(uint64_t(mineOld))); CHECK(l.p[0].hash == 999);  // the old one untouched
    CHECK(g_removed == his->guid[0] && g_drawn == newGun->guid[0] && g_unarmed == 1);
    CHECK(g_sent.size() == 2 && g_sent[0].find("\"ok\":true") != std::string::npos && g_sent[1].find("\"id\":\"player\"") != std::string::npos);
    // the game doesn't take it, or refuses: the NPC keeps theirs
    g_sent.clear(); g_removed = 0; g_stored = 0; CHECK(takeStart(ped, me, 100)); run(40);
    CHECK(g_sent.size() == 1 && !g_removed && g_sent[0].find("\"ok\":false") != std::string::npos);
    CHECK(g_gives == 3);  // stored once above; here stored, then carried
    g_sent.clear(); g_stored = 2; CHECK(takeStart(ped, me, 100)); run(30);  // not stored, but carried in hand
    CHECK(g_gives == 5 && g_sent.size() == 2 && g_removed == his->guid[0] && g_drawn == g_all[g_storedAt]->guid[0]);
    g_removed = 0; g_stored = 0; g_instant = true;
    g_sent.clear(); CHECK(takeStart(ped, me, 100)); run(6); CHECK(g_sent.size() == 1 && !g_removed && g_sent[0].find("\"why\":\"no\"") != std::string::npos);
    CHECK(!takeStart(ped, me, 12345));  // a gun they don't have
    // the player's own gun in hand, not the first of its kind
    g_held[2] = newGun->guid[0]; CHECK(gunId(me, 100) == idOf(uint64_t(newGun))); g_held[2] = 4242; CHECK(gunId(me, 100) == idOf(uint64_t(mineOld)));
    // a broken item pointer switches it off, nothing more
    g_sent.clear(); g = world(100); Node* bad = node(g, 20, 201, true); bad->info = reinterpret_cast<Info*>(0x10000); queue(ped, 100, s.c_str()); run(3);
    CHECK(!takeStart(ped, me, 100));
    CHECK(g_off && g_sent.size() == 1 && g_sent[0].find("fault") != std::string::npos);
    puts("gunparts: passed"); return 0;
}
