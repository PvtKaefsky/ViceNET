package main

import (
	"math"
	"testing"
	"time"
)

// (2.4.6) where the game's staff worked: kept from the asi's report (never an underground position), with heading,
// interior and height; at most native_anchor_max distinct positions, other floors kept apart; a new floor replaces
// one when full; the place goes Interior only; employees come back there (free spots first, beside one when all
// are taken, never on top of each other); clubs' staff observed without removal; kept across a restart
func nativeTestStore(t *testing.T) {
	t.Helper()
	loadStaff()
	staffMu.Lock()
	oldP, oldS, oldSet := staff.Premises, staff.Station, staff.StationSet
	staff.Premises, staff.Station, staff.StationSet = map[string]*WorkplacePremises{}, map[string]string{}, map[string]bool{}
	premisesCacheLocked()
	staffMu.Unlock()
	nanchMu.Lock()
	nativeSeen = map[string]bool{}
	nanchMu.Unlock()
	t.Cleanup(func() {
		staffMu.Lock()
		staff.Premises, staff.Station, staff.StationSet = oldP, oldS, oldSet
		premisesCacheLocked()
		staffMu.Unlock()
	})
}

func TestNativeAnchors246(t *testing.T) {
	worldTestReset(t)
	nativeTestStore(t)
	updateConfig(func(c *Config) { c.NativeAnchorMax = 10 })
	p, b := biz236Setup(t, "Native Test Espresso", 8100, 8100)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	const up = 15.0 // upstairs: the workers' positions (the floor is 1 m lower)
	probe := func(q WorkPosition) (WorkPosition, int64, bool) {
		// the game's walkable floor upstairs in interior 900 around the cafe; anything else: outside
		if q.Z > 12 && math.Hypot(q.X-8100, q.Y-8100) < 20 {
			return WorkPosition{q.X, q.Y, up - pedRootUp}, 900, true
		}
		return WorkPosition{q.X, q.Y, 4}, 0, true
	}
	premTestGame(t, 8100, 8100, up, 900, probe)
	worldEnsure()
	wrMu.Lock()
	a, ok := accessSpotAtLocked(8100, 8100, up, 900)
	wrMu.Unlock()
	if !ok || len(a.bizIDs) != 1 {
		t.Fatalf("the player's business: %+v %v", a, ok)
	}
	place := b.Name
	key := premisesKey(place)
	// from the asi: where the worker stood before they were sent home
	staffGoneAt("ped-a", a, true, 8101, 8102, up, 90, 900, 123, true, false, 0)
	staffGoneAt("ped-u", a, true, 8103, 8102, up-60, 0, 900, 123, true, false, 0)  // already underground: never
	staffGoneAt("ped-f", a, true, 8104, 8102, up, 0, 900, 123, false, true, 0)     // fleeing: never
	staffGoneAt("ped-o", a, true, 8105, 8102, 4, 0, 0, 123, true, false, 0)        // outside: never
	staffGoneAt("ped-d", a, true, 8101.4, 8102.3, up, 0, 900, 123, true, false, 0) // the same spot: once
	staffGoneAt("ped-2", a, true, 8101, 8102, up-4, 0, 900, 123, true, false, 0)   // the floor below, same x and y: kept
	raw, _ := premisesRawByKey(key)
	if len(raw.Native) != 2 {
		t.Fatalf("kept: %+v", raw.Native)
	}
	n0 := raw.Native[0]
	if n0.X != 8101 || n0.Y != 8102 || n0.Z != up || n0.Heading != 90 || n0.InteriorID != 900 || n0.StaffGroup != 123 {
		t.Fatalf("as read: %+v", n0)
	}
	if stationOf(place) != stationInterior {
		t.Fatal("Interior only once an inside is found")
	}
	// the limit: 10 by default; a new floor replaces one when full
	for i := 0; i < 12; i++ {
		staffGoneAt("ped-x", a, true, 8090+float64(i)*1.5, 8095, up, 0, 900, 123, false, false, 0)
	}
	raw, _ = premisesRawByKey(key)
	if len(raw.Native) != 10 {
		t.Fatalf("10 at most: %d", len(raw.Native))
	}
	staffGoneAt("ped-b", a, true, 8100, 8100, up+4, 0, 900, 123, true, false, 0) // the floor above: kept
	raw, _ = premisesRawByKey(key)
	floors := map[string]bool{}
	for _, x := range raw.Native {
		floors[floorKey(x.InteriorID, x.Z)] = true
	}
	if len(raw.Native) != 10 || len(floors) != 3 {
		t.Fatalf("a new floor replaces one: %d positions, %d floors", len(raw.Native), len(floors))
	}
	// checked with the game: never thrown out (a worker really stood there); where the game's safe spot is right
	// there, its floor (1 m under the worker's position); the floor below, where it snaps elsewhere and nobody else
	// stood, half a metre under the position (never under the floor) (2.4.8)
	checkNativeAnchors(key)
	raw, _ = premisesRawByKey(key)
	for _, x := range raw.Native {
		want := x.Z - pedRootUp
		if !x.Probed {
			want = x.Z - 0.5
		}
		if !x.Valid || x.Bad || math.Abs(x.FloorZ-want) > 0.01 || (x.Probed != (x.Z == up)) {
			t.Fatalf("checked: %+v", x)
		}
	}
	// the inside spot (where staff go when nothing else is known) is one of the workers' spots
	if sp, ok := innerOf(place); !ok || math.Hypot(sp.X-raw.Native[0].X, sp.Y-raw.Native[0].Y) > 30 || sp.Interior != 900 {
		t.Fatalf("inside spot: %+v", sp)
	}
	// the asi gets automatic areas (8 m around the spots, on their floor)
	eff, _ := premisesByKey(key)
	if !premisesReady(&eff) || eff.Regions[0].Radius != nativeRoamRadius {
		t.Fatalf("automatic areas: %+v", eff.Regions)
	}
	e := Employee{Key: "native-emp", Name: "Nia Native", WorkName: place}
	if _, ok := confinedPremises(e); !ok {
		t.Fatal("kept to the automatic areas")
	}
	if !premisesContains(eff, WorkPosition{8101, 8102, up}, 900, "") || premisesContains(eff, WorkPosition{8101, 8130, up}, 900, "") {
		t.Fatal("near the spots only")
	}
	// spawning: a free spot; one taken by someone standing there is skipped; all taken: beside one
	s := &Snapshot{Player: Player{ID: "player", X: 8200, Y: 8200, Z: up, Interior: 900}}
	pos, h, ok := pickNativeWorkAnchor(e, s)
	onSpot := false // (any recorded position, on its own floor: they're picked at random, the floor below too)
	for _, a := range nativeWorkAnchors(e) {
		onSpot = onSpot || (a.X == pos.X && a.Y == pos.Y && math.Abs(pos.Z-a.FloorZ) < 0.01)
	}
	if !ok || !onSpot || h < 0 {
		t.Fatalf("a spot: %+v %v", pos, ok)
	}
	releaseNativeWorkAnchor(pos)
	var everyone []Ped
	for i, x := range usableNative(raw) {
		everyone = append(everyone, Ped{ID: "occ" + string(rune('a'+i)), Human: true, X: x.X, Y: x.Y, Z: x.Z})
	}
	s.Peds = everyone
	pos, _, ok = pickNativeWorkAnchor(e, s)
	if !ok {
		t.Fatal("beside a taken spot")
	}
	for _, q := range everyone {
		if math.Hypot(q.X-pos.X, q.Y-pos.Y) < 0.9 {
			t.Fatalf("on top of someone: %+v", pos)
		}
	}
	// reserved: the same spot isn't handed out twice at once
	if reserveNativeWorkAnchor(pos) {
		t.Fatal("reserved while spawning")
	}
	releaseNativeWorkAnchor(pos)
	// kept across a restart
	staffMu.Lock()
	staffOK = false
	staffMu.Unlock()
	flushNativeAnchors(true)
	staffMu.Lock()
	staffOK = false
	staff = staffStore{}
	staffMu.Unlock()
	loadStaff()
	if raw2, _ := premisesRawByKey(key); len(raw2.Native) != 10 {
		t.Fatalf("after a restart: %d", len(raw2.Native))
	}
	// a choice the player made on the dashboard isn't changed by itself
	if err := setStation(place, stationBoth); err != nil {
		t.Fatal(err)
	}
	staffGoneAt("ped-c", a, true, 8099, 8099, up+8, 0, 900, 123, true, false, 0)
	if stationOf(place) != stationBoth {
		t.Fatal("the player's own stationing stays")
	}
	// clear: forgotten, learned again
	if _, err := nativeAction(place, "clear"); err != nil {
		t.Fatal(err)
	}
	if raw3, _ := premisesRawByKey(key); len(raw3.Native) != 0 {
		t.Fatal("cleared")
	}
	_ = time.Now()
}

