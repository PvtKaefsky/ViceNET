package main

import "strings"

// Somebody in the player's car knows it isn't theirs, in every prompt. A conversation says whose car it is (carOwnNote, promptExtras); a quick
// reaction has only their record ("Your car") and selfNow ("YOU are the one driving").

// notMyCarNote: "" when it's their own car, or when that can't be told.
func notMyCarNote(p Ped, s *Snapshot) string {
	if s == nil || !p.Veh || !p.Inpv || !s.Player.Veh || p.Vmk == "" {
		return ""
	}
	n := npcSnapshot(p.ID)
	ent, own := playerVehEnt(s), ownCarEnt(n)
	if ent != "" && ent == own {
		return ""
	}
	if n.Car == nil && own == "" {
		return "" // nothing known of a car of theirs: a stranger giving a lift may well be in it
	}
	if n.Car != nil && strings.EqualFold(strings.TrimLeft(n.Car.MK, "0"), strings.TrimLeft(p.Vmk, "0")) && (ent == "" || own == "") {
		return "" // the same model as theirs, and no telling which one this is
	}
	whose := "the one " + playerName() + " goes around in"
	if o, ok := playerCarOwner(s); ok {
		whose = o.Name + "'s"
	}
	mine := ""
	if n.Car != nil {
		if t := strings.TrimSpace(n.Car.Color + " " + n.Car.Name); t != "" {
			mine = " (yours is a " + t + ", and it isn't this one)"
		}
	}
	return "this car is NOT yours, it's " + whose + mine + ": never call it \"my car\", and don't talk as if " + playerName() + " were a guest in your car"
}
