package main

import (
	"strings"
	"testing"
)

// Somebody with the player who has known them for long, with the liking gone below none, is "sore" or "a bit cool" in every
// place the prompt speaks of the player, never "enemy" or "acquaintance" or "you like them"; a real enemy stays one.
func TestStrainedRelationInThePrompt(t *testing.T) {
	defer setWorld(nil)
	ped := func(c string, x float64) Ped {
		return Ped{ID: strings.Repeat("9"+c, 16), X: x, Human: true, HP: 200, Mv: "still"}
	}
	a, other := ped("m", 1), ped("n", 2)
	a.Follower = true
	setWorld(snap(a, other))
	for id, name := range map[string]string{a.ID: "Mo Strained", other.ID: "Nel Enemy"} {
		getNPC(id)
		withNPC(id, func(n *NPC) { n.Name, n.Age, n.Memories = name, 30, nil })
	}
	rel := func(id string, fam, aff float64) {
		bumpRelation(id, "player", 1, 0, "")
		pk, _, _ := pairKey(relKey(id), relKey("player"))
		relMu.Lock()
		rels[pk].Familiarity, rels[pk].Affinity = fam, aff
		relMu.Unlock()
	}
	withNPC(a.ID, func(n *NPC) { n.Following = true })
	for aff, w := range map[float64]string{-25.8: "sore at them", -17: "sore at them", -5: "a bit cool"} {
		rel(a.ID, 3566, aff)
		r, f, p := relationText(a.ID), familiarityText(a.ID, "player"), playerRelationWords(relKey(a.ID))
		for _, x := range []string{r, f, p} {
			if !strings.Contains(x, w) || strings.Contains(x, "enemy") || strings.Contains(x, "acquaintance") || strings.Contains(x, "You like them and it shows") {
				t.Errorf("%v: %s", aff, x)
			}
		}
	}
	rel(a.ID, 3566, 90)
	if f := familiarityText(a.ID, "player"); !strings.Contains(f, "You like them and it shows") || playerRelation(a.ID) != "" {
		t.Error("liked again:", f)
	}
	rel(other.ID, 100, -60)
	if x := relationText(other.ID); !strings.Contains(x, "enemy") {
		t.Error("somebody who isn't with the player is a real enemy:", x)
	}
	rel(other.ID, 2, -5)
	if playerRelation(other.ID) != "" {
		t.Error("hardly known")
	}
}
