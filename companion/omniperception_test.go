package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// a camera at the origin looking north (+y), level
func testCapture(peds ...Ped) omniCapture {
	var c omniCapture
	c.HasCam, c.W, c.H = true, 1600, 900
	c.Cam.Z = 1.6
	c.Peds = peds
	return c
}

// where a ped at (x,y) shows up for testCapture, as a box
func boxFor(c omniCapture, x, y float64) [4]float64 {
	fx, fy, _, _ := c.project(x, y, -0.9+1.0)
	hx, hy, _, _ := c.project(x, y, 0.8+1.0)
	cx := (fx + hx) / 2
	h := math.Abs(fy - hy)
	return [4]float64{cx - h/6, hy, cx + h/6, fy}
}

// §28 5-7: identity only from the game (projection + a fitting size); two that fit stay unbound
func TestVisionBinding261(t *testing.T) {
	a := Ped{ID: pid('A'), Human: true, HP: 200, X: 0, Y: 10, Z: 1}
	b := Ped{ID: pid('B'), Human: true, HP: 200, X: 4, Y: 10, Z: 1}
	c := testCapture(a, b)
	f := OmniFrame{cap: c, People: []OFPerson{{Box: boxFor(c, 0, 10), Clothing: []string{"red dress"}}, {Box: boxFor(c, 4, 10), Clothing: []string{"red dress"}}}}
	bindPeople(&f)
	if f.People[0].Entity != a.ID || f.People[1].Entity != b.ID {
		t.Fatalf("each to their own ped by position, never by look: %+v", f.People)
	}
	// a box nobody's projection fits: unbound
	f2 := OmniFrame{cap: c, People: []OFPerson{{Box: [4]float64{0.9, 0.1, 0.99, 0.3}}}}
	bindPeople(&f2)
	if f2.People[0].Entity != "" {
		t.Fatal("no fit: unbound")
	}
	// two peds right behind each other in one box: ambiguous, unbound
	c3 := testCapture(a, Ped{ID: pid('C'), Human: true, HP: 200, X: 0, Y: 10.5, Z: 1})
	f3 := OmniFrame{cap: c3, People: []OFPerson{{Box: boxFor(c3, 0, 10)}}}
	bindPeople(&f3)
	if f3.People[0].Entity != "" || f3.People[0].Bind != "ambiguous" {
		t.Fatalf("two fit: unbound, %+v", f3.People[0])
	}
	// no camera: never forced
	f4 := OmniFrame{cap: omniCapture{Peds: []Ped{a}}, People: []OFPerson{{Box: [4]float64{0.4, 0.2, 0.6, 0.9}}}}
	bindPeople(&f4)
	if f4.People[0].Entity != "" {
		t.Fatal("no camera: unbound")
	}
}

// §28 8-9: someone in another building or far off doesn't get what the camera saw
func TestVisionScope261(t *testing.T) {
	in5 := int64(5)
	near := Ped{ID: pid('N'), Human: true, HP: 200, X: 3, Y: 3}
	inside := Ped{ID: pid('I'), Human: true, HP: 200, X: 4, Y: 4, Int: &in5}
	far := Ped{ID: pid('F'), Human: true, HP: 200, X: 300, Y: 0}
	s := snap(near, inside, far)
	setWorld(s)
	observeNPCs(s)
	f := OmniFrame{cap: omniCapture{Peds: s.Peds}, Interior: 0}
	sc := visScope(f, 0, 0, 0)
	if !containsStr(sc, memKey(near.ID)) || containsStr(sc, memKey(inside.ID)) || containsStr(sc, memKey(far.ID)) {
		t.Fatalf("only who could see it: %v", sc)
	}
	// moving to another interior: the frame isn't about here any more
	visReset()
	visMu.Lock()
	visFrames = append(visFrames, OmniFrame{ID: 1, Interior: 0, CapturedAt: time.Now()})
	visMu.Unlock()
	s2 := snap(near)
	s2.Player.Interior = 9
	setWorld(s2)
	if _, ok := latestFrame(); ok {
		t.Fatal("another interior: stale")
	}
	setWorld(s)
}

