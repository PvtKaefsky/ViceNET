package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func namedScene(t *testing.T, peds ...Ped) *Snapshot {
	t.Helper()
	cache := map[string]string{}
	for n, f := range map[string]string{"Arturo Vega": "Артуро Вега", "Herman Black": "Герман Блэк", "Dana Reed": "Дана Рид", "Tom Hale": "Том Хейл", "Jason": "Джейсон"} {
		cache[nameFormKey+n] = f
	}
	withLanguage(t, "ru", cache)
	updateConfig(func(c *Config) { c.PlayerName = "Jason" })
	return pplScene(t, append(peds, pplPed("7", 1, false))...)
}

func Test_RUORD_27_OrderNamesAPersonInRussian(t *testing.T) {
	s := namedScene(t, pplPed("5", 2, true), pplPed("8", 5, true), pplPed("9", 9, true), pplPed("6", 12, false))
	me, _ := s.ped(strings.Repeat("7", 32))
	for target, want := range map[string]string{"Германа": "9", "Герману Блэку": "9", "парня по имени Герман": "9", "мужика Германа": "9", "Германом Блэком": "9", "Дану": "6", "Даны Рид": "6",
		"ДАНУ": "6", "Дана": "6", "Артуро": "8", "Вегу": "8", "мистера Вегу": "", "раненого Германа": "", "Марка": "", "парня рядом с Германом": "5", "того парня": "5"} {
		got := pplAttacked(t, s, target)
		g, _ := resolveGoTarget(s, npcSnapshot(me.ID), me, target)
		if got != want || (g.ped + " ")[:1] != (want + " ")[:1] {
			t.Errorf("%q: %q attacked, goes to %q, want %q", target, got, g.label, want)
		}
	}
	withNPC(strings.Repeat("9", 32), func(n *NPC) { n.Name = "Tom Hale" })
	for target, want := range map[string]string{"к тому парню": "5", "тому парню": "5", "Тома": "9", "Тому Хейлу": "9", "мужику Тому": "9", "тому": "", "тому, что в кепке": "", "раненому Тому": "", "тому с пистолетом": "", "тому у машины": ""} {
		if p, _ := findPedByDescription(s, me.ID, strings.ToLower(target)); (p.ID + " ")[:1] != (want + " ")[:1] {
			t.Errorf("%q: %q found, want %q", target, p.ID, want)
		}
	}
}

func Test_RUORD_27_OrderNamesThePlayerInRussian(t *testing.T) {
	s := namedScene(t, pplPed("5", 2, true))
	me, _ := s.ped(strings.Repeat("7", 32))
	if g, ok := resolveGoTarget(s, npcSnapshot(me.ID), me, "Джейсону"); !ok || g.label != "Jason" || g.ped != "player" {
		t.Errorf("goes to %+v", g)
	}
}

func Test_RUORD_27_EachActionReadsARussianName(t *testing.T) {
	s := namedScene(t, pplPed("5", 2, true), pplPed("6", 12, false))
	id := strings.Repeat("7", 32)
	withNPC(id, func(n *NPC) { n.Following = false })
	s.Peds[len(s.Peds)-1].Armed, s.Peds[len(s.Peds)-1].Follower = true, false
	worldMu.Lock()
	was, at := connected, lastSnapAt
	connected, lastSnapAt = true, time.Now()
	worldMu.Unlock()
	visitMu.Lock()
	visits[id] = &Visit{Key: id, State: "setting_off"}
	visitMu.Unlock()
	offline := func() {
		worldMu.Lock()
		connected, lastSnapAt = was, at
		worldMu.Unlock()
	}
	t.Cleanup(func() {
		offline()
		visitMu.Lock()
		delete(visits, id)
		visitMu.Unlock()
		aimMu.Lock()
		delete(aims, id)
		aimMu.Unlock()
		brMu.Lock()
		brawls = slices.DeleteFunc(brawls, func(b *brawl) bool { return b.a == id })
		brMu.Unlock()
	})
	withNPC(strings.Repeat("5", 32), func(n *NPC) { n.Name = "Tom Hale" })
	for name, want := range map[string]string{"Дану": "Mia Stone is already on the way", "Dana": "Mia Stone is already on the way", "Марка": "", "тому": ""} {
		if got := actionByName("GoSeePerson").run(s, npcSnapshot(id), map[string]string{"name": name}); got != want {
			t.Errorf("GoSeePerson %q: %q, want %q", name, got, want)
		}
	}
	offline()
	for target, want := range map[string]string{"Джейсона": noID, "Дану": strings.Repeat("6", 32)} {
		for action, verb := range map[string]string{"AimAt": "aim_at", "Brawl": "brawl"} {
			for len(cmdCh) > 0 {
				<-cmdCh
			}
			actionByName(action).run(s, npcSnapshot(id), map[string]string{"target": target})
			got := ""
			for got == "" && len(cmdCh) > 0 {
				if f := strings.Split(<-cmdCh, "\t"); f[0] == "ACT" && f[1] == verb {
					got = f[3]
				}
			}
			if got != want {
				t.Errorf("%s %q: at %q, want %q", action, target, got, want)
			}
		}
	}
}

