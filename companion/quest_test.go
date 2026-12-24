package main

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// (2.2.5) quests, phase 1: offer, Accept / Deny / Deny (Silent), steps checked against the snapshot, one payment,
// expiry, restart.
func questTestWorld(t *testing.T) (*Snapshot, NPC) {
	t.Helper()
	cfgMu.Lock()
	old := cfg
	c := *cfg
	c.QuestsEnabled, c.QuestAutoTrack, c.QuestMaxPending, c.QuestMaxActive, c.QuestAllowMultipleActive, c.MemorySummaries = true, false, 10, 5, true, false
	cfg = &c
	cfgMu.Unlock()
	t.Cleanup(func() { cfgMu.Lock(); cfg = old; cfgMu.Unlock() })
	p := Ped{ID: strings.Repeat("7", 32), Human: true, HP: 200, X: 5, MK: "7777777777777777"}
	s := snap(p)
	s.Clock.M = 0
	setWorld(s)
	observeNPCs(s)
	if _, err := persistNPC(p.ID, "gave their number"); err != nil {
		t.Fatal(err)
	}
	setContact(p.ID)
	return s, npcSnapshot(p.ID)
}

func changedWorld(s *Snapshot, change func(*Snapshot)) *Snapshot {
	c := *s
	c.Peds = slices.Clone(s.Peds)
	change(&c)
	setWorld(&c)
	return &c
}

func newTestQuest(n NPC, money int) *Quest {
	return &Quest{Title: "Stranded", GiverID: n.VNID, Summary: "come get me",
		Locations: map[string]*QuestLocation{"pickup": {X: 300, Y: 300, Label: "the pier"}},
		Objectives: []*QuestObjective{
			{Type: "GoToLocation", Params: map[string]any{"locationKey": "pickup", "radius": 25.0}},
			{Type: "WaitForDuration", Params: map[string]any{"minutes": 5.0}},
		},
		Rewards: QuestReward{Money: money}, OfferDurationGameMinutes: 60}
}

func TestQuestValidation(t *testing.T) {
	_, n := questTestWorld(t)
	q := newTestQuest(n, 0)
	q.Objectives = append(q.Objectives, &QuestObjective{Type: "TakePhoto"})
	if _, err := createQuest(q, "test"); err == nil || !strings.Contains(err.Error(), "phase 6") {
		t.Fatal("a later phase's step must be refused:", err)
	}
	q = newTestQuest(n, 0)
	q.Objectives[0].Params["locationKey"] = "nowhere"
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("an unknown location must be refused")
	}
	q = newTestQuest(n, 0)
	q.Objectives = append(q.Objectives, &QuestObjective{Type: "MadeUp"})
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("an unknown step must be refused")
	}
	q = newTestQuest(n, 0)
	q.GiverID = "vn-9999"
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("an unknown giver must be refused")
	}
	q = newTestQuest(n, 0)
	q.Rewards.Money = 99999999
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("a reward over the limit must be refused")
	}
}

