package main

import (
	"math"
	"testing"
)

func TestBoatRideIsNoRoad(t *testing.T) {
	trailMu.Lock()
	old := trail
	trail = map[[2]int]trailPt{}
	trailMu.Unlock()
	defer func() { trailMu.Lock(); trail = old; trailMu.Unlock() }()
	cls := func(n int) *int { return &n }
	at := func() bool { _, _, _, _, ok := trailSpot(0, 0, 50, 260, 120, math.NaN(), 0, 0); return ok }
	s := &Snapshot{}
	s.Player.Veh, s.Player.Speed, s.Player.X = true, 12, 100
	for _, c := range []int{14, 15, 16} {
		s.Player.VInfo = &VehInfo{Cls: cls(c)}
		noteRoadTrail(s)
	}
	s.Player.VInfo, s.Player.Mv = nil, "boat"
	noteRoadTrail(s)
	s.Player.Veh = false
	s.Peds = []Ped{{ID: "a", X: 110, Veh: true, Drv: true, Vs: 9}, {ID: "b", X: 120, Veh: true, Drv: true, Vs: 9, Mv: "boat"}}
	s.Vehs = []VehInfo{{Driver: "a", Cls: cls(14)}}
	noteRoadTrail(s)
	if at() {
		t.Fatal("a boat ride counts as a road")
	}
	s.Vehs[0].Cls = cls(2)
	noteRoadTrail(s)
	if !at() {
		t.Fatal("a car ride doesn't count any more")
	}
}

func TestAtSea(t *testing.T) {
	c14, c2 := 14, 2
	s := &Snapshot{}
	if atSea(nil) || atSea(s) {
		t.Fatal("on land")
	}
	for _, m := range []string{"swim", "underwater", "boat"} {
		s.Player.Mv = m
		if !atSea(s) {
			t.Fatal(m)
		}
	}
	s.Player.Mv = "still"
	s.Vehs = []VehInfo{{X: 3, Cls: &c14}}
	if !atSea(s) {
		t.Fatal("standing on a boat")
	}
	s.Vehs[0].X = 30
	if atSea(s) {
		t.Fatal("a boat 30 m off")
	}
	s.Player.Veh, s.Player.VInfo = true, &VehInfo{Cls: &c2}
	s.Vehs[0].X = 3
	if atSea(s) {
		t.Fatal("driving a car past a boat")
	}
}
