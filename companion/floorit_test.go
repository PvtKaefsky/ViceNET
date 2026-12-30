package main

import (
	"strings"
	"testing"
	"time"
)

func TestFloorAsked(t *testing.T) {
	for said, want := range map[string]string{
		"Floor it": "FloorIt", "floor it!": "FloorIt", "Come on, floor this thing": "FloorIt", "Floor it, don't stop for the lights": "FloorIt", "Floor it and run the lights": "FloorIt",
		"Pé na tábua": "FloorIt", "don't floor it": "", "he floored it": "", "why did you floor it?": "", "clean the floor": "", "step on it": "DriveFaster", "Faster": "DriveFaster",
	} {
		if got := wheelAsked(said, "Aight."); got != want {
			t.Errorf("%q gives %q, want %q", said, got, want)
		}
	}
	if wheelAsked("Floor it", "Hell no, not in this rain.") != "" {
		t.Error("a no")
	}
}

func TestFloorIt(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	tick := func() string {
		rideGetaway(r, n, s, d, true, true)
		if got := next(); got != "" || !r.lastCmd.IsZero() {
			return got
		}
		r.lastCmd = time.Now() // as rideLoose, which waits here for a plugin that isn't there
		return "cruise " + cruiseArg(r)
	}
	s.Player.Speed = 12
	if got := tick(); got != "cruise 15" {
		t.Fatalf("usual: %q", got)
	}
	r.noLights = true // the getaway's order has no room for it
	wheelSaid("Floor it", groupTarget)
	if got := tick(); got != "cruise 18,rush,calm" || r.police != polFloor {
		t.Errorf("floored: %q, %d", got, r.police)
	}
	r.noLights = false
	if !strings.Contains(paceNote(r), "foot down") {
		t.Error("the driver, and those behind, don't know")
	}
	// the answer's own action: done already, and not faster still
	if wheelLate(n, "FloorIt") == "" || wheelLate(n, "DriveFaster") == "" || r.pace != 0 || tick() != "" {
		t.Error("twice")
	}
	// no time limit, unlike the minute after a chase
	r.chasedAt = time.Now().Add(-time.Hour)
	if tick(); r.police != polFloor {
		t.Error("over by itself")
	}
	// a place: there, the same way, and it ends there
	rideTo(n, Place{Name: "Ocean View", X: 500})
	rideGetaway(r, n, s, d, true, true)
	if paceArg(r) != ",rush,18,calm" || notHere(r) {
		t.Errorf("to a place: %q", paceArg(r))
	}
	r.State = "cruising"
	// slower: the usual again, not slow
	next()
	wheelSaid("Slow down", groupTarget)
	if got := next(); got != "drive_pace 15" { // at once; the order in the other style follows
		t.Errorf("slower, at once: %q", got)
	}
	if got := tick(); got != "cruise 15" || r.floored || r.pace != 0 || r.police != polNone {
		t.Errorf("slower: %q, pace %d, %d", got, r.pace, r.police)
	}
	// the lights again: over too
	rideFloor(n)
	tick()
	wheelSaid("Stop at the lights", groupTarget)
	if got := tick(); got != "cruise 15" || r.floored {
		t.Errorf("lights: %q", got)
	}
	// from slow; then a stop ends it, and from standing it drives off
	r.pace = -1
	rideFloor(n)
	if got := tick(); got != "cruise 18,rush,calm" {
		t.Errorf("from slow: %q", got)
	}
	rideMode(n, "stay")
	if r.floored || r.State != "stay" {
		t.Error("a stop")
	}
	next()
	wheelSaid("floor it", groupTarget)
	if got := tick(); r.State != "cruising" || got != "cruise 18,rush,calm" {
		t.Errorf("from standing: %s %q", r.State, got)
	}
	// somebody after you: "faster" within the getaway, nothing left over after it
	unfloor(r)
	r.pace = 0
	s.Player.Wanted = 2
	copBy(s, true)
	tick()
	wheelSaid("floor it", groupTarget)
	if r.floored || r.pace != 1 || !chased(r.police) {
		t.Errorf("chased: %v, pace %d, %d", r.floored, r.pace, r.police)
	}
}
