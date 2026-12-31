package main

import (
	"strings"
	"testing"
	"time"
)

// a body ViceNet spawned for a persistent person this game session never becomes a stranger with a new name
func TestV253SpawnedBodyNeverANewPerson(t *testing.T) {
	g := lifeGame(t)
	gameSess.Store("gs-253")
	t.Cleanup(func() { gameSess.Store("") })
	a := lifePerson(t, g, "Sandra Fernandez", "307fdbb5e2d7b09b", true, false)
	ent := g.body(a.VNID, "307fdbb5e2d7b09b")
	noteSpawned(ent, a.Key, "op-1")
	s := &Snapshot{Player: Player{ID: "player", X: 100, Y: 100}, Peds: []Ped{{ID: ent, Human: true, MK: "307fdbb5e2d7b09b", X: 101, Y: 100, Follower: true}}}
	setWorld(s)
	observeNPCs(s)
	if cur, _ := personaByKey(a.Key); cur.ID != ent {
		t.Fatalf("their own body wasn't bound back to them: %q", cur.ID)
	}
	npcMu.Lock()
	k := byEntity[ent]
	strays := 0
	for _, n := range npcs {
		if n.ID == ent && n.Key != a.Key {
			strays++
		}
	}
	npcMu.Unlock()
	if k != a.Key || strays != 0 {
		t.Fatalf("a second record on her body: %q, %d", k, strays)
	}
	// a second body spawned for her while she has one: no record of its own
	extra := g.body(a.VNID, "307fdbb5e2d7b09b")
	noteSpawned(extra, a.Key, "op-2")
	s.Peds = append(s.Peds, Ped{ID: extra, Human: true, MK: "307fdbb5e2d7b09b", X: 102, Y: 100})
	setWorld(s)
	observeNPCs(s)
	if n := getNPC(extra); n != nil {
		t.Fatalf("the extra body got a record: %s", n.Name)
	}
	npcMu.Lock()
	_, has := byEntity[extra]
	npcMu.Unlock()
	if has {
		t.Fatal("the extra body was mapped to somebody")
	}
}

// two real people with the same model and the same outfit stay two people: shown as a possible visual duplicate only
func TestV253SameModelSameOutfitAreTwoPeople(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Sandra Fernandez", "307fdbb5e2d7b09b", true, true)
	b := lifePerson(t, g, "Courtney Holloway", "307fdbb5e2d7b09b", true, true)
	withNPC(a.Key, func(n *NPC) { n.Outfit, n.OutfitMK = "fb17712d3e918944040401ff", n.ModelKey })
	withNPC(b.Key, func(n *NPC) { n.Outfit, n.OutfitMK = "988216aa3e918944040401ff", n.ModelKey })
	for _, d := range findDuplicates() {
		if d.Dup.Key == a.Key || d.Dup.Key == b.Key {
			t.Fatal("a look-alike was taken for a duplicate")
		}
	}
	found := false
	for _, c := range scanPersistentIdentityConflicts() {
		if c.Class == "possible_visual_duplicate" && strings.Contains(strings.Join(c.Names, ","), "Sandra") {
			found = !c.AutoFix
		}
		if c.Class != "possible_visual_duplicate" && strings.Contains(strings.Join(c.Names, ","), "Courtney") {
			t.Fatalf("classed as %s", c.Class)
		}
	}
	if !found {
		t.Fatal("the look-alikes aren't shown for review")
	}
	if reconcileDuplicates() != 0 {
		t.Fatal("a look-alike was removed")
	}
	if _, ok := personaByKey(b.Key); !ok {
		t.Fatal("Courtney is gone")
	}
}

