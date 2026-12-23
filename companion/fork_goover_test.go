package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

type errandCase struct {
	id, name  string
	bystander bool
	path      func(sec float64) (dx, dy float64)
	after     func(p *Ped, n NPC)
	gone      bool
	keep      func(p *Ped)
}

func Test_GoOverErrands(t *testing.T) {
	note := func(name string) func(*Ped, NPC) {
		return func(_ *Ped, n NPC) { noteDone(n.Key, name, nil) }
	}
	cases := []errandCase{
		{id: "ERRAND_1", name: "fence"},
		{id: "ERRAND_1", name: "small steps", path: func(s float64) (float64, float64) { return 0.4 * float64(int(s)%2), 0 }},
		{id: "ERRAND_1", name: "busy before", after: note("SetPace")},
		{id: "ERRAND_1", name: "talked to", after: func(_ *Ped, n NPC) {
			registerPackage(n.ID, TalkPackage, 50, 0, false, "none", "player", "talk")
			scheduleRemoval(n.ID, TalkPackage, time.Minute)
		}},
		{id: "ERRAND_2", name: "slow", path: func(s float64) (float64, float64) { return 0.15 * s, 0 }},
		{id: "ERRAND_2", name: "around a building", path: func(s float64) (float64, float64) { return -0.2 * s, s }},
		{id: "ERRAND_4", name: "bystander", bystander: true},
		{id: "ERRAND_5", name: "wait", after: func(_ *Ped, n NPC) { withNPC(n.Key, func(x *NPC) { x.Waiting = true }) }},
		{id: "ERRAND_5", name: "another detour", after: func(_ *Ped, n NPC) { withNPC(n.Key, func(x *NPC) { x.DetourUntil = time.Now().Add(time.Hour) }) }},
		{id: "ERRAND_5", name: "another task", after: func(_ *Ped, n NPC) { act("goto", n, "", "1,1,1") }},
		{id: "ERRAND_8", name: "come here", after: note("ApproachPlayer")},
		{id: "ERRAND_8", name: "follow on foot", after: note("FollowOnFoot")},
		{id: "ERRAND_5", name: "bystander dance", bystander: true, after: note("PerformActivity")},
		{id: "ERRAND_5", name: "dance", after: note("PerformActivity")},
		{id: "ERRAND_5", name: "hands up", after: note("HandsUp")},
		{id: "ERRAND_9", name: "second errand", bystander: true, after: func(p *Ped, n NPC) {
			actionByName("GoOver").run(currentWorld(), n, map[string]string{"target": "P2"})
		}, path: func(s float64) (float64, float64) { return 0, -0.2 * max(0, s-2) }},
		{id: "ERRAND_5", name: "ride", after: func(_ *Ped, n NPC) {
			rideMu.Lock()
			rides[n.Key] = &Ride{Key: n.Key, Driver: n.ID, State: "driving"}
			rideMu.Unlock()
		}},
		{id: "ERRAND_5", name: "follow in a car", after: func(_ *Ped, n NPC) {
			carFollowMu.Lock()
			carFollow[n.Key] = &carFollowState{}
			carFollowMu.Unlock()
		}},
		{id: "ERRAND_5", name: "dismissed", after: func(_ *Ped, n NPC) { withNPC(n.Key, func(x *NPC) { x.Following = false }) }},
		{id: "ERRAND_5", name: "fight", keep: func(p *Ped) { p.Combat = true }},
		{id: "ERRAND_5", name: "vehicle", keep: func(p *Ped) { p.Veh = true }},
		{id: "ERRAND_5", name: "aim", keep: func(p *Ped) { p.Aimg = true }},
		{id: "ERRAND_5", name: "shooting", keep: func(p *Ped) { p.Shoot = true }},
		{id: "ERRAND_5", name: "fist fight", keep: func(p *Ped) { p.Mel = true }},
		{id: "ERRAND_5", name: "fleeing", keep: func(p *Ped) { p.Flee = true }},
		{id: "ERRAND_5", name: "fallen", keep: func(p *Ped) { p.Ragdoll = true }},
		{id: "ERRAND_5", name: "knocked out", keep: func(p *Ped) { p.Down = true }},
		{id: "ERRAND_5", name: "line", after: func(p *Ped, _ NPC) {
			lineEndMu.Lock()
			lineEnd[p.ID] = time.Now().Add(time.Minute)
			lineEndMu.Unlock()
		}},
		{id: "ERRAND_6", name: "target gone", gone: true},
	}
	people, targets := make([]Ped, len(cases)), make([]Ped, len(cases))
	for i := range cases {
		people[i], targets[i] = testPed(fmt.Sprintf("c0%02x", i), 5), testPed(fmt.Sprintf("d0%02x", i), 15)
		people[i].Y, targets[i].Y = float64(3*i), float64(3*i)
	}
	world := func(sec float64) *Snapshot {
		s := snap()
		for i, c := range cases {
			p := people[i]
			if c.path != nil {
				dx, dy := c.path(sec)
				p.X, p.Y = p.X+dx, p.Y+dy
			}
			if c.keep != nil && sec > 2 {
				c.keep(&p)
			}
			s.Peds = append(s.Peds, p)
			if !c.gone || sec < 2 {
				s.Peds = append(s.Peds, targets[i])
			}
		}
		return s
	}
	s := world(0)
	observeNPCs(s)
	summaries := C().MemorySummaries
	updateConfig(func(c *Config) { c.MemorySummaries = false })
	turnMu.Lock()
	oldTurns := turnQ
	turnQ = nil
	turnMu.Unlock()
	g := withFakeGame(t, s)
	t.Cleanup(func() {
		updateConfig(func(c *Config) { c.MemorySummaries = summaries })
		turnMu.Lock()
		turnQ = oldTurns
		turnMu.Unlock()
		for _, p := range people {
			withNPC(p.ID, func(x *NPC) { x.Following, x.Waiting, x.DetourUntil = false, false, time.Time{} })
			clearAllPackages(p.ID)
			key := npcSnapshot(p.ID).Key
			rideMu.Lock()
			delete(rides, key)
			rideMu.Unlock()
			carFollowMu.Lock()
			delete(carFollow, key)
			carFollowMu.Unlock()
			lineEndMu.Lock()
			delete(lineEnd, p.ID)
			lineEndMu.Unlock()
		}
	})
	time.Sleep(300 * time.Millisecond)
	for i, c := range cases {
		withNPC(people[i].ID, func(x *NPC) { x.Following = !c.bystander })
		if c.name == "busy before" {
			registerPackage(people[i].ID, BusyPackage, 40, 0, false, "none", "", "sit")
			scheduleRemoval(people[i].ID, BusyPackage, 4*time.Minute)
		}
		peopleRefMu.Lock()
		peopleRefs[people[i].ID] = map[string]string{"P1": targets[i].ID, "P2": targets[0].ID}
		peopleRefMu.Unlock()
		if actionByName("GoOver").run(s, npcSnapshot(people[i].ID), map[string]string{"target": "P1"}) == "" {
			t.Fatalf("%s: the errand did not start", c.name)
		}
	}
	told := false
	for t0 := time.Now(); time.Since(t0) < 14*time.Second; time.Sleep(250 * time.Millisecond) {
		sec := time.Since(t0).Seconds()
		setWorld(world(sec))
		if sec > 2 && !told {
			told = true
			for i, c := range cases {
				if c.after != nil {
					c.after(&people[i], npcSnapshot(people[i].ID))
				}
			}
		}
	}
	for i, c := range cases {
		t.Run(c.id+"_"+strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			id := people[i].ID
			g.mu.Lock()
			var acts []string
			for _, l := range g.cmds {
				if f := strings.Fields(l); len(f) > 2 && f[0] == "ACT" && f[2] == id && (f[1] == "stand" || f[1] == "detour" && f[len(f)-1] == "end") {
					acts = append(acts, f[1])
				}
			}
			g.mu.Unlock()
			turnMu.Lock()
			var lines []string
			for _, r := range turnQ {
				if strings.HasSuffix(r.key, id) {
					lines = append(lines, r.text)
				}
			}
			turnMu.Unlock()
			var want []string
			switch c.id {
			case "ERRAND_1", "ERRAND_6", "ERRAND_8":
				want = []string{"detour"}
				if c.id == "ERRAND_8" && len(lines) != 0 {
					t.Errorf("asked for the lines %q, want none", lines)
				}
				if c.id != "ERRAND_8" && (len(lines) != 1 || !strings.Contains(lines[0], "found no way")) {
					t.Errorf("asked for the lines %q, want one", lines)
				}
				if !npcSnapshot(id).DetourUntil.IsZero() || hasPackage(id, DetourPackage) || hasPackage(id, BusyPackage) {
					t.Error("still recorded as away")
				}
			case "ERRAND_4":
				want = []string{"stand"}
				fallthrough
			default:
				if len(lines) != 0 {
					t.Errorf("asked for the lines %q, want none", lines)
				}
			}
			if !slices.Equal(acts, want) {
				t.Errorf("the game got %v, want %v", acts, want)
			}
		})
	}
}

