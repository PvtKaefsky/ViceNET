package main

import (
	"testing"
)

func Test_ENG_13_OnlyClosingThinkingTag(t *testing.T) {
	for in, want := range map[string]string{
		"She is lying.</think>Hey.":              "Hey.",
		"<think>a</think>Hey.":                   "Hey.",
		"a</think>b<think>c</think>Hey.":         "bHey.",
		"<think>a<think>b</think>c</think> Hey.": "Hey.",
		"Hey.":                                   "Hey.",
	} {
		if got := stripThinking(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
