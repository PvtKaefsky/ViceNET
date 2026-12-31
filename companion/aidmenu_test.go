package main

import (
	"strings"
	"testing"
	"time"
)

func aidAll(string) bool { return true }

func aidCounts(s *Snapshot, z, a int) *Snapshot { s.Player.Zbx, s.Player.Adr = &z, &a; return s }

// Zombix sits in the first empty place of "Give..." only while he has one; nothing else on any page moves.
func TestAidGivePage(t *testing.T) {
	give := menuPage("Give...", true, false, aidAll)
	s := aidCounts(snap(), 2, 0)
	if got := strings.Join(aidPageFor(s, "Give...", give), "|"); got != "Give Weapon|Give Bag|Zombix||Back" {
		t.Error(got)
	}
	if got := strings.Join(give, "|"); got != "Give Weapon|Give Bag|||Back" {
		t.Error("the page itself changed: ", got)
	}
	for _, x := range []*Snapshot{aidCounts(snap(), 0, 3), snap(), nil} {
		if got := strings.Join(aidPageFor(x, "Give...", give), "|"); got != "Give Weapon|Give Bag|||Back" {
			t.Error("without Zombix: ", got)
		}
	}
	if got := strings.Join(aidPageFor(s, menuOthers, menuPage(menuOthers, true, false, aidAll)), "|"); got != "Give Item|Follow Me|Get Contact|Zombix|Anims" { // (2.5.7)
		t.Error("Interact: ", got)
	}
	if got := strings.Join(aidPageFor(s, menuOthers, menuPage(menuOthers, false, false, aidAll)), "|"); got != "Give Item|Zombix" {
		t.Error("Interact, not adult: ", got)
	}
	if got := strings.Join(aidPageFor(s, "Take...", menuPage("Take...", true, false, aidAll)), "|"); strings.Contains(got, aidZombix) {
		t.Error("Take...: ", got)
	}
	if menuNext("", aidPage) != aidPage || strings.Join(menuPage(aidPage, false, false, aidAll), "|") != aidAdrenaline {
		t.Error("the Revive page")
	}
}

// Revive: on anybody down or dead (a companion, or anyone else: not a protected character), while he has Adrenaline; within the limit when one is set.
func TestAidRevive(t *testing.T) {
	cfgMu.Lock()
	old := cfg.AidReviveLimitS
	cfg.AidReviveLimitS = 0
	cfgMu.Unlock()
	defer func() { cfgMu.Lock(); cfg.AidReviveLimitS = old; cfgMu.Unlock() }()

	up := Ped{ID: "aid-mate", Human: true, HP: 200, X: 2, Follower: true}
	stranger := Ped{ID: "aid-stranger", Human: true, HP: 200, X: 2}
	prot := Ped{ID: "aid-prot", Human: true, HP: 200, X: 2, Prot: true}
	aidTrack(snap(up, stranger, prot))
	up.Follower, up.Dead, stranger.Dead, prot.Dead = false, true, true, true // death lets go of the follower
	s := aidCounts(snap(up, stranger, prot), 0, 1)
	aidTrack(s)
	if got := strings.Join(companionMenuPeople(s), ","); got != "!aid-mate,!aid-stranger" {
		t.Error(got)
	}
	if menuRoot(s, "aid-mate") != aidPage || menuRoot(s, "aid-stranger") != aidPage || menuRoot(s, "aid-prot") == aidPage {
		t.Error("the first page")
	}
	aidMu.Lock()
	if !aidWith["aid-mate"].with || aidWith["aid-stranger"].with {
		t.Error("only the companion follows him again")
	}
	aidMu.Unlock()
	if got := companionMenuPeople(aidCounts(snap(up, stranger), 1, 0)); len(got) != 0 {
		t.Error("no Adrenaline: ", got)
	}
	far := up
	far.X = companionMenuRange + 1
	if got := companionMenuPeople(aidCounts(snap(far), 0, 1)); len(got) != 0 {
		t.Error("too far: ", got)
	}

	// an hour later: still, with no limit; not with a limit of a minute
	aidMu.Lock()
	aidWith["aid-mate"].downAt = time.Now().Add(-time.Hour)
	aidMu.Unlock()
	if !aidIsDown(s, "aid-mate") {
		t.Error("no limit: an hour is fine")
	}
	cfgMu.Lock()
	cfg.AidReviveLimitS = 60
	cfgMu.Unlock()
	if aidIsDown(s, "aid-mate") || !aidTooLate("aid-mate") {
		t.Error("past the limit")
	}

	// downed, alive and still following: Revive, not Companion
	knocked := Ped{ID: "aid-knocked", Human: true, HP: 120, X: 1, Follower: true}
	aidTrack(snap(knocked))
	knocked.Down = true
	s2 := aidCounts(snap(knocked), 0, 1)
	aidTrack(s2)
	if got := strings.Join(companionMenuPeople(s2), ","); got != "!aid-knocked" {
		t.Error("downed: ", got)
	}
	// up again on his own and no longer with him: forgotten
	knocked.Down, knocked.Follower = false, false
	aidTrack(snap(knocked))
	if _, ok := aidDownFor("aid-knocked"); ok {
		t.Error("still remembered")
	}
}

func TestAidWhy(t *testing.T) {
	for why, want := range map[string]string{
		"the player has no Zombix":           "You have no Zombix",
		"the player has no Adrenaline":       "You have no Adrenaline",
		"they aren't hurt":                   "Rosa isn't hurt",
		"they are down: it takes Adrenaline": "Rosa is down: it takes Adrenaline",
		"the game doesn't get them up":       "The Adrenaline didn't get Rosa up; you still have it",
		"too far apart":                      "Rosa is too far away",
		"not in a vehicle":                   "Not in a vehicle",
	} {
		if got := aidWhy("Rosa", aidZombix, why); got != want {
			t.Errorf("%q: %q", why, got)
		}
	}
}

// Who saw it remembers it only if they are with him; never the one it happened to, nor a passer-by.
func TestAidSawIt(t *testing.T) {
	s := snap(Ped{ID: "aid-w-mate", Human: true, Follower: true}, Ped{ID: "aid-w-street", Human: true}, Ped{ID: "aid-w-back", Human: true, Follower: true})
	worldMu.Lock()
	old := world
	world = s
	worldMu.Unlock()
	defer func() { worldMu.Lock(); world = old; worldMu.Unlock() }()
	if got := strings.Join(aidSawIt([]string{"aid-w-mate", "aid-w-street", "aid-w-back", "player", ""}, "aid-w-back", "k-back"), ","); got != "aid-w-mate" {
		t.Error(got)
	}
}

// Knocked out cold after a gunshot: death state 0, lying limp, 10 of 150 health: Revive.
func TestAidKnockedOut(t *testing.T) {
	ko := Ped{ID: "aid-ko", Human: true, HP: 150, X: 1, Follower: true}
	aidTrack(snap(ko))
	ko.Ragdoll, ko.HP = true, 10
	s := aidCounts(snap(ko), 0, 1)
	aidTrack(s)
	if got := strings.Join(companionMenuPeople(s), ","); got != "!aid-ko" {
		t.Error(got)
	}
}