func Test_ERRAND_3_NeverThere(t *testing.T) {
	way := newGoOverWay("nobody", "nobody")
	p := Ped{}
	for sec := 1; sec < 180; sec++ {
		p.Y += 2
		if why := way.second(p, 40, false); why != "" {
			t.Fatalf("gave up after %d s: %s", sec, why)
		}
	}
	if why := way.second(p, 40, true); why != "" {
		t.Errorf("gave up while held: %s", why)
	}
	if way.second(p, 40, false) == "" {
		t.Error("still on the way after three minutes")
	}
	p = testPed("ce", 5)
	observeNPCs(snap(p))
	g := withFakeGame(t, snap(p))
	time.Sleep(300 * time.Millisecond)
	withNPC(p.ID, func(x *NPC) { x.Following, x.DetourUntil = true, time.Now().Add(time.Minute) })
	defer withNPC(p.ID, func(x *NPC) { x.Following = false })
	way = newGoOverWay(p.ID, p.ID)
	way.secs = 179
	if !way.over(p, "Fredrick", 40) || !npcSnapshot(p.ID).DetourUntil.IsZero() {
		t.Error("the errand goes on after three minutes")
	}
	eventually(t, "the end of the detour", 5*time.Second, func() bool { return g.sent("ACT detour " + p.ID + " " + noID + " end") })
}

