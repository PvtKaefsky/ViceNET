package main

import (
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// "Floor it" holds until the player says otherwise. While their foot is down, the actions that end or turn the drive (PullOver, LeaveVehicle,
// GiveWheel, another destination) are only done when the player's words ask for them: not offered to the AI, and turned down in runActionLLM. The
// menus and E don't come through here. The same in any getaway, "floor it" said or not, until it's over or the car is wedged for good.

const (
	holdStop  = "stop"
	holdSlow  = "slow"
	holdRoam  = "cruise"
	holdWheel = "wheel"
	holdOut   = "out"
	holdPlace = "place"
)

// what ends or turns the drive -> the kind of words it takes. The ones that need a player's order anyway (AttackTarget) aren't here.
var floorHeldActs = map[string]string{
	"pullover": holdStop, "wait": holdStop, "waithere": holdStop, "waitincar": holdStop,
	"driveslower": holdSlow, "obeylights": holdSlow,
	"cruisearound": holdRoam,
	"givewheel":    holdWheel, "switchseat": holdWheel, "setcarseat": holdWheel,
	"leavevehicle": holdOut, "stepoutofcar": holdOut, "stopfollowing": holdOut, "followonfoot": holdOut, "followincar": holdOut, "followplayerincar": holdOut,
	"walkaway": holdOut, "flee": holdOut, "cower": holdOut, "handsup": holdOut, "recklessride": holdOut, "useowncar": holdOut, "getincar": holdOut,
	"gotonearestcar": holdOut, "hijacknearestcar": holdOut, "hijackcarforplayer": holdOut, "goseeperson": holdOut, "fetchperson": holdOut, "delivermessage": holdOut,
	"setridedestination": holdPlace, "changedestination": holdPlace, "driveusthere": holdPlace, "drivetolocation": holdPlace, "giveride": holdPlace, "giveridetoperson": holdPlace,
}

const (
	holdStopWords = `\b(stop|park|parking|parkin'?|pull (it |this |the car )?(over|up|in)|wait (here|in|by|for|up|a)|hold up|brakes?|drop(ping|pin'?)? (me|us|off|here)|let (me|us) out|para|pare|encosta|estaciona|espera|freia)\b|^\W*wait\W*$`
	holdOutWords  = `\b(get|getting|hop|step|jump|climb|bail) .{0,12}\b(out|off)\b|\bleave (the|this|it)\b|\bon foot\b|\bwalk\b|\bfollow me\b|\b(steal|jack|hijack|grab|take) .{0,20}\b(car|ride|whip|truck|bike)\b|\b(own|your) car\b|\b(sai|desce) d[oe]\b`
)

var holdWords = map[string]*regexp.Regexp{
	holdStop:  regexp.MustCompile(`(?i)` + holdStopWords),
	holdSlow:  regexp.MustCompile(`(?i)\b(slow\w*|easy|careful\w*|normal\w*|chill|calm|brakes?|devagar|calma|reduz\w*)\b|\b(not (so|too|that)|too) fast\b`),
	holdRoam:  cruiseAskRe,
	holdWheel: regexp.MustCompile(`(?i)\b(wheel|seats?|switch|swap|volante|(i'?ll|let me|lemme|i wanna|i want to|i'?m gonna) drive|(move|scoot) over)\b`),
	holdOut:   regexp.MustCompile(`(?i)` + holdStopWords + `|` + holdOutWords),
	holdPlace: regexp.MustCompile(`(?i)\b(gps|ping|pin|waypoint|marker|map|destination|route|mechanic|repair|spray|hospital|airport|home|go back|casa|leva (a gente|me)|me leva)\b` +
		`|\b(us|me|go|get|over|up|down|right|drive|to) there\b|\bturn (left|right|around|over|back|here|at)\b|\bfollow (the|that|this|him|her|them)\b` +
		`|\b(go|going|goin'?|get|take|drive|driving|drivin'?|head|heading|headin'?|bring|run|ride|swing|stop|pull|park|floor it)\b.{0,30}\b(to|by|at|for|toward|towards)\b`),
}

var (
	heardMu  sync.Mutex
	carHeard []carLine // what you said in the car lately, oldest first

	holdNotRe  = regexp.MustCompile(`(?i)\bwhy\b|\bdid (you|u)\b|\bwithout\b|\bno (stopping|stoppin'?|slowing)\b|\bnon-?stop\b|\bn[a\x{e3}]o\b`)
	clauseRe   = regexp.MustCompile(`[.!?;,]+`)
	questionRe = regexp.MustCompile(`[^.!?]*\?`)
	// in so many places' names that they say nothing about which one
	placeCommon = map[string]bool{"little": true, "great": true, "street": true, "store": true, "place": true, "north": true, "south": true, "point": true, "nearest": true, "right": true}
)

type carLine struct {
	said   string
	at     time.Time
	driver bool // said to the one driving you, or to everybody
}

func noteCarLine(said string, toDriver bool) {
	heardMu.Lock()
	defer heardMu.Unlock()
	if len(carHeard) >= 8 {
		carHeard = append(carHeard[:0:0], carHeard[1:]...)
	}
	carHeard = append(carHeard, carLine{said, time.Now(), toDriver})
}

const wedgedFor = time.Minute // the car won't go: getting out, or the wheel to you, is theirs to choose again

// floorHolds: told to floor it, or in a getaway, and driving. rideMu held.
func floorHolds(r *Ride) bool {
	return r.Passenger == "player" && (r.State == "driving" || r.State == "cruising") && (r.floored || fleeing(r.police) || time.Since(r.floorTold) < 5*time.Second)
}

// floorRide: the ride that is held so: whose, and since when.
func floorRide() (key string, since, wedged time.Time) {
	rideMu.Lock()
	defer rideMu.Unlock()
	for k, r := range rides {
		if floorHolds(r) {
			return k, r.floorTold, r.wedgedAt
		}
		if !r.floored {
			r.floorTold = time.Time{} // it was for a chase, and that's over
		}
	}
	return "", time.Time{}, time.Time{}
}

// saysSo: a clause of the line asks for this kind of thing: "don't stop", "why did you pull over" don't.
func saysSo(kind, said string) bool {
	for _, c := range clauseRe.Split(said, -1) {
		if holdWords[kind].MatchString(c) && !askNotRe.MatchString(c) && !holdNotRe.MatchString(c) {
			return true
		}
	}
	return false
}

func namesPlace(said, place string) bool {
	said = " " + strings.Join(strings.FieldsFunc(strings.ToLower(said), notWord), " ") + " "
	for _, w := range strings.FieldsFunc(strings.ToLower(place), notWord) {
		if len(w) >= 4 && !placeCommon[w] && strings.Contains(said, " "+w+" ") {
			return true
		}
	}
	return false
}

func notWord(r rune) bool { return strings.ContainsRune(" ,.!?;:-/()\"*", r) }

// offeredIt: they asked about it, in one of their last lines ("Want me to pull over?"): then a yes is an order.
func offeredIt(n NPC, kind string) bool {
	seen := 0
	for i := len(n.History) - 1; i >= 0 && seen < 3; i-- {
		if n.History[i].Speaker != n.Name {
			continue
		}
		seen++
		for _, q := range questionRe.FindAllString(n.History[i].Text, -1) {
			if holdWords[kind].MatchString(q) {
				return true
			}
		}
	}
	return false
}

// floorKeeps: this action of theirs is left out, because they're to keep driving flat out and nothing you said asks for it. params nil: is it worth offering.
func floorKeeps(n NPC, action string, params map[string]string) bool {
	action = strings.ToLower(strings.TrimSpace(action))
	kind, held := floorHeldActs[action]
	if !held || params["_forced"] == "1" || params["_byuser"] == "1" {
		return false
	}
	if calmKeeps(n, action) { // calmwheel.go: the wheel, at any pace
		return true
	}
	key, since, wedged := floorRide()
	if key == "" || kind != holdPlace && time.Since(wedged) < wedgedFor {
		return false
	}
	driver := n.Key == key
	if !driver && action != "changedestination" { // the others may do as they like, but the mark on the map steers
		return false
	}
	heardMu.Lock()
	lines := append([]carLine(nil), carHeard...)
	heardMu.Unlock()
	for i, l := range lines {
		if time.Since(l.at) > wheelLateFor || driver && !l.driver {
			continue
		}
		if kind != holdPlace && !l.at.After(since) { // "floor it" took that back
			continue
		}
		if saysSo(kind, l.said) || kind == holdPlace && namesPlace(l.said, params["place"]+" "+params["destination"]) {
			return false
		}
		if kind == holdPlace && params == nil && !floorAsked(l.said) { // it may be a place's name alone: judged by what they choose
			return false
		}
		if i == len(lines)-1 && utf8.RuneCountInString(l.said) < 40 && yesRe.MatchString(l.said) && !floorAsked(l.said) && offeredIt(n, kind) {
			return false
		}
	}
	return true
}
