package main

import (
	"math"
	"strings"
)

// (2.1.49) Whose car the player is in: a companion's own car (the one ViceNet spawned or tagged as theirs), or
// not. Companions know when you got into their car and drive it, versus your own car or one you stole.

// playerVehEnt: the entity of the vehicle the player is in (the same model, within 4 m of them).
func playerVehEnt(s *Snapshot) string {
	if s == nil || !s.Player.Veh || s.Player.Vmk == "" {
		return ""
	}
	ent, best := "", 4.0
	for _, v := range s.Vehs {
		if !strings.EqualFold(strings.TrimLeft(v.MK, "0"), strings.TrimLeft(s.Player.Vmk, "0")) {
			continue
		}
		if d := math.Hypot(v.X-s.Player.X, v.Y-s.Player.Y); d < best {
			best, ent = d, v.ID
		}
	}
	return ent
}

// playerCarOwner: the person whose own car the player is in ("" when it's nobody ViceNet knows).
func playerCarOwner(s *Snapshot) (NPC, bool) {
	ent := playerVehEnt(s)
	if ent == "" {
		return NPC{}, false
	}
	for _, n := range personas() {
		if !n.Deceased && ownCarEnt(n) == ent {
			return n, true
		}
	}
	return NPC{}, false
}
