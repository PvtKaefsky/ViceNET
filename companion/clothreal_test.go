package main

import (
	"os"
	"testing"
)

// run with VN_REALCLOTH=/path/to/plugins/ViceNet (the game's clothing.tsv + Hot-CofVIe's files next to it)
func TestRealClothMatch(t *testing.T) {
	d := os.Getenv("VN_REALCLOTH")
	if d == "" {
		t.Skip("no real catalogue")
	}
	baseDir = d
	for _, c := range []struct {
		q    string
		male bool
	}{{"a red bandana", false}, {"a red bandana tied around the head", false}, {"black bandana around the face", true}, {"bandana", true},
		{"black heels", false}, {"white tank top", false}, {"red dress", false}, {"black cocktail dress", false}, {"gold chain", true},
		{"white sneakers", true}, {"blue jeans", true}, {"black blazer", true}, {"leather jacket", true}, {"red bikini", false},
		{"flip flops", true}, {"aviators", true}, {"ringer tank", true}, {"satin dress", false}, {"grey joggers", true}, {"cowboy hat", true},
		{"thong", false}, {"black thong", false}, {"pink crop top", false}, {"hawaiian shirt", true}, {"beanie", true}, {"knee high boots", false}, {"dress shoes", true}} {
		it, ok := findCloth(c.q, c.male, nil)
		t.Logf("%-38s %-5v -> %v %s | %s | %s", c.q, c.male, ok, it.Category, it.Name, it.Style)
	}
	for _, s := range []string{"a black dress and heels, gold earrings", "black and white sneakers", "red bandana"} {
		t.Logf("split %q -> %q", s, splitPieces(s))
	}
}

func TestRealStyles(t *testing.T) {
	d := os.Getenv("VN_REALCLOTH")
	if d == "" {
		t.Skip("no real catalogue")
	}
	baseDir = d
	for _, c := range []struct {
		q    string
		male bool
	}{{"something fancy", false}, {"something sexy", false}, {"formal and black", false}, {"formal and black", true}, {"beach clothes", false},
		{"beach", true}, {"gym clothes", false}, {"something sexy in red", false}, {"all white casual", true}, {"club outfit, leather", false}, {"street", true}, {"cozy", false}} {
		st, picks, err := lookFor(c.q, c.male)
		var l []string
		for _, p := range picks {
			l = append(l, p.Name+" ("+p.Style+")")
		}
		t.Logf("%-24s %-5v %s %v %v", c.q, c.male, st, err, l)
	}
}
