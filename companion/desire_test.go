package main

import "testing"

func TestDesireIndependentOfLiking(t *testing.T) {
	hrtMu.Lock()
	hrtLoad()
	n := len(hrt.Desire)
	v := desireOfLocked("aaaa", "bbbb")
	kept := len(hrt.Desire) - n
	hrtMu.Unlock()
	if v < 0 || v > 100 || kept != 0 {
		t.Fatalf("attraction %v, kept %d just by asking", v, kept)
	}
	hrtDesireFromLine("player", "player", "you look sexy") // no self-desire, no panic
	for s, want := range map[string]bool{"damn you look good tonight": true, "you're beautiful": true, "I'm really into you": true, "pass the salt": false, "it's hot in here": false, "go to bed": false, "cute dog": false, "nice handsome car": false} {
		if flirtLineRe.MatchString(s) != want {
			t.Fatal(s)
		}
	}
}