func Test_RUORD_29_ClothesAndNicknamesNameAPersonInRussian(t *testing.T) {
	s := namedScene(t, pplPed("5", 2, true), pplPed("9", 9, true))
	id, herman, dana := strings.Repeat("7", 32), strings.Repeat("9", 32), strings.Repeat("6", 32)
	npcMu.Lock()
	npcs[dana] = &NPC{Key: dana, ID: dana, Name: "Dana Reed", Age: 30, LastSeen: time.Now()}
	npcMu.Unlock()
	pair, a, b := pairKey(id, dana)
	relMu.Lock()
	rels[pair] = &Relation{A: a, B: b, Familiarity: 5}
	relMu.Unlock()
	t.Cleanup(func() {
		relMu.Lock()
		delete(rels, pair)
		relMu.Unlock()
		npcMu.Lock()
		delete(npcs, dana)
		npcMu.Unlock()
	})
	for who, want := range map[string]struct{ person, wears string }{
		"Германа": {herman, herman}, "Герману Блэку": {herman, herman}, "Блэком": {herman, herman}, "Герман": {herman, herman}, "герману": {herman, herman}, "Herman": {herman, herman},
		"Джейсону": {"player", s.Player.ID}, "Дану": {dana, ""}, "Дане Рид": {dana, ""}, "Дана": {dana, ""}, "Марка": {}, "тому": {}, "": {},
	} {
		if got, _ := resolvePerson(npcSnapshot(id), who); got != want.person {
			t.Errorf("%q: the nickname goes to %q, want %q", who, got, want.person)
		}
		if got := clothPedID(who); got != want.wears {
			t.Errorf("%q: the clothes of %q, want %q", who, got, want.wears)
		}
	}
	if got := giveNickname(npcSnapshot(id), "Германа", "Гера", ""); got != `Mia Stone calls Herman Black "Гера" now` {
		t.Error(got)
	}
	withNPC(dana, func(n *NPC) { n.Name = "Tom Hale" })
	for who, want := range map[string]string{"тому": "", "Тома": dana, "Том": dana, "Тому Хейлу": dana} {
		if got, _ := resolvePerson(npcSnapshot(id), who); got != want {
			t.Errorf("%q: the nickname goes to %q, want %q", who, got, want)
		}
	}
	withNPC(herman, func(n *NPC) { n.Name = "Tom Hale" })
	for who, want := range map[string]string{"тому": "", "Тома": herman, "Том": herman, "Тому Хейлу": herman} {
		if got := clothPedID(who); got != want {
			t.Errorf("%q: the clothes of %q, want %q", who, got, want)
		}
	}
}

func Test_RUORD_29_CopiedClothesNeedAPerson(t *testing.T) {
	id := strings.Repeat("7", 32)
	shirt, player := youthPiece(t, "T-shirts & shirts", "T-Shirt"), strings.Repeat("a", 32)
	g := youthWorld(t, id, 30, map[string][]string{id: {shirt}, player: {shirt}})
	for _, c := range [][2]string{{"", id}, {id, ""}} {
		if err := copyOutfit(c[0], c[1]); err == nil || g.sets != 0 {
			t.Errorf("copied to %q from %q: %v, %d changes", c[0], c[1], err, g.sets)
		}
	}
}

func Test_RUORD_28_AgeOfAnActionSaidOnce(t *testing.T) {
	key := t.Name()
	noteDone(key, "WaitHere", nil)
	doneMu.Lock()
	doneActs[key][0].At = time.Now().Add(-3 * time.Minute)
	doneMu.Unlock()
	noteDone(key, "GetInCar", map[string]string{"car": "C2"})
	t.Cleanup(func() {
		doneMu.Lock()
		delete(doneActs, key)
		doneMu.Unlock()
	})
	got := strings.Join(recentActsNote(key), "")
	if !strings.HasSuffix(got, "GetInCar (car: C2; just now), WaitHere (3 minutes ago)") {
		t.Error(got)
	}
}
