package main

import (
	"regexp"
	"slices"
	"strings"
)

var (
	clothFemaleRe = clothWordsRe(append(slices.DeleteFunc(slices.Clone(femaleWords), func(w string) bool { return w == "dress" }), "halterneck", "bustier"))
	clothMaleRe   = clothWordsRe(maleWords)
)

// clothWordsRe matches lower-case text that holds one of the words, or its plural, as whole words.
func clothWordsRe(words []string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^a-z])(?:` + strings.Join(words, "|") + `)s?(?:[^a-z]|$)`)
}
