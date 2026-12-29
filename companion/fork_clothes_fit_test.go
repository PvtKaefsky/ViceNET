package main

import (
	"strings"
	"testing"
)

func Test_RUORD_18_WomansWordInAMansPiece(t *testing.T) {
	youthCatalogue(t)
	if clothCodeName("00000000") != "" || len(codeMap) > 0 {
		t.Skip("Hot-CofVIe is installed")
	}
	seen := map[string]int{}
	for _, it := range clothingItems() {
		male, _ := rigFits(it.ID, true, nil)
		female, _ := rigFits(it.ID, false, nil)
		kind := it.Category
		switch {
		case it.Category == "Watches & bracelets" && strings.Contains(it.Name, "Bracelet"):
			kind = "bracelet"
		}
		if male {
			seen[kind]++
		}
		if it.Category == "Dresses" && (male || !female) {
			t.Errorf("%s: fits a man %v, a woman %v", it.Name, male, female)
		}
	}
	if seen["bracelet"] == 0 || seen["Pants & jeans"] == 0 {
		t.Errorf("a man can wear %d bracelets and %d pants", seen["bracelet"], seen["Pants & jeans"])
	}
}
