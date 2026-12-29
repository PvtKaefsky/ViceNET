package main

import (
	"strings"
	"testing"
)

func TestManagerKnowsAfterPurchase242(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "After Test Espresso", 6300, 6300)
	biz236Separate(t, b.ID)
	b, p, _ = businessByID(b.ID)
	ps := biz236People(t, 'Q', "Elle Manager")
	biz236Bind(t, b.ManagerID, ps[0])
	wrMu.Lock()
	_, bb := businessByIDLocked(b.ID)
	bb.ManagerCanSell = true
	saveWorldLocked()
	wrMu.Unlock()
	m := npcSnapshot(ps[0].Key)
	a, err := offerBusinessForSale(m, businessValue(b, p, false), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := purchaseConfirmed(a.ID); err != nil {
		t.Fatal(err)
	}
	notes := strings.Join(worldNotes(npcSnapshot(ps[0].Key), "player"), "\n")
	t.Log(notes)
	if !strings.Contains(notes, "you work for") {
		t.Fatalf("the manager knows: %s", notes)
	}
	// (2.4.2) and the [JUST SOLD] note: the one who handled it, and nobody far off
	rn := strings.Join(recentPurchaseNote(npcSnapshot(ps[0].Key)), " ")
	if !strings.Contains(rn, "[JUST SOLD]") || !strings.Contains(rn, "your boss now") {
		t.Fatalf("the negotiator knows it's sold: %q", rn)
	}
	// the floor it's on, learned
	learnPlaceZ(p.ID, 7.5)
	if q, _ := propertyByID(p.ID); q.Z != 7.5 {
		t.Fatalf("the floor: %v", q.Z)
	}
}
