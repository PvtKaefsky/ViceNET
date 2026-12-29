package main

import (
	"strings"
	"testing"
)

// (2.4.0) the business's owner and manager know the building's owner personally, by full name
func TestLandlordKnown240(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Coral Test Comics", 5300, 5300)
	biz236Separate(t, b.ID)
	wrMu.Lock()
	ll := newLazyActorLocked("test-landlord-240", "Property Investor", "", "", "wealthy")
	if q := wr.Props[p.ID]; q != nil {
		q.OwnerID = ll.ID
	}
	saveWorldLocked()
	wrMu.Unlock()
	b, p, _ = businessByID(b.ID)
	ps := biz236People(t, 'L', "Wanda Worker", "Mona Manager", "Otto Owner")
	withNPC(ps[0].Key, func(n *NPC) { n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, b.Name })
	biz236Bind(t, b.ManagerID, ps[1])
	biz236Bind(t, b.OwnerID, ps[2])
	wrMu.Lock()
	full, _ := actorViewLocked(ll.ID)
	wrMu.Unlock()
	if !strings.Contains(full.Name, " ") {
		t.Fatalf("a full name: %q", full.Name)
	}
	for _, i := range []int{1, 2} {
		n := npcSnapshot(ps[i].Key)
		w, _ := npcWorkplaceOwner(n, nil)
		if !strings.Contains(w.statement, full.Name) || !strings.Contains(w.statement, "know them personally") {
			t.Fatalf("%s's prompt names the landlord they know: %s", n.Name, w.statement)
		}
		found := false
		for _, c := range bizContactsOf(n) {
			found = found || c.ActorID == ll.ID && c.Name == full.Name && c.Kind == "landlord"
		}
		if !found {
			t.Fatalf("%s has the landlord on their World list: %+v", n.Name, bizContactsOf(n))
		}
		if !onWorldList(worldListNames(n.Key, true), full.Name) {
			t.Fatalf("%s's World list names: never masked", n.Name)
		}
	}
	for _, c := range bizContactsOf(npcSnapshot(ps[0].Key)) {
		if c.ActorID == ll.ID {
			t.Fatal("a worker doesn't know the landlord personally")
		}
	}
}

// (2.4.0) in a place the player owns: the game's own staff go, everyone else stays
func TestGameStaffAt240(t *testing.T) {
	a := accessSpot{propID: "prop_t240", name: "Test Store", x: 100, y: 100, z: 1, level: "business"}
	s := &Snapshot{}
	s.Player.ID = "player-ent"
	in := int64(0)
	svc := int64(joaat("REL_SERVICE"))
	cop := int64(joaat("COP"))
	civ := int64(joaat("GEN_POP"))
	clerk := Ped{ID: "t240clerk", Human: true, X: 103, Y: 100, Z: 1, Grp: svc, Int: &in}
	if !gameStaffAt(clerk, a, s) {
		t.Fatal("the game's clerk in your store goes")
	}
	for name, p := range map[string]Ped{
		"customer":   {ID: "t240cust", Human: true, X: 103, Y: 100, Z: 1, Grp: civ, Int: &in},
		"cop":        {ID: "t240cop", Human: true, X: 103, Y: 100, Z: 1, Grp: cop, Int: &in},
		"companion":  {ID: "t240comp", Human: true, X: 103, Y: 100, Z: 1, Grp: svc, Follower: true, Int: &in},
		"story":      {ID: "t240prot", Human: true, X: 103, Y: 100, Z: 1, Grp: civ, Prot: true, Int: &in},
		"in a car":   {ID: "t240car", Human: true, X: 103, Y: 100, Z: 1, Grp: svc, Veh: true, Int: &in},
		"dead":       {ID: "t240dead", Human: true, X: 103, Y: 100, Z: 1, Grp: svc, Dead: true, Int: &in},
		"next door":  {ID: "t240far", Human: true, X: 160, Y: 100, Z: 1, Grp: svc, Int: &in},
		"upstairs":   {ID: "t240up", Human: true, X: 103, Y: 100, Z: 30, Grp: svc, Int: &in},
		"the player": {ID: "player-ent", Human: true, X: 100, Y: 100, Z: 1, Grp: svc, Int: &in},
	} {
		if gameStaffAt(p, a, s) {
			t.Fatalf("%s stays", name)
		}
	}
	// (2.4.1) the game's clerk with a named-character record (shown as protected): still the game's staff
	named := clerk
	named.ID, named.Prot = "t240named", true
	if !gameStaffAt(named, a, s) {
		t.Fatal("a named clerk of the game's goes too")
	}
	// someone ViceNet spawned (a visitor, the owner who came over) stays
	noteSpawned("t240vnbody", "vn:vn-t240", "")
	vb := clerk
	vb.ID = "t240vnbody"
	if gameStaffAt(vb, a, s) {
		t.Fatal("a body ViceNet made stays")
	}
}
