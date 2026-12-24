package main

import "testing"

func TestOfferSaidNo(t *testing.T) {
	if !offerSaidNo("Jason, you askin' that now? *leans back in the passenger seat* I'm good, papi") {
		t.Error("Dana's no not read")
	}
	if offerSaidNo("My shift starts at seven. I'm already late, so hell yeah. You drivin'?") {
		t.Error("a yes read as no")
	}
}

func TestWhisperTone(t *testing.T) {
	w := toneOf(stealthTone("annoyed"))
	if w.Inworld != "[whispering]" || w.Name != "annoyed whisper" {
		t.Fatalf("whisper tone: %+v", w)
	}
	if stealthTone("") != "whispering" {
		t.Error("neutral whisper")
	}
}
