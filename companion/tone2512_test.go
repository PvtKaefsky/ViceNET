package main

import "testing"

// (2.5.12) mood labels in front of a line come out of what's said and become its tone
func TestToneLabelInFront(t *testing.T) {
	for in, want := range map[string][2]string{
		"Excited. Right? I got a clip.":          {"Right? I got a clip.", "excited"},
		"Nervous. You ain't lyin'.":              {"You ain't lyin'.", "nervous"},
		"Annoyed. I saw.":                        {"I saw.", "annoyed"},
		"Defensive. I didn't say that.":          {"I didn't say that.", "suspicious"},
		"Surprised, you came back?":              {"you came back?", "surprised"},
		"Sarcastic. A true public service.":      {"A true public service.", "sarcastic"},
		"Happy. That's the word.":                {"Happy. That's the word.", ""},
		"Cold. Real cold out here.":              {"Cold. Real cold out here.", ""},
		"Right, whatever you say.":               {"Right, whatever you say.", ""},
		"TONE: amused\nAmused. Nice one, Jason.": {"Nice one, Jason.", "amused"},
	} {
		line, tone := splitTone(in)
		if line != want[0] || tone != want[1] {
			t.Fatalf("%q -> %q / %q, want %q / %q", in, line, tone, want[0], want[1])
		}
	}
}
