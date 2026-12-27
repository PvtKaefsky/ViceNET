package main

import (
	"strings"
	"testing"
	"time"
)

func TestHangoutCallOff262(t *testing.T) {
	for _, y := range []string{"I enjoyed this but I think its time we end the hangout", "let's call it a night", "hey I gotta cancel tonight, something came up", "I have to cancel", "can't make it", "let's wrap this up", "rain check?"} {
		if !hangoutOffRe.MatchString(y) {
			t.Errorf("should end it: %q", y)
		}
	}
	for _, n := range []string{"never mind that, what's the plan?", "forget it, it's fine", "this hangout is fun", "I'm off work today"} {
		if hangoutOffRe.MatchString(n) {
			t.Errorf("shouldn't end it: %q", n)
		}
	}
	_, org, fr := hangoutWorld(t)
	c, err := createQuest(hangoutQuest(org, fr, 30), "hangout")
	if err != nil {
		t.Fatal(err)
	}
	questMu.Lock()
	questByID[c.ID].setStatus(QInProgress, "test")
	questMu.Unlock()
	if hangoutCallOff(fr.Key, "I enjoyed this but I think its time we end the hangout") {
		t.Fatal("only the one who planned it")
	}
	if !hangoutCallOff(org.Key, "I enjoyed this but I think its time we end the hangout") {
		t.Fatal("the organiser: ended")
	}
	if g, _ := questCopy(c.ID); g.Status != QCancelled {
		t.Fatalf("abandoned: %s", g.Status)
	}
	time.Sleep(300 * time.Millisecond)
}

func TestSameLine262(t *testing.T) {
	if !sameLine("*shrugs* The money's in the safe.", "the moneys in the safe") || sameLine("The money's in the safe.", "The money's in the car.") {
		t.Fatal("sameLine")
	}
}

func TestRespPendingHoldsTalk262(t *testing.T) {
	done := respBegin("ped262")
	if !respPending(pkgActor("ped262")) {
		t.Fatal("pending while being made")
	}
	done()
	done()
	if respPending(pkgActor("ped262")) {
		t.Fatal("done once, not negative")
	}
}

func TestIntroductionsOnlyStrangers262(t *testing.T) {
	s, org, fr := hangoutWorld(t)
	third := Ped{ID: strings.Repeat("b", 32), Human: true, HP: 200, X: 950, Y: 950, MK: "bbbbbbbbbbbbbbbb"}
	nextWorld(&s, func(n *Snapshot) { n.Peds = append(n.Peds, third) })
	observeNPCs(s)
	if _, err := persistNPC(third.ID, "a third"); err != nil {
		t.Fatal(err)
	}
	th := npcSnapshot(third.ID)
	if _, err := setBond(org, fr, "family", "your cousin", "", "test"); err != nil {
		t.Fatal(err)
	}
	defer removeBond(org.Key, fr.Key, "family")
	if ok, why := knowEachOther(fr.VNID, org.VNID); !ok || !strings.Contains(why, "cousin") {
		t.Fatalf("cousins know each other (either side): %v %q", ok, why)
	}
	if ok, why := knowEachOther(fr.VNID, th.VNID); ok {
		t.Fatal("strangers", why, getRelation(fr.Key, th.Key))
	}
	q := &Quest{Title: "Drinks", GiverID: org.VNID, Objectives: []*QuestObjective{
		{ID: "o1", Type: "MeetGroup", Params: map[string]any{"participantIds": []any{org.VNID, fr.VNID, th.VNID}}},
		{ID: "o2", Type: "IntroduceNPCs", Params: map[string]any{"actorId": fr.VNID, "otherId": org.VNID}},
	}}
	if introAcquaintedErr(q) == nil {
		t.Fatal("introducing cousins is an error for IntelEngine")
	}
	repairIntroductions(q)
	a, b := pStr(q.Objectives[1], "actorId"), pStr(q.Objectives[1], "otherId")
	if q.Objectives[1].Type != "IntroduceNPCs" || a == b {
		t.Fatalf("another pair: %+v", q.Objectives[1])
	}
	if ok, _ := knowEachOther(a, b); ok {
		t.Fatalf("still people who know each other: %s %s", a, b)
	}
	// nobody there a stranger: a talk instead
	q2 := &Quest{Title: "Drinks", GiverID: org.VNID, Objectives: []*QuestObjective{
		{ID: "o1", Type: "IntroduceNPCs", Params: map[string]any{"actorId": fr.VNID, "otherId": org.VNID}},
	}}
	repairIntroductions(q2)
	if q2.Objectives[0].Type != "SpeakToNPC" || pStr(q2.Objectives[0], "actorId") != org.VNID {
		t.Fatalf("a talk with the second person: %+v", q2.Objectives[0])
	}
	if !strings.Contains(knownPairsText([]string{org.VNID, fr.VNID, th.VNID}), "cousin") {
		t.Fatal("the prompt says who knows whom")
	}
}

func TestDrinksFromGame262(t *testing.T) {
	for _, y := range []string{"Cerveja Logger", "Dose de tequila", "Champanhe Kunzite", "Mojito", "Refrigerante com vodca", "Vinho tinto", "Pisswasser Pilsner"} {
		if !isAlcohol(y) {
			t.Errorf("alcohol: %q", y)
		}
	}
	for _, n := range []string{"Root Beer", "Café", "Refrigerante Sprunk", "Água", "Suco de laranja", "Vitamina", "Milkshake"} {
		if isAlcohol(n) {
			t.Errorf("not alcohol: %q", n)
		}
	}
	if drinkStrength("Dose de tequila", 12) <= drinkStrength("Mojito", 12) || drinkStrength("Mojito", 12) <= drinkStrength("Cerveja Logger", 12) {
		t.Fatal("a shot > a cocktail > a beer")
	}
	for _, a := range actionDefs {
		if strings.Contains(a.Name, "Drunkness") {
			t.Fatal("no LLM action moves drunkness:", a.Name)
		}
	}
}
