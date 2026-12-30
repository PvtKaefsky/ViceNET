package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// premTestGame: a running game with the player at (x,y,z) in interior in; the game's safe spot answers from probe.
func premTestGame(t *testing.T, x, y, z float64, in int64, probe func(WorkPosition) (WorkPosition, int64, bool)) func(x, y, z float64, in int64) {
	t.Helper()
	worldMu.Lock()
	oldW, oldC := world, connected
	world = &Snapshot{Player: Player{ID: "player", X: x, Y: y, Z: z, Interior: in}}
	connected = true
	lastSnapAt, lastGTMove = time.Now(), time.Now()
	worldMu.Unlock()
	oldP := workProbe
	workProbe = probe
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(300 * time.Millisecond):
				worldMu.Lock()
				lastSnapAt, lastGTMove = time.Now(), time.Now()
				worldMu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		workProbe = oldP
		worldMu.Lock()
		world, connected = oldW, oldC
		worldMu.Unlock()
	})
	return func(x, y, z float64, in int64) {
		worldMu.Lock()
		world = &Snapshot{Player: Player{ID: "player", X: x, Y: y, Z: z, Interior: in}}
		worldMu.Unlock()
	}
}

func sq2(x0, y0, x1, y1 float64) []WorkPoint2D {
	return []WorkPoint2D{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

func TestPremisesGeometry245(t *testing.T) {
	shop := WorkRegion{ID: "r1", InteriorID: 500, MinZ: 14, MaxZ: 17, Polygon: sq2(0, 0, 6, 5)}
	p := WorkplacePremises{Regions: []WorkRegion{shop}}
	if !premisesContains(p, WorkPosition{3, 2, 15.5}, 500, "") {
		t.Fatal("inside the upstairs shop")
	}
	if premisesContains(p, WorkPosition{3, 2, 5}, 0, "") || premisesContains(p, WorkPosition{3, 2, 5}, 500, "") {
		t.Fatal("the street below, and the same interior's ground floor, are out")
	}
	if premisesContains(p, WorkPosition{9, 2, 15.5}, 500, "") {
		t.Fatal("beyond the outline")
	}
	if premisesContains(p, WorkPosition{3, 2, 15.5}, -1, "") {
		t.Fatal("an unknown interior is never in")
	}
	if !pointInPolygon(6, 2, shop.Polygon) || regionDest(shop, WorkPosition{5.9, 2, 15.5}, 500, 0.3) {
		t.Fatal("an edge counts as in; but not as a place to send someone")
	}
	if polygonProblem([]WorkPoint2D{{0, 0}, {10, 10}, {10, 0}, {0, 10}}) == "" {
		t.Fatal("a bow tie is refused")
	}
	if polygonProblem(sq2(0, 0, 0.5, 0.5)) == "" || polygonProblem([]WorkPoint2D{{0, 0}, {1, 1}}) == "" || polygonProblem([]WorkPoint2D{{0, 0}, {math.NaN(), 1}, {3, 3}}) == "" {
		t.Fatal("too small, too few corners, not a number: refused")
	}
	// two businesses in one interior, side by side
	a := WorkplacePremises{Regions: []WorkRegion{{ID: "a", InteriorID: 900, MinZ: 0, MaxZ: 4, Polygon: sq2(0, 0, 10, 10), Anchors: []WorkPosition{{5, 5, 0}}}}}
	b := WorkplacePremises{Regions: []WorkRegion{{ID: "b", InteriorID: 900, MinZ: 0, MaxZ: 4, Polygon: sq2(10.5, 0, 20, 10), Anchors: []WorkPosition{{15, 5, 0}}}}}
	if !premisesContains(a, WorkPosition{5, 5, 1}, 900, "") || premisesContains(b, WorkPosition{5, 5, 1}, 900, "") {
		t.Fatal("each keeps its own half of the interior")
	}
	// a hotel: reception and restaurant in one interior on two floors, offices in another; a stair between the first two
	h := WorkplacePremises{Regions: []WorkRegion{
		{ID: "rec", InteriorID: 34561, MinZ: 11, MaxZ: 14.5, Polygon: sq2(0, 0, 20, 20), Anchors: []WorkPosition{{5, 5, 12}}},
		{ID: "rest", InteriorID: 34561, MinZ: 15.5, MaxZ: 18.5, Polygon: sq2(0, 0, 20, 20), Anchors: []WorkPosition{{5, 5, 16}}},
		{ID: "off", InteriorID: 34562, MinZ: 19.5, MaxZ: 22.5, Polygon: sq2(0, 0, 20, 20), Anchors: []WorkPosition{{5, 5, 20}}},
	}, Connectors: []WorkConnector{{FromRegion: "rec", ToRegion: "rest", Points: []WorkPosition{{25, 5, 13}, {25, 7, 14.8}, {25, 9, 16.5}}}}}
	if !premisesReady(&h) {
		t.Fatal("ready")
	}
	if premisesRegionAt(h, WorkPosition{5, 5, 17}, 34561, "rec", 0) != "" || premisesRegionAt(h, WorkPosition{5, 5, 17}, 34561, "rest", 0) != "rest" {
		t.Fatal("kept to a floor")
	}
	if premisesRegionAt(h, WorkPosition{5, 5, 21}, 34562, "", 0) != "off" {
		t.Fatal("another interior of the same business")
	}
	if premisesRegionAt(h, WorkPosition{25, 7, 14.8}, 34561, "", 0) != "stairs" || premisesRegionAt(h, WorkPosition{25, 7, 14.8}, 34561, "rec", 0) != "" {
		t.Fatal("the stair: for every-floor staff only")
	}
	if premisesRegionAt(h, WorkPosition{5, 5, 26}, 34562, "", 0.6) != "" {
		t.Fatal("the roof is out")
	}
}

// (2.4.5) recording: Use current interior upstairs, four corners, complete; a safe spot on the floor below is refused;
// the asi gets the premises once and the worker's assignment; adjacent business access isn't granted by interior alone
func TestPremisesRecording245(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	updateConfig(func(c *Config) { c.WorldRegistry = true })
	p, b := biz236Setup(t, "Premises Test Cafe", 6400, 6400)
	const floorZ = 15.0 // the player's position upstairs (the floor itself is 1 m lower)
	probe := func(q WorkPosition) (WorkPosition, int64, bool) {
		// the game's safe spot: upstairs inside the cafe's room (6400..6406, 6400..6405); a point near x 6401
		// snaps to the walkway downstairs (the trap the strict check must refuse)
		if q.X < 6401.2 {
			return WorkPosition{q.X, q.Y, 4}, 0, true
		}
		return WorkPosition{q.X, q.Y, floorZ - pedRootUp}, 777, true
	}
	move := premTestGame(t, 6403, 6402, floorZ, 777, probe)
	place := b.Name
	key := premisesKey(place)
	if key != b.ID {
		t.Fatalf("keyed by the business ID: %s vs %s", key, b.ID)
	}
	if _, _, err := premisesCapture(place, "boundary_point", ""); err == nil {
		t.Fatal("no floor started yet")
	}
	if _, _, err := premisesCapture(place, "use_current_interior", "Upstairs"); err != nil {
		t.Fatal(err)
	}
	if sp, ok := innerOf(place); !ok || math.Abs(sp.Z-(floorZ-pedRootUp)) > 0.01 || sp.Interior != 777 {
		t.Fatalf("the inside spot is where the player stands, upstairs: %+v", sp)
	}
	for _, c := range [][2]float64{{6400, 6400}, {6406, 6400}, {6406, 6405}, {6400, 6405}} {
		move(c[0], c[1], floorZ, 777)
		if _, _, err := premisesCapture(place, "boundary_point", ""); err != nil {
			t.Fatal(err)
		}
	}
	move(6403, 6402, 5, 0) // downstairs, outside
	if _, _, err := premisesCapture(place, "boundary_point", ""); err == nil {
		t.Fatal("a corner from another floor is refused")
	}
	move(6403, 6402, floorZ, 777)
	if _, _, err := premisesCapture(place, "complete_boundary", ""); err != nil {
		t.Fatal(err)
	}
	learnRegion(key, "r1")
	pr, _ := premisesByKey(key)
	if !premisesReady(&pr) {
		t.Fatalf("ready after checking spots: %+v", pr.Regions)
	}
	for _, a := range pr.Regions[0].Anchors {
		if a.X < 6401.2 || math.Abs(a.Z-(floorZ-pedRootUp)) > 0.01 {
			t.Fatalf("a spot that snapped downstairs was kept: %+v", a)
		}
	}
	// adjacent business in the same interior: no access from the interior ID alone
	if err := setStation(place, stationInterior); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = setStation(place, stationBoth) })
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if lvl, _, _ := resolvePropertyAuthorization(6403, 6402, floorZ, 777); lvl == "" {
		t.Fatal("inside the premises: theirs")
	}
	if lvl, _, _ := resolvePropertyAuthorization(6412, 6402, floorZ, 777); lvl == "business" {
		t.Fatal("the shop next door in the same interior isn't theirs")
	}
	// the asi: the premises once (until it answers), then the assignment
	drain := func() []string {
		var out []string
		for len(cmdCh) > 0 {
			out = append(out, strings.ReplaceAll(<-cmdCh, "\t", " "))
		}
		return out
	}
	drain()
	resetWorkZones()
	e := Employee{Key: "premtest-emp", Name: "Test Worker", WorkName: place}
	zoneStaff(e, "ped1", true)
	zoneStaff(e, "ped1", true)
	sent := drain()
	begins, assigns := 0, 0
	for _, l := range sent {
		if strings.HasPrefix(l, "WORKZONE_BEGIN") {
			begins++
		}
		if strings.HasPrefix(l, "WORKZONE_ASSIGN") {
			assigns++
		}
	}
	if begins != 1 || assigns != 0 {
		t.Fatalf("sent once, no assignment before the asi has it: %v", sent)
	}
	z := zoneID(key)
	onWorkZoneAck([]byte(`{"t":"workzone","biz":"` + z + `","rev":` + itoa(int(pr.Revision&0xffffffff)) + `,"ok":true}`))
	drain()
	zoneStaff(e, "ped1", true)
	zoneStaff(e, "ped1", true)
	sent = drain()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "WORKZONE_ASSIGN ped1 "+z+" all") {
		t.Fatalf("one assignment: %v", sent)
	}
	zoneStaff(e, "ped1", false)
	sent = drain()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "WORKZONE_REMOVE ped1") {
		t.Fatalf("released off duty: %v", sent)
	}
	// a respawn comes back on a checked spot upstairs, never the street
	if a, ok := pickWorkSpawnAnchor(pr, e, currentWorld()); !ok || a.X < 6401.2 || math.Abs(a.Z-(floorZ-pedRootUp)) > 0.01 {
		t.Fatalf("respawn spot: %+v %v", a, ok)
	}
	// reset
	if _, _, err := premisesCapture(place, "reset", ""); err != nil {
		t.Fatal(err)
	}
	if pr, _ := premisesByKey(key); len(pr.Regions) != 0 {
		t.Fatal("cleared")
	}
}
