package main

import (
	"strings"
	"testing"
	"time"
)

func paperworkQuest(giver string) *Quest {
	return &Quest{GiverID: giver, Objectives: []*QuestObjective{
		{ID: "pickup", Type: "AcquireItem", Params: map[string]any{"actorId": "vn-1308", "item": "signed lease amendment"}},
		{ID: "deliver", Type: "DeliverItem", Params: map[string]any{"actorId": giver, "item": "signed lease amendment"}},
		{ID: "report", Type: "ReportBack", Params: map[string]any{"actorId": giver, "how": "text"},
			Description: "Text Thaddeus that the paperwork was delivered"},
	}}
}

func TestQuestContinuityPaperwork234(t *testing.T) {
	q := paperworkQuest("vn-1203")
	if err := validateQuestContinuity(q); err == nil || !strings.Contains(err.Error(), "redundant report") {
		t.Fatalf("same-recipient report: %v", err)
	}
	report := q.Objectives[2]
	report.Params["actorId"] = "vn-1308"
	if err := validateQuestContinuity(q); err != nil {
		t.Fatalf("Clara still needs to hear it: %v", err)
	}
	report.Params["aboutObjectiveId"] = "deliver"
	q.Objectives[0].OnFailure = "report"
	if err := validateQuestContinuity(q); err == nil || !strings.Contains(err.Error(), "has not succeeded") {
		t.Fatalf("report on failed path: %v", err)
	}
	q.Objectives[0].OnFailure = "deliver"
	if err := validateQuestContinuity(q); err == nil || !strings.Contains(err.Error(), "must be acquired") {
		t.Fatalf("delivery on failed pickup path: %v", err)
	}
	q.Objectives[0].OnFailure = ""
	report.Params["actorId"], report.Params["reportSubject"] = "vn-1203", "send the filing receipt"
	if err := validateQuestContinuity(q); err != nil {
		t.Fatalf("independent report: %v", err)
	}
}

func TestQuestContinuityLegacy234(t *testing.T) {
	oldWorld := currentWorld()
	setWorld(snap())
	n := NPC{Key: "vn:vn-90234", VNID: "vn-90234", Name: "Test recipient"}
	npcMu.Lock()
	npcs[n.Key] = &n
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		delete(npcs, n.Key)
		npcMu.Unlock()
		setWorld(oldWorld)
	})
	q := paperworkQuest(n.VNID)
	q.ID, q.GiverKey, q.GiverName, q.Status = "legacy-234", n.Key, n.Name, QInProgress
	q.Current = 1
	q.Objectives[0].Status, q.Objectives[1].Status, q.Objectives[2].Status = ObjCompleted, ObjCompleted, ObjActive
	if next := nextMeaningfulObjectiveLocked(q, q.Objectives[1]); next != 2 {
		t.Fatal("a status alone is not sufficient proof of handover")
	}
	q.Transactions = []QuestTransaction{{Kind: "item", Status: "completed", SenderID: "player", RecipientID: n.VNID,
		Item: "signed lease amendment", ObjectiveID: "deliver"}}
	if next := nextMeaningfulObjectiveLocked(q, q.Objectives[1]); next != -1 || q.Objectives[2].Status != ObjSkipped {
		t.Fatalf("confirmed delivery should go straight to completion: %d", next)
	}
	q.Objectives[2].Status = ObjActive
	q.Rewards.Money = 1
	questMu.Lock()
	questByID[q.ID] = q
	saveQuestsLocked()
	questMu.Unlock()
	t.Cleanup(func() {
		questMu.Lock()
		delete(questByID, q.ID)
		saveQuestsLocked()
		questMu.Unlock()
	})
	loadQuests()
	questTick()
	finished, _ := questCopy(q.ID)
	if finished.Status != QCompleted || finished.Objectives[2].Status != ObjSkipped {
		t.Fatalf("legacy report stayed active: %+v", finished)
	}
	loadQuests()
	questTick()
	reloaded, _ := questCopy(q.ID)
	if len(reloaded.Transactions) != len(finished.Transactions) || reloaded.Rewards.Paid != finished.Rewards.Paid {
		t.Fatalf("reload changed settlement: %+v -> %+v", finished.Rewards, reloaded.Rewards)
	}
}

