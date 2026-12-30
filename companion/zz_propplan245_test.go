package main

import (
	"strings"
	"testing"
)

// propTestActor: a registry person for the tests.
func propTestActor(id, first, occupation string) {
	wrMu.Lock()
	wr.Actors[id] = &WRActor{ID: id, First: first, Last: "Tester", Occupation: occupation, Status: "active", Source: "test"}
	saveWorldLocked()
	wrMu.Unlock()
}

func propRaw(id string) WRProperty {
	wrMu.Lock()
	defer wrMu.Unlock()
	if p := wr.Props[id]; p != nil {
		return *p
	}
	return WRProperty{}
}

// (2.4.5) rent: from a tenant business, from people living in a residential building, none from a vacant one or
// from the player's own business, once a day (after a restart too), stopping the moment the building is sold;
// values worked out and kept; a sale of the building alone leaves the business the player's
func TestPropertyRentAndSale245(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	paid := 0
	old := giveToPlayer
	giveToPlayer = func(a int) int { paid += a; return payDone }
	defer func() { giveToPlayer = old }()
	shop, sb := biz236Setup(t, "Rent Test Plaza", 6500, 6500)
	if _, err := setBuildingOwner(shop.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	flats, _ := propertyAt(6700, 6700, "Rent Test Apartments", 40)
	if _, err := setBuildingOwner(flats.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	propTestActor("wa_renter1", "Rhea", "Nurse")
	wrMu.Lock()
	wr.Props[flats.ID].Businesses = nil
	wr.Props[flats.ID].Type = "residential"
	wr.Props[flats.ID].OccupantIDs = []string{"wa_renter1"}
	saveWorldLocked()
	wrMu.Unlock()
	empty, _ := propertyAt(6900, 6900, "Rent Test Lot", 40)
	if _, err := setBuildingOwner(empty.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	wrMu.Lock()
	wr.Props[empty.ID].Businesses = nil
	saveWorldLocked()
	wrMu.Unlock()
	rentDay("2027-02-01")
	shopRent := rentPerTenant(propRaw(shop.ID), tenantRef{Kind: "business"})
	flatRent := rentPerTenant(propRaw(flats.ID), tenantRef{Kind: "resident"})
	if propRaw(shop.ID).RentEarned != shopRent || propRaw(flats.ID).RentEarned != flatRent || propRaw(empty.ID).RentEarned != 0 {
		t.Fatalf("rent: shop %d (%d) flats %d (%d) empty %d", propRaw(shop.ID).RentEarned, shopRent, propRaw(flats.ID).RentEarned, flatRent, propRaw(empty.ID).RentEarned)
	}
	if shopRent <= flatRent {
		t.Fatalf("a shop pays more than a flat: %d vs %d", shopRent, flatRent)
	}
	if paid != shopRent+flatRent {
		t.Fatalf("one payment of it all: %d", paid)
	}
	// the same day again, and after a restart (the registry read back from disk): not paid twice
	rentDay("2027-02-01")
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld()
	rentDay("2027-02-01")
	if paid != shopRent+flatRent {
		t.Fatalf("paid twice: %d", paid)
	}
	if v := propRaw(shop.ID); v.EstValue <= 0 || v.ValuedDay != "2027-02-01" {
		t.Fatalf("value kept: %+v", v.EstValue)
	}
	// the player's own business pays no rent
	if _, _, err := setBusinessOwner(shop.ID, sb.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	before := paid
	rentDay("2027-02-02")
	if paid-before != flatRent {
		t.Fatalf("only the flat pays now: %d", paid-before)
	}
	// sold to someone else: no more rent
	propTestActor("wa_buyer1", "Bart", "Property Investor")
	if _, err := setBuildingOwner(flats.ID, "wa_buyer1", "dashboard"); err != nil {
		t.Fatal(err)
	}
	before = paid
	rentDay("2027-02-03")
	if paid != before {
		t.Fatalf("a sold building's rent stops: %d", paid-before)
	}
	// selling the building alone: the business in it stays the player's
	buyers := biz236People(t, 'r', "Rory Buyer")
	what, err := sellToNPCWhat(buyers[0], shop.Name, 500000, "building")
	if err != nil {
		t.Fatal(err)
	}
	q := propRaw(shop.ID)
	bizMine := false
	for _, b := range q.Businesses {
		bizMine = bizMine || b.OwnerID == "player"
	}
	if q.OwnerID == "player" || !bizMine || what != shop.Name {
		t.Fatalf("building only: owner %s, business mine %v (%s)", q.OwnerID, bizMine, what)
	}
	if n := len(q.Transactions); n == 0 || q.Transactions[n-1].Kind != "sold" || q.Transactions[n-1].What != "building" || q.Transactions[n-1].Price != 500000 {
		t.Fatalf("the sale is on the record: %+v", q.Transactions)
	}
}

// (2.4.5) "your office" goes to the player's office; staff at a home bring in no takings; the property manager knows
// the job and the staff know their manager; a tenant knows the player is their landlord
func TestPropertyAwareness245(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	off, _ := propertyAt(7100, 7100, "Aware Test Tower", 40)
	home, _ := propertyAt(7300, 7300, "Aware Test Villa", 40)
	for _, p := range []WRProperty{off, home} {
		if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wrSetOverride("dashboard", "property", off.ID, map[string]any{"designation": "Private Office"}, 100, true); err != nil {
		t.Fatal(err)
	}
	if _, err := wrSetOverride("dashboard", "property", home.ID, map[string]any{"designation": "Private Residence"}, 100, true); err != nil {
		t.Fatal(err)
	}
	if pl, ok := resolvePlace("your office", ""); !ok || pl.Name != off.Name {
		t.Fatalf("your office: %+v", pl)
	}
	if pl, ok := resolvePlace(strings.Fields(playerName())[0]+"'s house", ""); !ok || pl.Name != home.Name {
		t.Fatalf("Jason's house: %+v", pl)
	}
	if _, _, ok := playerPropertyPlace("my office", false); ok {
		t.Fatal("an NPC's \"my office\" is their own, not the player's")
	}
	if _, _, ok := playerPropertyPlace("my office", true); !ok {
		t.Fatal("the player's own \"my office\"")
	}
	staffMu.Lock()
	staff.Employees["aw-emp1"] = &Employee{Key: "aw-emp1", Name: "Hana Housekeeper", Role: "Housekeeper", Pay: 120, WorkName: home.Name, WorkX: home.X, WorkY: home.Y, Status: "active"}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); delete(staff.Employees, "aw-emp1"); staffMu.Unlock() })
	if !placeNoRevenue(home.Name) || placeNoRevenue("Somewhere Else") {
		t.Fatal("staff at a home bring in no takings")
	}
	// the property manager
	mgr := biz236People(t, 'm', "Mona Manager")[0]
	actor := firstNonEmpty(mgr.VNID)
	wrMu.Lock()
	wr.Props[home.ID].ManagerID = actor
	saveWorldLocked()
	wrMu.Unlock()
	note := strings.Join(propertyStaffNote(mgr), " ")
	if !strings.Contains(note, "property manager of "+home.Name) || !strings.Contains(note, "Hana Housekeeper") {
		t.Fatalf("manager note: %q", note)
	}
	if n := strings.Join(propertyStaffNote(NPC{Key: "aw-emp1", Name: "Hana Housekeeper"}), " "); !strings.Contains(n, "Mona Manager") {
		t.Fatalf("staff note: %q", n)
	}
	// a tenant living in the villa? no: it's the player's home. A tenant in the tower:
	tn := biz236People(t, 'n', "Tess Tenant")[0]
	wrMu.Lock()
	wr.Props[off.ID].OccupantIDs = []string{tn.VNID}
	saveWorldLocked()
	wrMu.Unlock()
	holdMu.Lock()
	holdCache = holdStats{}
	holdMu.Unlock()
	if n := strings.Join(holdingsNote(tn), " "); !strings.Contains(n, "landlord") || !strings.Contains(n, "2 properties") {
		t.Fatalf("tenant note: %q", n)
	}
	// IntelEngine: the tenant can get in touch about the rent; the manager can have a meeting
	e := newWevEnv(NPC{})
	ten, _ := worldEventByID("overdue_rent")
	found := false
	for _, c := range wevCandidates(ten, e) {
		found = found || sameActor(c.Actor, tn.VNID)
	}
	if !found {
		t.Fatal("the tenant is a candidate for Overdue Rent")
	}
	pm, _ := worldEventByID("property_manager_meeting")
	found = false
	for _, c := range wevCandidates(pm, e) {
		found = found || (sameActor(c.Actor, actor) && containsStr(c.Props, home.ID))
	}
	if !found {
		t.Fatal("the property manager meeting is at the managed building")
	}
	// a meeting at the player's office: the place is the office's record
	guest := biz236People(t, 'g', "Gus Guest")[0]
	if res, err := arrangeMeeting(guest, "my office", "", "the contract"); err != nil || !strings.Contains(res, off.Name) {
		t.Fatalf("ArrangeMeeting: %q %v", res, err)
	}
	if m := pendingMeeting(guest.Key); m == nil || m.Place != off.Name {
		t.Fatalf("the meeting is at the office: %+v", m)
	}
	pr, _ := worldEventByID("prospective_tenant")
	if cs := wevCandidates(pr, e); len(cs) != 0 {
		t.Fatalf("no empty building to rent out (the tower has a tenant, the villa is home): %+v", cs)
	}
}

// (2.4.5) the landlord's decision moves the tenant's relationship: kindness up, pressure down (more the second time)
func TestLandlordOutcome245(t *testing.T) {
	worldTestReset(t)
	tn := biz236People(t, 'l', "Lou Lessee")[0]
	before := getRelation(tn.Key, "player")
	q := Quest{ID: "q-landlord-1", TemplateID: "overdue_rent", GiverKey: tn.Key, GiverID: tn.VNID, WorldCtx: &QuestWorldCtx{Outcome: "completed (decided: forgive it)"}}
	landlordOutcome(q, "forgive it")
	mid := getRelation(tn.Key, "player")
	if mid.Affinity <= before.Affinity {
		t.Fatalf("forgiving: %+v -> %+v", before, mid)
	}
	q2 := Quest{ID: "q-landlord-2", TemplateID: "overdue_rent", GiverKey: tn.Key, GiverID: tn.VNID, WorldCtx: &QuestWorldCtx{Outcome: "completed (decided: demand payment)"}}
	landlordOutcome(q2, "demand payment")
	after := getRelation(tn.Key, "player")
	if after.Affinity >= mid.Affinity {
		t.Fatalf("pressing: %+v -> %+v", mid, after)
	}
}
