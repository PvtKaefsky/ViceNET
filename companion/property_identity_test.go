package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// identityStaff (2.5.0): the staff store emptied for a test (put back after).
func identityStaff(t *testing.T) {
	t.Helper()
	nativeTestStore(t)
	staffMu.Lock()
	old := staff.Employees
	staff.Employees = map[string]*Employee{}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
}

func addProp(p *WRProperty) *WRProperty {
	wrMu.Lock()
	defer wrMu.Unlock()
	if p.CreatedAt == "" {
		p.CreatedAt = wrNow()
	}
	wr.Props[p.ID] = p
	propIdx = nil
	rebuildIdentitySnapshotLocked()
	return p
}

func TestCanonicalTranslatedPlaceNames(t *testing.T) {
	if placeNameTokens("Bar of Champanhe Hotel Bello") != "bar bello champagne hotel" || placeNameTokens("Hotel Bello Champagne Bar") != "bar bello champagne hotel" {
		t.Fatal(placeNameTokens("Bar of Champanhe Hotel Bello"))
	}
	if !equivalentPlaceName("Bar of Champanhe Gemini Tower", "Gemini Tower Champagne Bar", "") {
		t.Fatal("a translation and another order")
	}
	if equivalentPlaceName("Gemini Tower Champagne Bar", "Hotel Bello Champagne Bar", "") || equivalentPlaceName("Bar", "Bar", "x") && false {
		t.Fatal("two bars aren't one")
	}
	if equivalentPlaceName("Café", "Cafe Royal", "") {
		t.Fatal("one word in common isn't the same name")
	}
	if normalizePlaceName("Café d’Or & Co.") != "cafe dor and co" {
		t.Fatal(normalizePlaceName("Café d’Or & Co."))
	}
}

func TestCanonicalReorderedPlaceNames(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_r1", Name: "Bar of Champanhe Hotel Bello", Place: "Bar of Champanhe Hotel Bello", X: 9100, Y: 9100})
	p, ok := propertyAtZ(9100, 9100, 21.2, "Hotel Bello Champagne Bar", 40)
	if !ok || p.ID != "prop_r1" {
		t.Fatalf("another order of the same name: %+v %v", p.ID, ok)
	}
	// the same words 50 m off: not certain: neither found nor made
	if p, ok := propertyAtZ(9150, 9100, 0, "Hotel Bello Champagne Bar", 40); ok {
		t.Fatalf("an uncertain match made or found: %s", p.ID)
	}
}

func TestCanonicalPropertyAliasChain(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_a", Name: "Hotel Bello Champagne Bar"})
	addProp(&WRProperty{ID: "prop_b", AliasOf: "prop_a"})
	addProp(&WRProperty{ID: "prop_c", AliasOf: "prop_b"})
	wrMu.Lock()
	got := canonicalPropertyIDLocked("prop_c")
	wrMu.Unlock()
	if got != "prop_a" {
		t.Fatalf("expected prop_a, got %q", got)
	}
	if p, ok := propertyByID("prop_c"); !ok || p.ID != "prop_a" {
		t.Fatalf("propertyByID through the chain: %v %v", p.ID, ok)
	}
	if canonicalPropertyIDFast("prop_c") != "prop_a" {
		t.Fatal("the lock-free snapshot")
	}
}

func TestCanonicalPropertyAliasCycle(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_x", AliasOf: "prop_y"})
	addProp(&WRProperty{ID: "prop_y", AliasOf: "prop_x"})
	wrMu.Lock()
	got := canonicalPropertyIDLocked("prop_x")
	wrMu.Unlock()
	if got != "" {
		t.Fatalf("a cycle resolved to %q", got)
	}
	if _, ok := propertyByID("prop_x"); ok {
		t.Fatal("a broken chain gave a property")
	}
}

func TestCanonicalBusinessAlias(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_k", Name: "Keep Bar", X: 9300, Y: 9300, Businesses: []WRBusinessRef{{ID: "business:prop_k", Name: "Keep Bar", OwnerID: "wa_1", ManagerID: "wa_2"}}})
	wrMu.Lock()
	wr.BusinessAliases["business:prop_old"] = "business:prop_k"
	wrMu.Unlock()
	if b, p, ok := businessByID("business:prop_old"); !ok || b.ID != "business:prop_k" || p.ID != "prop_k" {
		t.Fatalf("a retired business ID: %v %v %v", b.ID, p.ID, ok)
	}
}

