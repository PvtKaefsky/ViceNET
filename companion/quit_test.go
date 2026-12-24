package main

import "testing"

func TestQuitWords(t *testing.T) {
	for _, l := range []string{"I'm out of here.", "Find someone else to drag around.", "I'm going home, Jason.", "Peace out.", "We're done."} {
		if !quitSelfRe.MatchString(l) {
			t.Errorf("should count as quitting: %q", l)
		}
	}
	for _, l := range []string{"The fuck am I sprintin' for? My shoes are gonna be ruined. Where are we goin'?", "Let's get food.", "Hell yeah, I'm in."} {
		if quitSelfRe.MatchString(l) {
			t.Errorf("not quitting: %q", l)
		}
	}
	for _, l := range []string{"you can go home", "That's all for today", "You're free to go"} {
		if !quitToldRe.MatchString(l) {
			t.Errorf("should count as letting go: %q", l)
		}
	}
	for _, l := range []string{"let's go home", "let's leave", "we should leave"} {
		if quitToldRe.MatchString(l) {
			t.Errorf("not letting go: %q", l)
		}
	}
}
