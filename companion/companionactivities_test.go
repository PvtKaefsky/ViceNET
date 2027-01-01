package main

import (
	"strings"
	"testing"
	"time"
)

func TestActivitiesMenu258(t *testing.T) {
	all := func(string) bool { return true }
	for _, p := range []string{menuMingle, menuSandbox, menuMakePlan, menuInvite} {
		if !isCompanionActivityPick(p) || companionActivityActionNames[p] == "" || companionActivityRequests[p] == "" {
			t.Errorf("%s: not a full activity choice", p)
		}
	}
	if isCompanionActivityPick("Grab the Loot") || isCompanionActivityPick(menuBack) {
		t.Error("not an activity")
	}
	// in a car: Make a Plan and Invite Friend stay, Mingle and Sandbox (on foot only) don't
	if got := strings.Join(menuCarPageFor(menuActivities, menuPage(menuActivities, true, false, all)), "|"); got != "||Make a Plan|Invite Friend|Back" {
		t.Error(got)
	}
	// the old loot orders keep their ids (F3, the API, saves) but aren't on a menu page
	for _, l := range menuOrderPages {
		for _, o := range l {
			if o == OrderGrabLoot || o == OrderStoreBags || o == OrderDriveToFence {
				t.Error("a loot order is still in the menu")
			}
		}
	}
	if orderLabel[OrderGrabLoot] == "" || orderLabel[OrderMingle] != "Mingle" || orderLabel[OrderSandbox] != "Sandbox" {
		t.Error("order labels")
	}
	if actionByName("Mingle") == nil || actionByName("Sandbox") == nil {
		t.Fatal("Mingle / Sandbox are not AI actions")
	}
}

func TestActivityClaimOnce258(t *testing.T) {
	if !claimCompanionActivityExecution("car-test-1") {
		t.Fatal("first claim refused")
	}
	for i := 0; i < 3; i++ {
		if claimCompanionActivityExecution("car-test-1") {
			t.Fatal("the same request ran twice")
		}
	}
	if claimCompanionActivityExecution("") {
		t.Error("an empty request id claimed")
	}
}

func TestActivityAcknowledgment258(t *testing.T) {
	u := &utterance{started: make(chan struct{}), done: make(chan struct{})}
	close(u.started)
	if !waitActivityAcknowledgment(u, time.Now().Add(time.Second)) {
		t.Error("a played answer not counted")
	}
	d := &utterance{started: make(chan struct{}), done: make(chan struct{})}
	d.dropped.Store(true)
	close(d.started)
	if waitActivityAcknowledgment(d, time.Now().Add(time.Second)) {
		t.Error("a dropped answer counted")
	}
	w := &utterance{started: make(chan struct{}), done: make(chan struct{})}
	if waitActivityAcknowledgment(w, time.Now().Add(50*time.Millisecond)) || waitActivityAcknowledgment(nil, time.Now().Add(time.Second)) {
		t.Error("an answer never played counted")
	}
}

func TestActivityDecide258(t *testing.T) {
	n := NPC{Key: "vn:decide", Name: "Dee"}
	ming := &CompanionActivityRequest{ID: "r1", Activity: menuMingle, ExpectedAction: "Mingle"}
	if a, _ := activityDecide(ming, n, "Sure, I'm gonna see who's around. I'll catch up with you.", "", nil); a != "Mingle" {
		t.Errorf("a clear yes without ACTION: %q", a)
	}
	if a, _ := activityDecide(ming, n, "Nah, I'd rather stay with you.", "Mingle", nil); a != "" {
		t.Error("a no started it")
	}
	if a, _ := activityDecide(ming, n, "Hmm. Maybe.", "", nil); a != "" {
		t.Error("an unclear answer started it")
	}
	if a, _ := activityDecide(ming, n, "Okay, I'll go.", "AttackPlayer", nil); a != "Mingle" {
		t.Errorf("another action wasn't set aside: %q", a)
	}
	_, p := activityDecide(ming, n, "Sure thing.", "Mingle", map[string]string{"duration": "3", "_forced": "1"})
	if p["_forced"] != "" || p["duration"] != "3" {
		t.Errorf("trusted params from the model: %v", p)
	}
	inv := &CompanionActivityRequest{ID: "r2", Activity: menuInvite, ExpectedAction: "BringFriend"}
	if a, _ := activityDecide(inv, n, "Let me call Zorblax.", "", nil); a != "" {
		t.Error("an invite with nobody they know")
	}
	if a, p := activityDecide(inv, n, "Let me call Alicia.", "BringFriend", map[string]string{"name": "Alicia"}); a != "BringFriend" || p["name"] != "Alicia" {
		t.Error("the friend they named")
	}
	plan := &CompanionActivityRequest{ID: "r3", Activity: menuMakePlan, ExpectedAction: "PlanHangout"}
	if a, _ := activityDecide(plan, n, "I'm good, honestly.", "", nil); a != "" {
		t.Error("a plan out of no proposal")
	}
	if a, _ := activityDecide(plan, n, "Why don't we grab something to eat and head to the beach?", "", nil); a != "PlanHangout" {
		t.Error("a proposal in words wasn't kept")
	}
}

