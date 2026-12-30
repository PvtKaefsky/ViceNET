package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A companion at the wheel of YOUR car.
//   - at the end of a ride in your car they stay at the wheel ("stay"), and drive on when you mark another place;
//   - CruiseAround drives around with no destination ("cruising"), PullOver stops, both at the wheel;
//   - DriveFaster and DriveSlower change the pace;
//   - your car is "full", you're a passenger and nobody drives it: one of them takes the wheel.

// rideInTheirCar: the player rides in the driver's own car: the driver may go where they were headed, and gets out there.
func rideInTheirCar(n NPC, s *Snapshot) bool {
	ent := playerVehEnt(s)
	if ent != "" && ent == ownCarEnt(n) {
		return true
	}
	if n.Following || n.Guard {
		return false // a companion: whatever you two are in, they're with you
	}
	return !carIsMine(s, ent)
}

func carIsMine(s *Snapshot, ent string) bool {
	for _, v := range s.Vehs {
		if v.ID == ent && ent != "" {
			return v.Mine
		}
	}
	return false
}

func noDriver(id string) bool { return id == "" || id == noID }

// rideTo: the driver takes the player to pl: the ride going on gets the new place, else a ride begins.
func rideTo(n NPC, pl Place) error {
	if r := activeRide(n.Key); r != nil {
		rideMu.Lock()
		was, wx, wy := r.DestName, r.DX, r.DY
		r.DX, r.DY, r.DZ, r.HasDest, r.DestName = pl.X, pl.Y, pl.Z, true, pl.Name
		r.lastCmd = time.Time{}
		switch r.State {
		case "where_to", "boarding", "cruising", "stay":
			r.State = "driving"
		}
		rideMu.Unlock()
		docWrite("ride", destLine(r.Name, was, wx, wy, pl.X, pl.Y, pl.Name, "asked for, not off the map", ""))
		return nil
	}
	if _, err := startRide(n, "player", &pl, "they set off for "+pl.Name); err != nil {
		return err
	}
	rideMu.Lock()
	if r := rides[n.Key]; r != nil {
		r.Own = true
	}
	rideMu.Unlock()
	return nil
}

// drivesPlayer: they drive, and the player is in the car.
func drivesPlayer(s *Snapshot, id string) bool {
	if s == nil || !s.Player.Veh || s.Player.Drv {
		return false
	}
	p, ok := s.ped(id)
	return ok && p.Veh && p.Drv && p.Inpv && !p.Dead
}

// driveOnAsRide: after DriveUsThere has swapped the seats: the rest is a ride. The game's own task for it ends with them getting out to walk the last bit.
func driveOnAsRide(id string, pl Place, z float64) {
	pl.Z = z
	for i := 0; i < 10; i++ {
		time.Sleep(500 * time.Millisecond)
		if drivesPlayer(currentWorld(), id) {
			if err := rideTo(npcSnapshot(id), pl); err != nil {
				docWrite("ride", npcName(id)+": no ride ("+err.Error()+")")
			}
			return
		}
	}
}

// rideMode: cruise around, or stop at the side and stay ("cruising", "stay").
func rideMode(n NPC, state string) string {
	s := currentWorld()
	if !drivesPlayer(s, n.ID) {
		publish("action", n.Name, "not driving you: "+state+" left out", nil)
		return ""
	}
	r := activeRide(n.Key)
	rideMu.Lock()
	if state == "stay" && inDanger(s) {
		wheelHold[n.Key] = true // getaway.go: your word goes before the police
	} else {
		delete(wheelHold, n.Key)
	}
	rideMu.Unlock()
	if r == nil {
		if state == "stay" { // nothing going on that would drive on by itself: just the brakes
			sendCmd("ACT", "park", n.ID, noID, "stay") // curb.h
			return n.Name + " pulls over"
		}
		if _, err := startRide(n, "player", nil, "cruising around"); err != nil {
			return ""
		}
		if r = activeRide(n.Key); r == nil {
			return ""
		}
	}
	// the order goes first: asking the map can take 3 s (noteMark)
	rideMu.Lock()
	r.State, r.Own, r.asked = state, true, true
	r.toldStop, r.backToStop = time.Time{}, false
	if state == "stay" {
		r.floored, r.floorTold = false, time.Time{}
		r.pace, r.stayAt, r.toldStop = 0, time.Now(), time.Now()
	}
	r.speed = 0
	r.rollSince, r.stopAgain = time.Time{}, 0
	r.HasDest, r.DestName, r.lastCmd, r.slowSince = false, "", time.Time{}, time.Time{}
	r.markAsk++
	rideMu.Unlock()
	go noteMark(r)
	if state == "stay" {
		sendCmd("ACT", "park", n.ID, noID, "stay")
		return n.Name + " pulls over"
	}
	return n.Name + " drives you around"
}

