package main

import (
	"strings"
	"testing"
	"time"
)

func pplScene(t *testing.T, peds ...Ped) *Snapshot {
	t.Helper()
	for i := range peds {
		peds[i].Follower = peds[i].ID[:1] == "7"
	}
	old := currentWorld()
	s := snap(peds...)
	setWorld(s)
	names := map[string]string{"7": "Mia Stone", "8": "Arturo Vega", "9": "Herman Black", "6": "Dana Reed", "5": "Shawn O'Neil"}
	npcMu.Lock()
	for _, p := range peds {
		npcs[p.ID] = &NPC{Key: p.ID, ID: p.ID, Name: names[p.ID[:1]], Male: p.Male, Age: 30, Following: p.Follower, LastSeen: time.Now()}
		byEntity[p.ID] = p.ID
	}
	npcMu.Unlock()
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	t.Cleanup(func() {
		npcMu.Lock()
		for _, p := range peds {
			delete(npcs, p.ID)
			delete(byEntity, p.ID)
		}
		npcMu.Unlock()
		setWorld(old)
	})
	return s
}

func pplPed(d string, x float64, male bool) Ped {
	return Ped{ID: strings.Repeat(d, 32), X: x, Human: true, HP: 200, Male: male}
}

func pplAttacked(t *testing.T, s *Snapshot, target string) string {
	t.Helper()
	notePlayerOrder("Стреляй в него!")
	defer clearAttackOrder()
	actionByName("AttackTarget").run(s, npcSnapshot(strings.Repeat("7", 32)), map[string]string{"target": target})
	for {
		select {
		case c := <-cmdCh:
			if f := strings.Split(c, "\t"); f[0] == "ACT" && f[1] == "attack" {
				return f[3][:1]
			}
		case <-time.After(100 * time.Millisecond):
			return ""
		}
	}
}

func Test_RUORD_14_TheOneAimedAt(t *testing.T) {
	s := pplScene(t, pplPed("7", 1, false), pplPed("8", 2, true), pplPed("9", 9, true))
	s.Player.Aim = strings.Repeat("9", 32)
	for target, want := range map[string]string{"the guy in the hat": "9", "Марко": "9", "him": "9", "man": "9", "": "9", "Arturo": "8", "vega": "8", "mr. Vega": "8", "a man named Arturo Vega": "8", "the guy Arturo Vega": "8", "Arturo Vega (the man in red)": "8", "Arturo Vega.": "8", "that Arturo Vega guy": "8"} {
		if got := pplAttacked(t, s, target); got != want {
			t.Errorf("%q: %q attacked, want %q", target, got, want)
		}
	}
}