func TestCanStartActivity258(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Act Mia", "1048f469dbfdc701", true, true)
	n := npcSnapshot(a.Key)
	setWorld(snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1}))
	if err := canStartCompanionActivity(currentWorld(), n, OrderMingle); err != nil {
		t.Fatalf("on foot, calm: %v", err)
	}
	setWorld(snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1, Veh: true}))
	if canStartCompanionActivity(currentWorld(), n, OrderSandbox) == nil {
		t.Error("from a car")
	}
	setWorld(snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1, Combat: true}))
	if canStartCompanionActivity(currentWorld(), n, OrderMingle) == nil {
		t.Error("in a fight")
	}
	n.Following, n.Guard = false, false
	if canStartCompanionActivity(currentWorld(), n, OrderMingle) == nil {
		t.Error("not a companion")
	}
}

func TestActivityRequestStill258(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Act Ray", "1048f469dbfdc702", true, true)
	n := npcSnapshot(a.Key)
	setWorld(snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1}))
	req, err := newCompanionActivityRequest(n, menuMingle, "Mingle")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := activityRequestStill(&req); err != nil {
		t.Fatalf("the same person: %v", err)
	}
	other := req
	other.EntityGeneration++
	if _, err := activityRequestStill(&other); err == nil {
		t.Error("a replaced body took the request")
	}
	other = req
	other.EntityID = "someone-else"
	if _, err := activityRequestStill(&other); err == nil {
		t.Error("a reused handle took the request")
	}
}

func TestActivityTargetsShared258(t *testing.T) {
	a := &CompanionActivityState{OrderID: "o-a", CompanionKey: "vn:a", stop: make(chan struct{}), RecentTargets: map[string]time.Time{}, RecentActions: map[string]time.Time{}}
	b := &CompanionActivityState{OrderID: "o-b", CompanionKey: "vn:b", stop: make(chan struct{}), RecentTargets: map[string]time.Time{}, RecentActions: map[string]time.Time{}}
	actStMu.Lock()
	actStates[a.OrderID], actStates[b.OrderID] = a, b
	actStMu.Unlock()
	defer func() {
		a.close()
		b.close()
		actStMu.Lock()
		delete(actStates, "o-a")
		delete(actStates, "o-b")
		actStMu.Unlock()
	}()
	if !reserveActivityTarget(a, "stranger") {
		t.Fatal("first companion refused")
	}
	if reserveActivityTarget(b, "stranger") {
		t.Error("two companions on the same person")
	}
	a.close() // released: the person is free again
	if !reserveActivityTarget(b, "stranger") {
		t.Error("still held after the first one ended")
	}
}

func TestMingleCandidates258(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Act Lou", "1048f469dbfdc703", true, true)
	n := npcSnapshot(a.Key)
	s := snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200},
		Ped{ID: "free-1", Human: true, HP: 200, X: 5},
		Ped{ID: "rude-1", Human: true, HP: 200, X: 6},
		Ped{ID: "car-1", Human: true, HP: 200, X: 4, Veh: true},
		Ped{ID: "far-1", Human: true, HP: 200, X: 200})
	setWorld(s)
	st := &CompanionActivityState{OrderID: "o-c", CompanionKey: n.Key, RecentTargets: map[string]time.Time{"rude-1": time.Now()}, RecentActions: map[string]time.Time{}, stop: make(chan struct{})}
	var ids []string
	for _, c := range mingleCandidates(s, n, st) {
		ids = append(ids, c.EntityID)
	}
	if strings.Join(ids, ",") != "free-1" {
		t.Errorf("candidates: %v (someone who turned them away, in a car or far off must not be one)", ids)
	}
}

func TestSandboxNoRepeat258(t *testing.T) {
	n := NPC{Key: "vn:sb", Name: "Sam"}
	st := &CompanionActivityState{OrderID: "o-s", RecentActions: map[string]time.Time{}}
	seat := SandboxOpportunity{ID: "L:seat", Kind: "rest"}
	do := SandboxOpportunity{ID: "L:lean", Kind: "local_activity"}
	before := scoreSandboxOpportunity(n, st, Ped{}, seat)
	st.RecentActions[seat.ID] = time.Now()
	st.CurrentKind = "rest"
	if after := scoreSandboxOpportunity(n, st, Ped{}, seat); after >= before-0.5 {
		t.Errorf("the same thing again isn't pushed down: %.2f -> %.2f", before, after)
	}
	seat.Score, do.Score = scoreSandboxOpportunity(n, st, Ped{}, seat), scoreSandboxOpportunity(n, st, Ped{}, do)
	if c, ok := chooseSandboxOpportunity(n, st, []SandboxOpportunity{seat, do}); !ok || c.ID != do.ID {
		t.Error("chose the thing just done")
	}
}

