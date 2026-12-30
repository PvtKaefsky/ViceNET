package main

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"
)

// A companion at the wheel, you their passenger, and the police or somebody attacking you. Nothing changes until they see you; from then on the driver
// goes fast and round the traffic. It stays so while they've lost sight of you and for a minute after it's over (polAway), unless you ask for slower.
// A wedged car backs up and turns off to one side, then to the other, and then they say so. More speed where the road is clear, in a getaway and out
// of it (roadSpeed).

const (
	polNone = iota // no stars, or the police haven't seen you yet
	polSeen        // they see you: get away
	polLow         // stars, but they've lost sight of you (the grey ones): fast all the same
)

const (
	wedgedR     = 10.0            // m: within this much for wedgedAfter, in a getaway: wedged
	wedgedAfter = 3 * time.Second // (nobody waits at a light then)
	wedgedRest  = 15 * time.Second
	chaseRest   = 4 * time.Second         // the same with somebody on you
	stillChase  = 2 * time.Second         // not moving at all, with somebody on you: no need for wedgedAfter
	stillLoose  = 4 * time.Second         // the same with nobody behind
	sideMost    = 4500 * time.Millisecond // off to the side after backing up, at most
	sideFar     = 15.0                    // m from where they were wedged: far enough
	clearFor    = 5 * time.Second         // at (nearly) the speed they were given for this long: the road is clear
	clearLong   = 15 * time.Second        // the same, unhurried, for more than clearFast
	clearFast   = 20                      // m/s
	bendG       = 3.0                     // m/s2 sideways: a bend taken quickly
	clearChase  = 2 * time.Second         // the same in a getaway
	aboardFor   = 3 * time.Second
	awayFor     = 60 * time.Second // after the last of them: still fast
	looseWedged = 8 * time.Second  // wedgedAfter with nobody behind
	holdFor     = 60 * time.Second // told to stop this short a time ago: an attack doesn't make them drive off
)

var wheelHold = map[string]bool{} // (rideMu) driver key -> told to stop while the police are after you: they don't drive off by themselves

// policeMode: what the police mean for the drive now. was: what it was a moment ago.
func policeMode(was int, s *Snapshot) int {
	if s == nil || s.Player.Wanted == 0 {
		return polNone
	}
	seen, los := copsSeeYou(s)
	if !los {
		seen = copsClose(s, 90) // as watchWanted
	}
	switch {
	case seen:
		return polSeen
	case llActive:
		return polLow
	}
	return was
}

// rideSpeeds: m/s to begin with, and at most where the road is clear.
func rideSpeeds(police, pace int) (base, top int) {
	switch police {
	case polLow, polAway, polFloor:
		if pace < 0 {
			return 9, 9 // you asked for slow
		}
		if police == polFloor { // nobody after you: as fast on a clear road only
			return map[int]int{0: 18, 1: 22}[pace], 40
		}
		fallthrough
	case polSeen, polFoes: // foesaway.go
		// from 22, not 28: 100 km/h would be asked for at every corner too. On a clear road it's 40 within some 8 s
		return map[int]int{-1: 20, 0: 22, 1: 28}[pace], map[int]int{-1: 20, 0: 40, 1: 45}[pace]
	}
	return paceSpeed(pace), map[int]int{-1: 9, 0: 30, 1: 35}[pace]
}

// rideSpeed: the speed the drive has now.
func rideSpeed(r *Ride) int {
	if r.speed > 0 {
		return r.speed
	}
	base, _ := rideSpeeds(r.police, r.pace)
	return base
}

// rideStep: how often a drive is looked at: twice as often in a hurry (30 m between two looks at 110 km/h; the game's picture is new every 250 ms).
func rideStep(r *Ride) time.Duration {
	rideMu.Lock()
	defer rideMu.Unlock()
	if runs(r) {
		return 500 * time.Millisecond
	}
	return time.Second
}

// bendNow: roadSpeed only sees a bend once most of the speed is gone, and the car runs wide into the oncoming lane. So the turning itself counts: h is
// the heading in degrees, v the speed. More than bendG sideways: back to where it began, at once; in a getaway only when it's twice that. True: it
// changed.
//
// In a getaway half a second of turning isn't a bend yet (a lane change turns back by then), unless it's a corner; and it slows to what the bend
// takes, not to the start.
func bendNow(r *Ride, h, v float64, now time.Time) bool {
	dt := now.Sub(r.turnAt).Seconds()
	if dt < 0.4 {
		return false
	}
	turned := math.Remainder(h-r.turnH, 360) * math.Pi / 180
	side, was := v*turned/dt, r.turnG
	r.turnH, r.turnAt, r.turnG = h, now, side
	most := bendG
	if runs(r) {
		most *= 2
	}
	if dt > 3 || math.Abs(side) < most {
		return false
	}
	if runs(r) && dt < 0.8 && math.Abs(side) < 2*most && (side*was < 0 || math.Abs(was) < most) {
		return false // the first look at it
	}
	cur := rideSpeed(r)
	base, _ := rideSpeeds(r.police, r.pace)
	to := base
	if runs(r) {
		to = max(base, min(cur, int(v*math.Sqrt(most/math.Abs(side)))))
	}
	r.clearSince, r.speed = time.Time{}, to
	return cur != to
}

