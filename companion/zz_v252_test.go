package main

import (
	"strings"
	"testing"
)

// (2.5.2) the recorded positions nearest the door are handed out first
func TestNativeAnchorsDoorFirst252(t *testing.T) {
	nativeTestStore(t)
	place := "Test Door Bank"
	key := premisesKey(place)
	staffMu.Lock()
	staff.Premises[key] = &WorkplacePremises{Place: place, Entrance: &WorkPosition{X: 100, Y: 100, Z: 2},
		Native: []NativeWorkAnchor{
			{ID: "back1", X: 100, Y: 125, Z: 3, InteriorID: 5, Valid: true},
			{ID: "back2", X: 104, Y: 130, Z: 3, InteriorID: 5, Valid: true},
			{ID: "front", X: 101, Y: 104, Z: 3, InteriorID: 5, Valid: true},
		}}
	premisesCacheLocked()
	staffMu.Unlock()
	e := Employee{Key: "door-emp", Name: "D", WorkName: place}
	for i := 0; i < 5; i++ {
		pos, _, ok := pickNativeWorkAnchor(e, nil)
		if !ok || pos.X != 101 || pos.Y != 104 {
			t.Fatalf("not the spot by the door: %+v", pos)
		}
		releaseNativeWorkAnchor(pos)
	}
	// taken: the next nearest
	pos, _, _ := pickNativeWorkAnchor(e, nil)
	pos2, _, _ := pickNativeWorkAnchor(e, nil)
	if pos2.Y != 125 {
		t.Fatalf("then the next nearest: %+v (after %+v)", pos2, pos)
	}
	releaseNativeWorkAnchor(pos)
	releaseNativeWorkAnchor(pos2)
}

// (2.5.2) someone at work names their business exactly as it's on record
func TestWhereYouWork252(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Test Sumerian Lobby", 5600, 5600)
	ps := biz236People(t, '7', "Rita Reception")
	withNPC(ps[0].Key, func(n *NPC) {
		n.ObservedWorkProperty, n.ObservedWorkSite, n.ObservedWorkBusinessID = p.ID, b.Name, b.ID
	})
	n := npcSnapshot(ps[0].Key)
	w, ok := npcWorkplaceOwner(n, nil)
	if !ok || w.business.Name != b.Name {
		t.Fatalf("%+v %v", w.business, ok)
	}
	found := false
	for _, l := range worldNotes(n, "player") {
		if strings.Contains(l, "[WHERE YOU WORK]") && strings.Contains(l, `"`+b.Name+`"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("the business by its registered name")
	}
}
