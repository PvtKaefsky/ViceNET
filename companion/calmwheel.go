package main

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Nobody leaves the wheel on their own on an ordinary drive either: a LeaveVehicle or FollowOnFoot that comes with a line about something else would
// leave the car in the street, or in a repair shop with nobody at the wheel. floorhold.go holds much more, but only flat out. Here only what gives up
// the wheel, only a companion's, and not what fear does (Flee, Cower, HandsUp). The player's words open it, as there.

var calmHeldActs = map[string]bool{
	"leavevehicle": true, "stepoutofcar": true, "followonfoot": true, "followincar": true, "followplayerincar": true, "stopfollowing": true, "walkaway": true,
	"givewheel": true, "switchseat": true, "setcarseat": true,
	"useowncar": true, "getincar": true, "gotonearestcar": true, "hijacknearestcar": true,
}

// "come with me", "let's go inside": out of the car as well
var calmOutRe = regexp.MustCompile(`(?i)\bcome (on|with|along|in|inside)\b|\b(go|going|goin'?|head|heading|headin'?|step) in(side)?\b|\binside\b|\bvem comigo\b|\bvamos entrar\b`)

const shopStays = 2 * time.Minute // at the wheel inside a repair shop: the shop needs a moment, then the wheel is offered (offerWheel)

// calmHolds: driving you, at any pace, on the way into a shop, or waiting in it. rideMu held.
func calmHolds(r *Ride) bool {
	if r.Passenger != "player" {
		return false
	}
	switch r.State {
	case "driving", "cruising", "garage":
		return true
	case "stay":
		return time.Since(r.shopIn) < shopStays
	}
	return false
}

func calmRide(key string) (held bool, wedged time.Time) {
	rideMu.Lock()
	defer rideMu.Unlock()
	r := rides[key]
	return r != nil && calmHolds(r), wedgedOf(r)
}

func wedgedOf(r *Ride) time.Time {
	if r == nil {
		return time.Time{}
	}
	return r.wedgedAt
}

// calmKeeps: this action of the driver's is left out: it gives up the wheel, and nothing you said lately asks for it.
func calmKeeps(n NPC, action string) bool {
	action = strings.ToLower(strings.TrimSpace(action))
	if !calmHeldActs[action] || !isCompanionNPC(n) {
		return false
	}
	held, wedged := calmRide(n.Key)
	if !held || time.Since(wedged) < wedgedFor || !drivesPlayer(currentWorld(), n.ID) {
		return false
	}
	kind := floorHeldActs[action]
	heardMu.Lock()
	lines := append([]carLine(nil), carHeard...)
	heardMu.Unlock()
	for i, l := range lines {
		if !l.driver || time.Since(l.at) > wheelLateFor {
			continue
		}
		if saysSo(kind, l.said) || kind == holdOut && calmOutRe.MatchString(l.said) && !holdNotRe.MatchString(l.said) {
			return false
		}
		if i == len(lines)-1 && utf8.RuneCountInString(l.said) < 40 && yesRe.MatchString(l.said) && offeredIt(n, kind) {
			return false
		}
	}
	return true
}

const calmNote = " You stay at the wheel until they say otherwise, whatever happens on the road."
