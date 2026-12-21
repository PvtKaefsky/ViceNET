package main

import "testing"

func TestLineWordsRepeat(t *testing.T) {
	a := lineWords("You seen how expensive the parking got over by the marina lately?")
	b := lineWords("*shrugs* You seen how expensive parking got by the marina lately?")
	same := 0
	for w := range a {
		if b[w] {
			same++
		}
	}
	if float64(same) < 0.75*float64(len(b)) {
		t.Fatalf("near-duplicate not matched: %d of %d", same, len(b))
	}
}