// §28 10, 13, 14: a gun in a picture isn't hostility; a chair seen isn't a seat to sit on; money seen isn't paid
func TestVisionNotAuthority261(t *testing.T) {
	sitReset()
	g := Ped{ID: pid('G'), Human: true, HP: 200, X: 0, Y: 10, Z: 1}
	s := snap(g)
	setWorld(s)
	observeNPCs(s)
	c := testCapture(g)
	f := OmniFrame{ID: 7, cap: c, CapturedAt: time.Now(), People: []OFPerson{{Box: boxFor(c, 0, 10), Holding: []string{"pistol"}, Activity: "holding a gun"}},
		Objects: []OFObject{{Name: "chair", Use: "sit"}, {Name: "stack of cash"}}}
	bindPeople(&f)
	absorbFrame(f)
	if len(playerAttackers(s)) != 0 || sitInDanger(memKey(g.ID)) {
		t.Fatal("a visible gun establishes no hostility or danger")
	}
	sitMu.Lock()
	n := len(sits)
	sitMu.Unlock()
	if n != 0 {
		t.Fatal("no situation from a picture alone")
	}
	for _, o := range visKnownTo("", "facility") {
		if strings.Contains(o.Text, "chair") && o.Entity != "" {
			t.Fatal("a seen chair is not an entity target")
		}
	}
}

// §28 11: a dangerous situation gets visual evidence, its sides untouched; only who could see it knows it
func TestVisionSituation261(t *testing.T) {
	s, br, g1, _, _ := sitWorld(t)
	sitReset()
	sitTick(s)
	sitMu.Lock()
	d := activeDangerLocked()
	if d == nil {
		sitMu.Unlock()
		t.Fatal("the attack")
	}
	sideBefore := d.Parts[g1.ID].Side
	sitMu.Unlock()
	f := OmniFrame{ID: 9, CapturedAt: time.Now(), cap: omniCapture{Peds: s.Peds}, Player: [3]float64{s.Player.X, s.Player.Y, 0},
		Vehicles: []OFVehicle{{Type: "SUV", Color: "black", Cond: "broken windows, bullet holes"}}}
	visSituationEvidence(f)
	sitMu.Lock()
	d = activeDangerLocked()
	found := false
	for _, x := range d.Facts {
		if x.Source == "vision" && strings.Contains(x.Text, "SUV") {
			found = true
		}
	}
	side := d.Parts[g1.ID].Side
	sitMu.Unlock()
	if !found || side != sideBefore {
		t.Fatalf("evidence added (%v), sides unchanged (%s -> %s)", found, sideBefore, side)
	}
	bn := npcSnapshot(br.ID)
	if note := strings.Join(sitNote(bn), " "); !strings.Contains(note, "SUV") {
		t.Fatalf("Brittany was there: she knows it: %s", note)
	}
}

// §28 12: an outfit that doesn't show is noted, the saved outfit untouched
func TestVisionOutfit261(t *testing.T) {
	if st, _ := outfitVisualState("black mini skirt, white top", []string{"blue jeans", "white top"}); st != "visually_inconsistent" {
		t.Fatalf("skirt asked, jeans seen: %s", st)
	}
	if st, _ := outfitVisualState("black mini skirt", []string{"black skirt"}); st != "visually_consistent" {
		t.Fatal("consistent")
	}
	if st, _ := outfitVisualState("black mini skirt", []string{"red cap"}); st != "partially_visible" {
		t.Fatal("not visible")
	}
	if st, _ := outfitVisualState("", []string{"jeans"}); st != "unverified" {
		t.Fatal("nothing asked")
	}
}

// §28 16, 18, 20: the API and the notes never take a picture or call the model; "hello" gets nothing; off: nothing
func TestVisionNoRequests261(t *testing.T) {
	before := callCount()
	_ = visUsage()
	_, _ = latestFrame()
	_ = visKnownTo("x")
	_ = visCategoriesLine()
	n := NPC{Key: "k1", ID: pid('Z')}
	if l := visualNote(n, "hello"); len(l) != 0 {
		t.Fatal("hello: no visual facts")
	}
	_ = visualNote(n, "what are you wearing? is that a nice car?")
	if callCount() != before {
		t.Fatal("no requests")
	}
	cfgMu.Lock()
	old := cfg
	cc := *cfg
	cc.VisionFacts = false
	cfg = &cc
	cfgMu.Unlock()
	if l := visualNote(n, "what are you wearing"); len(l) != 0 {
		t.Fatal("off: nothing")
	}
	cfgMu.Lock()
	cfg = old
	cfgMu.Unlock()
}

// §28 17: the same frame twice: one event, not two
func TestVisionDedup261(t *testing.T) {
	visReset()
	f := OmniFrame{ID: 1, CapturedAt: time.Now(), Vehicles: []OFVehicle{{Type: "sedan", Color: "red", Cond: "smashed front"}}}
	visMu.Lock()
	e0 := visStats["events"]
	visMu.Unlock()
	absorbFrame(f)
	f.ID = 2
	absorbFrame(f)
	time.Sleep(50 * time.Millisecond)
	visMu.Lock()
	e1 := visStats["events"]
	visMu.Unlock()
	if e1-e0 != 1 {
		t.Fatalf("one event for the same damage: %d", e1-e0)
	}
}
