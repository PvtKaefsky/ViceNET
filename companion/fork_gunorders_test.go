package main

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func dropOffered(id string) bool {
	return slices.ContainsFunc(eligibleFor(id), func(a *ActionDef) bool { return a.Name == "DropYourGun" })
}

func gunScene(t *testing.T, digits string, follower bool) (p, other *Ped) {
	t.Helper()
	a, b := testPed("e"+digits, 3), testPed("f"+digits, 6)
	a.Armed, a.Wpn, a.Follower = true, 1, follower
	s := snap(a, b)
	s.Player.Armed = true
	observeNPCs(s)
	old := currentWorld()
	setWorld(s)
	clearAttackOrder()
	t.Cleanup(func() { clearAttackOrder(); setWorld(old) })
	return &a, &b
}

func Test_GUN_9_AttackOrderKeepsTheGun(t *testing.T) {
	p, _ := gunScene(t, "1", true)
	for _, line := range []string{"Маек, стреляй в него!", "Shoot him!", "Shoot him, put it in his head!"} {
		notePlayerOrder(line)
		if dropOffered(p.ID) {
			t.Errorf("%q: the companion may drop their gun", line)
		}
	}
	for _, line := range []string{"Брось пушку", "Drop your gun or I'll shoot", "Drop it or I'll shoot", "Put down your weapons or I'll shoot you", "Nice weather"} {
		notePlayerOrder(line)
		if !dropOffered(p.ID) {
			t.Errorf("%q: the companion can't drop their gun", line)
		}
	}
}

func Test_GUN_10_PlayerAimsAtSomebodyElse(t *testing.T) {
	p, other := gunScene(t, "2", true)
	friend := testPed("d2", 4)
	friend.Follower, friend.Aimg = true, true
	for _, c := range []struct {
		name          string
		aim           string
		armed, aiming bool
		dead          bool
		want          bool
	}{
		{"at somebody else", other.ID, true, false, false, false},
		{"a dead stranger's aim", other.ID, true, true, true, false},
		{"a stranger aims too", other.ID, true, true, false, true},
		{"at the companion", p.ID, true, false, false, true},
		{"at nobody", noID, true, false, false, true},
		{"without a gun", other.ID, false, false, false, true},
	} {
		stranger := *other
		stranger.Aimg, stranger.Dead = c.aiming, c.dead
		s := snap(*p, stranger, friend)
		s.Player.Aim, s.Player.Armed = c.aim, c.armed
		setWorld(s)
		if got := dropOffered(p.ID); got != c.want {
			t.Errorf("%s: may drop the gun %v, want %v", c.name, got, c.want)
		}
	}
	s := snap(*p, *other)
	s.Player.Aim, s.Player.Armed = other.ID, true
	setWorld(s)
	notePlayerOrder("Drop your gun or I'll shoot")
	if dropOffered(p.ID) {
		t.Error("the companion may drop their gun on words meant for the one the player aims at")
	}
}

func Test_GUN_11_StrangerMayDropTheGun(t *testing.T) {
	p, other := gunScene(t, "3", false)
	notePlayerOrder("Стреляй в него!")
	s := snap(*p, *other)
	s.Player.Aim, s.Player.Armed = other.ID, true
	setWorld(s)
	if !dropOffered(p.ID) {
		t.Error("a stranger can't drop their gun")
	}
}

type aimPart struct {
	id  string
	dur time.Duration
}

func holdTrigger(t *testing.T) *Trigger {
	t.Helper()
	trigMu.Lock()
	tr := triggers["vicenet_aimed_at_reacts"]
	last, prob := tr.LastFired, tr.Probability
	tr.LastFired, tr.Probability = time.Time{}, pf(1)
	trigMu.Unlock()
	t.Cleanup(func() {
		trigMu.Lock()
		tr.LastFired, tr.Probability = last, prob
		trigMu.Unlock()
	})
	return tr
}

func aimAlong(peds []Ped, total time.Duration, parts ...aimPart) {
	var round time.Duration
	for _, a := range parts {
		round += a.dur
	}
	mk := func(id string) *Snapshot {
		s := snap(peds...)
		s.Player.Armed, s.Player.Aim = true, id
		return s
	}
	prev, mood := mk(noID), time.Time{}
	for t0 := time.Now(); time.Since(t0) < total; time.Sleep(50 * time.Millisecond) {
		at, id := time.Since(t0)%round, ""
		for _, a := range parts {
			if id = a.id; at < a.dur {
				break
			}
			at -= a.dur
		}
		cur := mk(id)
		setWorld(cur)
		detectEvents(prev, cur)
		prev = cur
		if time.Since(mood) >= 500*time.Millisecond {
			gameMoodTick()
			mood = time.Now()
		}
		for r := nextTurn(); r != nil; r = nextTurn() {
			r.run(&SpeechTurn{})
		}
	}
	aimStart, aimSeen = map[string]time.Time{}, map[string]time.Time{}
}

func aimEvents(id string) int {
	evMu.Lock()
	defer evMu.Unlock()
	n := 0
	for _, e := range events {
		if e.Kind == "threat" && e.Target == id {
			n++
		}
	}
	return n
}

func aimedPerson(t *testing.T, digits string) Ped {
	t.Helper()
	p := testPed(digits, 4)
	observeNPCs(snap(p))
	old := currentWorld()
	t.Cleanup(func() { setWorld(old) })
	return p
}

