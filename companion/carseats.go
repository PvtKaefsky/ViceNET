package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Each companion's own place in your car, kept with them until you let them go (a restart keeps it): "you drive from now on", "you ride in the front
// passenger seat", "you come with me in the back". E beside your car: you get in as the passenger and the driver takes the wheel
// (plugin/src/passengerkey.h). F: you drive, and they ride along. Nobody told them a place: any free seat. Said to them, with the action SetCarSeat,
// /seat <name> <place>, or on the dashboard (Settings, Companions).

var carSeatRoles = map[string]int{"driver": 1, "front": 2, "back": 3}

func carSeatWords(seat string) string {
	return map[string]string{"driver": "drives", "front": "front passenger seat", "back": "back seat"}[seat] + map[bool]string{true: "any free seat"}[carSeatRoles[seat] == 0]
}

// setCarSeat: seat "" = no place of their own. One driver and one in the front: whoever had it loses it.
func setCarSeat(id, seat string) error {
	if seat != "" && carSeatRoles[seat] == 0 {
		return fmt.Errorf("no such place: %q (driver, front, back or any)", seat)
	}
	n := npcSnapshot(id)
	if n.Key == "" || (seat != "" && !isCompanionNPC(n)) {
		return fmt.Errorf("only a companion has a place in your car")
	}
	if n.CarSeat == seat {
		return nil
	}
	if seat == "driver" || seat == "front" {
		for _, x := range allNPCs() {
			if x.Key != n.Key && x.CarSeat == seat {
				withNPC(x.Key, func(y *NPC) { y.CarSeat = "" })
				docWrite("companion", x.Name+" no longer has that place in your car: "+carSeatWords(seat))
			}
		}
	}
	withNPC(n.Key, func(x *NPC) { x.CarSeat = seat })
	if n.VNID == "" && seat != "" && currentWorld() != nil {
		persistNPC(n.ID, "has a place in "+playerName()+"'s car") // as after two minutes of following: they're back after a restart
	}
	saveNPCStore()
	sendCarSeats()
	docWrite("companion", n.Name+"'s place in your car: "+carSeatWords(seat))
	uiHintMsg(n.Name + " in your car: " + carSeatWords(seat))
	return nil
}

// carSeatList: "<ped>:<role>,..." of the companions in the world who have a place.
func carSeatList() string {
	var l []string
	wheel := wheelNow() // told to drive for now: before the driver for good
	npcMu.Lock()
	for _, n := range npcs { // every 5 s: not a copy of everybody
		r := carSeatRoles[n.CarSeat]
		if wheel != "" && n.Key == wheel {
			r = 1
		} else if wheel != "" && r == 1 {
			r = 0
		}
		if r > 0 && isCompanionNPC(*n) && !n.Deceased && n.ID != "" {
			l = append(l, fmt.Sprintf("%s:%d", n.ID, r))
		}
	}
	npcMu.Unlock()
	slices.Sort(l)
	return strings.Join(l, ",")
}

func sendCarSeats() { sendCmd("CARSEATS", carSeatList()) }

// runCarSeats: the plugin forgets with the game, and people come back as another entity: the list again every 5 s.
func runCarSeats() {
	had := false
	for range time.Tick(5 * time.Second) {
		if currentWorld() == nil {
			continue
		}
		if l := carSeatList(); l != "" || had {
			sendCmd("CARSEATS", l)
			had = l != ""
		}
	}
}

// carSeatNote: for their prompt, "" without a place.
func carSeatNote(n NPC) string {
	if !isCompanionNPC(n) {
		return ""
	}
	pn := playerName()
	switch n.CarSeat {
	case "driver":
		return "whenever you and " + pn + " take the car, you're the one who drives (unless " + pn + " takes the wheel): " + pn + " asked you to"
	case "front":
		return "your place in " + pn + "'s car is the front passenger seat: " + pn + " asked you to"
	case "back":
		return "your place in " + pn + "'s car is the back seat: " + pn + " asked you to"
	}
	return ""
}

var (
	seatStandRe = regexp.MustCompile(`(?i)\b(from now on|always|every ?time|when(ever)? (we|i) (ride|drive|roll|get in|take)|your (spot|seat|place|job)|(my|our) (new |designated |personal )?driver)\b`)
	seatNotRe   = regexp.MustCompile(`(?i)(\?|\b(don'?t|do not|never|not|yesterday|last night|remember|earlier|were|was|used to|if)\b)`)
	seatAnyRe   = regexp.MustCompile(`(?i)(\b(sit|ride) (wherever|anywhere)\b|\bany seat\b|\bno (fixed|set) seat\b|\b(don'?t|do not) (have|need) to drive (anymore|any more|no more|from now on)\b|\bnot (my|our|the) driver (anymore|any more|no more)\b)`)
	seatFrontRe = regexp.MustCompile(`(?i)(\bshotgun( seat)?\b[^a-z]*(from|every|always|$)|\b(ride|riding|sit|sitting|go|come|get|take|you'?re|you|is|goes|rides|sits|takes)( with me)?( in| on| up| at)*( the| my)? ((front[a-z]?|fornt|frnt|fron)( passenger)?( seat)?|passenger seat|shotgun)\b)`)
	seatBackRe  = regexp.MustCompile(`(?i)\b(ride|riding|sit|sitting|go|come|get|take|you'?re|you|is|goes|rides|sits|takes)( with me)?( (in|on)( the)? (back[a-z]?|bakc|bcak|bac|bak)| ((in|on|at|to) )?(the )?(back ?seat|rear seat))\b`)
	seatDriveRe = regexp.MustCompile(`(?i)\b(you'?re driving|(you|you'?ll|you will|is|gonna) (be )?(always )?(drive|driving|the driver|my driver|our driver)|drives|(my|our) (new |designated |personal )?driver|(take|takes|on|behind) the wheel)\b`)
	seatCutRe   = regexp.MustCompile(`(?i)[.;!,\n]+| and\b| then\b`)
)