// while the session check runs, nobody new is recorded; after it (or 20 s), as before
func TestV253NoNewRecordsWhileReconciling(t *testing.T) {
	g := lifeGame(t)
	_ = g
	t.Cleanup(func() { setIdentState(IdentOffline) })
	setIdentState(IdentHandshaking)
	s := &Snapshot{Player: Player{ID: "player", X: 100, Y: 100}, Peds: []Ped{{ID: "f0f0f0f0f0f0f0f0f0f0f0f0f0f0f253", Human: true, MK: "1111", X: 103, Y: 100}}}
	setWorld(s)
	observeNPCs(s)
	if n := getNPC("f0f0f0f0f0f0f0f0f0f0f0f0f0f0f253"); n != nil {
		t.Fatal("a new person was made during the handshake")
	}
	completeIdentityReconciliation()
	observeNPCs(s)
	if n := getNPC("f0f0f0f0f0f0f0f0f0f0f0f0f0f0f253"); n == nil {
		t.Fatal("nobody new after the session check")
	}
	npcMu.Lock()
	if k, ok := byEntity["f0f0f0f0f0f0f0f0f0f0f0f0f0f0f253"]; ok {
		delete(npcs, k)
		delete(byEntity, "f0f0f0f0f0f0f0f0f0f0f0f0f0f0f253")
	}
	npcMu.Unlock()
	setIdentState(IdentDisconnected)
	if identityReconciliationReady() {
		t.Fatal("records made from a game that went away")
	}
}

// existence: only the game saying so is "absent"; no answer is unknown
func TestV253ExistenceStates(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	if st, _ := queryEntityExistence(a.Key, a.ID, entityGenOf(a.Key)); st != EntityPresent {
		t.Fatal(st)
	}
	g.mu.Lock()
	g.noAnswer = true
	g.mu.Unlock()
	if st, _ := queryEntityExistence(a.Key, a.ID, entityGenOf(a.Key)); st != EntityUnknown {
		t.Fatal(st)
	}
	g.mu.Lock()
	g.noAnswer = false
	g.ents[a.ID].mk = "2222"
	g.mu.Unlock()
	if st, _ := queryEntityExistence(a.Key, a.ID, entityGenOf(a.Key)); st != EntityAbsent {
		t.Fatal("another model is not her", st)
	}
	g.kill(a.ID)
	if st, _ := queryEntityExistence(a.Key, a.ID, entityGenOf(a.Key)); st != EntityAbsent {
		t.Fatal(st)
	}
	if st, _ := queryEntityExistence(a.Key, a.ID, entityGenOf(a.Key)+1); st != EntityUnknown {
		t.Fatal("a stale generation is unknown", st)
	}
	if !sameVerifiedModel("00ABC", "abc") || sameVerifiedModel("", "") || sameVerifiedModel("0000", "0") || modelDiffers("", "abc") || !modelDiffers("abd", "abc") {
		t.Fatal("model checks")
	}
}

// a spawn the game hasn't answered stays reserved, however long it takes
func TestV253PendingSpawnStaysReserved(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	lifeMu.Lock()
	lives[a.Key] = &lifeRec{State: LifeSpawning, Op: "x.1", Since: time.Now().Add(-10 * time.Minute), Pending: true}
	lifeMu.Unlock()
	if _, busy := spawnBlocked(a.Key); !busy {
		t.Fatal("a timed-out spawn was freed after 10 minutes")
	}
	if _, err := recallPersonaNow(a.VNID, false); err == nil || g.spawns[a.VNID] != 0 {
		t.Fatalf("spawned again while one is unresolved: %v, %d", err, g.spawns[a.VNID])
	}
}

// a body that is someone else's in the reverse map isn't linked, even when the record already says it
func TestV253LinkChecksReverseOwner(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	b := lifePerson(t, g, "Lucia Aguilar", "1048f469dbfdc103", true, false)
	withNPC(b.Key, func(n *NPC) { n.ID = a.ID })
	if linkEntity(b.Key, a.ID) {
		t.Fatal("Lucia linked to Tasha's body")
	}
	npcMu.Lock()
	k := byEntity[a.ID]
	npcMu.Unlock()
	if k != a.Key {
		t.Fatal("Tasha's body was taken over")
	}
	withNPC(b.Key, func(n *NPC) { n.ID = "" })
}

