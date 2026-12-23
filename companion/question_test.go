package main

import (
	"strings"
	"testing"
	"time"
)

func TestIsQuestionLine(t *testing.T) {
	yes := []string{"You coming?", "Is that right? Whatever.", "\"Where'd he go?\""}
	no := []string{"Get out of here.", "I don't know.", ""}
	for _, s := range yes {
		if !isQuestionLine(s) {
			t.Errorf("%q should be a question", s)
		}
	}
	for _, s := range no {
		if isQuestionLine(s) {
			t.Errorf("%q isn't a question", s)
		}
	}
}

func TestPrepGaveUpDropsLateLine(t *testing.T) {
	id := "test-prep-ped"
	if speakPrepped(id, "player") {
		t.Fatal("nothing was prepped")
	}
	prepMu.Lock()
	_, marked := prepGaveUp[id]
	delete(prepGaveUp, id)
	prepMu.Unlock()
	if !marked {
		t.Fatal("a caller that stopped waiting should mark the prep as given up")
	}
}

func TestBizVisitorNotStaff(t *testing.T) {
	ev := &bizEvent{Place: "Rico's", Group: "two inspectors", IDs: []string{"v1", "v2"}, Leader: "v1", At: time.Now()}
	bizLive.Store("v1", ev)
	bizLive.Store("v2", ev)
	defer bizLive.Delete("v1")
	defer bizLive.Delete("v2")
	for _, s := range []string{"[PANDAMART] works for the player (he owns the place)", "[YOUR BOSS OWNS THIS PLACE] You work at Salon Belle", "Jason owns Salon Belle, where I work. He's my boss now."} {
		if !bizRefuseJob("v2", s) {
			t.Errorf("should refuse %q for a visitor", s)
		}
	}
	if bizRefuseJob("v2", "HandsUp") {
		t.Error("an ordinary package isn't refused")
	}
	if bizRefuseJob("someone-else", "works for the player") {
		t.Error("only visitors are protected")
	}
	note := strings.Join(bizVisitorNote("v2"), " ")
	if !strings.Contains(note, "WITH") || !strings.Contains(note, "don't work here") {
		t.Errorf("visitor note should name the crew and their side: %s", note)
	}
}

func TestBizWhere(t *testing.T) {
	if !strings.HasPrefix(bizWhere("Rico's", "rico's"), "HERE") {
		t.Error("same place is here")
	}
	if !strings.Contains(bizWhere("Rico's", "Salon Belle"), "COMPLETELY different") {
		t.Error("another place is said to be different")
	}
}
