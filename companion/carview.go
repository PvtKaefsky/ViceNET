package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.0.83) The player's car as the neighbourhood sees it, and companions not nagging about the driving.
//
// Where a car shows up says as much as the car: a supercar pulling up in a poor area is rare and impressive (or
// marks you as a dealer or a target), a beater rolling into a rich one gets looked down on. People nearby who aren't
// with you get that, for as long as you're in the car or it's parked near where you got out (3 minutes).
//
// Driving nags: after you get in, your companions may say something about your speed or a red light once or twice;
// then that's said, and only real things (a crash, a near miss, the cops) get a reaction for the rest of the ride.

var (
	carViewMu   sync.Mutex
	lastCarMK   string
	lastCarTier string
	lastCarAt   time.Time
	lastCarX    float64
	lastCarY    float64
	wasInCar    bool
	lastCarID   string // (2.2.70) the entity of the car you were last in
	driveNags   int
	redNags     int       // (2.1.26) lines about a red light this ride
	redRanRide  bool      // (2.1.26) a red light was already reported this ride
	redLastAt   time.Time // (2.1.41) the last red light reported (any ride)
)

// notePlayerCar: every snapshot (events.go): the car you're in, and a fresh ride when you get in.
func notePlayerCar(s *Snapshot) {
	carViewMu.Lock()
	defer carViewMu.Unlock()
	if s.Player.Veh {
		if !wasInCar {
			driveNags, redNags, redRanRide = 0, 0, false // a new ride
		}
		wasInCar = true
		lastCarMK, lastCarTier, lastCarAt, lastCarX, lastCarY = s.Player.Vmk, playerCarTier(s), time.Now(), s.Player.X, s.Player.Y
		for _, v := range s.Vehs { // (2.2.70) which car it is, for "drive my car"
			if v.Mine && v.ID != "" {
				lastCarID = v.ID
			}
		}
		return
	}
	wasInCar = false
}

// playerCarTier: low | mid | high, from ViceNet's car list by model, else the game's vehicle class; a wreck is low.
func playerCarTier(s *Snapshot) string {
	tier := ""
	if v, ok := rtVehicles[normKey(s.Player.Vmk)]; ok && v.Name != "" {
		name := strings.ToLower(v.Name)
		for t, list := range carTiers {
			for _, c := range list {
				if c.model == name {
					switch t {
					case "beater", "truck":
						tier = "low"
					case "high", "super":
						tier = "high"
					default:
						tier = "mid"
					}
				}
			}
		}
	}
	if tier == "" && s.Player.VInfo != nil && s.Player.VInfo.Cls != nil {
		switch *s.Player.VInfo.Cls {
		case 5, 6, 7:
			tier = "high"
		case 0, 10, 11, 12, 13, 20:
			tier = "low"
		default:
			tier = "mid"
		}
	}
	if vi := s.Player.VInfo; vi != nil && vi.HP != nil {
		hp := *vi.HP
		if hp > 1.5 {
			hp /= 100
		}
		if hp < 0.35 {
			tier = "low"
		}
	}
	return tier
}

// carAreaNote: for someone near you (40 m) who isn't one of yours: your car against the neighbourhood.
func carAreaNote(n NPC) []string {
	if isCompanionNPC(n) {
		return nil
	}
	s := currentWorld()
	if s == nil {
		return nil
	}
	_, d, ok := nearPlayer(n)
	if !ok || d > 40 {
		return nil
	}
	carViewMu.Lock()
	mk, tier, at, cx, cy := lastCarMK, lastCarTier, lastCarAt, lastCarX, lastCarY
	carViewMu.Unlock()
	if tier == "" || mk == "" {
		return nil
	}
	if !s.Player.Veh && (time.Since(at) > 3*time.Minute || math.Hypot(s.Player.X-cx, s.Player.Y-cy) > 60) {
		return nil
	}
	dist := districtAt(cx, cy)
	area := districtWealth[dist]
	if dist == "" || area == "" {
		return nil
	}
	car := carDesc(mk)
	pn := playerName()
	verb := "is in"
	if !s.Player.Veh {
		verb = "just pulled up in"
	}
	switch {
	case area == "low" && tier == "high":
		return []string{fmt.Sprintf("%s %s %s. Around %s nobody has a car like that: it stands out, it's the talk of the block. People here are impressed, curious or jealous, and some figure they're a dealer, a baller or a mark.", pn, verb, car, dist)}
	case area == "mid" && tier == "high":
		return []string{fmt.Sprintf("%s %s %s: a flashy car for %s, people notice it.", pn, verb, car, dist)}
	case area == "high" && tier == "low":
		return []string{fmt.Sprintf("%s %s %s. In %s that looks out of place: people here look down on it, and on whoever drives it (the help, lost, broke, up to no good).", pn, verb, car, dist)}
	}
	return nil
}

