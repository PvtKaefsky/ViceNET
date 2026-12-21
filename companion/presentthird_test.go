package main

import "testing"

func TestAboutPresentThird(t *testing.T) {
	names := []string{"Natasha", "Marcus"}
	cases := map[string]string{
		"\"Natasha's been acting shady lately, you notice?\"": "Natasha",
		"\"Natasha, you good?\"":                              "",
		"\"You see how Marcus keeps checking his phone?\"":    "Marcus",
		"\"Hey Marcus, grab the door.\"":                      "",
		"\"Weather's turning.\"":                              "",
	}
	for line, want := range cases {
		if got := aboutPresentThird(line, names); got != want {
			t.Errorf("%s: got %q want %q", line, got, want)
		}
	}
}
