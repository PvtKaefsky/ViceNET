package main

import (
	"sync/atomic"
	"testing"
	"time"
)

func subtitled(text string) bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	for _, s := range subs {
		if s.text == text {
			return true
		}
	}
	return false
}

func Test_MENU_16_ActivityPickIsSaidInRussian(t *testing.T) {
	g := lifeGame(t)
	withLanguage(t, "ru", nil)
	var answered atomic.Int32
	talkAI(t, func(string) string {
		answered.Add(1)
		return "Ладно."
	})
	setCfg(t, func(c *Config) { c.CompanionActivityAutoInitiate = false })
	a := lifePerson(t, g, "Act Nika", "1048f469dbfdc7f1", true, true)
	n := npcSnapshot(a.Key)
	p := Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1}
	setWorld(snap(p))
	for _, c := range []struct{ pick, said, kind string }{
		{menuMingle, "Может, пообщаешься с людьми вокруг?", OrderMingle},
		{menuSandbox, "Займись пока своими делами, только будь рядом.", OrderSandbox},
		{menuMakePlan, "Чем займёмся дальше? Придумай нам план.", ""},
		{menuInvite, "Может, позовёшь к нам кого-нибудь из друзей?", ""},
	} {
		requestCompanionActivity(n, c.pick)
		eventually(t, c.pick+": the line in the conversation", 5*time.Second, func() bool {
			said, _ := lastPlayerLineTo(n.ID)
			return said == c.said
		})
		if !subtitled(c.said) {
			t.Errorf("%s: no subtitle %q", c.pick, c.said)
		}
		if c.kind != "" && !activityAllowedFor(p, npcSnapshot(a.Key), currentWorld(), c.kind) {
			t.Errorf("%s: %s is not offered after %q", c.pick, c.kind, c.said)
		}
	}
	eventually(t, "the four answers", 10*time.Second, func() bool { return answered.Load() >= 4 && !dialogueBusy() })
}