// roadSpeed: v is how fast they go. Steadily at the speed they were given: the road is clear, 5 m/s more. Far below it (a bend, traffic, a light): back
// to where it began. True: it changed.
func roadSpeed(r *Ride, v float64, now time.Time) bool {
	base, top := rideSpeeds(r.police, r.pace)
	cur := rideSpeed(r)
	clear := clearFor
	if runs(r) {
		clear = clearChase
	} else if r.pace == 0 && cur >= clearFast {
		clear = clearLong
	}
	switch {
	case v < 0.6*float64(cur):
		r.clearSince = time.Time{}
		r.speed = base
	case v < 0.85*float64(cur):
		r.clearSince = time.Time{}
	case r.clearSince.IsZero():
		r.clearSince = now
	case now.Sub(r.clearSince) >= clear:
		r.clearSince = now
		r.speed = max(cur, min(top, cur+5))
	}
	return rideSpeed(r) != cur
}

// unhunted: fast because you asked, or for the minute after a getaway. Not with stars still on you, seen or not.
func unhunted(police int) bool { return police == polFloor || police == polAway }

// calmArg: in a hurry with nobody after you: the plugin waits behind people who stand and wait (dash::queued).
func calmArg(r *Ride) string {
	if !unhunted(r.police) {
		return ""
	}
	return ",calm"
}

// inQueue: standing behind somebody at their wheel, nobody after you: a queue, not wedged. A little longer than the plugin waits: 90 s at a light, 12
// elsewhere. (rideMu)
func inQueue(r *Ride, s *Snapshot, now time.Time) bool {
	if !unhunted(r.police) || !s.Queue || s.Player.Speed > 0.7 {
		r.queueAt, r.queueLit = time.Time{}, time.Time{}
		return false
	}
	if r.queueAt.IsZero() {
		r.queueAt = now
	}
	if s.Light {
		r.queueLit = now
	}
	most := 14 * time.Second
	if !r.queueLit.IsZero() && now.Sub(r.queueLit) < 10*time.Second {
		most = 92 * time.Second
	}
	return now.Sub(r.queueAt) < most
}

// wedged: which way out to try now: 1 back up and off to the left, 2 longer, and to the right, 3 neither helped (once until they're free), 0 nothing.
func wedged(r *Ride, x, y float64, now time.Time) int {
	if r.stuckAt.IsZero() || math.Hypot(x-r.stuckX, y-r.stuckY) > wedgedR {
		r.stuckX, r.stuckY, r.stuckAt, r.stuckN = x, y, now, 0
		return 0
	}
	wait := wedgedAfter
	if r.police == polLow || r.police == polAway || r.police == polFloor {
		wait = looseWedged
	}
	still := stillLoose
	if chased(r.police) {
		still = stillChase
	}
	if r.stuckN >= 3 {
		if wait = wedgedRest; chased(r.police) {
			wait = chaseRest
		}
	} else if !r.stillAt.IsZero() && now.Sub(r.stillAt) >= still {
		wait = min(wait, still)
	}
	if now.Sub(r.stuckAt) < wait {
		return 0
	}
	r.stuckN++
	r.stuckAt = now
	switch {
	case r.stuckN <= 2:
		r.stuckAt, r.stuckX, r.stuckY = now.Add(backMost(r.stuckN)), x, y // the time to back up isn't time wedged
		return r.stuckN
	case r.stuckN == 3:
		return 3
	}
	way := 1 + r.stuckN%2 // later on: a side each time, without a word
	r.stuckAt, r.stuckX, r.stuckY = now.Add(backMost(way)), x, y
	return way
}

// sideDone: off to the side after backing up (r.sideWay 0): on with the drive once they're well away from what they were wedged against, or it doesn't
// get them anywhere.
func sideDone(r *Ride, x, y, speed float64, now time.Time) bool {
	return r.sideWay == 0 && (math.Hypot(x-r.stuckX, y-r.stuckY) >= sideFar || speed < 0.7 && r.backUntil.Sub(now) < sideMost-2*time.Second)
}

