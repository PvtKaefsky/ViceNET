package main

import "testing"

func TestSameHandThing(t *testing.T) {
	realNames(t)
	const hurricane, cigarette, cigar, joint, unknown = 0x0110FAC4, 0x3C9C3511, 0x2C9435B6, 0xA1DE5A95, 0x12345678
	for _, c := range []struct {
		said string
		held uint32
		want bool
	}{
		{"this", hurricane, true}, {"", unknown, true}, {"what's in my hand", unknown, true}, {"the thing in your hand", joint, true},
		{"my Hurricane", hurricane, true}, {"my drink", hurricane, true}, {"a snack", hurricane, true},
		{"my sunglasses", hurricane, false}, {"my drink", joint, false}, {"a joint", hurricane, false},
		{"a joint", joint, true}, {"the blunt", joint, true}, {"a smoke", joint, true}, {"cigarettes", cigarette, true}, {"a cigarette", cigar, false},
		{"the blunt", cigarette, false}, {"the keys", unknown, false},
	} {
		if got := sameHandThing(c.said, c.held); got != c.want {
			t.Errorf("%q with %08X in the hand: %v", c.said, c.held, got)
		}
	}
}

// Apart, in a car, unknown or without the game, what is handed over in talk goes the older way, at once.
func TestTalkHandoverElsewhere(t *testing.T) {
	near, far, driver := Ped{ID: "a1", Human: true, HP: 200, X: 1}, Ped{ID: "a2", Human: true, HP: 200, X: 9}, Ped{ID: "a3", Human: true, HP: 200, X: 1, Veh: true}
	s := snap(near, far, driver)
	for id, want := range map[string]bool{"a1": true, "a2": false, "a3": false, "gone": false} {
		if got := canHandOver(s, id); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
	s.Player.Veh = true
	if canHandOver(s, "a1") || canHandOver(nil, "a1") {
		t.Error("the player is in a car, or nothing is known")
	}
	old := 0
	talkHandover(snap(near), NPC{ID: "a1"}, true, "gun", "my gun", nil, func() { old++ }) // no game connected
	if old != 1 {
		t.Errorf("the older way %d times", old)
	}
}
