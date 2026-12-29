package main

// (2.4.0) The game's own staff are gone from a place that's yours. Standing in your business's premises or your
// building (the same records and spots as property_access.go), the people the game itself put there to work (its
// service staff: the clerk at the register, the shop assistant, the bartender) are taken out of the world, so
// nobody the game runs is left there to warn you off the back room or set off its trespass warning. It keeps
// looking every 2 s while you're there, so a clerk the game puts back is taken out too.
//
// Never taken: your companions and bodyguards, the staff you hired (Staff), anyone ViceNet made or brought (a
// visitor, the owner or manager who came over), a story character or a mission's ped, the police, anyone in a car,
// customers (the game's ordinary people), the dead. ViceNet's record of someone (their name, memories, phone
// number) stays: only the game's body is removed. Settings → World Registry: "Send the game's own staff home in
// places you own" (owned_place_clear_staff) turns it off.

import (
	"strings"
	"sync"
	"time"
)

var (
	ownedClearMu   sync.Mutex
	ownedClearGone = map[string]time.Time{} // ped id -> when it was removed (not asked again)
	ownedClearHard = map[string]bool{}      // ped id -> the hard removal was sent too
	ownedClearIn   string                   // the place the player is in ("" = none)
	ownedClearLeft time.Time                // when they left it
	ownedClearSaid = map[string]bool{}      // place -> the notice was shown this visit
)

func ownedStaffLoop() {
	for {
		time.Sleep(2 * time.Second)
		func() {
			defer func() { _ = recover() }()
			ownedStaffTick(currentWorld())
		}()
	}
}

// spawnedByVN: ViceNet made this body (a visitor, a respawn, someone it brought over).
func spawnedByVN(ent string) bool {
	spawnedMu.Lock()
	defer spawnedMu.Unlock()
	loadSpawned()
	_, ok := spawned[ent]
	return ok
}

// gameStaffAt: someone the game put to work at the player's place, who may be taken out.
func gameStaffAt(p Ped, a accessSpot, s *Snapshot) bool {
	if !p.Human || p.Dead || p.Down || p.Prot || p.Follower || p.Guard || p.Veh || p.ID == "" || p.ID == s.Player.ID {
		return false
	}
	g := groupName(uint32(p.Grp))
	if g == "COP" || g == "REL_PLAYER_COP" || g == "MILITARY" || g == "PLAYER" || g == "REL_PLAYER_ALLY" || g == "REL_COMPANION_GROUP" {
		return false
	}
	in := int64(0)
	if p.Int != nil && *p.Int > 0 {
		in = *p.Int
	}
	if !a.covers(p.X, p.Y, p.Z, in) {
		return false
	}
	n := npcSnapshot(p.ID)
	if strings.HasPrefix(n.Key, "vn:") || n.Following || n.Guard || isCompanionID(p.ID) || spawnedByVN(p.ID) {
		return false
	}
	if n.Key != "" {
		if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
			return false
		}
	}
	return g == "REL_SERVICE" || g == "REL_BOUNCER" || g == "REL_GUARD" || n.Key != "" && n.ObservedWorkProperty == a.propID
}

func ownedStaffTick(s *Snapshot) {
	if s == nil || !C().WorldRegistry || !C().OwnedPlaceClearStaff || (s.Player.X == 0 && s.Player.Y == 0) {
		return
	}
	worldEnsure()
	wrMu.Lock()
	a, ok := accessSpotAtLocked(s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior)
	wrMu.Unlock()
	ownedClearMu.Lock()
	if !ok {
		if ownedClearIn != "" {
			ownedClearIn, ownedClearLeft = "", time.Now()
		}
		if !ownedClearLeft.IsZero() && time.Since(ownedClearLeft) > 2*time.Minute {
			ownedClearSaid = map[string]bool{} // a new visit gets its one notice
		}
		ownedClearMu.Unlock()
		return
	}
	ownedClearIn = a.propID
	for id, at := range ownedClearGone {
		if time.Since(at) > 10*time.Minute {
			delete(ownedClearGone, id)
			delete(ownedClearHard, id)
		}
	}
	ownedClearMu.Unlock()

	var names []string
	for _, p := range s.Peds {
		ownedClearMu.Lock()
		at, done := ownedClearGone[p.ID]
		hard := ownedClearHard[p.ID]
		ownedClearMu.Unlock()
		if done {
			// still there 6 s after the game's deferred removal (the game keeps some of its own): out at once, or
			// hidden for good where they stand (the asi's despawn_hard)
			if !hard && time.Since(at) > 6*time.Second && !p.Dead && !p.Prot {
				ownedClearMu.Lock()
				ownedClearHard[p.ID] = true
				ownedClearMu.Unlock()
				sendCmd("ACT", "despawn_hard", p.ID, noID, "")
				docWrite("staff", npcName(p.ID)+" was still there: removed again (hard)")
			}
			continue
		}
		if !gameStaffAt(p, a, s) {
			continue
		}
		n := npcSnapshot(p.ID)
		ownedClearMu.Lock()
		ownedClearGone[p.ID] = time.Now()
		ownedClearMu.Unlock()
		sendCmd("ACT", "despawn", p.ID, noID, "")
		who := firstNonEmpty(n.Name, "a worker")
		names = append(names, who)
		docWrite("staff", who+" (the game's staff) taken out of "+a.name+": it's "+playerName()+"'s, so nobody the game runs warns them off there")
	}
	if len(names) == 0 {
		return
	}
	go clearTrespassNear(a.x, a.y, 60)
	ownedClearMu.Lock()
	said := ownedClearSaid[a.propID]
	ownedClearSaid[a.propID] = true
	ownedClearMu.Unlock()
	if !said {
		uiToast(a.name + " is yours: the game's own staff there have gone home, so nobody warns you off the back")
	}
}
