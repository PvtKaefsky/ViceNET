package main

import (
	"strings"
	"testing"
	"time"
)

// (2.4.9) one place under the game's name and the place list's name is one property: no second one is made, two
// already there count as one (the one in use kept, the other left in the save), and different places stay apart
func TestSamePlace248(t *testing.T) {
	worldTestReset(t)
	if !samePlaceNames("Mezzasega Espresso - Tequesta", "Mezzasega Espresso", "Tequesta") ||
		samePlaceNames("Fleeca - Tequesta", "Fleeca - Downtown", "Tequesta") ||
		samePlaceNames("Fleeca", "Fleeca", "Tequesta") ||
		samePlaceNames("Pay 'n' Spray - Express", "Pay 'n' Spray", "Tequesta") {
		t.Fatal("names")
	}
	// registered under one name, looked up under the other: the same record
	a, _ := propertyAt(8000, 8000, "Test Mezzasega", 40)
	wrMu.Lock()
	wr.Props[a.ID].District = "Testdistrict"
	wrMu.Unlock()
	b, _ := propertyAt(8003, 8002, "Test Mezzasega - Testdistrict", 40)
	if a.ID != b.ID {
		t.Fatalf("a second record: %s %s", a.ID, b.ID)
	}
	// far away: another branch
	if c, _ := propertyAt(9000, 9000, "Test Mezzasega - Testdistrict", 40); c.ID == a.ID {
		t.Fatal("another branch taken for this one")
	}
	// two already registered (as before 2.4.8): the one in use is kept
	wrMu.Lock()
	used := &WRProperty{ID: "prop_t1", Name: "Test Fleeca - Testdistrict", Place: "Test Fleeca - Testdistrict", X: 8500, Y: 8500, Z: 2.7, District: "Testdistrict", OwnerType: "corporation"}
	used.Businesses = []WRBusinessRef{{ID: "business:prop_t1", Name: used.Name, OwnerID: "player"}}
	plain := &WRProperty{ID: "prop_t0", Name: "Test Fleeca", Place: "Test Fleeca", X: 8502, Y: 8517, District: "Testdistrict", OwnerType: "corporation", CatalogueID: "L1"}
	wr.Props[used.ID], wr.Props[plain.ID] = used, plain
	// and two that are both in use: left alone
	u1 := &WRProperty{ID: "prop_t2", Name: "Test Slinger", X: 8800, Y: 8800, District: "Testdistrict", OwnerID: "player"}
	u2 := &WRProperty{ID: "prop_t3", Name: "Test Slinger - Testdistrict", X: 8803, Y: 8800, District: "Testdistrict", OccupantIDs: []string{"x"}}
	wr.Props[u1.ID], wr.Props[u2.ID] = u1, u2
	wrMu.Unlock()
	// (2.5.0) both in use and agreeing: one property too (the player's kept, the tenants carried over)
	if n := mergeSamePlaceProps(); n != 2 {
		t.Fatalf("merged %d", n)
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	if plain.AliasOf != "prop_t1" || used.AliasOf != "" || used.CatalogueID != "L1" || u2.AliasOf != "prop_t2" || u1.AliasOf != "" || len(u1.OccupantIDs) != 1 {
		t.Fatalf("%+v / %+v / %q %q", plain, used, u1.AliasOf, u2.AliasOf)
	}
	if wr.Props["prop_t0"] == nil {
		t.Fatal("the other record is kept in the save")
	}
	for _, id := range wrSortedPropIDsLocked() {
		if id == "prop_t0" {
			t.Fatal("still listed")
		}
	}
	if p := matchPropertyLocked(8502, 8517, 0, "Test Fleeca", 40); p == nil || p.ID != "prop_t1" {
		t.Fatalf("looked up: %+v", p)
	}
}

// (2.4.9) when the last jobs were mostly pickups and deliveries, the next one isn't one
func TestDeliveryShare248(t *testing.T) {
	questMu.Lock()
	old := questByID
	questByID = map[string]*Quest{}
	now := time.Now()
	for i, typ := range []string{"DeliverItem", "GoToLocation", "AcquireItem", "TalkToNPC"} {
		id := string(rune('a' + i))
		questByID[id] = &Quest{ID: id, Source: "intelengine", CreatedAt: now.Add(time.Duration(i) * time.Minute), Objectives: []*QuestObjective{{Type: typ}}}
	}
	questMu.Unlock()
	t.Cleanup(func() { questMu.Lock(); questByID = old; questMu.Unlock() })
	if heavy, d, n := tooManyDeliveries(); !heavy || d != 2 || n != 4 { // 2 of 4 = 50% >= 35%
		t.Fatalf("%v %d %d", heavy, d, n)
	}
	if deliveryCheck(&Quest{Objectives: []*QuestObjective{{Type: "CollectMoney"}}}) == nil {
		t.Fatal("another delivery let through")
	}
	if deliveryCheck(&Quest{Objectives: []*QuestObjective{{Type: "TalkToNPC"}}}) != nil {
		t.Fatal("a talk refused")
	}
}

func TestPlayerStandingText248(t *testing.T) {
	s := playerStandingText(NPC{Key: "nobody-test", Name: "Test Person"})
	if !strings.Contains(s, "WHY IT'S") || !strings.Contains(s, "record with Test") {
		t.Fatal(s)
	}
}
