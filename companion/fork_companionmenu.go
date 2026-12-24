package main

import (
	"slices"
	"strings"
)

// companionMenuOffer returns the PMENU field for the people ids: the ids, a "|" and the menu's first word in the language.
// Without ids it is empty.
func companionMenuOffer(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return strings.Join(ids, ",") + "|" + questTextOwn(menuTop)
}

// companionMenuLabels returns the PMPAGE field for the labels l of page, in the language. The names of guns stay.
func companionMenuLabels(page string, l []string) string {
	shown := slices.Clone(l)
	for i, s := range l {
		if s == menuBack || page != menuGive && page != menuTake {
			shown[i] = questTextOwn(s)
		}
	}
	return strings.Join(shown, "|")
}

// companionMenuPick returns the English label of the pick the player saw on page, also where the language has changed since.
// A pick that is no label of that page, such as the name of a gun, is returned as it is.
func companionMenuPick(page, pick string) string {
	l := append(menuPage(page, true, false, func(string) bool { return true }), menuFree, menuBack, menuTop)
	for _, en := range l {
		if ru, ok := forkRu[en]; ok && ru == pick {
			return en
		}
	}
	return pick
}
