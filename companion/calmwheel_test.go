package main

import (
	"strings"
	"testing"
	"time"
)

// A driver must not leave the car unasked.
func TestCalmWheel(t *testing.T) {
	r, s, _, n, next := getawayRide(t, "driving")
	t.Cleanup(func() { carHeard = nil })
	say := func(said string, toDriver bool) {
		heardMu.Lock()
		carHeard = nil
		heardMu.Unlock()
		if said != "" {
			noteCarLine(said, toDriver)
		}
	}
	say("Take us to the pay n spray in ocean drive", true)
	for _, state := range []string{"driving", "cruising", "garage"} {
		r.State = state
		for _, a := range []string{"LeaveVehicle", "FollowOnFoot", "GiveWheel", "WalkAway"} {
			if !floorKeeps(n, a, nil) || !floorKeeps(n, a, map[string]string{}) {
				t.Errorf("%s, %s: they left the wheel", state, a)
			}
			if floorKeeps(n, a, map[string]string{"_forced": "1"}) || floorKeeps(n, a, map[string]string{"_byuser": "1"}) {
				t.Errorf("%s, %s from the menu", state, a)
			}
		}
		// stopping, slowing, another place, fear: theirs, as before
		for _, a := range []string{"PullOver", "DriveSlower", "SetRideDestination", "Flee", "HandsUp"} {
			if floorKeeps(n, a, map[string]string{"place": "City Hall"}) {
				t.Errorf("%s, %s is held on an ordinary drive", state, a)
			}
		}
	}
	r.State = "driving"
	for _, c := range []struct {
		said, act string
		kept      bool
	}{
		{"get out of the car", "LeaveVehicle", false}, {"Follow me", "FollowOnFoot", false}, {"come with me", "FollowOnFoot", false},
		{"let's go inside", "LeaveVehicle", false}, {"Pass me the wheel", "GiveWheel", false},
		{"Move a bit more forward", "LeaveVehicle", true}, {"Holy shit, you hit him", "LeaveVehicle", true}, {"don't get out", "LeaveVehicle", true},
	} {
		say(c.said, true)
		if got := floorKeeps(n, c.act, nil); got != c.kept {
			t.Errorf("%q, %s: kept %v", c.said, c.act, got)
		}
	}
	say("get out of the car", false)
	if !floorKeeps(n, "LeaveVehicle", nil) {
		t.Error("said to somebody else")
	}
	say("", true)
	for _, a := range eligibleFor(n.ID) {
		if a.Name == "LeaveVehicle" || a.Name == "GiveWheel" {
			t.Error("offered:", a.Name)
		}
	}
	if !strings.Contains(paceNote(r), "stay at the wheel") {
		t.Error("the driver doesn't know")
	}
	next()
	runActionLLM(s, n, "LeaveVehicle", nil)
	if got := next(); got != "" || r.State != "driving" {
		t.Errorf("%q, %s", got, r.State)
	}
	// stopped where you said: free; inside the shop: for two minutes
	r.State = "stay"
	if floorKeeps(n, "LeaveVehicle", nil) {
		t.Error("held after an ordinary stop")
	}
	r.shopIn = time.Now()
	if !floorKeeps(n, "FollowOnFoot", nil) || !floorKeeps(n, "LeaveVehicle", nil) {
		t.Error("out of the wheel inside the shop")
	}
	r.shopIn = time.Now().Add(-shopStays - time.Second)
	if floorKeeps(n, "FollowOnFoot", nil) {
		t.Error("held in the shop for good")
	}
	// wedged for good, or no companion of yours, or not at the wheel
	r.State, r.wedgedAt = "driving", time.Now()
	if floorKeeps(n, "LeaveVehicle", nil) {
		t.Error("wedged")
	}
	r.wedgedAt = time.Time{}
	other := n
	other.Key, other.ID = "somebody", "somebody"
	if floorKeeps(other, "LeaveVehicle", nil) {
		t.Error("a passenger")
	}
}