// the outfit they really wear is read back and logged
func TestV253OutfitVerified(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Sandra Fernandez", "307fdbb5e2d7b09b", true, true)
	old := lcReadOutfit
	t.Cleanup(func() { lcReadOutfit = old })
	lcReadOutfit = func(string) (string, bool) { return "988216aa3e918944040401ff", true }
	verifyRestoredOutfit(a.Key, a.ID, "fb17712d3e918944040401ff")
	outfitChkMu.Lock()
	c := outfitChks[a.Key]
	outfitChkMu.Unlock()
	if c.Match || c.Wearing != "988216aa3e918944040401ff" {
		t.Fatalf("%+v", c)
	}
	lcReadOutfit = func(string) (string, bool) { return "fb17712d3e918944040401ff", true }
	verifyRestoredOutfit(a.Key, a.ID, "FB17712D3E918944040401FF")
	outfitChkMu.Lock()
	c = outfitChks[a.Key]
	outfitChkMu.Unlock()
	if !c.Match {
		t.Fatalf("%+v", c)
	}
}

// orders: what can't be done says why and does nothing; your own car is never sold; one car, one order
func TestV253OrdersRefuseHonestly(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	stranger := lifePerson(t, g, "Lucia Aguilar", "aaaa469dbfdc1000", false, true)
	for _, typ := range []string{OrderGrabLoot, OrderStoreBags, OrderDriveToFence, OrderOrderMyCar, OrderSellCar} {
		if _, err := startCompanionOrder(a.Key, typ, OrderParameters{Source: "api"}); err == nil {
			t.Fatalf("%s was started", typ)
		}
		if isCompanionOnOrder(a.Key) {
			t.Fatalf("%s left an order running", typ)
		}
	}
	carViewMu.Lock()
	oldCar := lastCarID
	lastCarID = "car-mine"
	carViewMu.Unlock()
	t.Cleanup(func() { carViewMu.Lock(); lastCarID = oldCar; carViewMu.Unlock() })
	if err := validateStolenVehicleSale("car-mine"); err == nil || !strings.Contains(err.Error(), "your own car") {
		t.Fatalf("your car: %v", err)
	}
	if _, err := startCompanionOrder(a.Key, OrderSellCar, OrderParameters{Vehicle: "car-mine"}); err == nil || !strings.Contains(err.Error(), "never sold") {
		t.Fatalf("your car offered for sale: %v", err)
	}
	if _, err := startCompanionOrder(stranger.Key, OrderComeBack, OrderParameters{}); err == nil {
		t.Fatal("an order for somebody who isn't with you")
	}
	av := availableCompanionOrders(a.Key)
	if len(av) != len(orderTypes) {
		t.Fatal(len(av))
	}
	for _, x := range av {
		if _, bad := unsupportedWhy[x.Type]; bad && (x.Available || x.Why == "") {
			t.Fatalf("%s offered as possible", x.Type)
		}
	}
	// one car, one order at a time
	if !reserveOrderResource("o-1", "veh:car-x") {
		t.Fatal("reserve")
	}
	ordMu.Lock()
	ordLoadLocked()
	ordActive["k-o1"] = &CompanionOrder{ID: "o-1", CompanionKey: "k-o1"}
	ordMu.Unlock()
	if reserveOrderResource("o-2", "veh:car-x") {
		t.Fatal("two companions on one car")
	}
	ordMu.Lock()
	delete(ordActive, "k-o1")
	releaseOrderResourcesLocked("o-1")
	ordMu.Unlock()
	if !reserveOrderResource("o-2", "veh:car-x") {
		t.Fatal("the car wasn't let go")
	}
	releaseOrderResource("o-2", "veh:car-x")
}