func TestQuestAcceptRunPay(t *testing.T) {
	s, n := questTestWorld(t)
	money := 0
	if pocketCash(n.Key) >= 20 {
		money = 20
	}
	c, err := createQuest(newTestQuest(n, money), "test")
	if err != nil || c.Status != QDraft {
		t.Fatal(c.Status, err)
	}
	if _, err := decideQuest(c.ID, "accept", ""); err == nil {
		t.Fatal("a draft can't be accepted")
	}
	c, err = offerQuest(c.ID, "Can you come get me at the pier? I'll pay.")
	if err != nil || c.Status != QPending || c.MessageID == "" {
		t.Fatal(c.Status, err)
	}
	if m, q, ok := liveOfferIn(n.Key); !ok || q.ID != c.ID || m.ID != c.MessageID {
		t.Fatal("the offer text must carry the quest")
	}
	if _, err := decideQuest(c.ID, "accept", "msg_wrong"); err == nil {
		t.Fatal("another message's buttons can't answer this quest")
	}
	c, err = decideQuest(c.ID, "accept", c.MessageID)
	if err != nil || c.Status != QInProgress || c.Objectives[0].Status != ObjActive {
		t.Fatal(c.Status, err)
	}
	if _, err := decideQuest(c.ID, "accept", ""); err == nil {
		t.Fatal("accepting twice must fail")
	}
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 0 || q.Objectives[0].Progress == "" {
		t.Fatal("far away: still on the first step, with progress")
	}
	s = changedWorld(s, func(s *Snapshot) { s.Player.X, s.Player.Y = 300, 305 })
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 1 || q.Objectives[0].Status != ObjCompleted {
		t.Fatal("at the pier: the first step is done", q.Current, q.Objectives[0].Status)
	}
	questTick() // the same position again: nothing twice
	if q, _ := questCopy(c.ID); q.Current != 1 {
		t.Fatal("no double completion")
	}
	changedWorld(s, func(s *Snapshot) { s.Clock.M = 10 })
	questTick()
	q, _ := questCopy(c.ID)
	if q.Status != QCompleted {
		t.Fatal("after the wait: completed, got", q.Status)
	}
	t.Logf("reward tested: $%d", money)
	if money > 0 {
		if !q.Rewards.Paid || q.Rewards.TxID != "qtx_"+c.ID {
			t.Fatalf("paid once with its transaction id: %+v", q.Rewards)
		}
		before := pocketCash(n.Key)
		payQuest(c.ID)
		questTick()
		if pocketCash(n.Key) != before {
			t.Fatal("paid twice")
		}
	}
	if _, err := abandonQuest(c.ID); err == nil {
		t.Fatal("a finished quest can't move again")
	}
}

func TestQuestDenyAndSilent(t *testing.T) {
	_, n := questTestWorld(t)
	c, _ := createQuest(newTestQuest(n, 0), "test")
	c, _ = offerQuest(c.ID, "Need a hand tonight?")
	before := len(thread(n.Key))
	c, err := decideQuest(c.ID, "deny", "")
	if err != nil || c.Status != QDeclined || c.DecisionMode != "explicit" {
		t.Fatal(err)
	}
	th := thread(n.Key)
	if len(th) != before+1 || th[len(th)-1].From != "player" {
		t.Fatal("Deny sends your answer as a text")
	}
	if _, err := decideQuest(c.ID, "deny", ""); err == nil {
		t.Fatal("no second no")
	}
	if !strings.Contains(questOfferNote(c.ID), "said no") {
		t.Fatal(questOfferNote(c.ID))
	}
	d, _ := createQuest(newTestQuest(n, 0), "test")
	d, _ = offerQuest(d.ID, "Another one?")
	before = len(thread(n.Key))
	d, err = decideQuest(d.ID, "deny_silent", "")
	if err != nil || d.Status != QDeclined || d.DecisionMode != "silent" {
		t.Fatal(err)
	}
	if len(thread(n.Key)) != before {
		t.Fatal("Deny (Silent) sends nothing")
	}
	if note := questOfferNote(d.ID); !strings.Contains(note, "never answered") || strings.Contains(note, "silent") {
		t.Fatal("the giver only knows you never answered:", note)
	}
	if v, _ := decorators["get_quest_status"].fn([]any{d.ID}); v != "pending" {
		t.Fatal("prompts see a silent no as unanswered:", v)
	}
	if _, _, ok := liveOfferIn(n.Key); ok {
		t.Fatal("no buttons left under a declined offer")
	}
}

func TestQuestExpiryAndRestart(t *testing.T) {
	s, n := questTestWorld(t)
	c, _ := createQuest(newTestQuest(n, 0), "test")
	c, _ = offerQuest(c.ID, "Quick job?")
	e, _ := createQuest(newTestQuest(n, 0), "test")
	e, _ = offerQuest(e.ID, "And this one?")
	e, _ = decideQuest(e.ID, "deny_silent", "")
	changedWorld(s, func(s *Snapshot) { s.Clock.H++; s.Clock.M = 5 })
	questTick()
	if q, _ := questCopy(c.ID); q.Status != QExpired {
		t.Fatal("an unanswered offer runs out:", q.Status)
	}
	if _, err := decideQuest(c.ID, "accept", ""); err == nil {
		t.Fatal("an expired offer can't be accepted")
	}
	questMu.Lock()
	saveQuestsLocked()
	questMu.Unlock()
	loadQuests()
	if q, ok := questCopy(e.ID); !ok || q.DecisionMode != "silent" || q.QuietCheckGame == 0 {
		t.Fatal("kept across a restart, silent no included", q.DecisionMode, q.QuietCheckGame)
	}
	if q, _ := questCopy(c.ID); q.Status != QExpired {
		t.Fatal("expired stays expired")
	}
}

