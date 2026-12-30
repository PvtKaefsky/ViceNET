package main

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// biz236Setup: a building with a business, its owner and manager made, and ViceNet people standing in for them.
func biz236Setup(t *testing.T, name string, x, y float64) (WRProperty, WRBusinessRef) {
	t.Helper()
	p, ok := propertyAt(x, y, name, 40)
	if !ok {
		t.Fatal("no property")
	}
	b, ok := ensureBusinessLeadership(p.ID, p.Name)
	if !ok || b.ID == "" {
		t.Fatal("no business")
	}
	q, _ := propertyByID(p.ID)
	return q, b
}

// biz236People: test people whose names stay put (persistNPC's background enrichment may rename them first).
func biz236People(t *testing.T, base byte, names ...string) []NPC {
	t.Helper()
	var peds []Ped
	for i := range names { // IDs no other test uses
		peds = append(peds, Ped{ID: fmt.Sprintf("b236%c%027d", base, i), Human: true, HP: 200, X: float64(10 + i*3), Y: 5, MK: fmt.Sprintf("%016d", 7000+int(base)*10+i)})
	}
	s := snap(peds...)
	setWorld(s)
	observeNPCs(s)
	var ps []NPC
	for i, p := range peds {
		if _, err := persistNPC(p.ID, "test"); err != nil {
			t.Fatal(err)
		}
		withNPC(p.ID, func(n *NPC) { n.Name = names[i] })
		ps = append(ps, npcSnapshot(p.ID))
	}
	time.Sleep(300 * time.Millisecond)
	t.Cleanup(func() { // nobody left behind for the tests after this one
		npcMu.Lock()
		for _, p := range ps {
			delete(npcs, p.Key)
			delete(npcs, p.ID)
			delete(byEntity, p.ID)
		}
		npcMu.Unlock()
	})
	for i, p := range ps {
		withNPC(p.Key, func(n *NPC) { n.Name = names[i] })
		ps[i] = npcSnapshot(p.Key)
	}
	return ps
}

// biz236Bind: an actor's character is this ViceNet person (as wrResolveActor would make it).
func biz236Bind(t *testing.T, actorID string, n NPC) {
	t.Helper()
	wrMu.Lock()
	if a := wr.Actors[actorID]; a != nil {
		a.ResolvedVN = n.VNID
	}
	saveWorldLocked()
	wrMu.Unlock()
}

func biz236Separate(t *testing.T, bid string) {
	t.Helper()
	wrMu.Lock()
	_, b := businessByIDLocked(bid)
	if b.ManagerID == b.OwnerID {
		a := newLazyActorLocked("test-mgr:"+bid, "Restaurant Manager", "", "", "middle")
		b.ManagerID = a.ID
	}
	saveWorldLocked()
	wrMu.Unlock()
}

func TestBusinessLeadershipCanonical236(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "La Casita Test Grill", 5000, 5000)
	if b.OwnerID == "" || b.ManagerID == "" || b.Category != "restaurant" || b.PropertyID != p.ID {
		t.Fatalf("every business has an owner, a manager, a category and its property: %+v", b)
	}
	b2, _ := ensureBusinessLeadership(p.ID, p.Name)
	if b2.ID != b.ID || b2.OwnerID != b.OwnerID || b2.ManagerID != b.ManagerID {
		t.Fatalf("the same business every time: %+v vs %+v", b, b2)
	}
	q, _ := propertyByID(p.ID)
	if len(q.Businesses) != 1 {
		t.Fatalf("one record: %+v", q.Businesses)
	}
	// another branch of the same name elsewhere: its own business and its own manager
	_, other := biz236Setup(t, "La Casita Test Grill", 9000, 9000)
	if other.ID == b.ID || other.ManagerID == b.ManagerID {
		t.Fatalf("branches don't share a business or a manager: %+v %+v", b, other)
	}
	// kept across a restart
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld()
	b3, _, ok := businessByID(b.ID)
	if !ok || b3.OwnerID != b.OwnerID || b3.ManagerID != b.ManagerID {
		t.Fatalf("leadership persists: %+v", b3)
	}
}

