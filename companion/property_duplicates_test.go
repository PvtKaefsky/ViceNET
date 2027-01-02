package main

import (
	"strings"
	"testing"
)

func TestSamePlaceCommaDistrict(t *testing.T) {
	worldTestReset(t) // its places have the districts Tequesta, Peacock Bay and Little Haiti
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Test Condominiums", "Test Condominiums, Little Haiti", true},
		{"Test Condominiums, Little Haiti", "Test Condominiums", true},
		{"Test Condominiums, Little Haiti", "Test Condominiums, Tequesta", false}, // two branches
		{"Test Condominiums, Building B", "Test Condominiums", false},             // not a district
		{"Test Condominiums, Tequesta", "Other Condominiums", false},
		{"Test Condominiums - Little Haiti", "Test Condominiums", true},
		{"Test Condominiums - Express", "Test Condominiums", false},
	} {
		if got := samePlaceNames(c.a, c.b, "Little Haiti"); got != c.want {
			t.Errorf("%q / %q: %v", c.a, c.b, got)
		}
	}
}

// the place list's record, one renamed in the dashboard (which wrote a blank owner with the name) and the one the
// player added and owns: one property, still the player's
func TestDupPropsEditedNameKeepsPlayerOwner(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	addProp(&WRProperty{ID: "prop_d1", Name: "Test Condominiums, Little Haiti", X: 8000, Y: 8000, Z: 3, District: "Little Haiti", Type: "residential", OwnerID: "player", OwnerType: "player", OwnerConfirmed: true, OwnershipSource: "player_confirmed", Source: "player"})
	addProp(&WRProperty{ID: "prop_d2", Name: "the home where they work", X: 8010, Y: 8000, District: "Little Haiti", Type: "residence", OwnerID: "wa_x", OwnershipSource: "procedural"})
	if n := mergeSamePlaceProps(); n != 0 {
		t.Fatalf("different names joined: %d", n)
	}
	wrMu.Lock()
	wr.Overrides["dashboard|property|prop_d2"] = &WROverride{ID: "dashboard|property|prop_d2", ModID: "dashboard", RecordType: "property", RecordID: "prop_d2",
		Fields: map[string]any{"name": "Test Condominiums", "ownerId": "", "ownerConfirmed": true, "access": "private_residence"}, Original: map[string]any{"name": "the home where they work"}}
	wrCache = map[string]any{}
	wrMu.Unlock()
	if n := mergeSamePlaceProps(); n != 1 {
		t.Fatalf("merged %d", n)
	}
	p := effProp("prop_d2")
	if p.ID != "prop_d1" || p.OwnerID != "player" || !p.OwnerConfirmed || p.Name != "Test Condominiums, Little Haiti" || p.Access != "private_residence" {
		t.Fatalf("%+v", p)
	}
}

// an owner set in the dashboard on one record and another owner set on the other: the player decides
func TestDupPropsTwoSetOwnersAreAsked(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	addProp(&WRProperty{ID: "prop_d1", Name: "Test Condominiums, Little Haiti", X: 8000, Y: 8000, District: "Little Haiti", OwnerID: "player", OwnerConfirmed: true, OwnershipSource: "player_confirmed"})
	addProp(&WRProperty{ID: "prop_d2", Name: "Test Condominiums", X: 8010, Y: 8000, District: "Little Haiti", OwnerID: "wa_x", OwnershipSource: "procedural"})
	wrMu.Lock()
	wr.Overrides["dashboard|property|prop_d2"] = &WROverride{ID: "dashboard|property|prop_d2", ModID: "dashboard", RecordType: "property", RecordID: "prop_d2",
		Fields: map[string]any{"ownerId": "wa_y"}, Original: map[string]any{}}
	wrMu.Unlock()
	if n := mergeSamePlaceProps(); n != 0 {
		t.Fatalf("merged %d", n)
	}
	if r, _ := propertyIdentityStatus()["review"].([]map[string]any); len(r) != 1 {
		t.Fatalf("review: %+v", r)
	}
}

// an owner set only in the dashboard goes with its record to one with an invented owner
func TestDupPropsSetOwnerCarried(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	addProp(&WRProperty{ID: "prop_d1", Name: "Test Condominiums, Little Haiti", X: 8000, Y: 8000, District: "Little Haiti", OwnerID: "wa_x", OwnershipSource: "procedural",
		Businesses: []WRBusinessRef{{ID: "business:prop_d1", Name: "Test Condominiums, Little Haiti", OwnerID: "player", Operator: "player"}}})
	addProp(&WRProperty{ID: "prop_d2", Name: "Test Condominiums", X: 8010, Y: 8000, District: "Little Haiti", OwnerID: "wa_z", OwnershipSource: "procedural"})
	wrMu.Lock()
	wr.Overrides["dashboard|property|prop_d2"] = &WROverride{ID: "dashboard|property|prop_d2", ModID: "dashboard", RecordType: "property", RecordID: "prop_d2",
		Fields: map[string]any{"ownerId": "player", "ownerType": "player", "ownerConfirmed": true}, Original: map[string]any{}}
	wrMu.Unlock()
	if n := mergeSamePlaceProps(); n != 1 {
		t.Fatalf("merged %d", n)
	}
	if p := effProp("prop_d2"); p.ID != "prop_d1" || p.OwnerID != "player" {
		t.Fatalf("%+v", p)
	}
}

