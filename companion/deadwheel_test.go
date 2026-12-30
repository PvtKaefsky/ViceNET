package main

import (
	"strings"
	"testing"
	"time"
)

func TestRideLeft(t *testing.T) {
	defer func() { rideMu.Lock(); delete(rides, "dw-dead"); rideMu.Unlock() }()
	put := func(r Ride) {
		rideMu.Lock()
		rides["dw-dead"] = &r
		rideMu.Unlock()
	}
	r := Ride{Passenger: "player", State: "failed", HasDest: true, DestName: "the docks", DX: 5, Started: time.Now()} // runRide has just ended it
	put(r)
	if p, ok := rideLeft("dw-dead"); !ok || p.Name != "the docks" || p.X != 5 {
		t.Fatal("the ride that was cut short", p, ok)
	}
	for _, f := range []func(*Ride){
		func(r *Ride) { r.State = "arrived" }, func(r *Ride) { r.HasDest = false }, func(r *Ride) { r.Passenger = "someone" },
		func(r *Ride) { r.Started = time.Now().Add(-time.Hour) },
	} {
		x := r
		f(&x)
		put(x)
		if _, ok := rideLeft("dw-dead"); ok {
			t.Fatalf("not a ride to go on with: %+v", x)
		}
	}
	if _, ok := rideLeft("nobody"); ok {
		t.Fatal("no ride at all")
	}
}

func TestDeadWheelTrig(t *testing.T) {
	for _, c := range []struct {
		dest  string
		after string
		want  string
	}{{"", "", "ask where to"}, {"the docks", "", "drive on to the docks"}, {"the docks", "The police", "police are still on you"}} {
		if got := deadWheelTrig("Molly", "Victor", c.dest, c.after); !strings.Contains(got, c.want) || !strings.Contains(got, "Molly was driving") {
			t.Errorf("%+v: %s", c, got)
		}
	}
}
