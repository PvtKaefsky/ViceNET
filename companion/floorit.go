package main

import (
	"regexp"
	"time"
)

// "Floor it": whoever drives you drives as in a getaway, with nobody after you: the getaway's speed and style, round the cars and
// through the lights (getaway.go, polFloor). To the place you were going, or just on. Until "slower", "stop at the lights", a stop, or the end of
// the ride. With somebody after you it's a getaway already: then it is "faster", as before.

const floorWord = " puts the foot down"

var (
	floorRe    = regexp.MustCompile(`(?i)\bfloor (it|this( (thing|car|bitch|whip))?)\b|\bp[e\x{e9}] na t[a\x{e1}]bua\b`)
	floorNotRe = regexp.MustCompile(`(?i)\b(don'?t|do not|never|stop|didn'?t|if|when|yesterday|last night|remember|earlier|were|was|did|why|who|he|she|they)\b.{0,20}\bfloor `)
)

func floorAsked(said string) bool { return floorRe.MatchString(said) && !floorNotRe.MatchString(said) }

func rideFloor(n NPC) string {
	s := currentWorld()
	if !drivesPlayer(s, n.ID) {
		publish("action", n.Name, "not driving you: the speed left as it is", nil)
		return ""
	}
	r := activeRide(n.Key)
	if inDanger(s) {
		msg := ridePace(n, 1)
		if r = activeRide(n.Key); r != nil {
			rideMu.Lock()
			r.floorTold = time.Now() // floorhold.go
			rideMu.Unlock()
		}
		return msg
	}
	going := false
	if r != nil {
		rideMu.Lock()
		going = r.State == "driving" || r.State == "cruising"
		rideMu.Unlock()
	}
	if !going { // standing, or no drive yet: off
		if rideMode(n, "cruising") == "" {
			return ""
		}
		if r = activeRide(n.Key); r == nil {
			return ""
		}
	}
	rideMu.Lock()
	r.floored, r.floorTold = true, time.Now() // rideGetaway gives the order, within a second
	r.pace = max(0, r.pace)
	rideMu.Unlock()
	return n.Name + floorWord
}

// unfloor: driving as usual again. rideMu held. True: they had their foot down.
func unfloor(r *Ride) bool {
	was := r.floored
	r.floored, r.floorTold = false, time.Time{}
	if r.police == polFloor {
		r.police, r.speed, r.lastCmd, r.clearSince = polNone, 0, time.Time{}, time.Time{}
	}
	return was
}

const floorHoldNote = " It's their call, not yours: you keep going flat out. Stopping, slowing down, going somewhere else, getting out or giving up the wheel only when they say so; don't announce any of it by yourself."

// floorNote: for the driver's prompt.
func floorNote(r *Ride) string {
	if r.police == polFloor {
		return " You've got your foot down, through the lights and round the traffic, because they asked for it; nobody is after you." + floorHoldNote
	}
	if floorHolds(r) {
		return floorHoldNote
	}
	if calmHolds(r) { // calmwheel.go
		return calmNote
	}
	return ""
}

func init() {
	at := func(p Ped, n NPC, s *Snapshot) bool { return p.Veh && p.Drv && p.Inpv && s.Player.Veh }
	actionDefs = append(actionDefs,
		&ActionDef{Name: "FloorIt", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: drive flat out, as in a getaway, though nobody is after you (\"floor it\"). Through the lights and round the traffic. Only when they ask for exactly that; just faster is DriveFaster.",
			Effect:      "you drive as in a getaway until told to slow down", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "FloorIt") }})
}