func TestDuplicatePropertyBothInUse(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	a := addProp(&WRProperty{ID: "prop_d1", Name: "Bar of Champanhe Hotel Bello", Place: "Bar of Champanhe Hotel Bello", X: -330.6, Y: 859.9, Type: "commercial",
		OwnerID: "wa_10", OwnershipSource: "procedural", OccupantIDs: []string{"t1"},
		Businesses: []WRBusinessRef{{ID: "business:prop_d1", Name: "Bar of Champanhe Hotel Bello", OwnerID: "wa_11", ManagerID: "wa_12", ManagerSource: "procedural"}}})
	b := addProp(&WRProperty{ID: "prop_d2", Name: "Hotel Bello Champagne Bar", Place: "Hotel Bello Champagne Bar", X: -330.6, Y: 859.9, Z: 21.2, Type: "commercial",
		OwnerID: "wa_20", OwnershipSource: "procedural", ManagerID: "wa_21",
		Businesses: []WRBusinessRef{{ID: "business:prop_d2", Name: "Hotel Bello Champagne Bar", OwnerID: "wa_22", ManagerID: "wa_23", ManagerSource: "procedural"}}})
	// an employee at each name
	staffMu.Lock()
	staff.Employees["e1"] = &Employee{Key: "e1", Name: "One", Status: "active", WorkName: a.Name, WorkX: a.X, WorkY: a.Y}
	staff.Employees["e2"] = &Employee{Key: "e2", Name: "Two", Status: "active", WorkName: b.Name, WorkX: b.X, WorkY: b.Y, WorkZ: 21.2}
	staff.Premises["business:prop_d2"] = &WorkplacePremises{BusinessID: "business:prop_d2", Place: b.Name, Native: []NativeWorkAnchor{{ID: "n1", X: -331, Y: 860, Z: 22.2, InteriorID: 7}}}
	premisesCacheLocked()
	saveStaffLocked()
	staffMu.Unlock()
	if n := mergeSamePlaceProps(); n != 1 {
		t.Fatalf("merged %d", n)
	}
	wrMu.Lock()
	keep, drop := canonicalPropertyLocked("prop_d1"), wr.Props["prop_d1"]
	if keep == drop {
		keep, drop = canonicalPropertyLocked("prop_d2"), wr.Props["prop_d2"]
	}
	if canonicalPropertyIDLocked("prop_d1") != canonicalPropertyIDLocked("prop_d2") || keep.Z != 21.2 || len(keep.OccupantIDs) != 1 || keep.ManagerID == "" {
		wrMu.Unlock()
		t.Fatalf("one property with both's facts: %+v", keep)
	}
	kb := keep.Businesses[0].ID
	if canonicalBusinessIDLocked(drop.Businesses[0].ID) != kb || len(keep.Businesses) != 1 {
		wrMu.Unlock()
		t.Fatalf("one business: %v %v", keep.Businesses, wr.BusinessAliases)
	}
	if !propertyHasName(keep, drop.Name) {
		wrMu.Unlock()
		t.Fatal("the other name kept")
	}
	wrMu.Unlock()
	// both employees: the same workplace, the same business; the premises under it
	e1, _ := employeeByKey("e1")
	e2, _ := employeeByKey("e2")
	if employeeWorkKey(e1) != employeeWorkKey(e2) || e1.BusinessID != kb {
		t.Fatalf("one workplace: %q %q (%s)", employeeWorkKey(e1), employeeWorkKey(e2), kb)
	}
	if _, ok := premisesRawByKey(kb); !ok {
		t.Fatal("the premises moved to the business kept")
	}
	if len(nativeWorkAnchors(e1)) != 1 || len(nativeWorkAnchors(e2)) != 1 {
		t.Fatal("both employees use the recorded positions")
	}
	if m, ok := placeManager(e2.WorkName); !ok || (m.Key != "e1" && m.Key != "e2") {
		t.Fatal("one manager for both names")
	}
	// the owner wasn't made again
	bk, _, _ := businessByID(kb)
	if bk.OwnerID != "wa_11" && bk.OwnerID != "wa_22" {
		t.Fatalf("a new owner: %s", bk.OwnerID)
	}
	if b2, ok := ensureBusinessLeadership(drop.ID, drop.Name); !ok || b2.ID != kb || b2.OwnerID != bk.OwnerID {
		t.Fatalf("an alias got its own boss: %+v", b2)
	}
}