func Test_RUORD_15_NobodyFits(t *testing.T) {
	s := pplScene(t, pplPed("7", 1, false), pplPed("8", 2, true), pplPed("9", 9, true))
	me, _ := s.ped(strings.Repeat("7", 32))
	for _, target := range []string{"раненая женщина", "Марко", "the injured woman", "полицейский", "bartender", "раненый мужчина", "injured man", "no one", "the driver", "policeman", "policewoman", "the guy who hit the girl", "мужика, который ударил девушку", "the one who hit the girl", "the girl's attacker", "того, кто ударил девушку", "кто пристает к девушке", "he is", "her dog"} {
		if got := pplAttacked(t, s, target); got != "" {
			t.Errorf("%q: %q attacked", target, got)
		}
		if g, ok := resolveGoTarget(s, npcSnapshot(me.ID), me, target); ok {
			t.Errorf("%q: goes to %s", target, g.label)
		}
	}
	for _, target := range []string{"тот парень", "that guy", "ближайший человек", "the man next to her", "мужчина рядом с девушкой", "кто-нибудь", "him", "его", "her boyfriend", "её парня"} {
		if got := pplAttacked(t, s, target); got != "8" {
			t.Errorf("%q: %q attacked", target, got)
		}
		if g, ok := resolveGoTarget(s, npcSnapshot(me.ID), me, target); !ok || g.label != "Arturo Vega" {
			t.Errorf("%q: goes to %q", target, g.label)
		}
	}
	s = pplScene(t, pplPed("7", 1, false), pplPed("9", 2, true), pplPed("8", 9, true), pplPed("6", 12, false))
	for target, want := range map[string]string{"Arturo Vega, the guy in the hat": "8", "Arturo Vega (the man in red)": "8", "the man Arturo Vega": "8", "the man named Arturo Vega": "8", "that guy Arturo": "8",
		"Vega, that man": "8", "мужик Arturo Vega": "8", "that Vega guy": "", "the man, Arturo": "", "the man in the hat": "9", "the guy beating Dana Reed": "9"} {
		got, g := pplAttacked(t, s, target), goTarget{}
		if g, _ = resolveGoTarget(s, npcSnapshot(me.ID), me, target); got != want || (g.ped + " ")[:1] != (want + " ")[:1] {
			t.Errorf("%q: %q attacked, goes to %q, want %q", target, got, g.label, want)
		}
	}
	for _, target := range []string{"кто пристает к девушке", "того, кто ударил девушку", "кто стрелял", "the one that hit the girl", "the kid that hit the girl", "Herman Black's girlfriend", "the one who hit the girl", "the girl's attacker"} {
		if got := pplAttacked(t, s, target); got != "" {
			t.Errorf("%q: %q attacked", target, got)
		}
	}
	for _, target := range []string{"the girl next to Herman Black", "the girl with Herman Black", "the woman in black", "the girl down the street"} {
		if g, ok := resolveGoTarget(s, npcSnapshot(me.ID), me, target); !ok || g.label != "Dana Reed" {
			t.Errorf("%q: goes to %q", target, g.label)
		}
	}
	if g, _ := resolveGoTarget(s, npcSnapshot(me.ID), me, "the black car"); g.ped != "" {
		t.Errorf("the black car is %s", g.label)
	}
	for target, want := range map[string]string{"her": "6", "её": "6", "тётку": "6", "he": "9", "the man next to her": "9", "the guy beating Dana Reed": "9"} {
		if got := pplAttacked(t, s, target); got != want {
			t.Errorf("%q: %q attacked, want %q", target, got, want)
		}
	}
	hurt := pplPed("6", 12, false)
	hurt.HP = 90
	s = pplScene(t, pplPed("7", 1, false), pplPed("8", 2, true), hurt)
	for _, target := range []string{"раненая женщина", "the injured woman"} {
		if g, ok := resolveGoTarget(s, npcSnapshot(me.ID), me, target); !ok || g.label != "Dana Reed" {
			t.Errorf("%q: goes to %q", target, g.label)
		}
	}
}

func Test_RUORD_16_ColonAtTheStart(t *testing.T) {
	pplScene(t, pplPed("7", 1, false), pplPed("5", 2, true))
	i18nMu.Lock()
	i18nLoadLocked("ru")[nameFormKey+"Mia Stone"] = "Мия Стоун"
	i18nMu.Unlock()
	t.Cleanup(func() {
		i18nMu.Lock()
		delete(i18nLoadLocked("ru"), nameFormKey+"Mia Stone")
		i18nMu.Unlock()
	})
	for in, want := range map[string]string{"9:30, не опаздывай.": "9:30, не опаздывай.", "Слушай: я занят.": "Слушай: я занят.", "Listen: I'm busy.": "Listen: I'm busy.",
		"Mia: hey": "hey", "*Mia*: hey": "hey", "Мия: привет": "привет", "Stone: hey": "hey", "«Mia»: hey": "hey", "Aaron: hey": "hey", "O'Neil: hey": "hey", "Narrator: The sun sets.": "The sun sets.", "Assistant: sure.": "sure.", "NPC: hi": "hi", "You: hi": "hi", "Шёпотом: эй": "эй"} {
		if got := cleanSpeech(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func Test_RUORD_17_AmountsKeepTheirValue(t *testing.T) {
	for in, want := range map[string]int{"1,000": 1000, "$1,000": 1000, "500": 500, "500.00": 500, "500 долларов": 500, "$ 25": 25, "-5": -1, "": 0} {
		if got := amountParam(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
	pplScene(t, pplPed("7", 1, false))
	n := npcSnapshot(strings.Repeat("7", 32))
	prm := map[string]string{"amount": "1,000"}
	actionByName("BuckPlayer").run(currentWorld(), n, prm)
	if _, why := npcBucksPlayer(n.Key, 1000); prm["_failed"] != why {
		t.Errorf("BuckPlayer answers %q, 1000 dollars %q", prm["_failed"], why)
	}
	_, _, p := splitAction("Ok.\nACTION: AcceptBuck PARAMS: {\"amount\": 1500000, \"list\": [2500000, \"a\"], \"half\": 0.5, \"on\": true}")
	for k, want := range map[string]string{"amount": "1500000", "list": "2500000,a", "half": "0.5", "on": "true"} {
		if p[k] != want {
			t.Errorf("%s: %q, want %q", k, p[k], want)
		}
	}
}
