package main

import (
	"testing"
	"time"
)

func TestSharedPastNightOut(t *testing.T) {
	for _, l := range []string{"Last night we were at Club Bahia, wild.", "Yesterday we hit up the docks.", "When we went to the Vault you lost it."} {
		if !sharedPastRe.MatchString(l) {
			t.Errorf("not caught: %s", l)
		}
	}
	if sharedPastRe.MatchString("I went to a club last night with my cousin.") {
		t.Errorf("own story caught")
	}
}

func TestGameSpan(t *testing.T) {
	if g := gameSpan(4*24*time.Hour + 3*time.Hour); g != "about 4 days" {
		t.Errorf("%s", g)
	}
	if g := gameSpan(3 * time.Hour); g != "about 3 hours" {
		t.Errorf("%s", g)
	}
}
