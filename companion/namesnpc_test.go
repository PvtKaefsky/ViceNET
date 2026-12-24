package main

import (
	"strings"
	"testing"
)

func TestNPCNameMasking(t *testing.T) {
	a := Ped{ID: strings.Repeat("7", 32), X: 3, Male: true, Human: true, HP: 200}
	b := Ped{ID: strings.Repeat("8", 32), X: 40, Male: false, Human: true, HP: 200}
	s := snap(a, b)
	setWorld(s)
	getNPC(a.ID)
	getNPC(b.ID)
	withNPC(b.ID, func(n *NPC) { n.Name = "Jen Vargas" })
	withNPC(a.ID, func(n *NPC) { n.Name = "Monica Reyes" })
	mask := npcNameMasker(s, a.ID)
	got := mask("Jen Vargas started a fight. Jen ran.")
	if strings.Contains(got, "Jen") {
		t.Fatalf("stranger still sees the name: %q", got)
	}
	if q := maskOutsideQuotes(`Jen Vargas said: "hey Jen"`, mask); !strings.Contains(q, `"hey Jen"`) || strings.HasPrefix(q, "Jen") {
		t.Fatalf("quotes: %q", q)
	}
	noteNPCNamesHeard(strings.Repeat("9", 32), "Jen, get over here")
	_ = knowsNameOf(a.ID, b.ID)
	if own := npcNameMasker(s, b.ID)("Jen Vargas started a fight."); !strings.Contains(own, "Jen Vargas") {
		t.Fatalf("own name masked: %q", own)
	}
}

func TestGMLineKeepsBeat(t *testing.T) {
	ls := parseGMLines("A: [amused] He got us here.\nB: *laughs, letting go of the door handle* Mmm, he drive like that.\n**A:** Yeah.", 5)
	if len(ls) != 3 || !strings.HasPrefix(ls[1].text, "*laughs") || ls[2].text != "Yeah." {
		t.Fatalf("%+v", ls)
	}
}

// (2.2.19) your own name, said by you, is never hidden, even when someone else ViceNet knows has it
func TestOwnNameNeverMasked(t *testing.T) {
	a := Ped{ID: strings.Repeat("a", 32), X: 3, Male: false, Human: true, HP: 200}
	b := Ped{ID: strings.Repeat("b", 32), X: 20, Male: false, Human: true, HP: 200}
	s := snap(a, b)
	setWorld(s)
	getNPC(a.ID)
	getNPC(b.ID)
	withNPC(a.ID, func(n *NPC) { n.Name, n.First = "Josette", "Josette" })
	withNPC(b.ID, func(n *NPC) { n.Name, n.First = "Josette", "Josette" })
	if got := maskUnknownNames(a.ID, "I'm Josette, nice to meet you."); !strings.Contains(got, "Josette") {
		t.Fatalf("own name masked: %q", got)
	}
	if got := maskUnknownNames(a.ID, "Yo Jason, you good?"); !strings.Contains(got, "Jason") {
		t.Fatalf("player's name masked: %q", got)
	}
}
