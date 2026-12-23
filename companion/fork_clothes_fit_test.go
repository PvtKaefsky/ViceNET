package main

import "testing"

func Test_RUORD_18_WomansWordInAMansPiece(t *testing.T) {
	youthCatalogue(t)
	if clothCodeName("00000000") != "" || len(codeMap) > 0 {
		t.Skip("Hot-CofVIe is installed")
	}
	for _, c := range []struct {
		it   clothingItem
		male bool
		want bool
	}{
		{clothingItem{Category: "Watches & bracelets", Name: "Chain Bracelet"}, true, true}, {clothingItem{Category: "Pants & jeans", Name: "Dress Pants"}, true, true},
		{clothingItem{Category: "Dresses", Name: "Slip Dress"}, true, false}, {clothingItem{Category: "Dresses", Name: "Slip Dress"}, false, true},
		{clothingItem{Category: "Undershirts & tanks", Name: "Sports Bra"}, true, false}, {clothingItem{Category: "Skirts", Name: "Mini Skirt"}, true, false}, {clothingItem{Category: "T-shirts & shirts", Name: "Deep Halterneck Top"}, true, false}, {clothingItem{Category: "Undershirts & tanks", Name: "Paneled Bustier"}, true, false},
		{clothingItem{Category: "Shorts", Name: "Swim Trunks"}, false, false}, {clothingItem{Category: "Shoes", Name: "Untied Sneakers"}, false, true},
	} {
		if got := fitsSex(c.it, c.male); got != c.want {
			t.Errorf("%s, male %v: %v", c.it.Name, c.male, got)
		}
	}
	for _, it := range clothingItems() {
		if it.Category == "Dresses" && fitsSex(it, true) {
			t.Errorf("%s fits a man", it.Name)
		}
		if it.Category == "Watches & bracelets" && !fitsSex(it, true) {
			t.Errorf("%s does not fit a man", it.Name)
		}
	}
}
