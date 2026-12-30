package main

import (
	"fmt"
	"strings"
	"testing"
)

// com254Biz: a business in the building (made with its owner and manager as ViceNet does).
func com254Biz(t *testing.T, p WRProperty, site string) WRBusinessRef {
	t.Helper()
	b, ok := ensureBusinessLeadership(p.ID, site)
	if !ok || b.ID == "" {
		t.Fatal("no business")
	}
	return b
}

func com254Contacts(id string) map[string]vipContact {
	wrMu.Lock()
	defer wrMu.Unlock()
	out := map[string]vipContact{}
	for _, c := range commercialPartiesForActorLocked(id) {
		out[commercialCanonLocked(c.ActorID)] = c
	}
	return out
}

func com254Canon(id string) string {
	wrMu.Lock()
	defer wrMu.Unlock()
	return commercialCanonLocked(id)
}

// the owner and the manager of a business know every owner of its landlord company, and each of those knows both
func TestCom254LandlordOwnersAndTenantLeadersKnowEachOther(t *testing.T) {
	p, corp := own254Corp(t, 6100, -3100)
	b := com254Biz(t, p, p.Name)
	if b.OwnerID == "" || b.ManagerID == "" {
		t.Fatal("leadership missing")
	}
	owners := own254Owners(corp)
	for _, leader := range []string{b.OwnerID, b.ManagerID} {
		c := com254Contacts(leader)
		for _, o := range owners {
			if com254Canon(o.ActorID) == com254Canon(leader) {
				continue
			}
			if _, ok := c[com254Canon(o.ActorID)]; !ok {
				t.Errorf("%s doesn't know shareholder %s", leader, o.ActorID)
			}
			back := com254Contacts(o.ActorID)
			if _, ok := back[com254Canon(leader)]; !ok {
				t.Errorf("shareholder %s doesn't know %s (not both ways)", o.ActorID, leader)
			}
		}
	}
	// co-owners know each other
	for _, a := range owners {
		c := com254Contacts(a.ActorID)
		for _, o := range owners {
			if o.ActorID != a.ActorID {
				if _, ok := c[com254Canon(o.ActorID)]; !ok {
					t.Errorf("co-owners %s and %s don't know each other", a.ActorID, o.ActorID)
				}
			}
		}
	}
	// and the introduction check knows they're acquainted, characters or not
	if ok, why := knowEachOther("rec:"+b.ManagerID, "rec:"+owners[0].ActorID); !ok {
		t.Error("the manager and the landlord's owner taken for strangers")
	} else if why == "" {
		t.Error("no reason")
	}
}

// two businesses in one building: each one's leaders know the landlord's owners, and nobody is listed twice
func TestCom254TwoBusinessesOneBuildingNoDuplicates(t *testing.T) {
	p, corp := own254Corp(t, 6300, -3300)
	b1 := com254Biz(t, p, p.Name)
	b2 := com254Biz(t, p, "Own254 Second Shop")
	if b1.ID == b2.ID {
		t.Fatal("one business")
	}
	o := own254Owners(corp)[0]
	c := com254Contacts(o.ActorID)
	for _, b := range []WRBusinessRef{b1, b2} {
		if _, ok := c[com254Canon(b.OwnerID)]; !ok {
			t.Errorf("the owner of %s isn't known", b.Name)
		}
	}
	wrMu.Lock()
	l := commercialPartiesForActorLocked(o.ActorID)
	wrMu.Unlock()
	seen := map[string]bool{}
	for _, x := range l {
		k := com254Canon(x.ActorID)
		if seen[k] {
			t.Errorf("%s listed twice", x.Name)
		}
		seen[k] = true
	}
}

// a shareholder who also owns a tenant business doesn't know themselves; a player-owned business's manager still
// knows the landlord's owners; the player gets no records
func TestCom254SelfAndPlayerBusiness(t *testing.T) {
	p, corp := own254Corp(t, 6500, -3500)
	b := com254Biz(t, p, p.Name)
	o := own254Owners(corp)[0]
	wrMu.Lock()
	_, ref := businessByIDLocked(b.ID)
	ref.OwnerID = o.ActorID // the shareholder owns the tenant business too
	saveWorldLocked()
	wrMu.Unlock()
	if _, ok := com254Contacts(o.ActorID)[com254Canon(o.ActorID)]; ok {
		t.Error("knows themselves")
	}
	wrMu.Lock()
	_, ref = businessByIDLocked(b.ID)
	ref.OwnerID, ref.Operator = "player", "player"
	saveWorldLocked()
	wrMu.Unlock()
	c := com254Contacts(b.ManagerID)
	for _, x := range own254Owners(corp) {
		if _, ok := c[com254Canon(x.ActorID)]; !ok {
			t.Error("the manager of your business doesn't know the landlord's owners")
		}
	}
	if _, ok := c["player"]; ok {
		t.Error("the player in a contact list")
	}
}

