package main

import (
	"cmp"
	"slices"
	"strings"
)

// soldPlace returns the stored name of the place in hs that a Cyrillic place names, in any grammatical case: the nearest
// place of that Russian name where hs holds it, else the first in hs with the same Russian name. Any other place stays.
func soldPlace(place string, hs []holding) string {
	if !strings.ContainsFunc(place, isCyrillic) {
		return place
	}
	p, ok := placeByName(place)
	if !ok || slices.ContainsFunc(hs, func(h holding) bool { return strings.EqualFold(h.name, p.Name) }) {
		return cmp.Or(p.Name, place)
	}
	for _, h := range hs {
		if forkPlaces[h.name] != "" && forkPlaces[h.name] == forkPlaces[p.Name] {
			return h.name
		}
	}
	return p.Name
}

var jobWholeWords = []string{"bar", "hr", "law", "mill", "port", "tow"}

// holdsJobWord reports whether lower-case text s holds the job word w.
// A word of jobWholeWords counts only as a whole word or its plural, since names such as Downtown, Millport and Barbershop hold it.
func holdsJobWord(s, w string) bool {
	if slices.Contains(jobWholeWords, w) {
		return hasWholeWord(s, w)
	}
	return strings.Contains(s, w)
}
