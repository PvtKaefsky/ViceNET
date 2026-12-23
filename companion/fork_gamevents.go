package main

import (
	"math"
	"time"
)

const (
	attackGap  = time.Minute
	markerMove = 30
)

var (
	bizFarFor    = time.Minute
	visitGoneFor = 5 * time.Minute
)

// newAttack reports whether the player's damage on p, seen as o in the last snapshot, is an attack to record: the first
// one, or a drop in health at least attackGap after the last recorded one.
func newAttack(p, o Ped) bool {
	at, ok := dmgSeen[p.ID]
	return !ok || time.Since(at) >= attackGap && p.HP < o.HP
}

// rideMarkerMoved reports whether the map marker at x, y is more than markerMove metres from the last one the ride r saw,
// or the first it sees, and keeps it as the last one seen.
func rideMarkerMoved(r *Ride, x, y float64) bool {
	if r.marked && math.Hypot(x-r.mX, y-r.mY) <= markerMove {
		return false
	}
	r.mX, r.mY, r.marked = x, y, true
	return true
}

// visitTargetGone reports whether the person v visits has been missing from the game's picture for visitGoneFor. The time
// starts again after a break in the checks of over 30 seconds, as when the game is paused.
func visitTargetGone(v *Visit, s *Snapshot) bool {
	now := time.Now()
	paused := now.Sub(v.goneCheck) > 30*time.Second
	v.goneCheck = now
	if _, ok := s.ped(v.Target); ok || v.Target == "player" {
		v.goneSince = time.Time{}
		return false
	}
	if v.goneSince.IsZero() || paused {
		v.goneSince = now
	}
	return now.Sub(v.goneSince) >= visitGoneFor
}

// ofReleaseAll puts the people with these keys back in the companion loop.
func ofReleaseAll(keys []string) {
	for _, k := range keys {
		if id := npcSnapshot(k).ID; id != "" {
			ofRelease(id)
		}
	}
}
