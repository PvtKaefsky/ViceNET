package main

import "testing"

func TestDesireIndependentOfLiking(t *testing.T) {
	hrtMu.Lock()
	hrt.Desire = nil
	v := desireOfLocked("aaaa", "bbbb")
	hrtMu.Unlock()
	if v < 0 || v > 100 {
		t.Fatalf("desire out of range: %v", v)
	}
	hrtDesireFromLine("player", "player", "you look sexy") // no self-desire, no panic
	if !flirtLineRe.MatchString("damn you look good tonight") || flirtLineRe.MatchString("pass the salt") {
		t.Fatal("flirt lines")
	}
}