// an order started, then Come Back to Me: the first ends (cancelled), they come back, nothing is left running
func TestV253ComeBackEndsTheOrder(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	// a body id of its own (the fake game's ids start again in every test, and earlier tests' goroutines may still
	// look at theirs)
	uid := "c0ffee00c0ffee00c0ffee00c0ff2530"
	g.mu.Lock()
	g.ents[uid] = &fakeBody{mk: a.ModelKey, owner: a.VNID, alive: true}
	g.mu.Unlock()
	withNPC(a.Key, func(n *NPC) { n.ID = uid })
	npcMu.Lock()
	byEntity[uid] = a.Key
	npcMu.Unlock()
	a.ID = uid
	s := &Snapshot{Player: Player{ID: "player", X: 100, Y: 100}, Peds: []Ped{{ID: a.ID, Human: true, MK: a.ModelKey, X: 101, Y: 100, Follower: true}}}
	setWorld(s)
	o, err := startCompanionOrder(a.Key, OrderFollowByCar, OrderParameters{Source: "f3"})
	if err != nil {
		t.Fatal(err)
	}
	if cur, ok := getCompanionOrder(a.VNID); !ok || cur.ID != o.ID || cur.CompanionVNID != a.VNID {
		t.Fatal("the order isn't theirs by VNID")
	}
	b, err := startCompanionOrder(a.VNID, OrderComeBack, OrderParameters{Source: "menu"})
	if err != nil {
		t.Fatal(err)
	}
	ordMu.Lock()
	cancelled := false
	for _, h := range ordHistory {
		if h.ID == o.ID && h.State == OrdCanceled {
			cancelled = true
		}
	}
	ordMu.Unlock()
	if !cancelled {
		t.Fatal("the first order wasn't cancelled")
	}
	for i := 0; i < 20 && isCompanionOnOrder(a.Key); i++ {
		time.Sleep(200 * time.Millisecond)
	}
	if isCompanionOnOrder(a.Key) {
		cur, _ := getCompanionOrder(a.Key)
		t.Fatalf("still on %s (%s)", cur.Type, cur.Phase)
	}
	if carFollowing(a.Key) {
		t.Fatal("still following by car")
	}
	ordMu.Lock()
	done, got := false, ""
	for _, h := range ordHistory {
		if h.ID == b.ID {
			done, got = h.State == OrdDone, h.State+": "+h.FailureReason+h.Result
		}
	}
	ordMu.Unlock()
	if !done {
		t.Fatal("Come Back to Me didn't complete with them beside you: " + got)
	}
	if cur, _ := personaByKey(a.Key); !cur.Following {
		t.Fatal("no longer a companion after the order")
	}
}

// family: removed all at once or one relative, and not thought up again afterwards
func TestV253RemoveFamily(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Rosa Delgado", "1048f469dbfdc103", false, false)
	b := lifePerson(t, g, "Tomas Delgado", "1048f469dbfdc104", false, false)
	withNPC(a.Key, func(n *NPC) { n.Age = 30 })
	if _, err := setBond(npcSnapshot(a.Key), npcSnapshot(b.Key), "sibling", "", "", "test"); err != nil {
		t.Fatal(err)
	}
	ensureFamily([]NPC{npcSnapshot(a.Key)})
	fam := func() (int, int) {
		gc := 0
		for _, c := range gcFor(a.Key) {
			if c.Kind == "family" {
				gc++
			}
		}
		return gc, len(familyBonds(a.Key))
	}
	gc, bonds := fam()
	if gc == 0 || bonds != 1 {
		t.Fatalf("setup: %d thought-up, %d real", gc, bonds)
	}
	one := ""
	for _, c := range gcFor(a.Key) {
		if c.Kind == "family" {
			one = c.ID
			break
		}
	}
	if removeFamily(npcSnapshot(a.Key), one) != 1 {
		t.Fatal("one relative")
	}
	ensureFamily([]NPC{npcSnapshot(a.Key)})
	if g2, _ := fam(); g2 != gc-1 {
		t.Fatalf("refilled after removing one: %d -> %d", gc, g2)
	}
	removeFamily(npcSnapshot(a.Key), "")
	ensureFamily([]NPC{npcSnapshot(a.Key)})
	if g3, b3 := fam(); g3 != 0 || b3 != 0 {
		t.Fatalf("still %d thought-up, %d real", g3, b3)
	}
	if _, ok := personaByKey(b.Key); !ok {
		t.Fatal("the real brother was deleted")
	}
}