// paceSpeed: m/s for a pace, -1 slower, 0 as usual (the plugin's kCalmSpeed), 1 faster.
func paceSpeed(pace int) int { return map[int]int{-1: 9, 0: 15, 1: 25}[pace] }

// paceArg: for a "drive_car" order: its sixth value is the speed, the fifth "rush" with the police on you. Nothing at the usual pace.
func paceArg(r *Ride) string {
	v := rideSpeed(r)
	if runs(r) {
		return fmt.Sprintf(",rush,%d", v) + calmArg(r)
	}
	if v == paceSpeed(0) {
		return lightsArg(r)
	}
	return fmt.Sprintf(",pace,%d", v) + lightsArg(r)
}

// cruiseArg: the same for "cruise".
func cruiseArg(r *Ride) string {
	if runs(r) {
		return fmt.Sprint(rideSpeed(r)) + ",rush" + calmArg(r)
	}
	return fmt.Sprint(rideSpeed(r)) + lightsArg(r)
}

// ridePace: a step faster (1) or slower (-1), on the drive going on. From fast, "slower" is back to the usual.
func ridePace(n NPC, step int) string {
	if !drivesPlayer(currentWorld(), n.ID) {
		publish("action", n.Name, "not driving you: the speed left as it is", nil)
		return ""
	}
	speed, faster := paceSpeed(step), step > 0
	if r := activeRide(n.Key); r != nil {
		rideMu.Lock()
		moving := r.State == "driving" || r.State == "cruising"
		if moving {
			if was := r.police; step < 0 && unfloor(r) && was == polFloor {
				step, r.pace = 0, 0 // back to the usual, as from fast
			}
			r.pace = max(-1, min(1, r.pace+step))
			r.speed, r.clearSince = 0, time.Time{}
			speed = rideSpeed(r)
		}
		rideMu.Unlock()
		if !moving {
			if s := currentWorld(); step > 0 && inDanger(s) { // told to stop, then "go!" with somebody on you
				return rideMode(n, "cruising")
			}
			return "" // standing: nothing to speed up
		}
	}
	sendCmd("ACT", "drive_pace", n.ID, noID, fmt.Sprint(speed))
	return n.Name + map[bool]string{true: " drives faster", false: " slows down"}[faster]
}

// newMark: the player marked another place on the map than the one known when they stopped or began to cruise.
func newMark(r *Ride) (Place, bool) {
	rideMu.Lock()
	asking := r.markAsk > 0
	rideMu.Unlock()
	if asking {
		return Place{}, false
	}
	x, y, z, on, told := waypointAsk()
	if !told { // paused: nothing known, so nothing new either
		return Place{}, false
	}
	if !on {
		r.seenWp = false
		return Place{}, false
	}
	if isAutoMark(x, y) { // automark.go: ViceNet's own, not a wish
		return Place{}, false
	}
	if r.seenWp && math.Hypot(x-r.wpX, y-r.wpY) < 30 {
		return Place{}, false
	}
	return Place{X: x, Y: y, Z: z, Name: describeLocation(x, y, 0)}, true
}

// noteMark: what's marked on the map at an order is not a new wish. Asked apart, and again until the game answers: a paused game doesn't, and an order
// sent meanwhile would be lost.
func noteMark(r *Ride) {
	x, y, _, on, told := waypointAsk()
	for i := 0; !told && i < 20; i++ {
		x, y, _, on, told = waypointAsk()
	}
	rideMu.Lock()
	if r.markAsk--; told && r.markAsk == 0 {
		r.seenWp, r.wpX, r.wpY = on, x, y
	}
	rideMu.Unlock()
}

// rideStill: nobody has told them something else meanwhile.
func rideStill(r *Ride, state string) bool {
	rideMu.Lock()
	defer rideMu.Unlock()
	return r.State == state
}

