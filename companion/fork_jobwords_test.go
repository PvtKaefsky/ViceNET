package main

import (
	"strings"
	"testing"
	"time"
)

func Test_COMP_18_BadlyHurtBelowFortyPercent(t *testing.T) {
	p := testPed("95", 3)
	t.Cleanup(locked(&combatMu, func() { delete(combats, p.ID) }))
	last, attacker := p, testPed("96", 5)
	attacker.Combat, attacker.Tgt, attacker.Mv = true, p.ID, "run"
	for _, step := range []struct {
		hp   int
		hurt bool
	}{{190, false}, {141, false}, {139, true}} {
		now := p
		now.HP, now.Combat = step.hp, true
		trackCombat(snap(now, attacker), map[string]Ped{p.ID: last})
		last = now
		combatMu.Lock()
		if st := combats[p.ID]; st == nil || st.HP0 != 200 || st.Hurt != step.hurt {
			t.Errorf("at %d health: %+v, want badly hurt %v", step.hp, st, step.hurt)
		}
		combatMu.Unlock()
	}
}

func Test_COMP_19_ShortWordsInsideNames(t *testing.T) {
	for name, kind := range map[string]string{"Barbershop Kurt's": "entertainment", "Gym Ajax/Teatro Lawton": "office", "Burger Shot - Downtown": "gas",
		"247 - Millport": "industrial", "Alpha Sports": "industrial"} {
		if jobFits(kind, Place{Name: name, Category: "Shops"}) {
			t.Errorf("%s fits a job of the kind %s", name, kind)
		}
	}
	for name, kind := range map[string]string{"Slator Towing Inc": "gas", "Stone Hills Sawmill": "industrial", "Sunny Law Offices": "office", "The Corner Bar": "entertainment"} {
		if !jobFits(kind, Place{Name: name}) {
			t.Errorf("%s does not fit a job of the kind %s", name, kind)
		}
	}
	for occupation, want := range map[string]string{"town planner": "", "sports coach": "", "tow truck driver": "gas", "towing company owner": "gas",
		"airport worker": "industrial", "millworker": "industrial", "port worker": "industrial", "HR manager": "office", "HR lead": "office"} {
		if got := jobKind(NPC{Occupation: occupation}); got != want {
			t.Errorf("%s: kind %q, want %q", occupation, got, want)
		}
	}
	for model, want := range map[string]string{"a_m_x_aa_griffithranch_mixed_mixed_mid_00": "", "a_f_x_aa_watersportstourist_swim_mixed_mid_00": "",
		"s_f_x_ct_crosstowncutz_00": "", "s_m_x_aa_towtruckdriver_00": "gas", "s_m_x_aa_dockworker_00": "industrial"} {
		if got := jobKind(NPC{ModelName: model}); got != want {
			t.Errorf("%s: kind %q, want %q", model, got, want)
		}
	}
}

func Test_RUORD_102_WhoOwnsThePlace(t *testing.T) {
	withLanguage(t, "ru", nil)
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Owner Test Bar", 5800, 5800)
	ps := biz236People(t, 'x', "Wendy Waiter", "Jay Jobless")
	withNPC(ps[0].Key, func(n *NPC) { n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, b.Name })
	for _, person := range ps {
		for line, want := range map[string]bool{"Кто здесь хозяин?": true, "Который час?": false} {
			notePlayerLineTo(person.ID, line)
			if got := strings.Contains(strings.Join(worldNotes(npcSnapshot(person.Key), "player"), "\n"), "[NOT YOURS]"); got != want {
				t.Errorf("%s after %q: the note is there %v, want %v", person.Name, line, got, want)
			}
		}
	}
}

func Test_RUORD_103_JobTypedInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	worldTestReset(t)
	loadStaff()
	places = append(places, Place{X: 5, Y: 5, Name: "Test Corner Bakery", Category: "Food & Drink"})
	person := biz236People(t, 'y', "Pat Person")[0]
	s := snap(Ped{ID: person.ID, Human: true, HP: 200, X: 5, Y: 5, Scen: true})
	s.Player.Wanted = 2
	setWorld(s)
	for job, want := range map[string]struct{ works, sways bool }{"Пекарь": {true, false}, "Прохожий": {}, "Окружной судья": {false, true}, "Помощник прокурора": {}, "Assistant District Attorney": {}} {
		withNPC(person.Key, func(n *NPC) {
			n.Occupation, n.ObservedWorkProperty, n.ObservedWorkSite, n.LastSeen = job, "", "", time.Now()
		})
		n := npcSnapshot(person.Key)
		at, _, works := observedWorkMarker(s, n)
		if works != want.works || works && at.Name != "Test Corner Bakery" {
			t.Errorf("%s: works %v at %q", job, works, at.Name)
		}
		if got := actionByName("CallOffPolice").eligible(s.Peds[0], n, s); got != want.sways {
			t.Errorf("%s: may call off the police %v, want %v", job, got, want.sways)
		}
	}
}
