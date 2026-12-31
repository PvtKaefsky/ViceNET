package main

import (
	"strings"
	"testing"
)

func TestBizRefusal255(t *testing.T) {
	for _, l := range []string{"Ill take my chances. im good. thanks", "nah, I'm good", "no thanks", "I'll pass", "thanks but no", "Not interested.", "fuck off"} {
		if !bizRefusalRe.MatchString(l) && !bizSaysNo(l) {
			t.Errorf("not a no: %q", l)
		}
	}
	for _, l := range []string{"deal", "alright I'll pay", "how much?", "who sent you?"} {
		if bizRefusalRe.MatchString(l) {
			t.Errorf("taken as a no: %q", l)
		}
	}
}

func TestViolentOutcome255(t *testing.T) {
	if !violentOutcome("Jason refuses, the enforcers smash the vault door and threaten a police call, leaving the place in disarray.") {
		t.Fatal("not violent")
	}
	if violentOutcome("They leave annoyed and say they'll be back.") || violentOutcome("The inspector writes a citation.") {
		t.Fatal("calm taken as violent")
	}
}

func TestBringMyCarInAFight255(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Fight Driver", "1048f469dbfdc777", true, true)
	n := npcSnapshot(a.Key)
	setWorld(snap(Ped{ID: n.ID, Human: true, Follower: true, Combat: true, HP: 200, X: 1}))
	if err := validateCompanionOrder(n, OrderBringMyCar, OrderParameters{}); err != nil && strings.Contains(err.Error(), "fight") {
		t.Fatalf("Bring My Car refused in a fight: %v", err)
	}
	if err := validateCompanionOrder(n, OrderTakeWheel, OrderParameters{}); err == nil || !strings.Contains(err.Error(), "fight") {
		t.Fatalf("other orders still wait for the fight: %v", err)
	}
}
