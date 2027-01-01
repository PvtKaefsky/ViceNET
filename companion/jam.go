package main

import (
	"fmt"
	"math"
	"time"
)

// Stuck in a traffic jam. The everyday driving stops for cars and lights, and only a getaway knew what to do when wedged. On any drive with you as the
// passenger: about as long as a red light and more without getting anywhere, then slowly round the cars (still stopping for people), then back up and
// off to a side, left, right. Free: the everyday driving again. None of it worked: they say so, and try again a minute later.
//
// Nose against a wall or a post is no jam: 5 s, not 40, and backwards first, not on. The backing up is measured in metres, and ViceNet.asi stops it
// when something is behind (plugin/src/wallout.h).

// A light isn't a jam (up to jamLight), and with a car right at the bumper they back up first; no room behind either: they wait. Only the third time
// round, minutes later, do they push on: cars locked together for good are still got out of.

// With nothing moving for jamLight at a light, out by a free lane, as "Floor it" does (it backs up a little if need be, pushes nobody, and waits on
// when there is no way), until past the junction.

const (
	jamR      = 8.0  // m: within this much, not getting anywhere
	jamFreeR  = 20.0 // m: out of it
	jamAfter  = 40 * time.Second
	jamRest   = 60 * time.Second
	jamAround = 15 * time.Second
	jamSide   = 6 * time.Second
	jamSpeed  = 8 // m/s
	noseAfter = 5 * time.Second
	jamLight  = 90 * time.Second // a light is waited for this long at most, nothing moving (ordinary waits: under a minute)
	jamPast   = 60.0             // m: past the junction
	jamByLane = 45 * time.Second // to find a way out of there, and take it
	jamGreen  = 10 * time.Second // and the queue gets this long to move off
	jamPush   = 2 * time.Second  // against a car, on the way round
)

type trafficJam struct {
	x, y  float64
	at    time.Time // standing about here since
	until time.Time // this step's end
	step  int       // 0 waiting, 1 round the cars, 2 backing up, 3 off to the left, 4 backing up, 5 off to the right
	tries int
	// nose against something solid: since; this way out is for that; how often lately, and where
	noseAt time.Time
	wall   bool
	walls  int
	wx, wy float64
	going  bool      // it has moved since this drive began
	light  bool      // now: waiting at a light, or behind somebody who is
	car    bool      // now: a car right at the bumper
	queue  bool      // now: somebody in a car ahead in the lane
	litAt  time.Time // the light last seen
	carAt  time.Time // a car at the bumper since
	mx, my float64   // hardly moved from here
	mAt    time.Time // since
	shut   bool      // this way out is for a light that doesn't change
	ready  time.Time // told to drive, and everybody in, since: still standing after jamStart is no red light (slowstart.go)
}

// jamBackOut: how far they back up, and how long at most.
func jamBackOut(way int) (metres int, most time.Duration) {
	if way == 1 {
		return 5, 3500 * time.Millisecond
	}
	return 8, 5 * time.Second
}

func backOutArg(way int) string {
	m, t := jamBackOut(way)
	return fmt.Sprintf("%d,%d", m, t.Milliseconds())
}

const (
	jamNo = iota
	jamHold
	jamGoRound
	jamBack
	jamTurn
	jamOut
	jamGiveUp
)

