package main

import (
	"strings"
	"testing"
	"time"
)

// (2.2.59) friends and business contacts thought up for an organiser who has none, made real when a hangout uses one.
func TestHangoutGenContacts259(t *testing.T) {
	worldTestReset(t)
	_, org := questTestWorld(t)
	time.Sleep(400 * time.Millisecond) // the persona's background enrichment (persistNPC's goroutine) finishes first
	bumpRelation(org.Key, "player", 40, 60, "friends")
	org = npcSnapshot(org.Key)
	tpl, _ := hangoutTemplateByID("meet_my_friends")
	c := hangoutCircle(org)
	if len(c.Friends)+len(c.Previous) != 0 {
		t.Skip("the test organiser already has friends")
	}
	if why := hangoutTemplateOK(tpl, org, c, "", ""); why != "" {
		t.Fatalf("friends are thought up for someone with none: %s", why)
	}
	cfgMu.Lock()
	old := cfg
	cc := *cfg
	cc.HangoutGenContacts = false
	cfg = &cc
	cfgMu.Unlock()
	t.Cleanup(func() { cfgMu.Lock(); cfg = old; cfgMu.Unlock() })
	if why := hangoutTemplateOK(tpl, org, c, "", ""); why == "" {
		t.Fatal("switched off: no friends, no 'Meet my friends'")
	}
	cfgMu.Lock()
	cfg = old
	cfgMu.Unlock()
	txt := hangoutWorldText(org, &hangoutPlan{Organizer: org.Key, Template: "meet_my_friends"})
	if !strings.Contains(txt, "HASN'T MET") {
		t.Fatalf("the prompt lists them: %s", txt)
	}
	l := gcFor(org.Key)
	if len(l) < 2 {
		t.Fatalf("two friends kept: %v", l)
	}
	// the same names next time
	txt2 := hangoutWorldText(org, &hangoutPlan{Organizer: org.Key, Template: "meet_my_friends"})
	if len(gcFor(org.Key)) != len(l) || !strings.Contains(txt2, l[0].First) {
		t.Fatal("kept, not thought up again")
	}
	// a hangout brings one in: a real person with that first name, a bond
	sex := "woman"
	if l[0].Male {
		sex = "man"
	}
	npcMu.Lock()
	npcs["amb-m"] = &NPC{Key: "amb-m", Name: "x", ModelKey: "00000000000a1234", ModelName: "a_m_y_beach_01", Male: true}
	npcs["amb-f"] = &NPC{Key: "amb-f", Name: "y", ModelKey: "00000000000a1235", ModelName: "a_f_y_beach_01", Male: false}
	npcMu.Unlock()
	vn, err := newMissionPerson(intelNewPerson{Key: "f", Name: l[0].First + " Testerson", Gender: sex, Role: "a friend"}, "hangout")
	if err != nil {
		t.Skip("no ambient look in the test world: " + err.Error())
	}
	gcRatify(&Quest{ID: "q1", Hangout: &HangoutInfo{Organizer: org.Key}}, vn)
	n, _ := personaByID(vn)
	if bondBetween(org.Key, n.Key) == "" {
		t.Fatal("a friend bond with the organiser")
	}
	if len(gcFor(org.Key)) != len(l)-1 {
		t.Fatal("made real: no longer an unmade contact")
	}
	dropMissionPeople([]string{vn})
	if len(gcFor(org.Key)) != len(l) {
		t.Fatal("dropped: a first name again")
	}
}

func TestGenBusinessArea259(t *testing.T) {
	near, far := 0, 0
	for i := 0; i < 200; i++ {
		k := "k" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if hashStr("gcbiz|"+k)%10 < 7 {
			near++
		}
		if hashStr("gcbiz|"+k)%10 < 3 {
			far++
		}
	}
	if near < 110 || far > 90 {
		t.Fatalf("most near the centre, fewer elsewhere: %d / %d of 200", near, far)
	}
}
