package main

import (
	"testing"
	"time"
)

func TestRumorTopicFromPlayerTalk(t *testing.T) {
	dlgMu.Lock()
	saved := dlg
	dlg = []DLine{
		{ID: 1, Time: time.Now().Add(-90 * time.Second), SpeakerID: "player", Speaker: "Jason", TargetID: "julie", Target: "Julie Sato", Text: "robbery in capri"},
		{ID: 2, Time: time.Now().Add(-60 * time.Second), SpeakerID: "julie", Speaker: "Julie Sato", TargetID: "player", Target: "Jason", Text: "You serious?"},
		{ID: 3, Time: time.Now().Add(-30 * time.Second), SpeakerID: "player", Speaker: "Jason", TargetID: "julie", Target: "Julie Sato", Text: "even splits amongst us 3."},
	}
	dlgMu.Unlock()
	defer func() { dlgMu.Lock(); dlg = saved; dlgMu.Unlock() }()
	for _, c := range []struct {
		topic string
		want  bool
	}{
		{"Julie's robbery proposal", true},
		{"Nick's ridiculous robbery plan", true},
		{"the stranger's big talk", true},
		{"three-way splits never work", true},
		{"Shay's cheating boyfriend", false},
		{"Nick's injury", false},
		{"", false},
	} {
		if got := topicFromPlayerTalk(c.topic); got != c.want {
			t.Errorf("topicFromPlayerTalk(%q) = %v, want %v", c.topic, got, c.want)
		}
	}
	if !retellsPlayerTalk("Guy's trying to recruit a damn dance crew for a robbery.") {
		t.Error("retelling not caught")
	}
	if retellsPlayerTalk("Darren from my gym was spotting me.") {
		t.Error("unrelated line caught")
	}
	if p := recentPartners(3, 5*time.Minute); len(p) != 1 || p[0] != "julie" {
		t.Errorf("recentPartners = %v", p)
	}
	if l := withoutPlayerTalk(dialogueLog()); len(l) != 0 {
		t.Errorf("withoutPlayerTalk kept %d", len(l))
	}
}
