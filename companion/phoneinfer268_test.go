package main

import "testing"

func TestPhoneMeetDetect268(t *testing.T) {
	for _, s := range []string{"hey yaneisy, can we hang out?", "i dont see you", "how about we meet up tonight at 7PM. can we organize that?", "sure, ill meet you there."} {
		if !meetAskRe.MatchString(s) {
			t.Errorf("about meeting: %q", s)
		}
	}
	for _, s := range []string{"I'm at Barilotti's. You want to pull up, we can talk.", "I'll be outside. Don't keep me waiting.", "I'm on the sidewalk by the valet."} {
		if !meetReplyRe.MatchString(s) {
			t.Errorf("talks like a meet-up: %q", s)
		}
	}
	if meetAskRe.MatchString("lol that's wild") || meetReplyRe.MatchString("lol that's wild") {
		t.Fatal("not about meeting")
	}
	if phoneNothingSetNote("vn:nobody268") == "" {
		t.Fatal("nothing set up: said plainly")
	}
}