// stopLost: whatever else an order to stop may get lost in. Told to stop and still going faster than anybody looking for a place (5 m/s, curb.h), and
// not slowing down, for 4 s: the order again, 5 times at most.
func stopLost(r *Ride, v float64, now time.Time) bool {
	switch {
	case v < 8:
		r.rollSince, r.stopAgain = time.Time{}, 0
	case r.rollSince.IsZero() || v < r.rollFrom-2:
		r.rollSince, r.rollFrom = now, v
	case now.Sub(r.rollSince) >= 4*time.Second && r.stopAgain < 5:
		r.rollSince, r.rollFrom = now, v
		r.stopAgain++
		return true
	}
	return false
}

// rideLoose: "cruising" and "stay", a second of it. over: the ride has ended. (No time limit: a cruise lasts as long as you like.)
func rideLoose(r *Ride, s *Snapshot, dp Ped, aboard bool) (over bool) {
	rideMu.Lock()
	r.Started = time.Now()
	state := r.State
	rideMu.Unlock()
	end := func() bool {
		rideMu.Lock()
		if r.State == state {
			r.State = "arrived"
		}
		rideMu.Unlock()
		return true
	}
	if !aboard || !dp.Drv {
		if r.offSince.IsZero() {
			r.offSince = time.Now()
		}
		if time.Since(r.offSince) < 3*time.Second {
			return false
		}
		if state == "cruising" && dp.Drv {
			sendCmd("ACT", "park", r.Driver, noID, "out")
		}
		return end()
	}
	r.offSince = time.Time{}
	if pl, ok := newMark(r); ok {
		rideMu.Lock()
		r.DX, r.DY, r.DZ, r.HasDest, r.DestName, r.lastCmd = pl.X, pl.Y, pl.Z, true, pl.Name, time.Time{}
		r.State = "driving"
		rideMu.Unlock()
		noteDest(r, "", 0, 0)
		rideSay(r, fmt.Sprintf("(%s marked where to go on the map: %s. You're driving there now. Say something short.)", r.PassName, pl.Name), P1Directed)
		return false
	}
	if state == "stay" && stopLost(r, s.Player.Speed, time.Now()) {
		docWrite("ride", r.Name+" was told to pull over and drives on: told again")
		sendCmd("ACT", "park", r.Driver, noID, "stay")
	}
	if state != "cruising" || !rideStill(r, state) { // told to stop while the map was asked
		return false
	}
	// the game's own driving around, given once, and again when the car has stood still for long (a light is shorter)
	if s.Player.Speed > 1.5 {
		r.slowSince = time.Time{}
	} else if r.slowSince.IsZero() {
		r.slowSince = time.Now()
	}
	if r.lastCmd.IsZero() || !r.slowSince.IsZero() && time.Since(r.slowSince) > 25*time.Second && time.Since(r.lastCmd) > 25*time.Second {
		r.lastCmd = time.Now()
		sendCmd("ACT", "cruise", r.Driver, noID, cruiseArg(r))
	}
	return false
}

// holdAtWheel: held there while the ride drives (the companion loop keeps off them), and over to that loop while they're stopped: it leaves them in
// their seat, and they can get out with you, or fight.
func holdAtWheel(r *Ride) {
	switch {
	case !r.madeComp:
	case r.State == "stay" && !r.freed:
		r.freed = true
		sendCmd("ACT", "unbusy", r.Driver, noID, "")
		unregisterPackage(r.Driver, BusyPackage)
	case r.freed && (r.State == "driving" || r.State == "cruising"):
		r.freed = false
		sendCmd("ACT", "busy", r.Driver, noID, "1800000,3000")
		registerPackage(r.Driver, BusyPackage, 40, 0, false, "none", "", "ride")
	}
}