var driveNagRe = regexp.MustCompile(`(?i)red light|slow (it )?down|speed|too fast|reckless|drive like|driving like|kill us|ease up|easy on the|brakes|lights? (was|were) red|ran (that|the) light`)

// countDriveNag: a companion's line in your car about how you drive.
func countDriveNag(id, text string) {
	s := currentWorld()
	if s == nil || !s.Player.Veh || !driveNagRe.MatchString(text) {
		return
	}
	if p, ok := s.ped(id); !ok || !p.Inpv {
		return
	}
	carViewMu.Lock()
	driveNags++
	if redNagRe.MatchString(text) {
		redNags++
	}
	carViewMu.Unlock()
}

// (2.1.26) lines about a red light: once one companion has said it, the red light is done for the ride.
var redNagRe = regexp.MustCompile(`(?i)red light|lights? (was|were|is) red|ran (that|the|a) (red|light)|run(ning)? (that|the|a|red) (red|light)|red-light`)

func redLightNagged() bool {
	carViewMu.Lock()
	defer carViewMu.Unlock()
	return redNags >= 1
}

// claimRedLight: true the first time in a ride; a ride reports at most one red light.
func claimRedLight() bool {
	carViewMu.Lock()
	defer carViewMu.Unlock()
	if redRanRide || redNags >= 1 || (!redLastAt.IsZero() && time.Since(redLastAt) < 10*time.Minute) {
		return false // (2.1.41) and at most one red light every 10 minutes, whatever the rides
	}
	redRanRide, redLastAt = true, time.Now()
	return true
}

func driveNagged() bool {
	carViewMu.Lock()
	defer carViewMu.Unlock()
	return driveNags >= 2
}

// driveNagNote: for a companion riding with you once the driving's been commented on twice.
func driveNagNote(n NPC) []string {
	if !isCompanionNPC(n) {
		return nil
	}
	p, _, ok := nearPlayer(n)
	if !ok || !p.Inpv {
		return nil
	}
	var out []string
	if w := currentWorld(); w != nil && w.Player.Veh && !w.Player.Drv {
		// (2.1.26) the player is a passenger: whoever's at the wheel owns the driving
		drv := "someone else"
		for _, q := range w.Peds {
			if q.Inpv && q.Drv && !q.Dead {
				drv = npcName(q.ID)
			}
		}
		if drv == npcName(n.ID) { // (2.2.69) said plainly: it's YOUR driving
			out = append(out, "YOU are driving: you're at the wheel and "+playerName()+" is your passenger. The driving, the speed, the bumps and the route are yours; never talk about "+playerName()+"'s driving or say they drive badly.")
		} else {
			out = append(out, playerName()+" is riding as a passenger, not driving: "+drv+" is at the wheel. Don't blame "+playerName()+" for the driving, the speed, the lights or anything the car does.")
		}
	}
	switch {
	case driveNagged():
		out = append(out, "You've already said your piece about "+playerName()+"'s driving this ride: don't bring up the speed or the red lights again. A crash, a near miss or the cops is different.")
	case redLightNagged():
		out = append(out, "The red light's already been mentioned this ride: don't bring up red lights again.")
	}
	return out
}

// playerCarNear (2.2.70): the car you were last in, if it's around (within r of p) with nobody at its wheel.
func playerCarNear(s *Snapshot, p Ped, r float64) (VehInfo, bool) {
	carViewMu.Lock()
	id := lastCarID
	carViewMu.Unlock()
	if id == "" || s == nil {
		return VehInfo{}, false
	}
	for _, v := range s.Vehs {
		if v.ID == id && v.Driver == "" && math.Hypot(v.X-p.X, v.Y-p.Y) <= r {
			return v, true
		}
	}
	return VehInfo{}, false
}
