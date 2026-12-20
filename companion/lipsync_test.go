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

func TestStripToneWordsLeaks(t *testing.T) {
	for in, want := range map[string]string{
		"Amused":                          "",
		`Amused "Ay, Sunday mornin'.`:     "Ay, Sunday mornin'.",
		"Amused Yeah, well, at least.":    "Yeah, well, at least.",
		`Flirty "Well, if the signal's."`: "Well, if the signal's.",
		"Happy Birthday, man!":            "Happy Birthday, man!",
		"Bored out of my mind.":           "Bored out of my mind.",
		"Sad to see you go.":              "Sad to see you go.",
	} {
		if got, _ := stripToneWords(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestSharedContentWords(t *testing.T) {
	a := "Look at you — followin' through and everythin'. Noted. Here's to a Sunday that's already more interestin' than my whole week."
	b := "Ayy, look at you, actually followin' through. That's rare around here. Here's to Sundays that ain't borin' yet."
	if n := sharedContentWords(a, b); n < 3 {
		t.Errorf("echo not caught: %d", n)
	}
	if n := sharedContentWords("I'm headed to the beach later.", "My shift starts at nine, can't."); n >= 3 {
		t.Errorf("different lines caught: %d", n)
	}
}

func TestSexCode(t *testing.T) {
	if m := sexCode.FindStringSubmatch("GARMENT_S01_TSHIRTCREWNECK_MR1_013_024"); m == nil || m[1] != "M" {
		t.Error("MR")
	}
	if m := sexCode.FindStringSubmatch("GARMENT_S01_TANKTOPCROPPED_FR1_004_008"); m == nil || m[1] != "F" {
		t.Error("FR")
	}
	if sexCode.MatchString("GROOMCOLOR_S01_HAIR_PLATINUM_ROSE_000") {
		t.Error("no code")
	}
}

func TestSharedPastRe(t *testing.T) {
	for _, s := range []string{"Yo Jason, you remember that clown from the Robinson file?", "Like I told you, the boat's a wreck.", "We talked about this last week."} {
		if !sharedPastRe.MatchString(s) {
			t.Error("missed:", s)
		}
	}
	if sharedPastRe.MatchString("I had this client once who wore a red bandana to court.") {
		t.Error("false hit")
	}
	if got := dropSentences("Yo, you remember the Robinson file? Wild day.", []string{"Yo, you remember the Robinson file?"}); got != "Wild day." {
		t.Error(got)
	}
}

func TestBeatsOnly(t *testing.T) {
	for in, want := range map[string]string{
		"Yo *pendejo* move":                                         "Yo pendejo move",
		"He thinks he's *Crocodile Dundee* now":                     "He thinks he's Crocodile Dundee now",
		"*Ay no — she's armed, Jason, get down, get down!*":         "Ay no — she's armed, Jason, get down, get down!",
		"*wipes sweat off her forehead* Hot out":                    "*wipes sweat off her forehead* Hot out",
		"*glances at the street*":                                   "*glances at the street*",
		"*Cuts a sharp, jagged grin* Nah.":                          "*Cuts a sharp, jagged grin* Nah.",
		"*shrugs* Whatever.":                                        "*shrugs* Whatever.",
		"That's *really* not cool":                                  "That's really not cool",
		"*her eyes narrow* Try it.":                                 "*her eyes narrow* Try it.",
		"*a long pause* Fine.":                                      "*a long pause* Fine.",
		"*looks Jason up and down, clocking the dirt on his shoes*": "*looks Jason up and down, clocking the dirt on his shoes*",
	} {
		if got := normalizeRP(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
