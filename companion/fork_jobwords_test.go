package main

import "testing"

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
