package main

import "testing"

// (2.4.6) the catalogue's homes are registered once: existing records untouched, no duplicates (after a restart
// too), two houses side by side stay two, a "home" that's a warehouse left out, owners stay light records
func TestResidentialSeed246(t *testing.T) {
	worldTestReset(t)
	old := places
	t.Cleanup(func() { places = old })
	places = append(append([]Place(nil), places...),
		Place{CatalogueID: "T901", X: 9000, Y: 9000, Name: "Test Cypress Estate", Category: "Homes & Apartments", District: "Test District"},
		Place{CatalogueID: "T902", X: 9010, Y: 9000, Name: "Test Palm Cabin", Category: "Homes & Apartments", District: "Test District", Flags: "unconfirmed"},
		Place{CatalogueID: "T903", X: 9300, Y: 9300, Name: "Test Bayview Warehouse", Category: "Homes & Apartments"},
		Place{CatalogueID: "T904", X: 9500, Y: 9500, Name: "Test Existing Villa", Category: "Homes & Apartments"})
	// one is registered already, the player's, with a designation
	ex, _ := propertyAt(9500, 9500, "Test Existing Villa", 40)
	if _, err := setBuildingOwner(ex.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if _, err := wrSetOverride("dashboard", "property", ex.ID, map[string]any{"designation": "Private Residence"}, 100, true); err != nil {
		t.Fatal(err)
	}
	before := len(wr.Props)
	wrMu.Lock()
	wr.ResidentialSeeded = ""
	n := seedResidentialPropertiesLocked()
	again := seedResidentialPropertiesLocked()
	wrMu.Unlock()
	if again != 0 {
		t.Fatal("once per catalogue revision")
	}
	var estate, cabin *WRProperty
	wrMu.Lock()
	for _, p := range wr.Props {
		switch p.CatalogueID {
		case "T901":
			estate = p
		case "T902":
			cabin = p
		case "T903":
			t.Fatal("a warehouse filed under homes isn't one")
		}
	}
	after := len(wr.Props)
	wrMu.Unlock()
	if estate == nil || cabin == nil || estate.ID == cabin.ID {
		t.Fatal("two houses side by side: two records")
	}
	if estate.Type != "residence" || estate.Access != "private_residence" || cabin.CatalogueFlags != "unconfirmed" || estate.OwnerID == "" {
		t.Fatalf("a residence: %+v", estate)
	}
	if after-before != n || n < 2 {
		t.Fatalf("added %d (records %d -> %d)", n, before, after)
	}
	e, _ := propertyByID(ex.ID)
	if e.OwnerID != "player" || e.Designation != "Private Residence" {
		t.Fatalf("the one already there is untouched: %+v", e)
	}
	// the owner is a light record: no ViceNet person
	if v, ok := actorView(estate.OwnerID); ok && v.VN != "" {
		t.Fatalf("no character made for the owner: %+v", v)
	}
	// a restart (read back) and a new catalogue revision: still no duplicates
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld()
	wrMu.Lock()
	wr.ResidentialSeeded = ""
	if seedResidentialPropertiesLocked() != 0 {
		wrMu.Unlock()
		t.Fatal("no duplicates after a restart")
	}
	wrMu.Unlock()
}
