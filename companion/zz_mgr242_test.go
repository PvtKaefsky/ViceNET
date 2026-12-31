package main

import (
	"strings"
	"testing"
)

func TestManagerAskWords242(t *testing.T) {
	for _, l := range []string{"i want to buy the business. get the manager over here", "hey, bring your manager over here", "can I speak to your manager?", "who's in charge here?"} {
		if !managerAsk.MatchString(l) {
			t.Fatalf("a manager ask: %q", l)
		}
	}
	for _, l := range []string{"i want to buy it with cash.", "hey you work here?"} {
		if managerAsk.MatchString(l) {
			t.Fatalf("not a manager ask: %q", l)
		}
	}
}

// (2.4.2) a business you own is a work location for hiring, and on the map, before anyone works there
func TestOwnedPlaceHireAndBlip242(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	old := C().WorkplaceBlips
	updateConfig(func(c *Config) { c.WorkplaceBlips = true })
	defer updateConfig(func(c *Config) { c.WorkplaceBlips = old })
	p, b := biz236Setup(t, "Owned Test Electronics", 6100, 6100)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range placeOptions("") {
		found = found || o == b.Name+placeYours
	}
	if !found {
		t.Fatalf("in the hiring form's places: %v", placeOptions(""))
	}
	if n, x, y, _, ok := resolveWork(b.Name + placeYours); !ok || n != b.Name || x != p.X || y != p.Y {
		t.Fatalf("resolves to it: %s %v %v", n, x, y)
	}
	// (2.5.0) its blip is keyed by the building's identity (the same blip whatever it's called)
	if _, ok := wantedPlaceBlips()["wp:property:"+p.ID]; !ok {
		t.Fatalf("on the map: %v", wantedPlaceBlips())
	}
}

// (2.4.2) the World Registry forms' lists: kinds, every ped model, properties nearest first
func TestWorldChoices242(t *testing.T) {
	worldTestReset(t)
	biz236Setup(t, "Choice Test Shop", 6200, 6200)
	c := worldChoices()
	for _, k := range []string{"propertyTypes", "ownerTypes", "access", "wealthTiers", "actorStatuses", "territoryKinds", "properties", "businesses", "vehicleProfiles", "districts"} {
		if _, ok := c[k]; !ok {
			t.Fatalf("missing %s", k)
		}
	}
	ms := c["nativeModels"].([]string)
	nonGang := 0
	for _, m := range ms {
		if !strings.HasPrefix(m, "g_") {
			nonGang++
		}
	}
	if nonGang == 0 || len(ms) < 50 {
		t.Fatalf("every ped model: %d (%d not gang)", len(ms), nonGang)
	}
}
