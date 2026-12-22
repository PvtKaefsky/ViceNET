package main

import (
	"slices"
	"testing"
)

func dropOffered(id string) bool {
	return slices.ContainsFunc(eligibleFor(id), func(a *ActionDef) bool { return a.Name == "DropYourGun" })
}

func gunScene(t *testing.T, digits string, follower bool) (*Snapshot, *Ped, *Ped) {
	t.Helper()
	p, other := testPed("e"+digits, 3), testPed("f"+digits, 6)
	p.Armed, p.Wpn, p.Follower = true, 1, follower
	s := snap(p, other)
	s.Player.Armed = true
	observeNPCs(s)
	old := currentWorld()
	setWorld(s)
	clearAttackOrder()
	t.Cleanup(func() { clearAttackOrder(); setWorld(old) })
	return s, &s.Peds[0], &s.Peds[1]
}

func Test_GUN_9_AttackOrderKeepsTheGun(t *testing.T) {
	_, p, _ := gunScene(t, "1", true)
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
	s, p, other := gunScene(t, "2", true)
	friend := testPed("d2", 4)
	friend.Follower, friend.Aimg = true, true
	s.Peds = append(s.Peds, friend)
	p, other = &s.Peds[0], &s.Peds[1]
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
		s.Player.Aim, s.Player.Armed, other.Aimg, other.Dead = c.aim, c.armed, c.aiming, c.dead
		if got := dropOffered(p.ID); got != c.want {
			t.Errorf("%s: may drop the gun %v, want %v", c.name, got, c.want)
		}
	}
	s.Player.Aim, s.Player.Armed = other.ID, true
	notePlayerOrder("Drop your gun or I'll shoot")
	if dropOffered(p.ID) {
		t.Error("the companion may drop their gun on words meant for the one the player aims at")
	}
}

func Test_GUN_11_StrangerMayDropTheGun(t *testing.T) {
	s, p, other := gunScene(t, "3", false)
	notePlayerOrder("Стреляй в него!")
	s.Player.Aim = other.ID
	if !dropOffered(p.ID) {
		t.Error("a stranger can't drop their gun")
	}
}