// (2.2.6) phase 2: a conversation, a ride, a report by text, each checked from what really happened.
func TestQuestPhase2Steps(t *testing.T) {
	s, n := questTestWorld(t)
	q := newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{
		{Type: "SpeakToNPC", Params: map[string]any{"exchanges": 1.0}},
		{Type: "TransportNPC", Params: map[string]any{"actorId": n.VNID, "locationKey": "pickup"}},
		{Type: "ReportBack", Params: map[string]any{"how": "text"}},
	}
	c, err := createQuest(q, "test")
	if err != nil {
		t.Fatal(err)
	}
	if c.Objectives[0].Params["actorId"] != n.VNID {
		t.Fatal("SpeakToNPC defaults to the giver")
	}
	c, _ = offerQuest(c.ID, "Need a lift.")
	if c, err = decideQuest(c.ID, "accept", c.MessageID); err != nil {
		t.Fatal(err)
	}
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 0 {
		t.Fatal("nobody talked yet")
	}
	questHeard(n.ID, "player", "hey") // their line first: not an answer to you
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 0 {
		t.Fatal("a line nobody asked for isn't a conversation")
	}
	questHeard("player", n.ID, "hey, you ready?")
	questHeard(n.ID, "player", "yeah let's go")
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 1 {
		t.Fatal("they answered you: the talk is done")
	}
	s = changedWorld(s, func(s *Snapshot) { s.Peds[0].X, s.Peds[0].Y, s.Player.X, s.Player.Y = 300, 300, 300, 300 })
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 1 {
		t.Fatal("there without riding in your car isn't a ride")
	}
	changedWorld(s, func(s *Snapshot) { s.Peds[0].Inpv = true })
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 2 {
		q, _ := questCopy(c.ID)
		t.Fatal("rode and got there: done", q.Current, q.Objectives[1].Progress)
	}
	questTexted(n.Key, "dropped you off, all good", true)
	questTick()
	if q, _ := questCopy(c.ID); q.Status != QCompleted {
		t.Fatal("reported back by text: completed, got", q.Status)
	}
}

func TestQuestPhase3Validation(t *testing.T) {
	_, n := questTestWorld(t)
	q := newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{{Type: "MakeDecision", Params: map[string]any{"options": []any{"only one"}}}}
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("a decision needs 2-4 options")
	}
	q = newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{{Type: "PersuadeNPC", Params: map[string]any{"actorId": n.VNID}}}
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("persuade needs a goal")
	}
	q = newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{{Type: "AttendEvent", Params: map[string]any{"locationKey": "pickup", "hour": 21.0}}}
	if _, err := createQuest(q, "test"); err != nil {
		t.Fatal("a valid event:", err)
	}
}

// (2.2.6) phase 3: IntelEngine's answer goes through the same checks as any quest.
func TestQuestIntelParse(t *testing.T) {
	_, n := questTestWorld(t)
	savedP := places
	places = append(append([]Place{}, places...), Place{Name: "Test Pier", X: 300, Y: 300, Category: "Nature & Landmarks"})
	defer func() { places = savedP }()
	if p := intelQuestPrompt(n); !strings.Contains(p, "STEPS THE GAME CAN CHECK") || !strings.Contains(p, "PersuadeNPC") || strings.Contains(p, "TakePhoto") {
		t.Fatal("the prompt lists only the steps the game can check")
	}
	out := `{"title":"Ride","why":"My car's in the shop and I start a shift.","offer_text":"Can you get me to work? Car's dead.","reward":0,
	 "locations":{"pier":{"place":"Test Pier"}},
	 "objectives":[{"type":"TransportNPC","params":{"actorId":"` + n.VNID + `","locationKey":"pier"}},{"type":"SpeakToNPC","params":{}}]}`
	q, offer, err := parseIntelQuest(out, n)
	if err != nil || offer == "" {
		t.Fatal(err)
	}
	if _, err := createQuest(q, "intelengine"); err != nil {
		t.Fatal("a valid IntelEngine job:", err)
	}
	if _, _, err := parseIntelQuest(`{"title":"x","offer_text":"y","objectives":[{"type":"GoToLocation"}]}`, n); err == nil {
		t.Fatal("no why: refused")
	}
	bad := `{"title":"Knock","why":"w","offer_text":"o","objectives":[{"type":"KnockOnDoor","params":{}}]}`
	q, _, _ = parseIntelQuest(bad, n)
	if _, err := createQuest(q, "intelengine"); err == nil {
		t.Fatal("a step the game can't check is refused")
	}
}

