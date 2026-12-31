package main

import "testing"

func TestFishAudioSpokenText(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "*laughs* You serious right now? *walks away*",
			want: "[laugh] You serious right now?",
		},
		{
			in:   "*giggles softly* Stop it, Jason. *moans* Oh fuck.",
			want: "[giggle] Stop it, Jason. [moan] Oh fuck.",
		},
		{
			in:   "[chuckle] Yeah, alright. *sighs* Let's go.",
			want: "[chuckle] Yeah, alright. [sigh] Let's go.",
		},
		{
			in:   "*glances at the street* Keep moving.",
			want: "Keep moving.",
		},
	}
	for _, tc := range cases {
		got := fishAudioSpokenText(tc.in)
		if got != tc.want {
			t.Errorf("fishAudioSpokenText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFishToneTag(t *testing.T) {
	td := toneOf("amused")
	if got := fishToneTag(&td); got != "[chuckle]" {
		t.Errorf("amused -> %q, want [chuckle]", got)
	}
	td2 := toneOf("flirty")
	if got := fishToneTag(&td2); got != "[flirty]" {
		t.Errorf("flirty -> %q, want [flirty]", got)
	}
	td3 := toneOf("whisper:angry")
	if got := fishToneTag(&td3); got != "[whispering]" {
		t.Errorf("whisper:angry -> %q, want [whispering]", got)
	}
}
