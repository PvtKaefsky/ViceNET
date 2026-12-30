package main

import (
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

// "You drive", on foot beside your car: DriveTheirCar. They get in at the wheel of your car and wait there for you (the plugin's wheelAhead,
// passengerkey.h); you get in (E), and it is a ride as any other. Taking the wheel was only offered to somebody who sat in the car already, and
// UseOwnCar was the nearest thing to it on foot. In plain words, "you drive" is that order also when the AI answers yes with another car's action, or
// with none. "Your car", "follow me": left as they are.

var (
	youDriveRe  = regexp.MustCompile(`(?i)(\b(you|u|ya)(('?re| are)( gonna| going to)?| can| could| should| gotta| wanna| want to| have to|'?ll| will)? (drive|driving|drivin'?)\b|\btake the wheel\b|\b(get|hop|jump) (behind|on|at) the wheel\b|\b(get|hop|jump) in the driver'?s seat\b|\bdrive my (car|ride|whip|truck)\b)`)
	notDriveRe  = regexp.MustCompile(`(?i)(\b(do|did|does|how|way|when|while|if|what|where|why|who|like|since|don'?t|not|never|yesterday|last night|remember|earlier|were|was|used to)\b|\bme (crazy|nuts|insane|mad|up)\b)`)
	theirRideRe = regexp.MustCompile(`(?i)(\b(your|ur|yo) (own )?(car|ride|whip|truck|van|bike)\b|\byours\b|\bfollow (me|us)\b)`)
)

// driveMineAsked: the player's line asks them to drive now, in his car, and the answer isn't a no.
func driveMineAsked(said, reply string) bool {
	return youDriveRe.MatchString(said) && !notDriveRe.MatchString(said) && !theirRideRe.MatchString(said) && !seatStandRe.MatchString(said) &&
		!soundsLikeDecline(reply) && !wheelNoRe.MatchString(reply)
}

// insteadOfMine: what the AI answers with that DriveTheirCar replaces then.
var insteadOfMine = map[string]bool{"": true, "none": true, "useowncar": true, "giveride": true, "gotonearestcar": true, "getincar": true, "followincar": true, "takedriverseat": true}

// theirCarNear: the car the player last drove, parked near him with nobody at the wheel, for a companion on foot; "" else.
func theirCarNear(p Ped, n NPC, s *Snapshot) string {
	if s == nil || s.Player.Veh || p.Veh || p.Dead || p.Down || !isCompanionNPC(n) || activeRide(n.Key) != nil {
		return ""
	}
	mine := myParkedCar(s) // parkedmine.go
	if mine == "" {
		return ""
	}
	for _, v := range s.Vehs {
		if v.ID != mine {
			continue
		}
		if v.Cls != nil {
			switch *v.Cls {
			case 8, 13, 14, 15, 16, 21: // bikes, boats, aircraft, trains
				return ""
			}
		}
		if !noDriver(v.Driver) || v.Speed > 1 || math.Hypot(v.X-s.Player.X, v.Y-s.Player.Y) > 40 || math.Hypot(v.X-p.X, v.Y-p.Y) > 60 {
			return ""
		}
		return v.ID
	}
	return ""
}

type wheelPlace struct {
	pl Place
	at time.Time
}

var (
	hopInMu     sync.Mutex // onHopIn
	wheelDestMu sync.Mutex
	wheelDest   = map[string]wheelPlace{} // by key: the place named with the order, until you're in
)

// wheelDestOf: once.
func wheelDestOf(key string) (Place, bool) {
	wheelDestMu.Lock()
	defer wheelDestMu.Unlock()
	w, ok := wheelDest[key]
	delete(wheelDest, key)
	return w.pl, ok && time.Since(w.at) < 4*time.Minute
}

func driveTheirCar(s *Snapshot, n NPC, place string) string {
	p, _ := s.ped(n.ID)
	car := theirCarNear(p, n, s)
	if car == "" {
		publish("action", n.Name, "DriveTheirCar: your car isn't here, or somebody is at its wheel", nil)
		return ""
	}
	wheelDestMu.Lock()
	delete(wheelDest, n.Key)
	if place = strings.TrimSpace(place); place != "" && !isMapMark(place) {
		if pl, ok := resolvePlace(place, n.ID); ok {
			wheelDest[n.Key] = wheelPlace{pl, time.Now()}
		}
	}
	wheelDestMu.Unlock()
	sendCmd("ACT", "my_wheel", n.ID, car, "")
	return n.Name + " gets in at the wheel of your car"
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "DriveTheirCar", Category: "Rides", DefaultOn: true, Params: `{"destination": "optional: a place name they gave"}`,
		Description: "Get in at the wheel of the PLAYER'S car, parked here, and wait for them to get in as your passenger: you drive (\"you drive\", \"take the wheel\", \"drive my car\"). Not for your own car: that's UseOwnCar or GiveRide.",
		Effect:      "they get into the driver's seat of your car and wait for you (3 minutes at most)", When: "a companion on foot, your car parked close by with nobody at the wheel",
		eligible: func(p Ped, n NPC, s *Snapshot) bool { return theirCarNear(p, n, s) != "" },
		run:      func(s *Snapshot, n NPC, prm map[string]string) string { return driveTheirCar(s, n, prm["destination"]) }})
}
