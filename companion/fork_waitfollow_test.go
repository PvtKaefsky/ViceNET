package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func waitOrders(t *testing.T, digits string, orders ...string) []string {
	t.Helper()
	p := testPed(digits, 3)
	s := snap(p)
	s.Player.Veh = slices.Contains(orders, "FollowPlayerInCar")
	observeNPCs(s)
	script, summaries := C().CompanionScript, C().MemorySummaries
	updateConfig(func(c *Config) {
		c.MemorySummaries = false
		if slices.Contains(orders, "BecomeCompanion") {
			c.CompanionScript = "follow"
		}
	})
	t.Cleanup(func() {
		updateConfig(func(c *Config) { c.CompanionScript, c.MemorySummaries = script, summaries })
	})
	g := withFakeGame(t, s)
	worldMu.Lock()
	lastGTMove = time.Now()
	worldMu.Unlock()
	withNPC(p.ID, func(x *NPC) { x.Following, x.Waiting = true, false })
	carFollowMu.Lock()
	carFollow[npcSnapshot(p.ID).Key] = &carFollowState{}
	carFollowMu.Unlock()
	t.Cleanup(func() {
		stopCarFollow(npcSnapshot(p.ID).Key)
		withNPC(p.ID, func(x *NPC) { x.Following, x.Waiting = false, false })
		if slices.Contains(orders, "BecomeCompanion") {
			eventually(t, "the follow package", 5*time.Second, func() bool { return hasPackage(p.ID, FollowPackage) })
		}
		companionPackages(p.ID, false, false)
	})
	for _, name := range orders {
		if name == "lose the package" {
			unregisterPackage(p.ID, WaitPackage)
			withNPC(p.ID, func(x *NPC) { x.Waiting = true })
			sendCmd("ACT", "test_mark", p.ID, noID, "")
			continue
		}
		if name == "Teleport All" {
			opts := groupOptions()
			opts[slices.IndexFunc(opts, func(o tbOpt) bool { return o.label == name })].run()
			continue
		}
		if name == "two fights end" {
			endBrawl(&brawl{a: p.ID, b: "player", a0: -999})
			time.Sleep(300 * time.Millisecond)
			endBrawl(&brawl{a: p.ID, b: "player", a0: -999})
			time.Sleep(12500 * time.Millisecond)
			continue
		}
		a := actionByName(name)
		if a.eligible != nil && !a.eligible(p, npcSnapshot(p.ID), s) {
			t.Fatalf("%s is not offered", name)
		}
		a.run(s, npcSnapshot(p.ID), nil)
	}
	sendCmd("ACT", "test_end", p.ID, noID, "")
	var acts []string
	eventually(t, "the game got every command", 5*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		acts = nil
		for _, c := range g.cmds {
			if f := strings.Fields(c); len(f) > 2 && f[0] == "ACT" && f[2] == p.ID {
				acts = append(acts, f[1])
			}
		}
		return slices.Contains(acts, "test_end")
	})
	if npcSnapshot(p.ID).Waiting || hasPackage(p.ID, WaitPackage) {
		t.Error("still recorded as waiting")
	}
	return acts[:slices.Index(acts, "test_end")]
}

func countAct(acts []string, name string) int {
	n := 0
	for _, a := range acts {
		if a == name {
			n++
		}
	}
	return n
}

func Test_WAIT_1_EveryFollowOrderEndsTheWait(t *testing.T) {
	for _, order := range []string{"FollowOnFoot", "FollowInCar", "BecomeCompanion", "FollowPlayerInCar", "ComeAlong"} {
		t.Run(order, func(t *testing.T) {
			acts := waitOrders(t, "71", "WaitHere", order)
			if !slices.Contains(acts, "hold_here") || countAct(acts, "come_along") != 1 {
				t.Errorf("the game got %v, want hold_here and one come_along", acts)
			}
			if order == "FollowPlayerInCar" && slices.Index(acts, "car_follow") < slices.Index(acts, "come_along") {
				t.Errorf("the game got %v, want come_along before car_follow", acts)
			}
		})
	}
}

func Test_WAIT_2_NoWaitNoComeAlong(t *testing.T) {
	for _, order := range []string{"FollowOnFoot", "FollowInCar", "BecomeCompanion", "FollowPlayerInCar"} {
		t.Run(order, func(t *testing.T) {
			if acts := waitOrders(t, "72", order); countAct(acts, "come_along") != 0 {
				t.Errorf("the game got %v, want no come_along", acts)
			}
		})
	}
}

func Test_WAIT_3_OutOfTheCarAfterTheWait(t *testing.T) {
	acts := waitOrders(t, "73", "WaitInCar", "FollowOnFoot")
	along := slices.Index(acts, "come_along")
	if countAct(acts, "come_along") != 1 || !slices.Contains(acts[:along], "unbusy") || acts[len(acts)-1] != "leave_vehicle" {
		t.Errorf("the game got %v, want unbusy, one come_along and leave_vehicle last", acts)
	}
}

func Test_WAIT_4_WaitWithoutItsPackage(t *testing.T) {
	for _, order := range []string{"FollowOnFoot", "FollowInCar", "BecomeCompanion", "FollowPlayerInCar"} {
		t.Run(order, func(t *testing.T) {
			acts := waitOrders(t, "74", "WaitHere", "lose the package", order)
			if acts = acts[slices.Index(acts, "test_mark"):]; countAct(acts, "come_along") != 1 {
				t.Errorf("the game got %v, want one come_along", acts)
			}
		})
	}
}

func Test_WAIT_5_AFightEndsTheWait(t *testing.T) {
	acts := waitOrders(t, "75", "WaitHere", "two fights end")
	if countAct(acts, "unbusy") != 1 || countAct(acts, "come_along") != 2 {
		t.Errorf("the game got %v, want one unbusy for the wait and one come_along for each fight", acts)
	}
}

func Test_WAIT_6_TeleportAllEndsTheWait(t *testing.T) {
	for _, wait := range []string{"WaitHere", "WaitInCar"} {
		t.Run(wait, func(t *testing.T) {
			acts := waitOrders(t, "76", wait, "Teleport All")
			if want := []string{"comp_fix", "comp_bring"}; !slices.Equal(acts[len(acts)-2:], want) {
				t.Errorf("the game got %v, want %v last", acts, want)
			}
		})
	}
	t.Run("no wait", func(t *testing.T) {
		if acts := waitOrders(t, "76", "Teleport All"); !slices.Equal(acts, []string{"comp_bring"}) {
			t.Errorf("the game got %v, want comp_bring alone", acts)
		}
	})
}
