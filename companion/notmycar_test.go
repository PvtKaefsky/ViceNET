package main

import (
	"strings"
	"testing"
)

// Whoever drives the player's car must not call it their own.
func TestNotMyCar(t *testing.T) {
	_, s, d, n, _ := getawayRide(t, "cruising")
	s.Player.Veh, s.Player.Vmk = true, "AA11"
	s.Peds[0].Vmk = "AA11"
	d = s.Peds[0]
	s.Vehs = []VehInfo{{ID: "the-cavalcade", MK: "AA11", X: s.Player.X, Y: s.Player.Y}}
	withNPC(d.ID, func(x *NPC) { x.Car = &Car{Name: "Bravado Gresley XT", Color: "dark red", MK: "BB22"} })
	travelMu.Lock()
	was := ownCars[n.Key]
	delete(ownCars, n.Key)
	travelMu.Unlock()
	t.Cleanup(func() { travelMu.Lock(); ownCars[n.Key] = was; travelMu.Unlock() })
	own := func(e string) { travelMu.Lock(); ownCars[n.Key] = e; travelMu.Unlock() }

	if now := selfNow(d); !strings.Contains(now, "this car is NOT yours") || !strings.Contains(now, "dark red Bravado Gresley XT") {
		t.Errorf("at the wheel of the player's: %s", now)
	}
	own("the-cavalcade")
	if now := selfNow(d); strings.Contains(now, "NOT yours") {
		t.Errorf("at the wheel of their own: %s", now)
	}
	own("")
	withNPC(d.ID, func(x *NPC) { x.Car.MK = "AA11" })
	if now := selfNow(d); strings.Contains(now, "NOT yours") {
		t.Errorf("the same model, no telling which: %s", now)
	}
	own("another-cavalcade")
	if now := selfNow(d); !strings.Contains(now, "NOT yours") {
		t.Errorf("the same model, theirs is another one: %s", now)
	}
	own("")
	withNPC(d.ID, func(x *NPC) { x.Car = nil })
	if now := selfNow(d); strings.Contains(now, "NOT yours") {
		t.Errorf("a stranger's lift, no car on record: %s", now)
	}
	withNPC(d.ID, func(x *NPC) { x.Car = &Car{Name: "Gresley", MK: "BB22"} })
	d.Inpv = false
	if now := selfNow(d); strings.Contains(now, "NOT yours") {
		t.Errorf("in another car than the player: %s", now)
	}
}