func TestBusinessKnowledge236(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Coral Test Diner", 5100, 5100)
	biz236Separate(t, b.ID)
	b, p, _ = businessByID(b.ID)
	ps := biz236People(t, '3', "Wendy Waiter", "Walt Waiter", "Mona Manager", "Otto Owner")
	for _, w := range ps[:2] {
		withNPC(w.Key, func(n *NPC) { n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, b.Name })
	}
	biz236Bind(t, b.ManagerID, ps[2])
	biz236Bind(t, b.OwnerID, ps[3])
	mgr, _ := resolveBusinessManager(b)
	own, _ := resolveBusinessOwner(b)
	w1, ok1 := npcWorkplaceOwner(npcSnapshot(ps[0].Key), nil)
	w2, ok2 := npcWorkplaceOwner(npcSnapshot(ps[1].Key), nil)
	if !ok1 || !ok2 || w1.business.ID != b.ID || w2.business.ID != b.ID {
		t.Fatal("both workers resolve the same business")
	}
	for _, w := range []workplaceOwner{w1, w2} {
		if !strings.Contains(w.statement, mgr.Name) || !strings.Contains(w.statement, own.Name) {
			t.Fatalf("workers know the same manager and owner (%s %s / %s %s): %s", b.ManagerID, mgr.Name, w.business.ManagerID, w.business.OwnerID, w.statement)
		}
	}
	wm, _ := npcWorkplaceOwner(npcSnapshot(ps[2].Key), nil)
	if wm.role != "manager" || !strings.Contains(wm.statement, own.Name) {
		t.Fatalf("the manager knows the owner: %+v", wm)
	}
	wo, _ := npcWorkplaceOwner(npcSnapshot(ps[3].Key), nil)
	if wo.role != "owner" || !strings.Contains(wo.statement, mgr.Name) {
		t.Fatalf("the owner knows the manager: %+v", wo)
	}
	// the building's owner is someone else unless the business owner owns it
	if p.OwnerID != b.OwnerID && !strings.Contains(w1.statement, "landlord") {
		t.Fatalf("building owner and business owner kept apart: %s", w1.statement)
	}
	// contacts: a worker knows the owner and the manager
	cs := bizContactsOf(npcSnapshot(ps[0].Key))
	if len(cs) != 2 {
		t.Fatalf("the worker's business contacts: %+v", cs)
	}
	// a customer (no work evidence) gets nothing
	cu := biz236People(t, '7', "Carl Customer")
	if _, ok := npcWorkplaceOwner(npcSnapshot(cu[0].Key), nil); ok {
		t.Fatal("a customer isn't an employee")
	}
	// the manager changes: everyone knows the new one, the old one isn't authoritative
	wrMu.Lock()
	na := newLazyActorLocked("new-mgr-test", "Diner Manager", "", "", "middle")
	wrMu.Unlock()
	if err := setBusinessManager(b.ID, na.ID, "dashboard"); err != nil {
		t.Fatal(err)
	}
	w1b, _ := npcWorkplaceOwner(npcSnapshot(ps[0].Key), nil)
	if !strings.Contains(w1b.statement, "The manager is "+na.Name()) || !strings.Contains(w1b.statement, mgr.Name+" managed it before") {
		_, pok := personaByID(ps[2].VNID)
		wrMu.Lock()
		ra := *wr.Actors[mgr.ID]
		wrMu.Unlock()
		t.Fatalf("the new manager at once (%s / %s persona %v actor %+v): %s", na.Name(), mgr.Name, pok, ra, w1b.statement)
	}
}