// stayAtWheel: a ride in your car has arrived: they stop, stay in it, and it can go on from there.
func stayAtWheel(r *Ride, shop bool) {
	rideMu.Lock()
	r.State, r.pace, r.stayAt = "stay", 0, time.Now()
	r.markAsk++
	dest := r.DestName
	rideMu.Unlock()
	go noteMark(r)
	sendCmd("ACT", "park", r.Driver, noID, "stay") // curb.h: to the curb, and it stays stopped
	docWrite("ride", r.Name+" stays at the wheel of your car ("+dest+")")
	line := fmt.Sprintf("(You've arrived %s with %s. You stay at the wheel. Say you're here; you can ask where to next.)", atThePlace(dest), r.PassName)
	if shop { // workshop.go: no way in known yet
		line = fmt.Sprintf("(You've stopped outside %s with %s. You don't know the way in with a car. Say you're here, and offer them the wheel to drive in this once: next time you'll know. Short.)", dest, r.PassName)
		rideMu.Lock()
		wheelOffered[r.Key] = time.Now()
		rideMu.Unlock()
	}
	rideSay(r, line, P1Directed)
	addMemory(r.Key, "You drove "+r.PassName+" to "+dest)
	emitEvent("ride_arrived", map[string]any{"destination": dest}, r.Driver, r.Passenger, EmitOpts{Text: r.Name + " drove " + r.PassName + " to " + dest, Importance: 2})
}

// wheelTaker: which of the ones without a seat takes the free wheel of the car the player is a passenger in, "" when it isn't free. last: who drove
// it before goes first.
func wheelTaker(keys []string, s *Snapshot, last string) string {
	ent := playerVehEnt(s)
	if ent == "" || s.Player.Drv || len(keys) == 0 {
		return ""
	}
	free := false
	for _, v := range s.Vehs {
		if v.ID == ent {
			free = noDriver(v.Driver)
		}
	}
	for _, p := range s.Peds {
		if p.Inpv && p.Drv {
			free = false
		}
	}
	if !free {
		return ""
	}
	if k := wheelNow(); k != "" && slices.Contains(keys, k) {
		return k
	}
	for _, k := range keys {
		if npcSnapshot(k).CarSeat == "driver" {
			return k
		}
	}
	for _, k := range keys {
		if k == last {
			return k
		}
	}
	return keys[0]
}

// takeFreeWheel: assignOverflow's first step. The ones still without a place are returned.
func takeFreeWheel(keys []string, s *Snapshot) []string {
	rideMu.Lock()
	last, at := "", time.Time{}
	for k, r := range rides {
		if r.Passenger == "player" && r.Started.After(at) {
			last, at = k, r.Started
		}
	}
	rideMu.Unlock()
	k := wheelTaker(keys, s, last)
	if k == "" {
		return keys
	}
	n := npcSnapshot(k)
	sendCmd("INTOVEH", n.ID, playerVehEnt(s), "-1")
	docWrite("companion", npcName(n.ID)+" takes the free wheel of the car you're in (no other seat left)")
	var rest []string
	for _, x := range keys {
		if x != k {
			rest = append(rest, x)
		}
	}
	return rest
}

func init() {
	at := func(p Ped, n NPC, s *Snapshot) bool { return p.Veh && p.Drv && p.Inpv && s.Player.Veh }
	actionDefs = append(actionDefs,
		&ActionDef{Name: "CruiseAround", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: just drive around, nowhere in particular, until they say or mark a place or want to stop (\"just cruise\", \"drive around\", \"let's ride\", \"anywhere\").",
			Effect:      "you drive around with no destination (TASK_VEHICLE_DRIVE_WANDER)", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return rideMode(n, "cruising") }},
		&ActionDef{Name: "PullOver", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: pull over, stop, and stay at the wheel (\"stop here\", \"pull over\", \"park\", \"wait a second\").",
			Effect:      "you brake to a stop and stay in the driver's seat", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "PullOver") }},
		&ActionDef{Name: "DriveFaster", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: speed up (\"faster\", \"step on it\", \"hurry up\"). Where you're going stays the same.",
			Effect:      "you drive faster (SET_DRIVE_TASK_CRUISE_SPEED)", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "DriveFaster") }},
		&ActionDef{Name: "DriveSlower", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: slow down, without stopping (\"slow down\", \"not so fast\"). Where you're going stays the same.",
			Effect:      "you drive slower (SET_DRIVE_TASK_CRUISE_SPEED)", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "DriveSlower") }})
}