// (2.4.6) the game's staff at a club stay: they're still observed (no one removed), each once
func TestNativeObserveClub246(t *testing.T) {
	worldTestReset(t)
	nativeTestStore(t)
	p, b := biz236Setup(t, "Delights Cabaret Test", 8300, 8300)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	worldEnsure()
	wrMu.Lock()
	a, ok := accessSpotAtLocked(8300, 8300, 10, 901)
	wrMu.Unlock()
	if !ok {
		t.Fatal("theirs")
	}
	in := int64(901)
	grp := int64(joaat("REL_SERVICE"))
	s := &Snapshot{Player: Player{ID: "player", X: 8300, Y: 8300, Z: 10, Interior: 901}, Peds: []Ped{
		{ID: "club-bartender", Human: true, X: 8302, Y: 8301, Z: 10, H: 45, Int: &in, Grp: grp, Mv: "still", Scen: true},
		{ID: "club-walker", Human: true, X: 8305, Y: 8301, Z: 10, Int: &in, Grp: grp, Mv: "walk"},
	}}
	if n := observeNativeStaff(s, a); n != 1 {
		t.Fatalf("the one at work: %d", n)
	}
	if n := observeNativeStaff(s, a); n != 0 {
		t.Fatalf("each once: %d", n)
	}
	raw, _ := premisesRawByKey(premisesKey(b.Name))
	if len(raw.Native) != 1 || !raw.Native[0].Scenario || raw.Native[0].Heading != 45 {
		t.Fatalf("kept: %+v", raw.Native)
	}
}
