package main

import "testing"

func TestBizLeanAndKinds(t *testing.T) {
	bad := []BizVisit{{Kind: "protection_racket"}, {Kind: "rival_crew"}}
	g := 0
	for i := 0; i < 1000; i++ {
		if bizLean(bad) {
			g++
		}
	}
	if g < 700 {
		t.Fatal("after two bad visits good news should be likely", g)
	}
	k := bizKindsFor(false, bad)
	for _, x := range k {
		if x == "protection_racket" || x == "rival_crew" {
			t.Fatal("repeat kind", k)
		}
	}
	if len(bizKindsFor(true, nil)) != len(bizGoodKinds) {
		t.Fatal()
	}
	for _, x := range append(append([]string{}, bizGoodKinds...), bizBadKinds...) {
		if indexOf(bizKinds, x) < 0 {
			t.Fatal("unknown kind", x)
		}
	}
}
