package main

import "testing"

func TestStripSpeechLabel(t *testing.T) {
	for in, want := range map[string]string{
		"Out loud: Red lights are just decoration to you, huh.": "Red lights are just decoration to you, huh.",
		"Say it out loud: yo, come here.":                       "yo, come here.",
		"Nervous: I don't like this.":                           "I don't like this.",
		"*nervous*: I don't like this.":                         "I don't like this.",
		"Look, I told you.":                                     "Look, I told you.",
		"Yo: what's up":                                         "Yo: what's up",
	} {
		if got := stripSpeechLabel(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