func TestBusinessSuccession236(t *testing.T) {
	worldTestReset(t)
	_, b := biz236Setup(t, "Meridian Test Hotel", 5200, 5200)
	if b.ManagerID == b.OwnerID {
		t.Fatal("a hotel has a separate manager")
	}
	old := b.ManagerID
	worldOnDeath(old, "shot")
	b2, _, _ := businessByID(b.ID)
	if b2.ManagerID == "" || b2.ManagerID == old {
		t.Fatalf("a successor manages it: %+v", b2)
	}
	if len(b2.PrevManagerIDs) == 0 || b2.PrevManagerIDs[len(b2.PrevManagerIDs)-1] != old {
		t.Fatalf("the predecessor is remembered: %+v", b2)
	}
	if v, _ := actorView(old); !v.Dead {
		t.Fatal("the dead stay dead")
	}
	if _, err := wrResolveActor(old, "test"); err == nil {
		t.Fatal("a dead manager can't be made a living character")
	}
}

type biz236Pay struct{ calls atomic.Int32 }

func biz236Money(t *testing.T, result int) *biz236Pay {
	t.Helper()
	pm := &biz236Pay{}
	old := takeFromPlayer
	takeFromPlayer = func(int) int { pm.calls.Add(1); return result }
	t.Cleanup(func() { takeFromPlayer = old })
	return pm
}

func biz236Wait(t *testing.T, id string, want func(WRAcquisition) bool) WRAcquisition {
	t.Helper()
	for i := 0; i < 200; i++ {
		wrMu.Lock()
		a := *wr.Acquisitions[id]
		wrMu.Unlock()
		if want(a) {
			return a
		}
		time.Sleep(20 * time.Millisecond)
	}
	wrMu.Lock()
	a := *wr.Acquisitions[id]
	wrMu.Unlock()
	t.Fatalf("acquisition never got there: %+v", a)
	return a
}

