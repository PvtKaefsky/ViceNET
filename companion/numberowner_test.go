package main

import "testing"

func TestNumberOwnerInLine254(t *testing.T) {
	n := NPC{Name: "Hana Nguyen"}
	yes := map[string]string{
		"For Sherene? Sure, it's (645) 771-1955. Don't use it for small talk.": "Sherene",
		"Here's Marco's number: 555-1234.":                                     "Marco",
		"That's the number for Sherene Louis, the owner.":                      "Sherene Louis",
	}
	for l, w := range yes {
		if g := numberOwnerInLine(n, l); g != w {
			t.Errorf("%q: %q, want %q", l, g, w)
		}
	}
	no := []string{
		"Sure, it's 771-1955. Don't use it for small talk.",
		"Here's my number, 771-1955. Call me.",
		"My cell is 771-1955, call me for work stuff.",
		"Hana's number? That's me. 771-1955.",
		"I work for Sherene. Here's my number: 771-1955.",
	}
	for _, l := range no {
		if g := numberOwnerInLine(n, l); g != "" {
			t.Errorf("%q: %q, want none", l, g)
		}
	}
	s, a, _ := fixNumberOwnership(NPC{Name: "Hana Nguyen", ID: "x"}, "For Sherene? Sure, it's (645) 771-1955. Don't use it for small talk.", "GiveContactToPlayer", nil)
	if a != "" || spokenPhoneRe.MatchString(s) {
		t.Fatalf("%q %q", s, a)
	}
	t.Log(s)
}
