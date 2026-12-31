package main

import "testing"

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