func TestBusinessAcquisition236(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Biscayne Test Cafe", 5300, 5300)
	ps := biz236People(t, '8', "Sam Seller", "Wanda Worker")
	biz236Bind(t, b.OwnerID, ps[0])
	withNPC(ps[1].Key, func(n *NPC) { n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, b.Name })
	seller := npcSnapshot(ps[0].Key)
	value := businessValue(b, p, false)
	// (2.5.2) any price named stands (the player decides on the pop-up)
	if lo, err := offerBusinessForSale(seller, value/10, false); err != nil || lo.AgreedPrice != value/10 {
		t.Fatalf("a low price refused: %v", err)
	}
	if p.OwnerID != b.OwnerID {
		if _, err := offerBusinessForSale(seller, value, true); err == nil {
			t.Fatal("never the building of an unrelated landlord")
		}
	}
	a, err := offerBusinessForSale(seller, value, false)
	if err != nil {
		t.Fatal(err)
	}
	if a2, _ := offerBusinessForSale(seller, value, false); a2.ID != a.ID {
		t.Fatal("the same offer, not a second one")
	}
	// not accepted yet: no sale
	if err := sellBusiness(seller); err == nil {
		t.Fatal("no sale before the player says yes")
	}
	if bizOfferHeard(seller.Key, "I'm not sure about that") {
		t.Fatal("'not sure' is no yes")
	}
	if !bizOfferHeard(seller.Key, "You've got a deal.") {
		t.Fatal("the player's yes")
	}
	// short of cash: nothing changes
	pm := biz236Money(t, payShort)
	if err := sellBusiness(seller); err != nil {
		t.Fatal(err)
	}
	biz236Wait(t, a.ID, func(x WRAcquisition) bool {
		return x.Status == "accepted" && x.Transaction != nil && x.Transaction.Status == "failed"
	})
	if bb, _, _ := businessByID(b.ID); bb.OwnerID == "player" {
		t.Fatal("ownership unchanged when the payment fails")
	}
	// paid: the business is the player's, the building isn't
	takeFromPlayer = func(int) int { pm.calls.Add(1); return payDone }
	before := pm.calls.Load()
	if err := sellBusiness(seller); err != nil {
		t.Fatal(err)
	}
	done := biz236Wait(t, a.ID, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified })
	if pm.calls.Load() != before+1 {
		t.Fatalf("one payment: %d", pm.calls.Load()-before)
	}
	tx := done.Transaction
	if tx.SenderID != "player" || tx.RecipientID != seller.VNID || tx.Amount != value || done.PaymentStatus != "native" {
		t.Fatalf("the player pays the seller the agreed price: %+v", tx)
	}
	bb, pp, _ := businessByID(b.ID)
	if bb.OwnerID != "player" || bb.PrevOwnerID != b.OwnerID || bb.AcquisitionID != a.ID || bb.PurchasePrice != value {
		t.Fatalf("the business is the player's: %+v", bb)
	}
	if pp.OwnerID != p.OwnerID {
		t.Fatal("business only: the landlord keeps the building")
	}
	// again: nothing more (no payment, no second notice)
	if changed, _ := finalizeBusinessAcquisition(a.ID); changed {
		t.Fatal("finalizing twice does nothing")
	}
	if err := sellBusiness(seller); err == nil {
		t.Fatal("no second sale")
	}
	// Enterprises: once, with its record, even without staff
	n := 0
	for _, r := range registeredSeverBusinesses() {
		if strings.EqualFold(r.name, b.Name) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("in Enterprises exactly once: %d", n)
	}
	if bv, ok := playerBusinessView(b.Name); !ok || bv["businessId"] != b.ID {
		t.Fatalf("the enterprise record: %+v", bv)
	}
	staffMu.Lock()
	l := staff.Ledgers[strings.ToLower(b.Name)]
	staffMu.Unlock()
	if l == nil || len(l.Entries) != 1 || l.Balance != 0 || l.Entries[0].Kind != "acquired" {
		t.Fatalf("the books start with the purchase note and no invented income: %+v", l)
	}
	// Sever's sync reuses the canonical ID (no second business)
	staffMu.Lock()
	staff.Employees[ps[1].Key] = &Employee{Key: ps[1].Key, Name: "Wanda Worker", Role: "Waitress", Status: "active", WorkName: b.Name, WorkX: p.X, WorkY: p.Y}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); delete(staff.Employees, ps[1].Key); staffMu.Unlock() })
	syncPlayerProperties()
	cnt := 0
	for _, x := range allBusinesses() {
		if strings.EqualFold(x["name"].(string), b.Name) && x["playerOwnsBusiness"] == true {
			cnt++
			if x["businessId"] != b.ID {
				t.Fatalf("the canonical ID: %v", x["businessId"])
			}
		}
	}
	if cnt != 1 {
		t.Fatalf("one business after Sever's sync: %d", cnt)
	}
	// the worker knows, once
	w, _ := npcWorkplaceOwner(npcSnapshot(ps[1].Key), nil)
	if !strings.Contains(w.statement, "you work for "+playerName()) {
		t.Fatalf("the worker knows the new owner: %s", w.statement)
	}
	npcWorkplaceOwner(npcSnapshot(ps[1].Key), nil)
	m := 0
	for _, x := range npcSnapshot(ps[1].Key).Memories {
		if strings.Contains(x, "bought "+b.Name) {
			m++
		}
	}
	if m != 1 {
		t.Fatalf("one acquisition memory: %d", m)
	}
	// the player's business premises: access there, not further off
	if l, _, _ := resolvePropertyAuthorization(p.X+5, p.Y, p.Z, 0); l != "business" {
		t.Fatalf("access to the business: %q", l)
	}
	if l, _, _ := resolvePropertyAuthorization(p.X+40, p.Y, p.Z, 0); l != "" {
		t.Fatal("business access is scoped")
	}
}