// backMost: how long they back up at most (jamBackOut: metres count).
func backMost(way int) time.Duration {
	_, t := jamBackOut(way)
	return t
}

// backedOut: far enough back already, or it won't go: no waiting for the rest of the time.
func backedOut(r *Ride, x, y, speed float64, now time.Time) bool {
	m, most := jamBackOut(r.sideWay)
	return r.sideWay != 0 && (math.Hypot(x-r.stuckX, y-r.stuckY) >= 0.9*float64(m) || speed < 0.3 && r.backUntil.Sub(now) < most-2500*time.Millisecond)
}

// sidePoint: 60 m off to the side (1 left, 2 right) and somewhat behind: an order to go there makes them turn. h: degrees, 0 north, counter-clockwise.
func sidePoint(x, y, h float64, way int) (float64, float64) {
	a := (h + map[int]float64{1: 120, 2: -120}[way]) * math.Pi / 180
	return x - 60*math.Sin(a), y + 60*math.Cos(a)
}

// rideGetaway: a second of any ride with you as the passenger, before the ride's own step. live: the game is being played (not paused).
// True: they're backing out, no drive order now.
func rideGetaway(r *Ride, n NPC, s *Snapshot, dp Ped, aboard, live bool) bool {
	if r.Passenger != "player" {
		return false
	}
	now := time.Now()
	rideMu.Lock()
	was, state, held := r.police, r.State, wheelHold[r.Key] || r.State == "stay" && now.Sub(r.toldStop) < holdFor
	moving := state == "driving" || state == "cruising"
	if !aboard || !dp.Drv || !live || !(moving || state == "stay" || state == "where_to") {
		r.stuckAt, r.clearSince, r.sideWay, r.jam = time.Time{}, time.Time{}, 0, trafficJam{going: r.jam.going && aboard && dp.Drv && (moving || !live)}
		rideMu.Unlock()
		return false
	}
	mode := polNone
	if C().CompGetaway && isCompanionNPC(n) {
		mode = threatMode(was, s, &r.foesAt, now)
		switch {
		case attackOrdered() != "":
			r.chasedAt = time.Time{} // you want the fight
		case mode != polNone:
			r.chasedAt = now
		case now.Sub(r.chasedAt) < awayFor && r.pace >= 0:
			mode = polAway
		}
	}
	if mode == polNone && r.floored {
		mode = polFloor
	}
	off := chased(mode) && !moving && !held // standing at the wheel: they drive off
	r.police = mode
	fast := runs(r)
	back := mode == polNone && r.backToStop
	if back {
		r.backToStop = false
		back = state == "cruising" && !r.HasDest
	}
	if !moving {
		r.stuckAt = time.Time{} // standing on purpose isn't wedged
	}
	if !moving || mode != polNone {
		r.jam = trafficJam{going: moving} // jam.go
	}
	if fast != r.fast || off {
		r.speed, r.lastCmd = 0, time.Time{}                                                      // the order again, in the other style
		r.stuckAt, r.clearSince, r.stillAt, r.sideWay = time.Time{}, time.Time{}, time.Time{}, 0 // getting going takes a moment
	}
	if fast && unhunted(was) && !unhunted(mode) {
		r.lastCmd = time.Time{} // the order again: no waiting in a queue any more (calmArg)
	}
	r.fast = fast
	if off {
		r.backToStop = !r.toldStop.IsZero() // once it's over: stopped again, as you asked
		r.State, moving = "cruising", true
	}
	rideMu.Unlock()
	if off {
		x, y, _, on := waypointNow() // what's marked now is not a new wish
		rideMu.Lock()
		r.asked, r.HasDest, r.DestName, r.slowSince = true, false, "", time.Time{}
		r.seenWp, r.wpX, r.wpY = on, x, y
		rideMu.Unlock()
	}
	if mode != was {
		docWrite("ride", r.Name+": "+map[int]string{polNone: "nobody after you, driving as usual", polFloor: "foot down, as in a getaway: you asked for it", polSeen: "the police see you: getting away", polLow: "the police lost sight of you: still fast", polAway: "nobody after you any more: fast for another minute", polFoes: "you're under attack: getting away"}[mode])
	}
	if back {
		docWrite("ride", r.Name+": it's over, and you had asked to stop: pulling over")
		rideMode(n, "stay")
		return true
	}
	if !moving {
		return false
	}
	if now.Before(r.backUntil) && !backedOut(r, dp.X, dp.Y, s.Player.Speed, now) && !sideDone(r, dp.X, dp.Y, s.Player.Speed, now) {
		return true
	}
	if r.sideWay != 0 { // backed up: now off to the side
		x, y := sidePoint(dp.X, dp.Y, dp.H, r.sideWay)
		r.sideWay, r.backUntil, r.stillAt = 0, now.Add(sideMost), time.Time{}
		sendCmd("ACT", "drive_car", r.Driver, noID, fmt.Sprintf("%.1f,%.1f,%.1f,5,rush,%d", x, y, dp.Z, 10))
		return true
	}
	if mode == polNone && rideJam(r, dp, s, now) { // jam.go
		return true
	}
	way := 0
	rideMu.Lock()
	if s.Player.Speed > 0.7 {
		r.stillAt = time.Time{}
	} else if r.stillAt.IsZero() {
		r.stillAt = now
	}
	if inQueue(r, s, now) { // waiting isn't being wedged
		r.stuckAt, r.stillAt = time.Time{}, time.Time{}
	} else if fast {
		way = wedged(r, dp.X, dp.Y, now)
	}
	if way == 1 || way == 2 {
		r.backUntil, r.sideWay, r.lastCmd, r.speed, r.stillAt = now.Add(backMost(way)), way, time.Time{}, 0, time.Time{}
	}
	bend := bendNow(r, dp.H, s.Player.Speed, now)
	changed := way == 0 && !r.lastCmd.IsZero() && (bend || roadSpeed(r, s.Player.Speed, now))
	speed := rideSpeed(r)
	rideMu.Unlock()
	switch {
	case way == 1 || way == 2:
		side := map[int]string{1: "left", 2: "right"}[way]
		sendCmd("ACT", "back_out", r.Driver, noID, backOutArg(way))
		docWrite("ride", r.Name+" is wedged"+map[bool]string{true: " with " + strings.ToLower(whoIsAfter(mode)) + " on you"}[chased(mode)]+": backing up, then off to the "+side)
		return true
	case way == 3:
		docWrite("ride", r.Name+" can't get the car free")
		rideMu.Lock()
		r.wedgedAt = now // floorhold.go: they may get out
		rideMu.Unlock()
		rideSay(r, fmt.Sprintf("(%she car is wedged: you've tried to back out both ways and it won't go. Tell %s right now, short: they take the wheel or you both get out and run.)", map[bool]string{true: whoIsAfter(mode) + " are right on you and t", false: "T"}[chased(mode)], r.PassName), P1Directed)
	case changed:
		sendCmd("ACT", "drive_pace", r.Driver, noID, fmt.Sprint(speed))
	}
	return false
}

