package main

import (
	"strings"
	"testing"
)

func TestOwnershipFlow241(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Coral Test Hardware", 5400, 5400)
	origOwner := b.OwnerID
	origBuilding := p.OwnerID
	ps := biz236People(t, 'O', "Bea Buyer")
	buyer := ps[0]

	// found by name, and among the nearest
	if l := ownershipSearch("coral test hard", 0, 0, 40); len(l) == 0 || l[0].PropertyID != p.ID {
		t.Fatalf("search by name: %+v", l)
	}
	if l := ownershipSearch("", 5401, 5401, 10); len(l) == 0 || l[0].PropertyID != p.ID || len(l) > 10 {
		t.Fatalf("the nearest first: %+v", l)
	}
	// the business to the player: in Enterprises
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range registeredSeverBusinesses() {
		found = found || r.name == b.Name
	}
	if !found {
		t.Fatal("a business taken on the dashboard is in Enterprises")
	}
	// the building too
	if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	q, _ := propertyByID(p.ID)
	if q.OwnerID != "player" || q.PrevOwnerID != origBuilding {
		t.Fatalf("the building is the player's, the owner before kept: %+v", q)
	}
	// give the building back
	if _, err := setBuildingOwner(p.ID, "previous", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if q, _ = propertyByID(p.ID); q.OwnerID != origBuilding {
		t.Fatalf("the building back to its owner before: %s vs %s", q.OwnerID, origBuilding)
	}
	// Delete business under Enterprises: back to its owner before, not wiped
	if _, err := closeSeverBusiness(b.Name); err != nil {
		t.Fatal(err)
	}
	b2, _, ok := businessByID(b.ID)
	if !ok || b2.OwnerID != origOwner || b2.Operator == "player" {
		t.Fatalf("deleted from Enterprises: back to %s, got %+v", origOwner, b2)
	}
	// sold in the game: the buyer owns it, the player is paid
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	paid := 0
	old := giveToPlayer
	giveToPlayer = func(a int) int { paid += a; return payDone }
	defer func() { giveToPlayer = old }()
	what, err := sellToNPC(npcSnapshot(buyer.Key), "hardware", 250000, true)
	if err != nil {
		t.Fatal(err)
	}
	b3, _, _ := businessByID(b.ID)
	q, _ = propertyByID(p.ID)
	bv := npcSnapshot(buyer.Key).VNID
	if paid != 250000 || b3.OwnerID != bv || q.OwnerID != bv || !strings.Contains(what, "building") {
		t.Fatalf("sold: paid %d, business %s, building %s (buyer %s): %s", paid, b3.OwnerID, q.OwnerID, bv, what)
	}
	for _, r := range registeredSeverBusinesses() {
		if r.name == b.Name {
			t.Fatal("a sold business leaves Enterprises")
		}
	}
	// the buyer knows they own it now
	w, ok := npcWorkplaceOwner(npcSnapshot(buyer.Key), nil)
	if !ok || w.role != "owner" {
		t.Fatalf("the buyer is its owner: %+v %v", w, ok)
	}
	// a home: no business made in it
	h, _ := propertyAt(5600, 5600, "Coral Test Apartments", 40)
	if _, _, err := setBusinessOwner(h.ID, "", "player", "dashboard"); err == nil {
		t.Fatal("a home has no business")
	}
	if _, err := setBuildingOwner(h.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
}