func TestBusinessAcquisitionWithBuildingAndResume236(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Palmetto Test Bar", 5400, 5400)
	ps := biz236People(t, ':', "Bea Barowner")
	// the business's owner owns the building too
	wrMu.Lock()
	wr.Props[p.ID].OwnerID, wr.Props[p.ID].OwnerType = b.OwnerID, "individual"
	saveWorldLocked()
	wrMu.Unlock()
	biz236Bind(t, b.OwnerID, ps[0])
	seller := npcSnapshot(ps[0].Key)
	// an old warning there
	tzMu.Lock()
	tzone = append(tzone, trespassZone{p.X, p.Y, time.Now().Add(time.Hour), "x"})
	tzMu.Unlock()
	p, _ = propertyByID(p.ID)
	price := businessValue(b, p, true)
	a, err := offerBusinessForSale(seller, price, true)
	if err != nil {
		t.Fatal(err)
	}
	bizOfferHeard(seller.Key, "deal")
	// the payment went through and the game closed before the change was saved
	wrMu.Lock()
	x := wr.Acquisitions[a.ID]
	x.Status = "paying"
	x.Transaction = &QuestTransaction{ID: "tx-" + a.ID + "-payment", QuestID: a.ID, ObjectiveID: "payment", Kind: "money", SenderID: "player", RecipientID: seller.VNID, Amount: price, Status: "completed"}
	saveWorldLocked()
	wrMu.Unlock()
	pm := biz236Money(t, payDone)
	resumeAcquisitions()
	if pm.calls.Load() != 0 {
		t.Fatal("finishing after a restart charges nothing")
	}
	bb, pp, _ := businessByID(b.ID)
	if bb.OwnerID != "player" || pp.OwnerID != "player" || !pp.OwnerConfirmed {
		t.Fatalf("business and building: %+v / %s", bb, pp.OwnerID)
	}
	if !playerOwnsPropertyAt(pp.X+10, pp.Y, pp.Z, 0) || playerOwnsPropertyAt(pp.X+200, pp.Y, pp.Z, 0) {
		t.Fatal("ownership access, scoped to the building")
	}
	if trespassAt(pp.X, pp.Y) {
		t.Fatal("old trespass warnings there don't count")
	}
	if offLimitsAt(pp.X, pp.Y, pp.Name) != "" || !playerOwnPlace(pp.X, pp.Y, "") {
		t.Fatal("quest places accept the player's own building")
	}
	// sold to someone else: the access goes with it
	wrMu.Lock()
	wr.Props[p.ID].OwnerID, wr.Props[p.ID].OwnerConfirmed = "wa_someone", false
	for i := range wr.Props[p.ID].Businesses {
		wr.Props[p.ID].Businesses[i].OwnerID, wr.Props[p.ID].Businesses[i].Operator = "wa_someone", "wa_someone"
	}
	saveWorldLocked()
	wrMu.Unlock()
	if playerHasPropertyAccess(pp.X, pp.Y, pp.Z, 0) {
		t.Fatal("sold: no access")
	}
	// an unrelated place stays as it was
	if playerHasPropertyAccess(1000, 1000, 0, 0) {
		t.Fatal("unrelated places aren't the player's")
	}
}

func TestBusinessManagerAuthority236(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Delphino Test Hotel", 5500, 5500)
	ps := biz236People(t, ';', "Max Manager")
	wrMu.Lock()
	_, lb := businessByIDLocked(b.ID)
	lb.ManagerCanSell = false
	saveWorldLocked()
	wrMu.Unlock()
	biz236Bind(t, b.ManagerID, ps[0])
	mgr := npcSnapshot(ps[0].Key)
	v := businessValue(b, p, false)
	// (2.5.2) the price named stands: the owner agrees to it (the player decides on the pop-up)
	if lo, err := offerBusinessForSale(mgr, v*6/10, false); err != nil || lo.AuthorizedBy != "owner_approved" {
		t.Fatalf("a manager's low price: %v", err)
	}
	a, err := offerBusinessForSale(mgr, v, false)
	if err != nil || a.AuthorizedBy != "owner_approved" || a.SellerID != b.OwnerID {
		t.Fatalf("a fair price: the owner agrees, and is the seller: %+v %v", a, err)
	}
	if err := declineBusinessOffer(mgr, "test"); err != nil {
		t.Fatal(err)
	}
	if businessOfferOpen(mgr) {
		t.Fatal("declined: closed")
	}
}