// next: what to do this second. way: 1 left, 2 right, for jamBack and jamTurn.
func (j *trafficJam) next(x, y float64, nose bool, now time.Time) (do, way int) {
	d := math.Hypot(x-j.x, y-j.y)
	if j.walls > 0 && math.Hypot(x-j.wx, y-j.wy) > 40 {
		j.walls = 0
	}
	if !nose {
		j.noseAt = time.Time{}
	} else if j.noseAt.IsZero() {
		j.noseAt = now
	}
	if j.light {
		j.litAt = now
	}
	if !j.car {
		j.carAt = time.Time{}
	} else if j.carAt.IsZero() {
		j.carAt = now
	}
	shut := j.car && j.tries < 2 && !j.shut // no way on without pushing
	if j.mAt.IsZero() {
		j.mx, j.my, j.mAt = j.x, j.y, j.at
	}
	if j.mAt.IsZero() || math.Hypot(x-j.mx, y-j.my) > jamStartR {
		j.mx, j.my, j.mAt = x, y, now
	}
	if j.step == 0 && nose && now.Sub(j.noseAt) >= noseAfter {
		// the first time back and on; there again: back and off to a side
		j.x, j.y, j.at, j.wall, j.step = x, y, j.noseAt, true, 2
		if j.walls++; j.walls == 1 {
			j.wx, j.wy = x, y
		}
		_, most := jamBackOut(1)
		j.until = now.Add(most)
		return jamBack, 1
	}
	if j.step == 0 {
		if j.at.IsZero() || d > jamR {
			if d > jamFreeR {
				j.tries = 0
			}
			j.going = j.going || !j.at.IsZero()
			j.x, j.y, j.at = x, y, now
			return jamNo, 0
		}
		j.going = j.going || d > jamStartR
		wait := jamAfter
		if j.tries > 0 {
			wait = jamRest
		} else if !j.going && !j.queue && !j.ready.IsZero() && now.Sub(j.ready) >= jamStart {
			wait = jamStart
		}
		if now.Sub(j.at) < wait || now.Sub(j.mAt) < jamLight && !j.litAt.IsZero() && now.Sub(j.litAt) < jamGreen {
			return jamNo, 0
		}
		j.x, j.y = x, y // what counts from here on is how far this gets them
		if !j.litAt.IsZero() && now.Sub(j.litAt) < jamGreen && j.tries < 2 {
			j.shut, j.step, j.until = true, 1, now.Add(jamByLane)
			return jamGoRound, 0
		}
		if shut {
			_, most := jamBackOut(1)
			j.step, j.until = 2, now.Add(most)
			return jamBack, 1
		}
		j.step, j.until = 1, now.Add(jamAround)
		return jamGoRound, 0
	}
	if j.shut {
		if d <= jamPast && now.Before(j.until) && !(d > jamR && now.Sub(j.mAt) >= jamGreen) {
			return jamHold, 0
		}
		if d <= jamR { // no way out: they wait on
			*j = trafficJam{x: x, y: y, at: now, tries: j.tries + 1, going: j.going, walls: j.walls, wx: j.wx, wy: j.wy}
			return jamGiveUp, 0
		}
	}
	if d > jamFreeR {
		*j = trafficJam{going: true, walls: j.walls, wx: j.wx, wy: j.wy}
		return jamOut, 0
	}
	if now.Before(j.until) && !(shut && j.step%2 == 1 && now.Sub(j.carAt) >= jamPush) {
		return jamHold, 0
	}
	if j.wall && j.walls == 1 && j.step == 2 && d > 3.5 && !nose { // room ahead again: the usual driving finds its way
		*j = trafficJam{going: true, walls: j.walls, wx: j.wx, wy: j.wy}
		return jamOut, 0
	}
	if j.step%2 == 1 && d > jamR { // it moves: on as usual
		*j = trafficJam{going: true, tries: j.tries, walls: j.walls, wx: j.wx, wy: j.wy}
		return jamOut, 0
	}
	if j.step++; shut && j.step%2 == 1 {
		j.step = 6 // still at their bumper: they wait
	}
	switch way = j.step / 2; j.step {
	case 2, 4:
		_, most := jamBackOut(way)
		j.until = now.Add(most)
		return jamBack, way
	case 3, 5:
		j.x, j.y, j.until = x, y, now.Add(jamSide)
		return jamTurn, way
	}
	*j = trafficJam{x: x, y: y, at: now, tries: j.tries + 1, going: j.going, wall: j.wall, walls: j.walls, wx: j.wx, wy: j.wy}
	return jamGiveUp, 0
}

