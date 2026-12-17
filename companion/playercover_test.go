package main

import (
	"testing"
	"time"
)

func TestDropRevealWords(t *testing.T) {
	got := dropRevealWords("just had sex with Yesenia Delgado, it's over (quick, amazing); naked")
	if got != "just had sex with Yesenia Delgado, it's over (quick, amazing)" {
		t.Fatalf("got %q", got)
	}
	if dropRevealWords("topless") != "" {
		t.Fatal("topless kept")
	}
}

func TestPlayerPictureLevel(t *testing.T) {
	pcMu.Lock()
	pcClaimAt, pcAt, pcCov = time.Time{}, time.Time{}, ""
	pcMu.Unlock()
	if _, ok := playerPictureLevel(true); ok {
		t.Fatal("no picture yet should be ok=false")
	}
}