func TestPowerContactMake236(t *testing.T) {
	worldTestReset(t)
	ps := biz236People(t, '<', "Pat Person")
	if _, err := makePowerContact(ps[0], "wa_nobody"); err == nil {
		t.Fatal("only one of their contacts")
	}
}

func TestCancelledAndCallLink236(t *testing.T) {
	if !cancelledErr(errors.New("context canceled")) || !cancelledErr(errors.New("Post: context deadline exceeded")) || cancelledErr(errors.New("401 unauthorized")) {
		t.Fatal("cancelled turns are recognised from the text too")
	}
	id := reserveCallID("default", "Jimmy Test")
	reserveCallID("meta", "Jimmy Test") // an animation pick afterwards
	if lastDialogueCallFor("Jimmy Test") != id {
		t.Fatal("the line links to the dialogue call, never the meta call")
	}
}

func TestNoFullScreenNotices236(t *testing.T) {
	got := make(chan int, 1)
	gameUIx(UIChoice, "X", "Y", 5, []string{"Yes", "No"}, "", func(i int) { got <- i }, false)
	select {
	case i := <-got:
		if i != -1 {
			t.Fatal("a choice panel is never shown (no answer)")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the caller hears no answer")
	}
	for _, k := range []string{"banner", "big"} {
		if noticeStyleOK(k) {
			t.Fatalf("%s isn't a notice style any more", k)
		}
	}
}

func TestHeartsVoiceAnswer236(t *testing.T) {
	ps := biz236People(t, '=', "Holly Heart")
	n := npcSnapshot(ps[0].Key)
	yes := false
	heartsAskOpen(n, "be together for real", "being together", func() { yes = true })
	if heartsAnswer(n.Key, "hmm let me think") {
		t.Fatal("not an answer")
	}
	if !heartsAnswer(n.Key, "Yes, I'd love that") || !yes {
		t.Fatal("a spoken yes answers it")
	}
}

func TestPriceParse236(t *testing.T) {
	for in, want := range map[string]int{"2400000": 2400000, "2.4e+06": 2400000, "2,400,000": 2400000, "$85,000": 85000, "85k": 85000, "$2.4 million": 2400000} {
		if got := parsePrice(in); got != want {
			t.Fatalf("%q: %d", in, got)
		}
	}
}

// accepting with more money than asked and the money right there closes the sale at the agreed price
func TestAcceptWithCash236(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Rack Test Bakery", 5600, 5600)
	ps := biz236People(t, '>', "Tara Seller")
	biz236Bind(t, b.OwnerID, ps[0])
	seller := npcSnapshot(ps[0].Key)
	v := businessValue(b, p, false)
	a, err := offerBusinessForSale(seller, v, false)
	if err != nil {
		t.Fatal(err)
	}
	pm := biz236Money(t, payDone)
	if bizOfferHeard(seller.Key, "how about $1,000?") {
		t.Fatal("a lower counter-offer is no yes")
	}
	if !bizOfferHeard(seller.Key, "deal, we have the 4 million in cash right here.") {
		t.Fatal("a yes with the money")
	}
	// (2.4.2) the pop-up's Purchase closes it at the agreed price; no money taken for now
	if err := purchaseConfirmed(a.ID); err != nil {
		t.Fatal(err)
	}
	done := biz236Wait(t, a.ID, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified })
	if pm.calls.Load() != 0 || done.Transaction.Amount != v || !done.OnScreen {
		t.Fatalf("confirmed on screen at the agreed price, no money moved: %d calls, $%d", pm.calls.Load(), done.Transaction.Amount)
	}
	if bb, _, _ := businessByID(b.ID); bb.OwnerID != "player" {
		t.Fatal("the player's now")
	}
}

