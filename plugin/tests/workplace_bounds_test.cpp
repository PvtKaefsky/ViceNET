// (2.4.5) the premises rules (src/workplace_bounds.h): small shops, upstairs businesses, several floors, two
// businesses in one interior, the stairs, bad outlines.
#include <cstdio>
#include <cstring>
#include "../src/workplace_bounds.h"
int bad = 0;
#define CHECK(x) do { if (!(x)) { ++bad; printf("FAIL %d: %s\n", __LINE__, #x); } } while (0)
using namespace wz;
static P3 at(float x, float y, float z) { P3 p; p.x = x; p.y = y; p.z = z; return p; }
static void box(Region& r, const char* id, int inter, float x0, float y0, float x1, float y1, float mn, float mx) {
    std::strncpy(r.id, id, sizeof r.id - 1); r.interior = inter; r.minZ = mn; r.maxZ = mx; r.nv = 4;
    r.vx[0] = x0; r.vy[0] = y0; r.vx[1] = x1; r.vy[1] = y0; r.vx[2] = x1; r.vy[2] = y1; r.vx[3] = x0; r.vy[3] = y1;
    r.na = 1; r.anc[0] = at((x0 + x1) / 2, (y0 + y1) / 2, (mn + mx) / 2);
}
int main() {
    // a small upstairs shop (Mezzasega): interior 500, second floor (z 14 to 17), 6 x 5 m; the street below is z 4
    Zone shop; std::strcpy(shop.biz, "mezzasega"); shop.nr = 1; box(shop.r[0], "main", 500, 0, 0, 6, 5, 14, 17);
    CHECK(polyOK(shop.r[0]));
    CHECK(zoneAt(shop, at(3, 2, 15.5f), 500, -1, 0) == 0);      // inside
    CHECK(zoneAt(shop, at(3, 2, 5.f), 0, -1, 0.6f) < 0);        // the street right below
    CHECK(zoneAt(shop, at(3, 2, 5.f), 500, -1, 0.6f) < 0);      // the same interior's ground floor: another floor
    CHECK(zoneAt(shop, at(9, 2, 15.5f), 500, -1, 0.6f) < 0);    // beyond its outline, same floor and interior
    CHECK(zoneAt(shop, at(6.4f, 2, 15.5f), 500, -1, 0.6f) == 0); // on the doorstep while walking: still in
    CHECK(!regionDest(shop.r[0], at(5.9f, 2, 15.5f), 500, 0.3f)); // but not a place to send them
    CHECK(regionDest(shop.r[0], at(3, 2, 15.5f), 500, 0.3f));
    CHECK(zoneAt(shop, at(3, 2, 15.5f), -1, -1, 0) < 0);        // interior unknown: never "in"
    CHECK(inPoly(shop.r[0], 6, 2));                              // on an edge
    // two businesses in one interior (900), side by side: each keeps its own
    Zone a, b; a.nr = b.nr = 1;
    box(a.r[0], "a", 900, 0, 0, 10, 10, 0, 4); box(b.r[0], "b", 900, 10.5f, 0, 20, 10, 0, 4);
    CHECK(zoneAt(a, at(5, 5, 1), 900, -1, 0.3f) == 0 && zoneAt(b, at(5, 5, 1), 900, -1, 0.3f) < 0);
    CHECK(zoneAt(b, at(15, 5, 1), 900, -1, 0.3f) == 0 && zoneAt(a, at(15, 5, 1), 900, -1, 0.3f) < 0);
    // a hotel: reception (interior 34561, z 12-14), restaurant (34561, z 16-18), offices (34562, z 20-22); a stair
    // walked from reception to restaurant
    Zone h; h.nr = 3;
    box(h.r[0], "reception", 34561, 0, 0, 20, 20, 11, 14.5f); box(h.r[1], "restaurant", 34561, 0, 0, 20, 20, 15.5f, 18.5f); box(h.r[2], "offices", 34562, 0, 0, 20, 20, 19.5f, 22.5f);
    h.nc = 1; h.c[0].from = 0; h.c[0].to = 1; h.c[0].np = 3; h.c[0].pts[0] = at(25, 5, 13); h.c[0].pts[1] = at(25, 7, 14.8f); h.c[0].pts[2] = at(25, 9, 16.5f);
    CHECK(zoneAt(h, at(5, 5, 13), 34561, 0, 0) == 0);           // kept to reception: in
    CHECK(zoneAt(h, at(5, 5, 17), 34561, 0, 0) < 0);            // kept to reception: the restaurant is out
    CHECK(zoneAt(h, at(5, 5, 17), 34561, 1, 0) == 1);           // kept to the restaurant: in
    CHECK(zoneAt(h, at(5, 5, 21), 34562, -1, 0) == 2);          // every floor: another interior of the same business
    CHECK(zoneAt(h, at(25, 7, 14.8f), 34561, -1, 0) == h.nr);   // every floor: on the stair
    CHECK(zoneAt(h, at(25, 7, 14.8f), 34561, 0, 0) < 0);        // kept to one floor: the stair is out
    CHECK(zoneAt(h, at(5, 5, 26), 34562, -1, 0.6f) < 0);        // the roof
    P3 g;
    CHECK(nearestAnchor(h, 1, at(25, 30, 17), g) && g.z > 15.f && g.z < 19.f);  // back to their own floor's spot
    CHECK(nearestAnchor(h, -1, at(5, 5, 17), g) && g.z > 15.f && g.z < 19.f);   // the same floor first
    // bad outlines: crossed, too small, no interior, upside-down floor range
    Region x; box(x, "x", 1, 0, 0, 10, 10, 0, 3);
    x.vx[1] = 10; x.vy[1] = 10; x.vx[2] = 10; x.vy[2] = 0; x.vx[3] = 0; x.vy[3] = 10;  // a bow tie
    CHECK(!polyOK(x));
    Region t; box(t, "t", 1, 0, 0, 0.5f, 0.5f, 0, 3); CHECK(!polyOK(t));
    Region n; box(n, "n", 0, 0, 0, 10, 10, 0, 3); CHECK(!polyOK(n));
    Region u; box(u, "u", 1, 0, 0, 10, 10, 3, 0); CHECK(!polyOK(u));
    // (2.4.6) an automatic region: within 10 m of the game's own staff spots, on their floor, in their interior
    Zone au; au.nr = 1; Region& ar = au.r[0]; std::strcpy(ar.id, "auto1"); ar.interior = 500; ar.minZ = 13.4f; ar.maxZ = 18.6f; ar.radius = 10.f;
    ar.na = 2; ar.anc[0] = at(0, 0, 14); ar.anc[1] = at(14, 0, 14);
    CHECK(polyOK(ar));
    CHECK(zoneAt(au, at(7, 0, 15), 500, -1, 0) == 0);           // between two spots
    CHECK(zoneAt(au, at(30, 0, 15), 500, -1, 0.6f) < 0);        // far from both
    CHECK(zoneAt(au, at(2, 0, 5), 500, -1, 0.6f) < 0);          // the floor below
    CHECK(zoneAt(au, at(2, 0, 15), 501, -1, 0.6f) < 0);         // another interior
    CHECK(regionDest(ar, at(2, 0, 15), 500, 0.3f) && !regionDest(ar, at(24, 0, 15), 500, 0.3f));
    Region ar2 = ar; ar2.na = 0; CHECK(!polyOK(ar2));            // no spots: refused
    printf(bad ? "workplace bounds: %d failed\n" : "ok\n", bad);
    return bad ? 1 : 0;
}
