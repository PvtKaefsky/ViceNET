package main

import (
	"strings"
	"testing"
	"time"
)

// Lines as players say them.
func TestFloorHolds(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	fresh := func(said ...string) {
		heardMu.Lock()
		carHeard = nil
		heardMu.Unlock()
		wheelDidMu.Lock()
		delete(wheelDid, n.Key)
		wheelDidMu.Unlock()
		rideMu.Lock()
		r.State, r.floored = "cruising", false
		rideMu.Unlock()
		wheelSaid("Floor it", groupTarget)
		time.Sleep(2 * time.Millisecond)
		for _, x := range said { // what isn't an order done at once
			noteCarLine(x, true)
		}
	}
	t.Cleanup(func() { carHeard = nil })
	some := map[string]string{"place": "Little Cuba"}
	none := map[string]string{}

	fresh()
	for _, a := range []string{"PullOver", "LeaveVehicle", "GiveWheel", "DriveSlower", "ObeyLights", "CruiseAround", "WaitInCar", "StopFollowing", "SetRideDestination", "ChangeDestination", "Flee"} {
		if !floorKeeps(n, a, some) || !floorKeeps(n, a, nil) {
			t.Errorf("%s by themselves", a)
		}
		if floorKeeps(n, a, map[string]string{"_forced": "1"}) {
			t.Errorf("%s from the menu", a)
		}
	}
	for _, a := range []string{"FloorIt", "DriveFaster", "IgnoreLights", "GiveNickname", "AttackTarget"} {
		if floorKeeps(n, a, none) {
			t.Errorf("%s has nothing to do with it", a)
		}
	}

	for _, c := range []struct {
		said, act, place string
		kept             bool
	}{
		{"Slower, Horace", "DriveSlower", "", false},
		{"Drive normaly dude", "DriveSlower", "", false},
		{"I am dropping here, you find a parking spot and wait by the car", "WaitInCar", "", false},
		{"I am dropping here, you find a parking spot and wait by the car", "PullOver", "", false},
		{"Pass me the wheel", "GiveWheel", "", false},
		{"Jump to the passenger seat dude", "SwitchSeat", "", false},
		{"get out of the car", "LeaveVehicle", "", false},
		{"Take the car to a Pay n Spray, lets have em boys take a look at", "SetRideDestination", "Pay 'n' Spray - nearest", false},
		{"Follow the GPS, I have till 9 AM to get there", "SetRideDestination", "City Hall, Ocean Beach", false},
		{"Drive us there", "SetRideDestination", "Hank's Waffles - Port Gellhorn", false},
		{"We cant be here, turn over", "SetRideDestination", "Little Cuba", false},
		{"City Hall, man", "SetRideDestination", "City Hall, Ocean Beach", false},
		{"just cruise", "CruiseAround", "", false},
		{"Stop! Don't hit him", "PullOver", "", false},

		{"don't stop", "PullOver", "", true},
		{"Man, just follow the damn GPS. Why the fuck did you pull over here", "PullOver", "", true},
		{"Damn, an hour late already", "SetRideDestination", "City Hall", true},
		{"a little louder", "SetRideDestination", "Little Cuba", true},
		{"nice car", "PullOver", "", true},
		{"nice car", "LeaveVehicle", "", true},
		{"yeah", "PullOver", "", true},
		{"Take us to the beach", "PullOver", "", true},
	} {
		fresh(c.said)
		if got := floorKeeps(n, c.act, map[string]string{"place": c.place}); got != c.kept {
			t.Errorf("%q, then %s %s: left out %v", c.said, c.act, c.place, got)
		}
	}

	// a yes to their own question
	fresh("yeah man")
	asks := n
	asks.History = append(asks.History, Line{Speaker: n.Name, Text: "*squints* That truck's smokin'. Want me to pull over?"})
	if floorKeeps(asks, "PullOver", none) || !floorKeeps(asks, "GiveWheel", none) {
		t.Error("yes, to pulling over")
	}
	// said before "floor it": taken back; a place isn't
	fresh()
	heardMu.Lock()
	carHeard = []carLine{{"park here", time.Now().Add(-5 * time.Second), true}, {"take me to the airport", time.Now().Add(-4 * time.Second), true}}
	heardMu.Unlock()
	if !floorKeeps(n, "PullOver", none) || floorKeeps(n, "SetRideDestination", some) {
		t.Error("said before")
	}
	// said long ago, or to somebody else
	fresh()
	heardMu.Lock()
	r.floorTold = time.Now().Add(-10 * time.Minute)
	carHeard = []carLine{{"stop here", time.Now().Add(-2 * time.Minute), true}, {"stop here", time.Now(), false}}
	heardMu.Unlock()
	if !floorKeeps(n, "PullOver", none) {
		t.Error("not said to them, or long ago")
	}
	// somebody in the back: only the mark on the map
	other := NPC{Key: "back-seat", Name: "Marcus"}
	fresh()
	if floorKeeps(other, "LeaveVehicle", none) || !floorKeeps(other, "ChangeDestination", some) {
		t.Error("the passengers")
	}

	// the whole way: left out, then your word
	next()
	was := r.floored
	runActionLLM(s, n, "PullOver", nil)
	if got := next(); !was || got != "" || r.State != "cruising" || !r.floored {
		t.Errorf("they stopped by themselves: %q, %s", got, r.State)
	}
	if !strings.Contains(paceNote(r), "their call") {
		t.Error("the driver doesn't know")
	}
	wheelSaid("Pull over", groupTarget)
	if got := next(); got != "park stay" || r.State != "stay" {
		t.Errorf("your word: %q, %s", got, r.State)
	}
	if floorKeeps(n, "PullOver", none) || floorKeeps(n, "LeaveVehicle", none) {
		t.Error("held after the stop")
	}

	// somebody after you: the same, until that's over
	fresh()
	unfloor(r)
	if floorKeeps(n, "PullOver", none) {
		t.Error("held as usual")
	}
	s.Player.Wanted = 2
	copBy(s, true)
	rideGetaway(r, n, s, d, true, true)
	runActionLLM(s, n, "LeaveVehicle", nil) // a bite in the middle of it
	for _, a := range []string{"PullOver", "LeaveVehicle", "GiveWheel", "DriveSlower", "SetRideDestination"} {
		if !floorKeeps(n, a, some) {
			t.Errorf("%s in a getaway", a)
		}
	}
	if r.State != "cruising" || !strings.Contains(paceNote(r), "their call") {
		t.Error("in a getaway: " + r.State)
	}
	noteCarLine("Pull up at the diner", true)
	if floorKeeps(n, "PullOver", none) || floorKeeps(n, "SetRideDestination", some) {
		t.Error("your word in a getaway")
	}
	heardMu.Lock()
	carHeard = nil
	heardMu.Unlock()
	r.wedgedAt = time.Now()
	if floorKeeps(n, "LeaveVehicle", none) || floorKeeps(n, "GiveWheel", none) || !floorKeeps(n, "SetRideDestination", some) {
		t.Error("wedged for good")
	}
	r.wedgedAt = time.Time{}
	r.police = polAway // the minute after
	if !floorKeeps(n, "PullOver", none) {
		t.Error("nobody on you any more, still fast")
	}
	rideFloor(n)
	if !floorKeeps(n, "PullOver", none) {
		t.Error("floored in a getaway")
	}
	r.police, r.floorTold = polNone, time.Now().Add(-time.Minute)
	if floorKeeps(n, "PullOver", none) || !r.floorTold.IsZero() {
		t.Error("held after the chase")
	}
}

func TestFloorHoldsList(t *testing.T) {
	_, _, _, n, _ := getawayRide(t, "cruising")
	has := func(name string) bool {
		for _, a := range eligibleFor(n.ID) {
			if a.Name == name {
				return true
			}
		}
		return false
	}
	t.Cleanup(func() { carHeard = nil })
	carHeard = nil
	if !has("PullOver") || !has("SetRideDestination") {
		t.Skip("the driver isn't offered these in this test world")
	}
	rideFloor(n)
	if has("PullOver") || has("SetRideDestination") || !has("DriveFaster") {
		t.Error("what they're offered while flooring it")
	}
	noteCarLine("City Hall", true)
	if has("PullOver") || !has("SetRideDestination") {
		t.Error("after a place's name")
	}
	noteCarLine("stop here", true)
	if !has("PullOver") {
		t.Error("after \"stop here\"")
	}
}