func TestOfferFit234(t *testing.T) {
	weak := offerContext{contact: true, familiarity: 2, budget: outingBudget{known: true, funds: 40}}
	q := paperworkQuest("vn-1203")
	q.Rewards.Money = 370
	if err := weak.check(q, "Would you consider a one-off delivery?"); err != nil {
		t.Fatal(err)
	}
	if err := weak.check(q, "You're my runner; pick up the amendment."); err == nil {
		t.Fatal("a phone contact is not an established runner")
	}
	q.Rewards.Money = 0
	if err := weak.check(q, "Could you do me a favor?"); err == nil {
		t.Fatal("unsolicited unpaid favor from weak tie")
	}
	weak.favor = true
	if err := weak.check(q, "Could you do me a favor?"); err != nil {
		t.Fatal(err)
	}
	q.Objectives = append(q.Objectives, &QuestObjective{Type: "TransferMoney", Params: map[string]any{"amount": 60}})
	if err := weak.check(q, "Could you advance the fee?"); err == nil {
		t.Fatal("requires more than the player has")
	}
	weak.budget.funds = 10000
	if err := weak.check(q, "Could you advance the fee?"); err != nil {
		t.Fatal(err)
	}
	weak.budget.known = false
	if err := weak.check(q, "Could you advance the fee?"); err == nil {
		t.Fatal("unknown funds are not advance approval")
	}
}

func TestPassengerAppraisal234(t *testing.T) {
	for _, test := range []struct {
		trait      int
		fast, bump string
	}{
		{-65, "scared", "jolted"}, {0, "", ""}, {65, "excited", ""},
	} {
		n := NPC{Key: "passenger", TraitsByHand: true, TraitVals: map[string]int{"reckless_driver": test.trait, "thrill_seeker": 0, "hot_tempered": 0}}
		for _, event := range []struct {
			kind  string
			speed float64
			want  string
		}{
			{"speed", 38.5, test.fast}, {"small", 0, test.bump}, {"big", 0, "shaken"}, {"speed", 54, "scared"},
		} {
			if got := passengerAppraisal(n, event.kind, event.speed); got != event.want {
				t.Errorf("trait %d, %s: got %q want %q", test.trait, event.kind, got, event.want)
			}
		}
	}
	s := &Snapshot{}
	p := Ped{Inpv: true}
	st := &gameMoodState{}
	for _, speed := range []float64{39, 37, 39, 37} {
		s.Player.Speed = speed
		readStateMood(s, p, st)
		if !st.fastRide {
			t.Fatal("threshold crossing reset an ongoing fast ride")
		}
	}
	s.Player.Speed = 20
	readStateMood(s, p, st)
	if st.fastRide {
		t.Fatal("a settled ride should clear the fast segment")
	}
}

func TestSocialRequest234(t *testing.T) {
	const host = "brittany-234"
	if got := socialRequestFor(host, "Can you introduce me to some of your friends?"); got.guests != 2 {
		t.Fatal(got)
	}
	if got := socialRequestFor(host, "hmm, the crazy ones"); got.guests != 2 {
		t.Fatal("clarification lost the group ask", got)
	}
	if got := socialRequestFor("unrelated-234", "the crazy ones"); got.guests != 0 {
		t.Fatal("request carried over to someone else", got)
	}
	if got := classifySocialRequest("Can you bring three of your friends?"); got != 3 {
		t.Fatal("explicit count lost", got)
	}
	if got := socialRequestFor(host, "Call one of your friends over"); got.guests != 1 {
		t.Fatal("singular request was treated as a group", got)
	}
	if got := classifySocialRequest("Call Marisol over"); got != 1 {
		t.Fatal("named immediate introduction lost", got)
	}
	if agreedToGroup("the crazy ones") || agreedToGroup("not tonight") || !agreedToGroup("yes") {
		t.Fatal("only a clear yes accepts a group proposal")
	}
	s := &Snapshot{}
	if friendArrivedAt(s, Ped{X: 155}, Ped{X: 0}) || friendArrivedAt(s, Ped{X: 2, Veh: true}, Ped{X: 1}) {
		t.Fatal("an off-screen spawn or a guest still in a car isn't an introduction")
	}
	if friendArrivedAt(s, Ped{X: 42}, Ped{X: 40}) || !friendArrivedAt(s, Ped{X: 4}, Ped{X: 1}) {
		t.Fatal("look for the host, guest and player together")
	}
	if !socialRequestFor(host, "Can you introduce me to some of your friends?").at.After(time.Now().Add(-time.Second)) {
		t.Fatal("request wasn't registered")
	}
}