// wheelAsked: the player asked the one driving them, in plain words, to drive around or to stop, and the answer isn't a no: GLM 5.2 says yes and
// leaves the ACTION out in 3 of 18. Only when that action is theirs to use (they're driving you). "" else.
var (
	cruiseAskRe = regexp.MustCompile(`(?i)\b(cruis(e|ing|in')\b|(just|let'?s|keep) (drive|driving|drivin'?|ride|riding|ridin'?)\b( around)?[.!]?$|(drive|driving|drivin'?|ride|riding|ridin'?) (us )?around\b)`)
	stopAskRe   = regexp.MustCompile(`(?i)\b(pull (over|up here)|stop (the car|here|right here)|park (here|it|this( thing)?|us|the (car|ride|whip|truck)|right here|(up )?(over )?there)|pull (it|the car) over)\b|^\W*(just |now )?park( up)?\W*$|^\W*(\w+, ?)?((ok|okay|just|now|please|then|go|go ahead and|can you|could you),? )*park (around|somewhere|nearby|near|close|right|by|behind|next|along|on the|in the|at the)\b`)
	fasterAskRe = regexp.MustCompile(`(?i)(\b(go|drive|driving|move) (a (bit|little) )?faster\b|\b(go|drive) fast\b|^faster\b|\bspeed (it |this thing )?up\b|\bstep on it\b|\bpunch it\b|\bhit the gas\b)`)
	slowerAskRe = regexp.MustCompile(`(?i)(\b(go|drive|driving) (a (bit|little) )?slower\b|^slower\b|\bslow (it )?down( a (bit|little))?(,? (man|bro|girl|please))?[.!]*$|\b(not (so|too|that)|too) fast[.!]*$)`)
	wheelNoRe   = regexp.MustCompile(`(?i)(\bno way\b|\bhell no\b|\bforget it\b|\b(ain'?t|not) (goin'?|going|drivin'?|driving|stoppin'?|stopping)\b|(^|[.!*] )(no|nope)[.,!])`)
	askNotRe    = regexp.MustCompile(`(?i)\b(don'?t|do not|never|stop (cruis|driv|rid)\w*|no more|yesterday|last night|remember|earlier|were|was)\b`)
)

func wheelAsked(said, reply string) string {
	act := lightsAsked(said)
	if floorAsked(said) { // no stopping for the lights either
		act = "FloorIt"
	}
	if act != "" && !soundsLikeDecline(reply) && !wheelNoRe.MatchString(reply) { // its "don't stop at the lights" is no "don't"
		return act
	}
	if said == "" || askNotRe.MatchString(said) || soundsLikeDecline(reply) || wheelNoRe.MatchString(reply) {
		return ""
	}
	switch {
	case stopAskRe.MatchString(said):
		return "PullOver"
	case fasterAskRe.MatchString(said):
		return "DriveFaster"
	case slowerAskRe.MatchString(said):
		return "DriveSlower"
	case cruiseAskRe.MatchString(said):
		return "CruiseAround"
	}
	return ""
}

var offWheelRe = regexp.MustCompile(`(?i)\b(get|hop|step|jump|climb) (the (hell|fuck) )?(out|off)\b|\bleave\b|\bon foot\b`)

// insteadOfPark: "Park it" answered by getting out of the car: they stop and stay, unless getting out was said too.
func insteadOfPark(said, action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "leavevehicle", "stepoutofcar":
		return !offWheelRe.MatchString(said)
	}
	return false
}

// paceNote: for the driver's prompt, while moving.
func paceNote(r *Ride) string {
	if r.Passenger != "player" {
		return ""
	}
	return map[int]string{-1: " You're going slow, as they asked.", 0: "", 1: " You're going fast, as they asked."}[r.pace] + floorNote(r) + lightsNote(r) + jamNote(r) + " Faster or slower: DriveFaster, DriveSlower."
}

// rideLooseNote: for the driver's prompt.
func rideLooseNote(r *Ride) string {
	switch r.State {
	case "cruising":
		return fmt.Sprintf("You're driving %s around, nowhere in particular: that's what they wanted. A place they name: SetRideDestination. To stop: PullOver.%s", r.PassName, paceNote(r))
	case "stay":
		where, how := "", "stopped"
		if r.DestName != "" {
			where = " " + atThePlace(r.DestName)
		}
		// told they were stopped while the car pushes against a wall, they would deny it
		if s := currentWorld(); s != nil && s.Player.Veh && s.Player.Speed > 0.7 && time.Since(r.stayAt) > 20*time.Second {
			how = "meant to be stopped, but the car is still moving, maybe pushing against something: if they complain, they're right, own up to it"
		}
		return fmt.Sprintf("You're at the wheel, %s%s, with %s in the car. A place they name: SetRideDestination. Just driving around: CruiseAround. Pulling over again: PullOver.", how, where, r.PassName)
	}
	return ""
}
