package main

import (
	"testing"
	"time"
)

func TestHarpedOn(t *testing.T) {
	n := NPC{Name: "Rachel Gray"}
	for _, l := range []string{
		"*rolls the shoulder slow, testing it* Cops gone, spa's a minute out.",
		"*settles into the seat, easing the shoulder* So this Super Friki place, it open?",
		"Two minutes more and we outta that mess. my shoulder still talkin' to me.",
		"Coño, look at that bus up ahead.",
	} {
		n.History = append(n.History, Line{Time: time.Now(), Speaker: "Rachel Gray", Text: l})
	}
	part, k := harpedOn(n)
	if part != "shoulder" || k != 3 {
		t.Fatalf("got %q %d", part, k)
	}
	if _, k := harpedOn(NPC{Name: "X", History: []Line{{Time: time.Now(), Speaker: "X", Text: "Let's head back to the car."}}}); k != 0 {
		t.Fatalf("false hit %d", k)
	}
}