func TestPackageOwned258(t *testing.T) {
	registerPackage("pkg-owned-1", CompanionOrderPackage, 45, 0, false, "none", "player", "ord-new")
	defer unregisterPackage("pkg-owned-1", CompanionOrderPackage)
	if unregisterPackageOwned("pkg-owned-1", CompanionOrderPackage, "ord-old") {
		t.Error("an older order took a newer order's package away")
	}
	if !hasPackage("pkg-owned-1", CompanionOrderPackage) {
		t.Fatal("package gone")
	}
	if !unregisterPackageOwned("pkg-owned-1", CompanionOrderPackage, "ord-new") {
		t.Error("its own order couldn't remove it")
	}
}

func TestActivityNoteReachesPrompt258(t *testing.T) {
	data := map[string]any{"ActivityAsk": "## asked\nnote"}
	if !strings.Contains(withMenuAsk(data, "user part"), "note") {
		t.Error("the activity note isn't in the prompt")
	}
	data["Combat"] = true
	if !strings.Contains(withMenuAsk(data, "user part"), "note") {
		t.Error("lost in a fight-flagged prompt")
	}
}

func TestCopArrestLine258(t *testing.T) {
	for _, l := range []string{"Tell him I'm arresting a hit-and-run piece of shit. Now, hands on the car.", "I'm still a cop, and you're still under arrest.",
		"Get in the car. We're going to the station.", "You're under arrest."} {
		if !copArrestLine(l) {
			t.Errorf("not an arrest: %q", l)
		}
	}
	for _, l := range []string{"I'm not arresting you, relax.", "Keep it up and I'll arrest you.", "Nice day, huh?", "Do that again or I'll take you in."} {
		if copArrestLine(l) {
			t.Errorf("an arrest: %q", l)
		}
	}
	if !copCallInOnce("cop-1") || copCallInOnce("cop-1") {
		t.Error("one call-in per cop at a time")
	}
}

func TestGunDirect258(t *testing.T) {
	for _, w := range []string{gameSaysNo, "it didn't change hands", "not in a vehicle"} {
		if !gunDirectAfter(w) {
			t.Errorf("%q: no straight move", w)
		}
	}
	for _, w := range []string{onlyPistolWhy, sameGunWhy, handBusyWhy, "they have no gun"} {
		if gunDirectAfter(w) {
			t.Errorf("%q: a straight move around the game's rule", w)
		}
	}
	all := func(string) bool { return true }
	if got := strings.Join(menuCarPageFor(menuTakes, menuPage(menuTakes, true, false, all)), "|"); got != "Take Weapon|Take Bag|||Back" {
		t.Errorf("Take... in a car: %s", got)
	}
	if got := strings.Join(menuCarPageFor(menuGives, menuPage(menuGives, true, false, all)), "|"); got != "Give Weapon||||Back" {
		t.Errorf("Give... in a car: %s", got)
	}
}

// (2.5.8) Take the Wheel whether or not someone is in a car
func TestTakeWheelFromASeat258(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Seat Santi", "1048f469dbfdc704", true, true)
	n := npcSnapshot(a.Key)
	carViewMu.Lock()
	was := lastCarID
	lastCarID = "car-mine"
	carViewMu.Unlock()
	defer func() { carViewMu.Lock(); lastCarID = was; carViewMu.Unlock() }()
	worldMu.Lock()
	wasConn, wasAt := connected, lastSnapAt
	connected, lastSnapAt = true, time.Now().Add(time.Hour)
	worldMu.Unlock()
	defer func() { worldMu.Lock(); connected, lastSnapAt = wasConn, wasAt; worldMu.Unlock() }()
	s := snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 2, Veh: true, Vid: "car-mine"})
	s.Vehs = []VehInfo{{ID: "car-mine", X: 2}}
	setWorld(s)
	if err := validateCompanionOrder(n, OrderTakeWheel, OrderParameters{}); err != nil {
		t.Errorf("a passenger in your car, you outside: %v", err)
	}
	s2 := snap(Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 2})
	s2.Player.Veh, s2.Player.Drv = true, true
	setWorld(s2)
	if err := validateCompanionOrder(n, OrderTakeWheel, OrderParameters{}); err != nil {
		t.Errorf("you driving, them on foot: %v", err)
	}
}