// (2.2.7) a step about a person gets the place it means; IDs never show in words.
func TestQuestStepPlaceAndIDs(t *testing.T) {
	_, n := questTestWorld(t)
	q := newTestQuest(n, 0)
	q.Locations["vault"] = &QuestLocation{X: 100, Y: 100, Label: "The Vault"}
	q.Objectives = []*QuestObjective{
		{Type: "MeetNPC", Params: map[string]any{"actorId": n.VNID}, Description: "Meet them at The Vault"},
		{Type: "GoToLocation", Params: map[string]any{"locationKey": "pickup"}},
		{Type: "SpeakToNPC", Params: map[string]any{}},
	}
	c, err := createQuest(q, "test")
	if err != nil {
		t.Fatal(err)
	}
	if k := pStr(c.Objectives[0], "locationKey"); k != "vault" {
		t.Fatal("named in the words: the Vault, got", k)
	}
	if k := pStr(c.Objectives[2], "locationKey"); k != "pickup" {
		t.Fatal("after a step that ends at the pier: the pier, got", k)
	}
	if got := stripVNIDs("Vanessa (vn-0625) hasn't shown up"); got != "Vanessa hasn't shown up" {
		t.Fatal(got)
	}
	if got := pillText("Jason, baby, quick one. Vanessa hasn't shown her face"); len([]rune(got)) > 28 {
		t.Fatal("the pill shows the first words only:", got)
	}
}

// (2.2.10) phases 4 and 5: checks against the game, money that really moves.
func TestQuestPhase45(t *testing.T) {
	s, n := questTestWorld(t)
	q := newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{{Type: "DeliverVehicle", Params: map[string]any{"locationKey": "pickup"}}}
	if _, err := createQuest(q, "test"); err == nil {
		t.Fatal("a car delivery needs the car first (AcquireVehicle)")
	}
	q = newTestQuest(n, 0)
	q.Objectives = []*QuestObjective{{Type: "LoseWantedLevel"}, {Type: "TransferMoney", Params: map[string]any{"actorId": n.VNID, "amount": 50.0}}}
	c, err := createQuest(q, "test")
	if err != nil {
		t.Fatal(err)
	}
	var paid atomic.Int64
	old := takeFromPlayer
	takeFromPlayer = func(a int) int { paid.Add(int64(a)); return payDone }
	defer func() { takeFromPlayer = old }()
	c, _ = offerQuest(c.ID, "Pay my guy.")
	if c, err = decideQuest(c.ID, "accept", c.MessageID); err != nil {
		t.Fatal(err)
	}
	s = changedWorld(s, func(s *Snapshot) { s.Player.Wanted = 2 })
	questTick()
	changedWorld(s, func(s *Snapshot) { s.Player.Wanted = 0 })
	questTick()
	st4Mu.Lock()
	for k, v := range st4 {
		if strings.HasPrefix(k, c.ID+"/") {
			v.ClearAt = time.Now().Add(-11 * time.Second)
		}
	}
	st4Mu.Unlock()
	questTick()
	if q, _ := questCopy(c.ID); q.Current != 1 {
		t.Fatal("no wanted level for 10 s: done")
	}
	questHeard("player", n.ID, "here's what I owe")
	questHeard(n.ID, "player", "thanks")
	questTick() // starts the payment
	for i := 0; i < 50 && paid.Load() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	questTick()
	if paid.Load() != 50 {
		q, _ := questCopy(c.ID)
		t.Fatal("paid", paid.Load(), q.Current, q.Objectives[1].Status, q.Objectives[1].Progress, sigRead(&q, q.Objectives[1]))
	}
	if q, _ := questCopy(c.ID); q.Status != QCompleted {
		t.Fatal("paid in person: done, got", q.Status)
	}
}