// rideJam: a second of a drive with nobody after you. True: they're on their way out of it, no other drive order now.
func rideJam(r *Ride, dp Ped, s *Snapshot, now time.Time) bool {
	crewIn := !crewOnFoot(currentWorld())
	rideMu.Lock()
	if r.lastCmd.IsZero() && r.jam.step > 0 { // a new place, or another order: that first
		r.jam = trafficJam{going: r.jam.going}
	}
	if !crewIn || r.lastCmd.IsZero() {
		r.jam.ready = time.Time{}
	} else if r.jam.ready.IsZero() {
		r.jam.ready = now
	}
	r.jam.light, r.jam.car, r.jam.queue = s.Light && !r.noLights, s.CarBy, s.Queue
	do, way := r.jam.next(dp.X, dp.Y, s.Nose, now)
	stood, wall, never, shut := r.jam.at, r.jam.wall, !r.jam.going, r.jam.shut
	first := r.jam.tries == 1
	state, x, y, z := r.State, r.pX, r.pY, r.pZ
	if do == jamOut || do == jamGiveUp {
		r.lastCmd, r.slowSince, r.speed = time.Time{}, time.Time{}, 0
	}
	rideMu.Unlock()
	switch do {
	case jamGoRound:
		if shut {
			docWrite("ride", fmt.Sprintf("%s: at a light that doesn't change, for %.0f s: out by a free lane", r.Name, now.Sub(stood).Seconds()))
			if state == "cruising" {
				sendCmd("ACT", "cruise", r.Driver, noID, fmt.Sprintf("%d,rush,calm,stuck", jamSpeed))
			} else {
				sendCmd("ACT", "drive_car", r.Driver, noID, fmt.Sprintf("%.1f,%.1f,%.1f,5,rush,%d,calm,stuck", x, y, z, jamSpeed))
			}
			break
		}
		docWrite("ride", fmt.Sprintf("%s: %s for %.0f s: slowly round the cars", r.Name, map[bool]string{true: "hasn't got going", false: "stuck in traffic"}[never], now.Sub(stood).Seconds()))
		if state == "cruising" {
			sendCmd("ACT", "cruise", r.Driver, noID, fmt.Sprintf("%d,around", jamSpeed))
		} else {
			sendCmd("ACT", "drive_car", r.Driver, noID, fmt.Sprintf("%.1f,%.1f,%.1f,5,around,%d", x, y, z, jamSpeed))
		}
	case jamBack:
		sendCmd("ACT", "back_out", r.Driver, noID, backOutArg(way))
		docWrite("ride", r.Name+map[bool]string{true: " stands nose against something", false: " is still stuck in traffic"}[wall]+": backing up, then off to the "+map[int]string{1: "left", 2: "right"}[way])
	case jamTurn:
		sx, sy := sidePoint(dp.X, dp.Y, dp.H, way)
		sendCmd("ACT", "drive_car", r.Driver, noID, fmt.Sprintf("%.1f,%.1f,%.1f,5,around,%d", sx, sy, dp.Z, jamSpeed))
	case jamOut:
		docWrite("ride", r.Name+" is out of the jam: driving as usual")
		return false
	case jamGiveUp:
		docWrite("ride", r.Name+" can't get out of the jam yet")
		if first && wall {
			rideSay(r, fmt.Sprintf("(You drove the car nose-first against something with %s in it, and backing out didn't work. Say so, short; they can take the wheel.)", r.PassName), P2Urgent)
		} else if first {
			rideSay(r, fmt.Sprintf("(You're stuck in a traffic jam with %s. You tried to get round it and it won't go. Say so, short; you'll try again in a minute, or they can take the wheel.)", r.PassName), P2Urgent)
		}
		return false
	case jamNo:
		return false
	}
	return true
}

// jamNote: for the driver's prompt. rideMu held.
func jamNote(r *Ride) string {
	switch s := time.Since(r.jam.at); {
	case r.jam.at.IsZero():
	case r.jam.step > 0 && r.jam.wall:
		return " You drove it nose-first against something and are backing out."
	case r.jam.step > 0:
		return " You've been stuck in traffic and are trying to get round it."
	case s > 25*time.Second && s < 10*time.Minute:
		return fmt.Sprintf(" You're hardly moving: traffic or a light, for %.0f seconds now.", s.Seconds())
	}
	return ""
}
