package main

import (
	"slices"
	"strings"
)

var jobWholeWords = []string{"bar", "hr", "law", "mill", "port", "tow"}

// holdsJobWord reports whether lower-case text s holds the job word w.
// A word of jobWholeWords counts only as a whole word or its plural, since names such as Downtown, Millport and Barbershop hold it.
func holdsJobWord(s, w string) bool {
	if slices.Contains(jobWholeWords, w) {
		return hasWholeWord(s, w)
	}
	return strings.Contains(s, w)
}
