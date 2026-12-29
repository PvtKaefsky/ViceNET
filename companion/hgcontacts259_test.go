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
	if !strings.Contains(txt2, l[0].First) || len(gcFor(org.Key)) > 5 { // (2.2.61) the group (2-5) may add some, never new names for the same people
		t.Fatal("kept, not thought up again")
	}
	if !strings.Contains(txt2, "THE GROUP") {
		t.Fatal("a group outing: several people")
	}
	l = gcFor(org.Key)
	// a hangout brings one in: a real person with that first name, a bond
	sex := "woman"
	if l[0].Male {
		sex = "man"
	}
	npcMu.Lock()
	npcs["amb-m"] = &NPC{Key: "amb-m", Name: "x", ModelKey: "00000000000a1234", ModelName: "a_m_y_beach_01", Male: true, LastSeen: time.Now()}
	npcs["amb-f"] = &NPC{Key: "amb-f", Name: "y", ModelKey: "00000000000a1235", ModelName: "a_f_y_beach_01", Male: false, LastSeen: time.Now()}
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

// Kiara's outing: "new:phil" in a step's list of people and in the quest's people becomes the person made for it;
// a new:<key> never described in new_people is made up, not refused.
func TestNewRefsInLists259(t *testing.T) {
	worldTestReset(t)
	_, org := questTestWorld(t)
	time.Sleep(400 * time.Millisecond)
	npcMu.Lock()
	npcs["amb-m"] = &NPC{Key: "amb-m", Name: "x", ModelKey: "00000000000a1234", ModelName: "a_m_y_beach_01", Male: true, LastSeen: time.Now()}
	npcs["amb-f"] = &NPC{Key: "amb-f", Name: "y", ModelKey: "00000000000a1235", ModelName: "a_f_y_beach_01", Male: false, LastSeen: time.Now()}
	npcMu.Unlock()
	q := &Quest{Title: "Business networking dinner",
		Participants: []QuestParticipant{{ActorID: org.VNID}, {ActorID: "new:phil"}},
		Objectives: []*QuestObjective{{Type: "MeetGroup", Description: "Meet Phil and Dana",
			Params: map[string]any{"participantIds": []any{org.VNID, "new:phil", "new:dana"}, "locationKey": "bar"}}}}
	err := intelMakePeople(q, []intelNewPerson{{Key: "phil", Name: "Phil Marlowe", Gender: "man", Role: "insurance broker"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := q.Objectives[0].Params["participantIds"].([]any)
	for _, v := range ids {
		if s, _ := v.(string); strings.HasPrefix(s, "new:") {
			t.Fatalf("a new: left in the list: %v", ids)
		}
		if _, err := questActor(v.(string)); err != nil {
			t.Fatalf("everyone in the list is a kept person: %v", err)
		}
	}
	if strings.HasPrefix(q.Participants[1].ActorID, "new:") {
		t.Fatal("the quest's people too")
	}
	dana, ok := personaByID(ids[2].(string))
	if !ok || !strings.HasPrefix(dana.Name, "Dana ") || len(strings.Fields(dana.Name)) < 2 {
		t.Fatalf("Dana made up with a last name: %+v", dana.Name)
	}
	if swapNewRefs(q.newRefs, "new:phil") == "new:phil" {
		t.Fatal("the hangout's own list can use the same map")
	}
}

// Family: everyone has some, they share the last name (a cousin has their own); coworkers work at the same place.
func TestFamilyAndCoworkers259(t *testing.T) {
	worldTestReset(t)
	_, org := questTestWorld(t)
	time.Sleep(400 * time.Millisecond)
	withNPC(org.Key, func(n *NPC) {
		n.Name, n.Last = "Kiara Bishop", "Bishop"
		if n.Bio == nil {
			n.Bio = &Bio{}
		}
		n.Bio.Schedule = []ScheduleItem{{StartTime: 9, Category: "work", LocationName: "Cell Phone Zone", LocationCoords: [3]float64{500, 500, 10}}}
	})
	t.Cleanup(func() { withNPC(org.Key, func(n *NPC) { n.Bio.Schedule = nil }) }) // other tests use this person
	bumpRelation(org.Key, "player", 40, 60, "friends")
	org = npcSnapshot(org.Key)
	c := hangoutCircle(org)
	fam, _ := hangoutTemplateByID("meet_the_family")
	if why := hangoutTemplateOK(fam, org, c, "", ""); why != "" {
		t.Fatalf("everyone has family: %s", why)
	}
	l := gcEnsure(org, "family", 3)
	if len(l) < 3 {
		t.Fatalf("three relatives: %v", l)
	}
	for _, f := range l {
		if f.Relation == "cousin" {
			if f.Last == "Bishop" {
				t.Fatal("a cousin has their own last name")
			}
		} else if f.Last != "Bishop" {
			t.Fatalf("%s %s, %s: the family name", f.First, f.Last, f.Relation)
		}
	}
	aw, _ := hangoutTemplateByID("after_work_drinks")
	if why := hangoutTemplateOK(aw, org, c, "", ""); why != "" {
		t.Fatalf("a workplace: coworkers there: %s", why)
	}
	cw := gcEnsure(org, "coworker", 2)
	if len(cw) == 0 || cw[0].Place != "Cell Phone Zone" {
		t.Fatalf("coworkers at her workplace: %v", cw)
	}
	// a kept person who works at the same place is a coworker on record
	ps := wr258People(t, 'C', "Co Worker")
	withNPC(ps[0].ID, func(n *NPC) {
		n.Bio = &Bio{Schedule: []ScheduleItem{{StartTime: 9, Category: "work", LocationName: "cell phone zone"}}}
	})
	t.Cleanup(func() { withNPC(ps[0].ID, func(n *NPC) { n.Bio = nil }) })
	c = hangoutCircle(npcSnapshot(org.Key))
	if !containsStr(c.Coworkers, ps[0].Key) {
		t.Fatal("same workplace: a coworker")
	}
}
