package main

import (
	"cmp"
	"strings"
	"unicode"
)

const focusNameBytes = 47

// forkStoredNames returns, for each person of s that ViceNet knows, a copy that holds only the stored name. It takes
// npcMu.
func forkStoredNames(s *Snapshot) map[string]*NPC {
	npcMu.Lock()
	defer npcMu.Unlock()
	names := map[string]*NPC{}
	for _, p := range s.Peds {
		if n := lookup(p.ID); n != nil {
			names[p.ID] = &NPC{Name: n.Name}
		}
	}
	return names
}

// forkFocusName returns the text the focus menu gets for the person id, whose stored name is n. With the language ru it
// is the stored name where that holds a Cyrillic letter, or the cached name form, asking for a missing one only for the
// person lookingAt gives. Everything else is what focusNameText returns. The caller does not hold npcMu.
func forkFocusName(n, id string, s *Snapshot) string {
	if curLang().Code != "ru" || strings.EqualFold(focusClean(n), "someone") {
		return focusNameText(n)
	}
	f := n
	if !strings.ContainsFunc(n, isCyrillic) {
		if id == lookingAt(s) {
			f = displayName(n)
		} else {
			i18nMu.Lock()
			f = cmp.Or(i18nLoadLocked("ru")[nameFormKey+n], n)
			i18nMu.Unlock()
		}
	}
	if !strings.ContainsFunc(f, isCyrillic) {
		return focusNameText(n)
	}
	return focusFit(f)
}

// focusClean returns name with the command's marks, the game's text codes and control characters as single spaces.
func focusClean(name string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("|=~<>", r) {
			return ' '
		}
		return r
	}, name)), " ")
}

// focusFit returns the cleaned name cut to the focusNameBytes bytes the game plugin keeps, after a word where one
// fits and otherwise after a letter.
func focusFit(name string) string {
	name = focusClean(name)
	if len(name) <= focusNameBytes {
		return name
	}
	if i := strings.LastIndexByte(name[:focusNameBytes+1], ' '); i > 0 {
		return name[:i]
	}
	return cutBytes(name, focusNameBytes)
}
