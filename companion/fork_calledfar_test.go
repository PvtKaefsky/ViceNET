package main

import (
	"strings"
	"testing"
	"time"
)

func Test_TALK_21_CompanionCalledFromAfar(t *testing.T) {
	forms := map[string]string{"Lucia Caminos": "Лусия Каминос", "Kyle Wilson": "Кайл Уилсон"}
	ids := talkPeople(t, forms, "Lucia Caminos", "Kyle Wilson")
	lucia, kyle := ids[0], ids[1]
	kyleAt := func(x float64, companion bool) {
		s := *currentWorld()
		s.Peds = append([]Ped{}, s.Peds...)
		s.Peds[1].X = x
		s.Player.Look = &Look{T: 1, ID: lucia}
		setWorld(&s)
		withNPC(kyle, func(n *NPC) { n.Following = companion })
	}
	t.Cleanup(func() {
		withNPC(kyle, func(n *NPC) { n.Following = false })
		locked(&uiMu, func() { subs = nil })()
	})
	for _, tc := range []struct {
		line      string
		x         float64
		companion bool
		want      string
	}{
		{"Кайл, стреляй в неё.", 200, true, ""},
		{"Kyle, shoot her.", 200, true, ""},
		{"Kyle Wilson! Come here", 200, true, ""},
		{"/w Кайл, стреляй в неё.", 200, true, ""},
		{"Кайл, стреляй в неё.", 3, true, kyle},
		{"Кайл, стреляй в неё.", 200, false, lucia},
		{"Как думаешь, Кайл, наверное, спит?", 200, true, lucia},
		{"Кайл куда-то пропал", 200, true, lucia},
		{"Kylee, shoot her.", 200, true, lucia},
		{"Стреляй в неё.", 200, true, lucia},
	} {
		kyleAt(tc.x, tc.companion)
		if got, why := selectTarget(tc.line); got != tc.want {
			t.Errorf("%q with Kyle at %.0f m, companion %v, goes to %q (%s), want %q", tc.line, tc.x, tc.companion, npcName(got), why, npcName(tc.want))
		}
	}
	kyleAt(200, true)
	if got := hudText(unheardNotice("Кайл, стреляй в неё.")); got != "Кайл Уилсон вас не слышит" {
		t.Errorf("the notice is %q", got)
	}
	if got := unheardNotice("Стреляй в неё."); !strings.HasPrefix(got, "Nobody close enough") {
		t.Errorf("the notice for a line to nobody is %q", got)
	}
	far := *currentWorld()
	far.Peds = []Ped{far.Peds[1], far.Peds[0]}
	far.Peds[0].X, far.Peds[1].X, far.Peds[1].Follower = 3, 200, true
	if got := calledFar(&far, "Люся, стреляй в него."); got != lucia {
		t.Errorf("a misheard name calls %q", npcName(got))
	}
	far.Peds[1].Dead = true
	if got := calledFar(&far, "Люся, стреляй в него."); got != "" {
		t.Errorf("a dead companion is called: %q", npcName(got))
	}
	far.Peds[1].Dead = false
	for name, want := range map[string]string{"Kyle Reed": "", "Jo": lucia} {
		withNPC(lucia, func(n *NPC) { n.Name = name })
		first, _, _ := strings.Cut(name, " ")
		if got := calledFar(&far, first+", shoot her."); got != want {
			t.Errorf("with a companion %q far away and Kyle Wilson near, the line calls %q, want %q", name, npcName(got), npcName(want))
		}
	}
	withNPC(lucia, func(n *NPC) { n.Name = "Lucia Caminos" })
	playerSays("", "Кайл, стреляй в неё.", "typed")
	eventually(t, "the end of the line", 5*time.Second, func() bool { return !holdingForReply() })
	if got := attackOrdered(); got != "" {
		t.Errorf("the order %q is left for others", got)
	}
	logMu.Lock()
	log := strings.Join(logTail, "\n")
	logMu.Unlock()
	if l := lastDLines(1); len(l) != 1 || l[0].Text != "Кайл, стреляй в неё." || l[0].TargetID != "" || !strings.Contains(log, "Kyle Wilson is called by name and can't hear the player") {
		t.Errorf("the last line is %+v, and the log says %q", l, log)
	}
}

func Test_EVT_24_MisheardPassengerKeepsTheLine(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Lucia Caminos": "Лусия Каминос", "Kyle Wilson": "Кайл Уилсон"}, "Lucia Caminos", "Kyle Wilson")
	s := *currentWorld()
	s.Player.Veh = true
	s.Peds = append([]Ped{}, s.Peds...)
	for i := range s.Peds {
		s.Peds[i].Veh, s.Peds[i].Inpv = true, true
	}
	s.Peds[1].Drv = true
	setWorld(&s)
	for line, want := range map[string]string{"Люся, поехали на пляж": ids[0], "Поехали на пляж": ids[1]} {
		if got := lineFor(&s, line, ids[0]); got != want {
			t.Errorf("%q is for %q, want %q", line, npcName(got), npcName(want))
		}
	}
}
