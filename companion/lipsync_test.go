package main

import "testing"

func TestLetterShapes(t *testing.T) {
	if got := string(letterShapes("Bob")); got != "mom" {
		t.Errorf("Bob: %q", got)
	}
	if got := string(letterShapes("five")); got != "faf" {
		t.Errorf("five: %q", got)
	}
	if got := string(letterShapes("shoe")); got != "co" {
		t.Errorf("shoe: %q", got)
	}
}

func TestMouthShapes(t *testing.T) {
	lv := "00888800"
	// Inworld visemes inside the word's time: "map" from 0.08 to 0.24 s at 40 ms steps (steps 2..5)
	got := mouthShapes(lv, 40, []WordTime{{Text: "map", Start: 0.08, End: 0.24, Visemes: []string{"bmp", "aei", "bmp"}}}, "")
	if got[2] != 'm' || got[0] != '0' || got[7] != '0' || len(got) != len(lv) {
		t.Errorf("visemes: %q", got)
	}
	// no timing: shapes over the voiced steps only
	got = mouthShapes(lv, 40, nil, "ma")
	if got[0] != '0' || got[2] != 'm' || got[5] != 'a' {
		t.Errorf("text: %q", got)
	}
	if moodFace("angry") != "060a04" || len(moodFace("nonsense-tone")) != 6 {
		t.Error("mood")
	}
}