func Test_ERRAND_7_PausedGame(t *testing.T) {
	p := testPed("cf", 5)
	observeNPCs(snap(p))
	worldMu.Lock()
	moved := lastGTMove
	lastGTMove = time.Time{}
	worldMu.Unlock()
	defer func() {
		worldMu.Lock()
		lastGTMove = moved
		worldMu.Unlock()
	}()
	way := newGoOverWay(p.ID, p.ID)
	for i := range 15 {
		if i == 10 {
			way.order = time.Now()
		}
		if way.over(p, "Fredrick", 10) {
			t.Fatal("the errand ended in a pause")
		}
	}
	if way.secs != 0 {
		t.Errorf("counted %d s of the pause", way.secs)
	}
}

func Test_ERRAND_8_OnTheSpot(t *testing.T) {
	p := testPed("cd", 5)
	observeNPCs(snap(p))
	withFakeGame(t, snap(p))
	time.Sleep(300 * time.Millisecond)
	key := npcSnapshot(p.ID).Key
	forget := func() {
		doneMu.Lock()
		delete(doneActs, key)
		doneMu.Unlock()
	}
	defer withNPC(key, func(x *NPC) { x.Following = false })
	for _, order := range []string{"PerformActivity", "HandsUp", "Wait", "StopEmote", "StandDown"} {
		t.Run(order, func(t *testing.T) {
			defer forget()
			withNPC(key, func(x *NPC) { x.Following, x.DetourUntil = true, time.Now().Add(time.Minute) })
			way := newGoOverWay(key, p.ID)
			noteDone(key, order, nil)
			for sec := 1; sec <= 60; sec++ {
				if way.over(p, "Fredrick", 10) {
					t.Fatalf("the order was cut short after %d s", sec)
				}
			}
			fleeing := p
			fleeing.Flee = true
			if way.over(fleeing, "Fredrick", 10) {
				t.Fatal("cut short while fleeing")
			}
			if !way.over(p, "Fredrick", 10) || !npcSnapshot(key).DetourUntil.IsZero() {
				t.Error("still off the follow after the order")
			}
		})
	}
}
