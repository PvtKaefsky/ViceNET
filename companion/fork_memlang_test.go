package main

import (
	"strings"
	"testing"
)

func Test_MEM_6(t *testing.T) {
	const rule = "Never write which language someone spoke"
	data := map[string]any{"name": "Maria", "events": "Kyle said: \"Привет\"", "related": []*Memory{{Content: "Kyle spoke Russian."}}}
	for lang, want := range map[string]bool{"ru": true, "es": true, "en": false} {
		withLanguage(t, lang, nil)
		if code, err := decorators["game_language"].fn(nil); err != nil || code != lang {
			t.Errorf("game_language = %v, %v, want %s", code, err, lang)
		}
		out := renderPrompt("memory_segment", data)
		before, after, found := strings.Cut(out, "Kyle spoke Russian.")
		if !found {
			t.Fatalf("%s: the older memory is missing:\n%s", lang, out)
		}
		if strings.Contains(before, rule) {
			t.Errorf("%s: the rule stands before the older memory:\n%s", lang, out)
		}
		if got := strings.Contains(after, rule); got != want {
			t.Errorf("%s: the rule after the older memory = %v, want %v:\n%s", lang, got, want, out)
		}
	}
}
