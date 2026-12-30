package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

var own254Seq atomic.Int64

// own254Corp: a procedural company of its own (an ID no other test uses) that owns a new building in the district
// of (x, y), with its owners filled in as ViceNet does.
func own254Corp(t *testing.T, x, y float64) (WRProperty, string) {
	t.Helper()
	n := own254Seq.Add(1)
	p, ok := propertyAt(x, y, fmt.Sprintf("Own254 Commercial Building %d", n), 30)
	if !ok {
		t.Fatal("no property")
	}
	id := fmt.Sprintf("corp_test254_%d", n)
	worldEnsure()
	wrMu.Lock()
	wr.Orgs[id] = &WROrg{ID: id, Name: fmt.Sprintf("Test%d Holdings", n), Type: "corporation", Source: "procedural", Roles: map[string]string{}}
	q := wr.Props[canonicalPropertyIDLocked(p.ID)]
	q.OwnerID, q.OwnerType = id, "corporation"
	delete(wrCache, "property:"+q.ID)
	if _, err := ensureOrganizationOwnersLocked(id, q.District); err != nil {
		wrMu.Unlock()
		t.Fatal(err)
	}
	saveWorldLocked()
	e, _ := effectivePropLocked(q.ID)
	out := *e
	wrMu.Unlock()
	return out, id
}

func own254Owners(id string) []WROrganizationOwner {
	wrMu.Lock()
	defer wrMu.Unlock()
	return activeOrganizationOwnersLocked(id)
}

func TestOwn254AtLeastThreeOwnersExactShares(t *testing.T) {
	p, id := own254Corp(t, 4100, -1200)
	l := own254Owners(id)
	if len(l) < 3 {
		t.Fatalf("%d owners", len(l))
	}
	total, seen := 0, map[string]bool{}
	for _, x := range l {
		total += x.OwnershipBPS
		if seen[x.ActorID] || x.ActorID == "player" {
			t.Fatalf("owner %s twice or the player", x.ActorID)
		}
		seen[x.ActorID] = true
		wrMu.Lock()
		v, ok := actorViewLocked(x.ActorID)
		wrMu.Unlock()
		if !ok || v.Name == "" || v.Dead {
			t.Fatalf("owner %s isn't a real person", x.ActorID)
		}
	}
	if total != 10000 {
		t.Fatalf("shares total %d", total)
	}
	// a building found later never redraws them
	wrMu.Lock()
	ch, err := ensureOrganizationOwnersLocked(id, p.District)
	wrMu.Unlock()
	if ch || err != nil {
		t.Fatalf("redrawn: %v %v", ch, err)
	}
}

func TestOwn254DistrictCompaniesOverlapNotIdentical(t *testing.T) {
	_, a := own254Corp(t, 4300, -1300)
	_, b := own254Corp(t, 4310, -1330)
	oa, ob := own254Owners(a), own254Owners(b)
	// b shares an owner with another company of the district (the district's companies are one network)
	in := map[string]bool{}
	wrMu.Lock()
	var dist string
	for _, l := range orgPropertiesLocked()[a] {
		dist = l.District
	}
	for _, org := range districtPropertyOrganizationsLocked(dist) {
		if org == b {
			continue
		}
		for _, x := range activeOrganizationOwnersLocked(org) {
			in[x.ActorID] = true
		}
	}
	wrMu.Unlock()
	shared := 0
	for _, x := range ob {
		if in[x.ActorID] {
			shared++
		}
	}
	if shared == 0 {
		t.Fatal("companies of one district share no owner")
	}
	same := len(oa) == len(ob)
	ina := map[string]bool{}
	for _, x := range oa {
		ina[x.ActorID] = true
	}
	for _, x := range ob {
		same = same && ina[x.ActorID]
	}
	if same {
		t.Fatal("the same owners for both companies")
	}
	// one person, one record, however many companies
	wrMu.Lock()
	for _, x := range ob {
		if in[x.ActorID] && len(organizationsOwnedByActorLocked(x.ActorID)) < 2 {
			t.Error("a shared owner doesn't own both")
		}
	}
	wrMu.Unlock()
}