// a person who owns businesses in two buildings knows both buildings' landlord owners
func TestCom254MultipleBusinessesBothLandlords(t *testing.T) {
	p1, c1 := own254Corp(t, 6700, -3700)
	p2, c2 := own254Corp(t, 9700, 2700)
	b1 := com254Biz(t, p1, p1.Name)
	b2 := com254Biz(t, p2, p2.Name)
	wrMu.Lock()
	_, r2 := businessByIDLocked(b2.ID)
	r2.OwnerID = b1.OwnerID
	saveWorldLocked()
	wrMu.Unlock()
	c := com254Contacts(b1.OwnerID)
	for _, corp := range []string{c1, c2} {
		for _, x := range own254Owners(corp) {
			if com254Canon(x.ActorID) == com254Canon(b1.OwnerID) {
				continue
			}
			if _, ok := c[com254Canon(x.ActorID)]; !ok {
				t.Errorf("doesn't know %s of %s", x.ActorID, corp)
			}
		}
	}
}

// the building is sold: the old landlord's owners aren't current landlords any more, but still acquaintances
func TestCom254SaleKeepsFormerAcquaintance(t *testing.T) {
	p, corp := own254Corp(t, 6900, -3900)
	b := com254Biz(t, p, p.Name)
	o := own254Owners(corp)[0]
	if _, err := setBuildingOwner(p.ID, b.OwnerID, "test_sale"); err != nil {
		t.Fatal(err)
	}
	c := com254Contacts(b.ManagerID)
	if x, ok := c[com254Canon(o.ActorID)]; ok && strings.Contains(x.What, "landlord") && strings.Contains(x.What, orgNameOf(corp)) {
		t.Error("still described as the current landlord after the sale")
	}
	if ok, why := commercialAcquainted(b.ManagerID, o.ActorID); !ok || !strings.Contains(why, "knew each other") {
		t.Errorf("the old acquaintance is forgotten: %v %q", ok, why)
	}
}

func orgNameOf(id string) string {
	wrMu.Lock()
	defer wrMu.Unlock()
	return orgNameLocked(id)
}

// the manager's prompt names every owner of the landlord company; a worker's doesn't say they know them
func TestCom254PromptLines(t *testing.T) {
	p, corp := own254Corp(t, 7100, -4100)
	b := com254Biz(t, p, p.Name)
	owners := own254Owners(corp)
	wrMu.Lock()
	bb, pp, _ := businessByIDEffLocked(b.ID)
	mgr := bizStatementLocked(bb, pp, "manager", NPC{Key: "t254m", Name: "Maria Test"})
	wkr := bizStatementLocked(bb, pp, "worker", NPC{Key: "t254w", Name: "Wes Test"})
	var names []string
	for _, x := range owners {
		v, _ := actorViewLocked(x.ActorID)
		names = append(names, v.Name)
	}
	wrMu.Unlock()
	if !strings.Contains(mgr, "[YOUR CORPORATE LANDLORD]") {
		t.Fatal(mgr)
	}
	for _, n := range names {
		if !strings.Contains(mgr, n) {
			t.Errorf("the manager isn't told %s", n)
		}
	}
	if strings.Contains(wkr, "You personally know its owners") || !strings.Contains(wkr, "you don't know them") {
		t.Errorf("a worker told they know the owners: %s", wkr)
	}
}

// the people in power pool lists a person once, however many buildings
func TestCom254OnePersonOnceInPool(t *testing.T) {
	own254Corp(t, 7300, -4300)
	n := NPC{Key: fmt.Sprintf("vip254|%d", own254Seq.Load()), Occupation: "real estate investor", Name: "Pool Test"}
	l := vipChoose(n)
	seen := map[string]bool{}
	for _, c := range l {
		if seen[com254Canon(c.ActorID)] {
			t.Errorf("%s twice", c.Name)
		}
		seen[com254Canon(c.ActorID)] = true
	}
}