// justAway: this long after the last of them they don't stop at the place either.
const justAway = 15 * time.Second

// notHere: a getaway doesn't end at the place they were driving to: past it, and on.
func notHere(r *Ride) bool {
	rideMu.Lock()
	near := r.police == polAway && time.Since(r.chasedAt) < justAway
	if r.Passenger != "player" || !chased(r.police) && !near {
		rideMu.Unlock()
		return false
	}
	x, y, dest := r.DX, r.DY, r.DestName
	r.State, r.HasDest, r.DestName, r.lastCmd, r.slowSince = "cruising", false, "", time.Time{}, time.Time{}
	r.seenWp, r.wpX, r.wpY = true, x, y // the mark is still there: not a new wish
	rideMu.Unlock()
	docWrite("ride", r.Name+" drives past "+dest+": "+map[bool]string{true: "they were on you a moment ago", false: "you're being chased"}[near])
	return true
}

var (
	gwSince time.Time // since when you've sat beside someone with no drive going on, the police seeing you
	gwBusy  atomic.Bool
)

// watchGetaway runs with every snapshot (events.go): you get in, a companion is at the wheel, no drive has been asked for, and the police see you.
func watchGetaway(s *Snapshot) {
	if !inDanger(s) {
		rideMu.Lock()
		clear(wheelHold)
		rideMu.Unlock()
	}
	drv := ""
	if C().CompGetaway && chased(threatMode(polNone, s, nil, time.Now())) {
		for _, p := range s.Peds {
			if !p.Prot && (p.Follower || p.Guard) && drivesPlayer(s, p.ID) {
				drv = p.ID
			}
		}
	}
	if drv == "" {
		gwSince = time.Time{}
		return
	}
	n := npcSnapshot(drv)
	rideMu.Lock()
	held := wheelHold[n.Key]
	rideMu.Unlock()
	if held || !isCompanionNPC(n) || activeRide(n.Key) != nil {
		gwSince = time.Time{}
		return
	}
	if gwSince.IsZero() {
		gwSince = time.Now()
	}
	if time.Since(gwSince) < aboardFor || !gwBusy.CompareAndSwap(false, true) { // a moment for the others to get in
		return
	}
	go func() {
		defer gwBusy.Store(false)
		rideMode(n, "cruising")
	}()
}
