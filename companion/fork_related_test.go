package main

import (
	"testing"
)

func Test_STORE_25_OnlyPeopleAreRelated(t *testing.T) {
	withChain(t, "store25")
	for target, want := range map[string]bool{"self": false, "phone": false, "everyone nearby": false, "": false, "vn:vn-0002": true} {
		for _, kind := range []string{"dialogue", "dialogue_player", "dialogue_background"} {
			locked(&relMu, func() { clear(rels) })()
			relationsFromEvent(Event{Type: kind, Originator: "vn:vn-0001", Target: target})
			relMu.Lock()
			if got := len(rels) > 0; got != want {
				t.Errorf("%s to %q: relation %v, want %v", kind, target, got, want)
			}
			relMu.Unlock()
		}
	}
}