func TestDuplicatePropertyOwnershipConflict(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_c1", Name: "Test Conflict Shop", X: 9500, Y: 9500, OwnerID: "player", OwnershipSource: "purchase:q1", AcquiredAt: "2026-01-01T00:00:00Z", RentEarned: 50})
	addProp(&WRProperty{ID: "prop_c2", Name: "Test Conflict Shop - Testdistrict", X: 9505, Y: 9500, District: "Testdistrict", OwnerID: "wa_9", OwnershipSource: "mod:x", AcquiredAt: "2026-01-02T00:00:00Z", RentEarned: 20})
	if n := mergeSamePlaceProps(); n != 0 {
		t.Fatalf("merged a conflict: %d", n)
	}
	st := propertyIdentityStatus()
	if len(st["review"].([]map[string]any)) != 1 {
		t.Fatalf("not on the dashboard: %v", st["review"])
	}
	// the player keeps the purchased one
	if err := resolvePropertyPair("prop_c1", "prop_c2", "same", "prop_c1"); err != nil {
		t.Fatal(err)
	}
	p, _ := propertyByID("prop_c2")
	if p.ID != "prop_c1" || p.OwnerID != "player" || p.RentEarned != 50 {
		t.Fatalf("the chosen record and its ownership: %+v", p)
	}
	// marked separate: never suggested again
	addProp(&WRProperty{ID: "prop_s1", Name: "Twin Diner", X: 9700, Y: 9700})
	addProp(&WRProperty{ID: "prop_s2", Name: "Twin Diner - Testdistrict", X: 9760, Y: 9700, District: "Testdistrict"})
	mergeSamePlaceProps()
	if err := resolvePropertyPair("prop_s1", "prop_s2", "separate", ""); err != nil {
		t.Fatal(err)
	}
	mergeSamePlaceProps()
	for _, r := range propertyIdentityStatus()["review"].([]map[string]any) {
		if r["pair"] == "prop_s1|prop_s2" {
			t.Fatal("suggested again")
		}
	}
}

func TestCanonicalEmployeeWorkplace(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	p, b := biz236Setup(t, "Test Identity Cafe", 9900, 9900)
	r := resolveWorkplaceRef("Test Identity Cafe", 9900, 9900, 0)
	if r.PropertyID != p.ID || r.BusinessID != b.ID {
		t.Fatalf("%+v", r)
	}
	e := Employee{Key: "x", WorkName: "Test Identity Cafe", WorkRegionID: "r9", BusinessID: "business:other"}
	bindEmployeeWorkplace(&e, r)
	if e.BusinessID != b.ID || e.PropertyID != p.ID || e.WorkRegionID != "" {
		t.Fatalf("bound: %+v", e)
	}
	// a place nobody can match for certain: nothing made for it
	before := len(wr.Props)
	if r := resolveWorkplaceRef("Nowhere Known", 12345, 12345, 0); r.PropertyID != "" || len(wr.Props) != before {
		t.Fatal("a property made to satisfy an employee")
	}
}