func TestOwn254GovernmentAndModCompaniesUntouched(t *testing.T) {
	p, _ := propertyAt(4500, -1500, "Own254 Government Annex", 30)
	worldEnsure()
	wrMu.Lock()
	wr.Orgs["gov_test254"] = &WROrg{ID: "gov_test254", Name: "Test Department", Type: "government_department", Source: "core", Roles: map[string]string{}}
	wr.Orgs["mod_test254"] = &WROrg{ID: "mod_test254", Name: "Mod Co", Type: "corporation", Source: "mod:test", Roles: map[string]string{}}
	q := wr.Props[canonicalPropertyIDLocked(p.ID)]
	q.OwnerID = "gov_test254"
	delete(wrCache, "property:"+q.ID)
	ch, err := ensureOrganizationOwnersLocked("gov_test254", q.District)
	if ch || err != nil || len(wr.Orgs["gov_test254"].Owners) != 0 {
		t.Error("a government got shareholders")
	}
	q.OwnerID = "mod_test254"
	delete(wrCache, "property:"+q.ID)
	ch, err = ensureOrganizationOwnersLocked("mod_test254", q.District)
	if ch || err == nil || len(wr.Orgs["mod_test254"].Owners) != 0 {
		t.Errorf("a mod's company was changed: %v %v", ch, err)
	}
	if l := resolvePropertyLandlordsLocked(q.ID); len(l) != 0 {
		t.Error("people behind a company with no owners on record")
	}
	q.OwnerID = ""
	delete(wrCache, "property:"+q.ID)
	saveWorldLocked()
	wrMu.Unlock()
}

func TestOwn254ShareholderDiesShareGoesOn(t *testing.T) {
	_, id := own254Corp(t, 4700, -1700)
	l := own254Owners(id)
	dead := l[0].ActorID
	wrMu.Lock()
	wr.Actors[dead].Status = "dead"
	if !corporateOwnersOnDeathLocked(map[string]bool{dead: true}) {
		t.Fatal("nothing changed")
	}
	saveWorldLocked()
	wrMu.Unlock()
	after := own254Owners(id)
	if len(after) < 3 {
		t.Fatalf("%d owners after a death", len(after))
	}
	total := 0
	for _, x := range after {
		if x.ActorID == dead {
			t.Fatal("the dead still own it")
		}
		total += x.OwnershipBPS
	}
	if total != 10000 {
		t.Fatalf("shares total %d", total)
	}
	wrMu.Lock()
	hist := false
	for _, x := range wr.Orgs[id].Owners {
		hist = hist || x.ActorID == dead && x.EndedWhy == "died"
	}
	wrMu.Unlock()
	if !hist {
		t.Fatal("the dead owner's record is gone (kept as history)")
	}
}

func TestOwn254MigrationIdempotent(t *testing.T) {
	own254Corp(t, 4900, -1900)
	wrMu.Lock()
	repairCorporateOwnershipLocked()
	a := len(wr.Actors)
	n := repairCorporateOwnershipLocked()
	b := len(wr.Actors)
	wrMu.Unlock()
	if n != 0 || a != b {
		t.Fatalf("again: %d changed, %d -> %d actors", n, a, b)
	}
}

func TestOwn254OwnersOverrideValidated(t *testing.T) {
	_, id := own254Corp(t, 5100, -2100)
	l := own254Owners(id)
	wrMu.Lock()
	defer wrMu.Unlock()
	dup := []any{map[string]any{"actorId": l[0].ActorID, "ownershipBasisPoints": 5000.0}, map[string]any{"actorId": l[0].ActorID, "ownershipBasisPoints": 5000.0}}
	if err := wrValidateRefsLocked("organization", map[string]any{"owners": dup}); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("a duplicate owner: %v", err)
	}
	over := []any{map[string]any{"actorId": l[0].ActorID, "ownershipBasisPoints": 9000.0}, map[string]any{"actorId": l[1].ActorID, "ownershipBasisPoints": 9000.0}}
	if err := wrValidateRefsLocked("organization", map[string]any{"owners": over}); err == nil {
		t.Error("180% owned")
	}
	ghost := []any{map[string]any{"actorId": "wa_nobody254", "ownershipBasisPoints": 100.0}}
	if err := wrValidateRefsLocked("organization", map[string]any{"owners": ghost}); err == nil {
		t.Error("an owner who doesn't exist")
	}
	okL := []any{map[string]any{"actorId": l[0].ActorID, "ownershipBasisPoints": 6000.0}, map[string]any{"actorId": l[1].ActorID, "percentageUnspecified": true}}
	if err := wrValidateRefsLocked("organization", map[string]any{"owners": okL}); err != nil {
		t.Error(err)
	}
}