var aimAsked atomic.Int64

func aimLines(t *testing.T, digits string, talked bool, total, off time.Duration) {
	t.Helper()
	p := aimedPerson(t, digits)
	withNPC(p.ID, func(n *NPC) { n.Name = "Bob Stone" })
	withFakeGame(t, snap(p))
	base := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = base }) })
	updateConfig(func(c *Config) { c.Narration, c.WitnessReactions, c.MemorySummaries = false, false, false })
	talkAI(t, func(string) string {
		return []string{"Whoa, easy with that thing!", "Please, my kids need me.", "Take the wallet and go.", "What did I ever do to you?"}[aimAsked.Add(1)%4]
	})
	evMu.Lock()
	old := slices.Clone(events)
	evMu.Unlock()
	t.Cleanup(func() {
		evMu.Lock()
		events = old
		evMu.Unlock()
	})
	turnMu.Lock()
	turnQ, recentLines = nil, nil
	turnMu.Unlock()
	holdTrigger(t)
	if talked {
		noteTalkRequest(p.ID)
	}
	had := len(dialogueLog())
	aimAlong([]Ped{p}, total, aimPart{p.ID, 900 * time.Millisecond}, aimPart{noID, off})
	var said []string
	for _, l := range dialogueLog()[had:] {
		if l.SpeakerID == p.ID {
			said = append(said, l.Text)
		}
	}
	if len(said) != 1 {
		t.Errorf("said %q, want one line", said)
	}
	if n := aimEvents(p.ID); n != 1 {
		t.Errorf("%d events, want 1", n)
	}
}

func Test_AIM_1_AimSlips(t *testing.T) {
	t.Run("right after talking", func(t *testing.T) { aimLines(t, "b4", true, 2500*time.Millisecond, 250*time.Millisecond) })
	t.Run("no talk before", func(t *testing.T) { aimLines(t, "b5", false, 5*time.Second, 250*time.Millisecond) })
}

func Test_AIM_2_SteadyAim(t *testing.T) { aimLines(t, "b6", false, 2500*time.Millisecond, 0) }

func Test_AIM_3_OntoAPasserby(t *testing.T) {
	p, by := aimedPerson(t, "b7"), aimedPerson(t, "b8")
	aimAlong([]Ped{p, by}, 1800*time.Millisecond, aimPart{p.ID, 900 * time.Millisecond}, aimPart{by.ID, 200 * time.Millisecond})
	if n, m := aimEvents(p.ID), aimEvents(by.ID); n != 1 || m != 0 {
		t.Errorf("%d events for the person and %d for the passer-by, want 1 and 0", n, m)
	}
}

func Test_AIM_4_LongGapStartsOver(t *testing.T) {
	p := aimedPerson(t, "b9")
	aimAlong([]Ped{p}, 2250*time.Millisecond, aimPart{p.ID, 500 * time.Millisecond}, aimPart{noID, 1200 * time.Millisecond})
	if n := aimEvents(p.ID); n != 0 {
		t.Errorf("%d events, want none", n)
	}
}

func Test_AIM_5_TriggerAnswersWhereNoLineIsAsked(t *testing.T) {
	held := func(tr *Trigger) bool {
		trigMu.Lock()
		defer trigMu.Unlock()
		return !tr.LastFired.IsZero()
	}
	tr := holdTrigger(t)
	psMu.Lock()
	aimedAt["quiet"] = time.Now()
	psMu.Unlock()
	turnMu.Lock()
	queue := turnQ
	turnQ = nil
	turnMu.Unlock()
	t.Cleanup(func() {
		psMu.Lock()
		delete(aimedAt, "quiet")
		psMu.Unlock()
		turnMu.Lock()
		turnQ = queue
		turnMu.Unlock()
	})
	if oneAimLine("quiet"); held(tr) {
		t.Error("the trigger is held although the person answered a gun a moment ago")
	}
	turnMu.Lock()
	turnQ = []*speakReq{{prio: P2Urgent, key: "gun-pointed", at: time.Now(), ttl: 10 * time.Second}}
	turnMu.Unlock()
	if oneAimLine("second"); held(tr) {
		t.Error("the trigger is held although the person's line would join another one")
	}
	turnMu.Lock()
	turnQ = nil
	turnMu.Unlock()
	if oneAimLine("second"); !held(tr) {
		t.Error("the trigger is free although the person is about to be asked")
	}
}

func Test_RUORD_91_AttackOrderAndADroppedGun(t *testing.T) {
	p, _ := gunScene(t, "3", true)
	for line, want := range map[string]bool{
		"Кайл, стреляй в него! А ты брось пушку": true, "Стреляйте в него, а ты положи оружие!": true, "Убей его! А вы бросайте стволы": true, "Стреляй в него! А ты положи свой пистолет.": true,
		"Убей его! Ты, пушку опусти!": true, "Shoot him! And you, drop your gun!": true,
		"Стреляй в него, не бросай пушку!": false, "Стреляй в него! Он бросил пистолет": false, "Стреляй в него и брось машину": false, "Стреляй в него! Пушку не бросай!": false,
		"Стреляй в него! Не опускай пушку!": false, "Убей его, пока он не поднял ствол!": false, "Убей его, брось гранату!": false,
	} {
		notePlayerOrder(line)
		if got := dropOffered(p.ID); got != want {
			t.Errorf("%q: the companion may drop their gun: %v, want %v", line, got, want)
		}
	}
}