// the people on someone's World list keep their names in what they say
func TestWorldListNamesKept236(t *testing.T) {
	worldTestReset(t)
	_, b := biz236Setup(t, "Name Test Cafe", 5700, 5700)
	ps := biz236People(t, '?', "Tom Manager", "Shanelle")
	biz236Bind(t, b.ManagerID, ps[0])
	own, _ := resolveBusinessOwner(b)
	first := strings.Fields(own.Name)[0]
	withNPC(ps[1].Key, func(n *NPC) { n.Name = first }) // someone else around with the owner's first name
	worldNamesMu.Lock()
	worldNamesBy = map[string]worldNames{}
	worldNamesMu.Unlock()
	line := own.Name + " owns it. " + first + " lets me sell it."
	if got := naturalizeRefs(ps[0].Key, "player", line, false); got != line {
		t.Fatalf("the owner's name stays: %q", got)
	}
}

func TestPriceWords239(t *testing.T) {
	for in, want := range map[string]int{"The asking price is four million. Cash.": 4000000, "two point four million, lock, stock": 2400000,
		"eighty-five thousand and it's yours": 85000, "half a million": 500000, "$4 million": 4000000, "no number here": 0} {
		if got := priceSaid(in); got != want {
			t.Fatalf("%q: %d", in, got)
		}
	}
}

// a price said for the business (no action) is the offer, and "I have the cash" closes it
func TestSpokenOffer239(t *testing.T) {
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Spoken Test Cafe", 5800, 5800)
	ps := biz236People(t, '@', "Randy Seller")
	biz236Bind(t, b.OwnerID, ps[0])
	seller := npcSnapshot(ps[0].Key)
	v := businessValue(b, p, false) * 12 // well over its value: theirs to ask
	noteSaleOffer(seller, "im ready to purchase", "Fine. The asking price is "+commas(v)+" dollars, cash.")
	noteSaleOffer(seller, "im ready to purchase", "The asking price is $"+commas(v)+". Cash. No contingencies.")
	if !businessOfferOpen(seller) {
		t.Fatal("the spoken price is an offer")
	}
	pm := biz236Money(t, payDone)
	if !bizOfferHeard(seller.Key, "i have the full cash. $"+commas(v)) {
		t.Fatal("yes with the money")
	}
	wrMu.Lock()
	var id string
	for k, a := range wr.Acquisitions {
		if a.BusinessID == b.ID {
			id = k
		}
	}
	wrMu.Unlock()
	if err := purchaseConfirmed(id); err != nil { // (2.4.2) Purchase on the pop-up
		t.Fatal(err)
	}
	biz236Wait(t, id, func(x WRAcquisition) bool { return x.Status == "completed" })
	if pm.calls.Load() != 0 {
		t.Fatal("no money moved for now")
	}
}

// (2.4.2) Cancel on the pop-up turns the offer down
func TestPurchaseCancel242(t *testing.T) {
	worldTestReset(t)
	p, b := biz236Setup(t, "Cancel Test Shop", 5900, 5900)
	ps := biz236People(t, '#', "Cara Seller")
	biz236Bind(t, b.OwnerID, ps[0])
	a, err := offerBusinessForSale(npcSnapshot(ps[0].Key), businessValue(b, p, false), false)
	if err != nil {
		t.Fatal(err)
	}
	purchaseCancelled(a.ID)
	if businessOfferOpen(npcSnapshot(ps[0].Key)) {
		t.Fatal("cancelled: no offer open")
	}
	if err := purchaseConfirmed(a.ID); err == nil {
		t.Fatal("a cancelled offer can't be bought")
	}
}

func TestTopicPlayerRaisedLater239(t *testing.T) {
	o := &QuestObjective{Type: "SpeakToNPC", Params: map[string]any{"topic": "the zoning request", "requirePlayerInitiation": true, "requiredIntent": "request_payment"}}
	sg := qSig{Outcomes: map[string]bool{"TopicIntroduced": true, "TopicAcknowledged": true}, RaisedBy: "npc"}
	if ok, _ := topicStepDone(o, sg); ok {
		t.Fatal("they raised it, you never did")
	}
	sg.PlayerRaised = true
	if ok, why := topicStepDone(o, sg); !ok {
		t.Fatal("you asked about it later: done", why)
	}
}