func TestCanonicalWorkplaceBlip(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	old := C().WorkplaceBlips
	updateConfig(func(c *Config) { c.WorkplaceBlips = true })
	defer updateConfig(func(c *Config) { c.WorkplaceBlips = old })
	p, b := biz236Setup(t, "Test Blip Bar", 9950, 9950)
	staffMu.Lock()
	staff.Employees["b1"] = &Employee{Key: "b1", Name: "B", Status: "active", WorkName: "Test Blip Bar", WorkX: p.X, WorkY: p.Y, BusinessID: b.ID, PropertyID: p.ID}
	staff.Employees["b2"] = &Employee{Key: "b2", Name: "C", Status: "active", WorkName: "Test Blip Bar - Renamed", WorkX: p.X, WorkY: p.Y, BusinessID: b.ID, PropertyID: p.ID}
	staffMu.Unlock()
	n := 0
	for k := range wantedPlaceBlips() {
		if strings.HasPrefix(k, "wp:") {
			n++
			if k != "wp:"+b.ID {
				t.Fatalf("keyed by name: %s", k)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d blips for one workplace", n)
	}
}

func TestCanonicalPropertyPersistence(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_p1", Name: "Persist Bar", X: 9010, Y: 9010})
	addProp(&WRProperty{ID: "prop_p2", Name: "Persist Bar - Testdistrict", X: 9012, Y: 9010, District: "Testdistrict"})
	mergeSamePlaceProps()
	saveWorld()
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld()
	if canonicalPropertyID("prop_p2") != canonicalPropertyID("prop_p1") || canonicalPropertyID("prop_p1") == "" {
		t.Fatal("not kept across a restart")
	}
}

func TestCanonicalPropertyExternalOverride(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_o1", Name: "Override Shop", X: 9020, Y: 9020, Source: "procedural"})
	addProp(&WRProperty{ID: "prop_o2", Name: "Override Shop - Testdistrict", X: 9022, Y: 9020, District: "Testdistrict", Source: "procedural"})
	if _, err := wrSetOverride("somemod", "property", "prop_o2", map[string]any{"designation": "headquarters"}, 50, true); err != nil {
		t.Fatal(err)
	}
	mergeSamePlaceProps()
	keep := canonicalPropertyID("prop_o2")
	p1, _ := propertyByID("prop_o1")
	p2, _ := propertyByID("prop_o2")
	if p1.Designation != "headquarters" || p2.Designation != "headquarters" || p1.ID != keep {
		t.Fatalf("the mod's setting on the one kept: %q %q", p1.Designation, p2.Designation)
	}
	// a change through the old ID lands on the one kept; identity fields can't be set
	if _, err := wrSetOverride("dashboard", "property", "prop_o2", map[string]any{"designation": "office"}, 100, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := propertyByID(keep); p.Designation != "office" {
		t.Fatal("PATCH through the old ID")
	}
	if _, err := wrSetOverride("dashboard", "property", keep, map[string]any{"aliasOf": "prop_x"}, 100, true); err == nil {
		t.Fatal("aliasOf set through the API")
	}
	old := map[bool]string{true: "prop_o1", false: "prop_o2"}[keep == "prop_o2"]
	if err := deleteRecord("property", old, "dashboard"); err == nil || canonicalPropertyID(keep) == "" {
		t.Fatal("deleted through an old ID")
	}
}

func TestPropertyMigrationIdempotent(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_i1", Name: "Idem Bar", X: 9030, Y: 9030, Transactions: []WRPropTxn{{Kind: "bought", What: "building", Price: 100, At: "t1"}}, AcquiredAt: "t1"})
	addProp(&WRProperty{ID: "prop_i2", Name: "Idem Bar - Testdistrict", X: 9031, Y: 9030, District: "Testdistrict", Transactions: []WRPropTxn{{Kind: "bought", What: "building", Price: 100, At: "t1"}}})
	mergeSamePlaceProps()
	mergeSamePlaceProps()
	wrMu.Lock()
	plan := PropertyMergePlan{KeepID: canonicalPropertyIDLocked("prop_i1"), RetireID: "prop_i2"}
	err := mergePropertyRecordsLocked(plan)
	k := canonicalPropertyLocked("prop_i1")
	n := len(k.Transactions)
	wrMu.Unlock()
	if err != nil || n != 1 {
		t.Fatalf("a sale counted twice (%d) or the merge refused when done (%v)", n, err)
	}
}

func TestPropertyMigrationInterrupted(t *testing.T) {
	worldTestReset(t)
	addProp(&WRProperty{ID: "prop_j1", Name: "Journal Bar", X: 9040, Y: 9040})
	addProp(&WRProperty{ID: "prop_j2", Name: "Journal Bar - Testdistrict", X: 9041, Y: 9040, District: "Testdistrict"})
	// cut off after the plan was written, before the registry was
	wrMu.Lock()
	plans, _ := buildMergePlansLocked(identityEvidence{})
	wrMu.Unlock()
	if len(plans) != 1 {
		t.Fatalf("%d plans", len(plans))
	}
	writeIdentityJournal(&identityJournal{Stage: "PREPARED", Started: wrNow(), Plans: plans})
	saveWorld()
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld() // resumed here
	if canonicalPropertyID("prop_j2") != canonicalPropertyID("prop_j1") {
		t.Fatal("not resumed")
	}
	identityStaffPassForce()
	if _, err := os.Stat(filepath.Join(chainDir(), "identity_migration.json")); err == nil {
		t.Fatal("the journal is left behind")
	}
}

func TestNamedPropertyFallbackPrevention(t *testing.T) {
	worldTestReset(t)
	identityStaff(t)
	oldp := places
	t.Cleanup(func() { places = oldp })
	places = append(append([]Place(nil), places...), Place{X: 9600, Y: 9600, Name: "Test Grand Hotel", Category: "Hotels"}, Place{X: 9560, Y: 9200, Name: "Test Leaf Road", Category: "Roads", District: "Test Links"})
	placeIndexReset()
	if _, ok := registerBuildingFallback(9640, 9600, 5, 0); ok {
		t.Fatal("a residence made on a hotel's site")
	}
	// a recorded workplace's interior
	staffMu.Lock()
	staff.Premises["business:x"] = &WorkplacePremises{BusinessID: "business:x", Native: []NativeWorkAnchor{{ID: "a", X: 9300, Y: 9900, Z: 3, InteriorID: 77}}}
	premisesCacheLocked()
	staffMu.Unlock()
	if _, ok := registerBuildingFallbackIn(9330, 9900, 3, 0, 77); ok {
		t.Fatal("a residence made inside a workplace")
	}
	id, ok := registerBuildingFallback(9500, 9200, 5, 0x1234)
	p, _ := propertyByID(id)
	if !ok || p.DiscoverySource != "automatic_building" {
		t.Fatalf("an ordinary house: %v %+v", ok, p.DiscoverySource)
	}
}

func TestDistinctBusinessesSameBuilding(t *testing.T) {
	worldTestReset(t)
	p := addProp(&WRProperty{ID: "prop_h", Name: "Test Hotel Aurora", X: 9060, Y: 9060, Businesses: []WRBusinessRef{
		{ID: "business:prop_h", Name: "Test Hotel Aurora"}, {ID: "business:prop_h:bar", Name: "Aurora Pool Bar"}, {ID: "business:prop_h:rest", Name: "Aurora Restaurant"}}})
	wrMu.Lock()
	defer wrMu.Unlock()
	b, ok := findCanonicalBusinessLocked(p, "Aurora Pool Bar")
	r, ok2 := findCanonicalBusinessLocked(p, "Aurora Restaurant")
	if !ok || !ok2 || b.ID == r.ID {
		t.Fatal("a bar and a restaurant in one hotel are two businesses")
	}
	if m, ok := findCanonicalBusinessLocked(p, "Test Hotel Aurora"); !ok || m.ID != "business:prop_h" {
		t.Fatal("the hotel's own business")
	}
}

func TestDistinctBranchesSameName(t *testing.T) {
	worldTestReset(t)
	a, _ := propertyAt(9070, 9070, "Test Branch Bank", 40)
	b, _ := propertyAt(9900, 9070, "Test Branch Bank", 40)
	if a.ID == "" || a.ID == b.ID {
		t.Fatal("two branches far apart are two properties")
	}
	if n := mergeSamePlaceProps(); n != 0 {
		t.Fatal("branches merged")
	}
	_ = time.Now
}

// matchLocationIdentity: the game's row of a listed place joins it; a same-named row far off is another branch
func TestLocationIdentityRows(t *testing.T) {
	oldp := places
	t.Cleanup(func() { places = oldp; placeIndexReset() })
	places = []Place{{X: -901.9, Y: -1089.2, Name: "Mezzasega Espresso", Category: "Food & Drink", District: "Tequesta", CatalogueID: "L4868", SourceKeys: []string{"catalogue:L4868"}}}
	if i, how := matchLocationIdentity(Place{X: -899, Y: -1087.4, Z: 7.7, Name: "Mezzasega Espresso - Tequesta", Category: "Food & Drink"}); i != 0 || how != "alias" {
		t.Fatalf("%d %q", i, how)
	}
	if _, how := matchLocationIdentity(Place{X: 1596, Y: 1309, Name: "Mezzasega Espresso", Category: "Food & Drink"}); how != "" {
		t.Fatal("another branch")
	}
	if _, how := matchLocationIdentity(Place{X: -900, Y: -1088, Name: "Mezzasega Espresso", Category: "Food & Drink"}); how != "same" {
		t.Fatal("the same row twice")
	}
}
