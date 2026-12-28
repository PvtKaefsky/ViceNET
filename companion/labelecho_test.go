package main

import (
	"strings"
	"testing"
)

func TestLabelEcho(t *testing.T) {
	const line = "TONE: annoyed\nAw, man... here come that damn rain.\n"
	if got := noLabelEcho("FIRST line, how you say it:\n" + line); got != line {
		t.Errorf("the heading goes, the line stays: %q", got)
	}
	if got, ok := lineReady(noLabelEcho("FIRST line, how you say it:\nTONE: annoyed\n")); ok {
		t.Errorf("no line yet: %q", got)
	}
	for _, keep := range []string{line, "I like how you say it: slow.\n", "First line of coke's on me.\n", "That's the first line, bro.\n"} {
		if got := noLabelEcho(keep); got != keep {
			t.Errorf("%q became %q", keep, got)
		}
	}
	for _, p := range defaultPrompts {
		if strings.Contains(p, "FIRST line, how") {
			t.Error("the heading is still in a prompt")
		}
	}
}
