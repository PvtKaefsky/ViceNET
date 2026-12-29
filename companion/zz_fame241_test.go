package main

import (
	"strings"
	"testing"
)

// (2.4.1) an official standing with the player: everyone near knows it's really them; the police are told to act
func TestFamousNote241(t *testing.T) {
	ps := biz236People(t, 'F', "Yara Soto", "Cora Cop", "Pete Passerby")
	withNPC(ps[0].Key, func(n *NPC) { n.Occupation = "Deputy Mayor"; n.Following = true })
	withNPC(ps[1].Key, func(n *NPC) { n.Police = true })
	cop := int64(joaat("COP"))
	s := snap(
		Ped{ID: ps[0].ID, Human: true, HP: 200, X: 2, Y: 0, Follower: true},
		Ped{ID: ps[1].ID, Human: true, HP: 200, X: 6, Y: 0, Grp: cop},
		Ped{ID: ps[2].ID, Human: true, HP: 200, X: 12, Y: 0},
	)
	setWorld(s)
	c := famousNote(npcSnapshot(ps[1].Key))
	if !strings.Contains(c, "Yara Soto, the Deputy Mayor of Vice City") || !strings.Contains(c, "Never ask") || !strings.Contains(c, "act on") {
		t.Fatalf("the officer knows who's there and acts on it: %s", c)
	}
	p := famousNote(npcSnapshot(ps[2].Key))
	if !strings.Contains(p, "Yara Soto") || !strings.Contains(p, "big deal") {
		t.Fatalf("a passer-by knows too: %s", p)
	}
	if famousNote(npcSnapshot(ps[0].Key)) != "" {
		t.Fatal("not about themselves")
	}
	// gone from the player's side: nothing
	s2 := snap(Ped{ID: ps[0].ID, Human: true, HP: 200, X: 30, Y: 0}, Ped{ID: ps[1].ID, Human: true, HP: 200, X: 6, Y: 0, Grp: cop})
	setWorld(s2)
	if famousNote(npcSnapshot(ps[1].Key)) != "" {
		t.Fatal("only while they're with the player")
	}
}
