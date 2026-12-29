package main

import (
	"strings"
	"testing"
)

// (2.4.4) a golf club bought and made a private residence: a home to everyone there and to IntelEngine's visits;
// rent from its tenants once a game day; on the portfolio
func TestPropertyDesignation244(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	updateConfig(func(c *Config) { c.WorldRegistry = true })
	paid := 0
	old := giveToPlayer
	giveToPlayer = func(a int) int { paid += a; return payDone }
	defer func() { giveToPlayer = old }()
	p, b := biz236Setup(t, "Leaf Test Golf Club", 6300, 6300)
	if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if _, err := wrSetOverride("dashboard", "property", p.ID, map[string]any{"designation": "Private Residence", "designationDescription": "The family's house now."}, 100, true); err != nil {
		t.Fatal(err)
	}
	if !placeIsResidence(p.Name) {
		t.Fatal("a residence by the registry")
	}
	if bizKindFits("opportunity", p.Name) || bizKindFits("business_visit", p.Name) || bizKindFits("customer_trouble", p.Name) {
		t.Fatal("no business visits at a home")
	}
	if !bizKindFits("police_inquiry", p.Name) || !bizKindFits("inspector", p.Name) {
		t.Fatal("the police and maintenance still come")
	}
	if info := placeInfo(p.Name); !strings.Contains(info, "private residence") || !strings.Contains(info, playerName()) || !strings.Contains(info, "family's house") {
		t.Fatalf("the visits know what it is: %q", info)
	}
	s := snap(Ped{ID: "p244visitor0000000000000000001", Human: true, HP: 200, X: p.X + 5, Y: p.Y})
	setWorld(s)
	note := strings.Join(worldPlaceNote(NPC{ID: "p244visitor0000000000000000001"}), " ")
	if !strings.Contains(note, "home") || !strings.Contains(note, "private residence") {
		t.Fatalf("the place note: %q", note)
	}
	if !strings.Contains(note, b.Name) || !strings.Contains(note, "landlord") {
		t.Fatalf("the tenant: %q", note)
	}
	// rent: once a game day, paid in
	rentDay("2027-01-01")
	rentDay("2027-01-01")
	q, _ := propertyByID(p.ID)
	per := rentPerTenant(q, tenantRef{Kind: "business"})
	if q.RentEarned != per || paid != per || q.RentPaidDay != "2027-01-01" {
		t.Fatalf("rent once: earned %d paid %d per %d day %s", q.RentEarned, paid, per, q.RentPaidDay)
	}
	rentDay("2027-01-02")
	var it *PortfolioItem
	for _, x := range portfolio() {
		if x.PropertyID == p.ID {
			x := x
			it = &x
		}
	}
	if it == nil || it.RentEarned != 2*per || it.Designation != "Private Residence" || !it.OwnsBuilding || it.Value <= 0 || len(it.Tenants) != 1 {
		t.Fatalf("portfolio: %+v", it)
	}
}