// a building added in the dashboard as the player's stays theirs when their business is found in it, including one
// saved before its ownership was marked as confirmed (2.2.56's automatic ones, with Place, are still put back:
// TestPlayerBusinessRented258)
func TestDashboardOwnedPropertyStaysThePlayers(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	id, err := createRecord("property", map[string]any{"name": "Test Player Depot", "ownerId": "player", "ownerType": "individual", "x": 8000.0, "y": 8000.0}, "dashboard")
	if err != nil {
		t.Fatal(err)
	}
	staffMu.Lock()
	staff.Employees["dup_e"] = &Employee{Key: "dup_e", Name: "Mara Cole", Status: "active", WorkName: "Test Player Depot", WorkX: 8000, WorkY: 8000}
	staffMu.Unlock()
	for _, src := range []string{"player_confirmed", ""} {
		wrMu.Lock()
		if src != "" && wr.Props[id].OwnershipSource != src {
			t.Errorf("ownership source %q", wr.Props[id].OwnershipSource)
		}
		wr.Props[id].OwnershipSource = src
		wrMu.Unlock()
		syncPlayerProperties()
		p, _ := propertyByID(id)
		if p.OwnerID != "player" || !p.OwnerConfirmed || p.Source != "player" || !playerRunsBusinessIn(p) {
			t.Fatalf("source %q: %+v", src, p)
		}
	}
}

func TestDashboardAddRefusesRegisteredPlace(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_d1", Name: "Test Condominiums", X: 8000, Y: 8000, District: "Little Haiti"})
	add := func(name string, x float64, mod string) error {
		_, err := createRecord("property", map[string]any{"name": name, "x": x, "y": 8000.0, "district": "Little Haiti"}, mod)
		return err
	}
	count := func() int { wrMu.Lock(); defer wrMu.Unlock(); return len(wr.Props) }
	n := count()
	if err := add("Test Condominiums, Little Haiti", 8010, "dashboard"); err == nil || !strings.Contains(err.Error(), "prop_d1") || count() != n {
		t.Fatalf("a second record: %v", err)
	}
	if err := add("Another Building", 8010, "dashboard"); err != nil { // another place next to it
		t.Fatal(err)
	}
	if err := add("Test Condominiums", 9000, "dashboard"); err != nil { // far away
		t.Fatal(err)
	}
	if err := add("Test Condominiums, Little Haiti", 8010, "HousingMod"); err != nil { // a mod's own record, as before
		t.Fatal(err)
	}
}

// the kept record's blank owner (written with a new name in the dashboard) doesn't hide the owner it takes over
func TestDupPropsBlankOwnerOnKeptRecord(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	addProp(&WRProperty{ID: "prop_d1", Name: "Test Condominiums, Little Haiti", X: 8000, Y: 8000, District: "Little Haiti", OwnerID: "player", OwnerType: "player", OwnerConfirmed: true, OwnershipSource: "player_confirmed"})
	addProp(&WRProperty{ID: "prop_d2", Name: "the home where they work", X: 8060, Y: 8000, District: "Little Haiti", OwnerID: "wa_x", OwnershipSource: "procedural"})
	wrMu.Lock()
	wr.Overrides["dashboard|property|prop_d2"] = &WROverride{ID: "dashboard|property|prop_d2", ModID: "dashboard", RecordType: "property", RecordID: "prop_d2",
		Fields: map[string]any{"name": "Test Condominiums", "ownerId": "", "ownerConfirmed": true}, Original: map[string]any{}}
	wrCache = map[string]any{}
	wrMu.Unlock()
	if n := mergeSamePlaceProps(); n != 0 { // 60 m apart: asked, not joined
		t.Fatalf("merged %d", n)
	}
	if err := resolvePropertyPair("prop_d1", "prop_d2", "same", "prop_d2"); err != nil {
		t.Fatal(err)
	}
	if p := effProp("prop_d1"); p.ID != "prop_d2" || p.OwnerID != "player" || !p.OwnerConfirmed || p.Name != "Test Condominiums" {
		t.Fatalf("%+v", p)
	}
}
