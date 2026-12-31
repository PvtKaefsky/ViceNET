package main

import (
	"strings"
	"testing"
)

// (2.5.7) the mod's name never reaches what people say or know happened
func TestNoModName257(t *testing.T) {
	got := noModName("Picked up a package. ViceNet talkin' 'bout some new traffic cams, wanted the physical drive. What's your excuse?")
	if strings.Contains(strings.ToLower(got), "vicenet") || !strings.Contains(got, "What's your excuse?") || !strings.Contains(got, "Picked up a package.") {
		t.Error(got)
	}
	if got := noModName("Hey, it's vn-0807 here."); got != "" {
		t.Error(got)
	}
	if got := noModName("Vice City's hot tonight."); got != "Vice City's hot tonight." {
		t.Error(got)
	}
	if got := cleanSpeech("ViceNet says hi."); got != "" {
		t.Error("cleanSpeech: ", got)
	}
	if wmSkip("package_apply") != true {
		t.Error("package_apply reaches working memory")
	}
	if l := eventLines([]Event{{Type: "package_apply", Text: "Reggie got package ViceNet_TalkPackage"}}); l != "nothing notable" {
		t.Error(l)
	}
}

// (2.5.7) the voice volume changes the samples: quieter below 100%, louder above, never past full scale
func TestScaledPCM257(t *testing.T) {
	p := &PCM{Rate: 24000, Data: []int16{1000, -1000, 16000, -16000, 30000}}
	rms := func(q *PCM) (s float64) {
		for _, v := range q.Data {
			s += float64(v) * float64(v)
		}
		return s
	}
	lo, mid, hi := scaledPCM(p, 0.5), scaledPCM(p, 1.3), scaledPCM(p, 3)
	if !(rms(lo) < rms(p) && rms(p) < rms(mid) && rms(mid) < rms(hi)) {
		t.Error(rms(lo), rms(p), rms(mid), rms(hi))
	}
	for _, v := range hi.Data {
		if v > 32767 || v < -32768 {
			t.Error(v)
		}
	}
	if p.Data[0] != 1000 {
		t.Error("the original was changed")
	}
	if scaledPCM(p, 1) != p {
		t.Error("100% should leave it as is")
	}
}