// seatOrders: who was told which place, by key. people: names as said, lower case, to key; to: who the line was said to. Driving and nothing about it being
// for good is an order for now (the action TakeDriverSeat), unless the line gives out several places.
func seatOrders(said string, people map[string]string, to string) map[string]string {
	out, _ := seatOrdersNow(said, people, to)
	return out
}

// seatOrdersNow: and who is told to drive for now ("" for nobody), wheelnow.go.
func seatOrdersNow(said string, people map[string]string, to string) (map[string]string, string) {
	out, now, wheel := map[string]string{}, map[string]string{}, ""
	forGood := seatStandRe.MatchString(said)
	for _, part := range seatCutRe.Split(said, -1) {
		part = ruNamesSaid(part, people)
		at := len(part)
		for name, key := range people {
			if m := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\b`).FindStringIndex(part); m != nil && m[0] < at {
				at, to = m[0], key // the first one named
			}
		}
		if to == "" {
			continue
		}
		if seatAnyRe.MatchString(part) {
			out[to] = ""
			continue
		}
		if seatNotRe.MatchString(part) {
			continue
		}
		switch {
		case theirRideRe.MatchString(part) && seatDriveRe.MatchString(part): // "you drive your own car"
		case !forGood && saidDriveNow(part):
			now[to], wheel = "driver", to
		case seatDriveRe.MatchString(part):
			if forGood {
				out[to] = "driver"
			} else {
				now[to] = "driver"
			}
		case seatFrontRe.MatchString(part):
			out[to] = "front"
		case seatBackRe.MatchString(part):
			out[to] = "back"
		}
	}
	if len(out) > 0 {
		for k, v := range now {
			if _, ok := out[k]; !ok {
				out[k] = v
			}
		}
	}
	return out, wheel
}

// seatOrdersSaid: the player's line. /seat <name> <place> is true: nothing left to say to anybody.
func seatOrdersSaid(target, text string) bool {
	if s := currentWorld(); s != nil {
		if say, is := shopCommand(text, s.Player.X, s.Player.Y); is { // shoplock.go
			uiHintMsg(say)
			return true
		}
	}
	people, only := map[string]string{}, ""
	count := map[string]int{}
	k := 0
	for _, n := range allNPCs() {
		if !isCompanionNPC(n) || n.Deceased || n.ID == "" {
			continue
		}
		k++
		only = n.Key
		full := strings.ToLower(strings.TrimSpace(n.Name))
		people[full] = n.Key
		if f := strings.Fields(full); len(f) > 1 {
			count[f[0]]++
			people[f[0]] = n.Key
		}
	}
	for f, c := range count {
		if c > 1 {
			delete(people, f) // two of them: the full name
		}
	}
	delete(people, "")
	if f := strings.Fields(strings.ToLower(text)); len(f) > 0 && (f[0] == "/seat" || f[0] == "/seats") {
		if len(f) >= 3 {
			seat := f[len(f)-1]
			if seat == "any" {
				seat = ""
			}
			if key := people[strings.Join(f[1:len(f)-1], " ")]; key != "" {
				if err := setCarSeat(key, seat); err != nil {
					uiHintMsg(err.Error())
				}
				return true
			}
		}
		uiHintMsg("Your companions' places in the car: /seat <name> driver|front|back|any")
		return true
	}
	wheelSaid(text, target) // wheelsaid.go
	if k == 0 {
		return false
	}
	to := ""
	if n := npcSnapshot(target); target != "" && target != noID && isCompanionNPC(n) {
		to = n.Key
	} else if (target == "" || target == noID || target == groupTarget) && k == 1 {
		to = only
	}
	orders, wheel := seatOrdersNow(text, people, to)
	for key, seat := range orders {
		if key != wheel {
			wheelNowOver(key)
		}
		_ = setCarSeat(key, seat)
	}
	if wheel != "" {
		driveNow(wheel)
	}
	return false
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "SetCarSeat", Category: "Companion", DefaultOn: true, Params: `{"seat": "driver, front, back, or any"}`,
		Description: "The player gives you a place of your own in their car, for every ride from now on: the one who drives, the front passenger, the back seat, or any seat again (\"you drive from now on\", \"you always ride up front\"). Not for one ride only.",
		Effect:      "their place in your car is kept until you let them go", When: "following the player",
		eligible: func(p Ped, n NPC, s *Snapshot) bool { return n.Following || p.Follower },
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			seat := strings.ToLower(strings.TrimSpace(prm["seat"]))
			if seat == "any" {
				seat = ""
			} else if seat == "" {
				return ""
			}
			if err := setCarSeat(n.Key, seat); err != nil {
				return err.Error()
			}
			return ""
		}})
}
