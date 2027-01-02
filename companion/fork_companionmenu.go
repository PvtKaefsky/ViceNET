package main

import (
	"slices"
	"strings"
)

// companionMenuOffer returns the PMENU field for the people ids: the ids, then the first words for a companion, for somebody
// else and for a person who is down, in the language, each after a "|".
// Without ids it is empty.
func companionMenuOffer(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return strings.Join([]string{strings.Join(ids, ","), companionMenuWord(menuTop + "..."), companionMenuWord(menuOthers + "..."), companionMenuWord(aidPage + "...")}, "|")
}

// companionMenuWord returns the button label s in the language. A label that ends in "..." and has no dictionary entry of
// its own is translated without the dots, which are then put back.
func companionMenuWord(s string) string {
	t, dotted := strings.CutSuffix(s, "...")
	if _, own := forkRu[s]; !dotted || own {
		return questTextOwn(s)
	}
	return questTextOwn(t) + "..."
}

// companionMenuLabels returns the PMPAGE field for the labels l of page, in the language. The names of guns stay.
func companionMenuLabels(page string, l []string) string {
	shown := slices.Clone(l)
	for i, s := range l {
		if s == menuBack || page != menuGive && page != menuTake {
			shown[i] = companionMenuWord(s)
		}
	}
	return strings.Join(shown, "|")
}

// companionMenuPick returns the English label of the pick the player saw on page, also where the language has changed since.
// A pick that is no label of that page, such as the name of a gun, is returned as it is.
func companionMenuPick(page, pick string) string {
	l := append(menuPage(page, true, false, func(string) bool { return true }), menuFree, menuBack, menuTop, menuOthers, aidPage, aidZombix, aidAdrenaline)
	for _, en := range l {
		if ru, ok := forkRu[en]; ok && ru == pick {
			return en
		}
	}
	if t, dotted := strings.CutSuffix(pick, "..."); dotted {
		for _, en := range l {
			if ru, ok := forkRu[en]; ok && ru == t {
				return en + "..."
			}
		}
	}
	return pick
}
