package main

import (
	"testing"
)

func TestRelLedgerOnceAndDiminishing(t *testing.T) {
	k := "test-rel-229"
	a1, n1 := applyRel(k, "t:1:"+k, "meal_together", "test", "dinner", nil, RewardCtx{})
	_, n2 := applyRel(k, "t:1:"+k, "meal_together", "test", "dinner", nil, RewardCtx{})
	if !n1 || n2 {
		t.Fatalf("same transaction applied twice (%v %v)", n1, n2)
	}
	a2, _ := applyRel(k, "t:2:"+k, "meal_together", "test", "dinner again", nil, RewardCtx{})
	if a2.Affinity >= a1.Affinity || a2.Affinity <= 0 {
		t.Fatalf("no diminishing return: %v then %v", a1.Affinity, a2.Affinity)
	}
	if a1.Romantic != 0 {
		t.Fatal("a meal made romantic interest")
	}
}

func TestPlaceClassWords(t *testing.T) {
	cases := map[string]string{"Joe's Barber Shop": "store", "Parking Garage": "place", "Rusty Bar": "bar", "Cassava Cuban Cuisine": "restaurant", "Ocean Park": "park"}
	for name, want := range cases {
		if got := classifyPlace(Place{Name: name}); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestOfferAnswers(t *testing.T) {
	for _, l := range []string{"Sure", "Yeah, let's go somewhere nearby", "Okay, I'll take you", "let's go"} {
		if !ofAcceptRe.MatchString(l) || ofUnsureRe.MatchString(l) {
			t.Errorf("should accept: %q", l)
		}
	}
	for _, l := range []string{"maybe", "hmm I don't know", "not sure"} {
		if ofAcceptRe.MatchString(l) && !ofUnsureRe.MatchString(l) {
			t.Errorf("ambiguous accepted: %q", l)
		}
	}
	if !ofPostponeRe.MatchString("maybe later") || !ofDeclineRe.MatchString("nah I'm good") {
		t.Error("postpone / decline not read")
	}
	if !ofAskRe.MatchString("Do you need help with anything?") || !ofAskRe.MatchString("Are you hungry?") {
		t.Error("ask not read")
	}
}

func TestStaffScenarios(t *testing.T) {
	for _, prof := range []string{"guard", "cashier", "bartender", "manager", "mechanic", "cleaner", "general"} {
		if h, _ := scenFor(prof, true, 0); h == 0 {
			t.Errorf("no scenario for %s", prof)
		}
	}
	if occupationOf("Security Guard") != "guard" || occupationOf("Bartender") != "bartender" {
		t.Error("occupation profiles")
	}
	if !crewHostileAction("AttackPerson") || crewHostileAction("Hug") {
		t.Error("crew hostile actions")
	}
}
