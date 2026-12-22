package main

import (
	"strings"
	"testing"
	"time"
	"unicode"
)

func textedNPC(t *testing.T, p Ped) NPC {
	t.Helper()
	observeNPCs(snap(p))
	setContact(p.ID)
	return npcSnapshot(p.ID)
}

func lastText(key string) string {
	th := thread(key)
	if len(th) == 0 {
		return ""
	}
	return th[len(th)-1].Text
}

func russianOnly(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) &&
		!strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Latin, r) })
}

func Test_EVT_1_FixedTextsInLanguage(t *testing.T) {
	visitor := testPed("e1", 60)
	n := textedNPC(t, visitor)
	s := snap(visitor)
	withFakeGame(t, s)
	texts := func() []string {
		var out []string
		v := &Visit{Key: n.Key, Name: n.Name, Target: "player", TargetName: playerName(), Ent: n.ID, State: "setting_off", Started: time.Now(), prepped: true}
		go runVisit(v)
		had := len(thread(n.Key))
		eventually(t, "a text on the way", 5*time.Second, func() bool { return len(thread(n.Key)) > had })
		out = append(out, lastText(n.Key))
		visitMu.Lock()
		v.cancel = true
		visitMu.Unlock()
		eventually(t, "a text about the failed visit", 5*time.Second, func() bool { return len(thread(n.Key)) > had+1 })
		out = append(out, lastText(n.Key))

		visitMu.Lock()
		delete(visits, n.Key)
		visitMu.Unlock()
		away := snap()
		setWorld(away)
		localUntil(n, "in 20 minutes")
		later := snap()
		later.Clock.M = 25
		setWorld(later)
		eventually(t, "a text after the errand", 8*time.Second, func() bool { return len(thread(n.Key)) > had+2 })
		out = append(out, lastText(n.Key))
		eventually(t, "the visit after the errand", 5*time.Second, func() bool {
			visitMu.Lock()
			defer visitMu.Unlock()
			if v := visits[n.Key]; v != nil {
				v.cancel = true
				return v.State == "failed"
			}
			return false
		})
		setWorld(s)
		return out
	}
	withLanguage(t, "ru", nil)
	for _, s := range texts() {
		if !russianOnly(s) {
			t.Errorf("language ru: the stored text is %q", s)
		}
	}
	for i := 0; i < 200; i++ {
		for _, s := range []string{visitFailText(), visitText(NPC{}, true), visitText(NPC{}, false)} {
			if !russianOnly(npcTextLocal(s)) {
				t.Fatalf("no Russian for %q", s)
			}
		}
	}
	updateConfig(func(c *Config) { c.Language = "en" })
	for _, s := range texts() {
		if _, ok := npcTextsRu[s]; !ok {
			t.Errorf("language en: the stored text is %q", s)
		}
	}
}
