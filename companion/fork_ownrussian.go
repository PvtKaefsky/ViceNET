package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	textWord       = regexp.MustCompile(`\p{L}{2,}`)
	russianLabel   = regexp.MustCompile(`^[А-ЯЁ][А-ЯЁ ]+:`)
	placeSmallWord = map[string]bool{"of": true, "the": true, "and": true, "on": true, "to": true, "de": true, "or": true, "los": true,
		"italiana": true, "abandoned": true, "under": true, "construction": true, "bam": true, "quokka": true, "unspecified": true}
)

// alreadyRussian reports whether a notice that holds Latin letters is Russian text with names in it: it starts with a
// Russian label in capitals or has a lower-case Russian word, and has no lower-case English word other than those inside
// the place names of locations.txt.
func alreadyRussian(s string) bool {
	russian := russianLabel.MatchString(s)
	for _, w := range textWord.FindAllString(s, -1) {
		if w != strings.ToLower(w) || placeSmallWord[w] {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(w); !isCyrillic(r) {
			return false
		}
		russian = true
	}
	return russian
}