// (2.2.11) money and things change hands with their own steps, never in a talk
func TestIntelThingsInPerson(t *testing.T) {
	q := &Quest{Objectives: []*QuestObjective{{Type: "ReportBack", Description: "Tell Vanessa the tuition is paid"}}}
	if intelThingsInPerson(q) == nil {
		t.Fatal("a ReportBack that pays tuition was allowed")
	}
	q = &Quest{Objectives: []*QuestObjective{{Type: "SpeakToNPC", Description: "Talk to Marco about the party"}, {Type: "TransferMoney", Description: "Pay Marco $200"}}}
	if err := intelThingsInPerson(q); err != nil {
		t.Fatalf("a proper money step was refused: %v", err)
	}
}

// (2.2.11) a step names its real place; no made-up businesses
func TestIntelTextMatches(t *testing.T) {
	savedP := places
	places = append(append([]Place{}, places...), Place{Name: "Spiral Cafe", X: 400, Y: 400, Category: "Food"})
	defer func() { places = savedP }()
	mk := func(desc, offer string) *Quest {
		return &Quest{Title: "x", Locations: map[string]*QuestLocation{"a": {Place: "Spiral Cafe"}},
			Objectives: []*QuestObjective{{Type: "GoToLocation", Description: desc, Params: map[string]any{"locationKey": "a"}}}}
	}
	if intelTextMatches(mk("Drive it to Victor's Autocare", ""), "") == nil {
		t.Fatal("a step naming another place was allowed")
	}
	if err := intelTextMatches(mk("Drive it to Spiral Cafe", "Bring it to Spiral Cafe"), "Bring it to Spiral Cafe"); err != nil {
		t.Fatalf("a matching step was refused: %v", err)
	}
	if intelTextMatches(mk("Drive it to Spiral Cafe", ""), "Take it to Victor's Autocare") == nil {
		t.Fatal("a made-up business in the offer was allowed")
	}
}

// (2.2.13) things in the car come with the car step
func TestFoldCarItems(t *testing.T) {
	q := &Quest{Objectives: []*QuestObjective{
		{Type: "AcquireVehicle", Description: "Take the Intruder", Params: map[string]any{"ownerId": "x"}},
		{Type: "AcquireItem", Description: "Grab the bag out of the trunk", Params: map[string]any{"item": "the laundry bag from the trunk"}},
		{Type: "AcquireItem", Description: "Grab the kit", Params: map[string]any{"item": "the first-aid kit from the trunk"}},
		{Type: "DeliverVehicle", Description: "Bring it over", Params: map[string]any{}},
	}}
	foldCarItems(q)
	if len(q.Objectives) != 2 || q.Objectives[1].Type != "DeliverVehicle" {
		t.Fatalf("not folded: %d steps", len(q.Objectives))
	}
	if !strings.Contains(pStr(q.Objectives[0], "items"), "first-aid kit") {
		t.Fatal("items not carried over")
	}
}

// (2.2.13) no place in a step, or its short name, is fine; another place isn't
func TestOtherPlaceNamed(t *testing.T) {
	savedP := places
	places = append(append([]Place{}, places...), Place{Name: "Loja of Conveniência Rico's", X: 1, Y: 1}, Place{Name: "Cassava Cuban Cuisine", X: 2, Y: 2})
	defer func() { places = savedP }()
	if o := otherPlaceNamed("Collect the $500 Derek owes.", "Cassava Cuban Cuisine"); o != "" {
		t.Fatalf("no place named, but got %q", o)
	}
	if o := otherPlaceNamed("Get the cash bag from Lorenzo at Rico's.", "Loja of Conveniência Rico's"); o != "" {
		t.Fatalf("its own short name, but got %q", o)
	}
	if otherPlaceNamed("Pick up the car from the lot behind the Rico's", "Lab in Ocean Beach") == "" {
		t.Fatal("Rico's for a lab in Ocean Beach was allowed")
	}
}

func TestItemMatch(t *testing.T) {
	if !itemMatch("a Cartier watch in a hotel envelope", "the Cartier watch") {
		t.Fatal("the watch didn't match")
	}
	if itemMatch("the Cartier watch", "a money bag") {
		t.Fatal("different things matched")
	}
}
