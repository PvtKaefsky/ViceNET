package main

import "testing"

// (2.1.26) a red light only counts for a car waiting in a lane beside the player's, not cross traffic.
func TestRanRedLight(t *testing.T) {
	snap := func(h float64, vx, vy float64) *Snapshot {
		s := &Snapshot{}
		s.Player.Veh, s.Player.Drv, s.Player.Speed, s.Player.H = true, true, 15, h
		s.Vehs = []VehInfo{{X: vx, Y: vy, Lights: true}}
		return s
	}
	cases := []struct {
		name   string
		h      float64
		vx, vy float64
		want   bool
	}{
		{"waiting in the next lane, heading north", 0, 3.5, 1, true},
		{"waiting in the next lane, heading east", 270, 2, -3.5, true},
		{"cross traffic waiting off to the side", 0, 11, 6, false},
		{"cross traffic on the far side", 0, -12, 9, false},
		{"far ahead in the same lane", 0, 0, 30, false},
	}
	for _, c := range cases {
		if got := ranRedLight(snap(c.h, c.vx, c.vy)); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	moving := snap(0, 3.5, 1)
	moving.Vehs[0].Speed = 8
	if ranRedLight(moving) {
		t.Error("a moving car isn't waiting at the lights")
	}
}

func TestRedLightOncePerRide(t *testing.T) {
	carViewMu.Lock()
	redRanRide, redNags = false, 0
	carViewMu.Unlock()
	if !claimRedLight() || claimRedLight() {
		t.Fatal("a ride reports one red light")
	}
	carViewMu.Lock()
	redRanRide, redNags = false, 1
	carViewMu.Unlock()
	if claimRedLight() {
		t.Fatal("after a companion mentioned a red light, no more red lights this ride")
	}
	for _, l := range []string{"Dat light was red 'fore we even got dere", "That red light is dere for a reason", "Who we watchin' for, the red-light guy?"} {
		if !redNagRe.MatchString(l) {
			t.Errorf("not counted as a red light line: %q", l)
		}
	}
	if redNagRe.MatchString("Put on a red shirt, de light's good in here") {
		t.Error("not a red light line")
	}
	carViewMu.Lock()
	redRanRide, redNags = false, 0
	carViewMu.Unlock()
}
