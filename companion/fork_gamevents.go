package main

import (
	"math"
	"time"
)

const (
	attackGap  = time.Minute
	markerMove = 30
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

// ofReleaseAll puts the people with these keys back in the companion loop.
func ofReleaseAll(keys []string) {
	for _, k := range keys {
		if id := npcSnapshot(k).ID; id != "" {
			ofRelease(id)
		}
	}
}
