package main

import (
	"testing"
	"time"
)

func TestSwapSaid(t *testing.T) {
	for said, want := range map[string]bool{
		"Let me drive": true, "Move over, I'll drive": true, "switch seats": true, "Give me the wheel": true, "Pass me the wheel": true, "swap places with me": true,
		"Don't let me drive": false, "When we get there I'll drive": false, "You drive": false, "Drive faster": false, "Should I let me drive?": false, "": false,
	} {
		if swapSaid(said) != want {
			t.Errorf("%q: %v", said, !want)
		}
	}
}

func TestWheelIsYours(t *testing.T) {
	s := &Snapshot{}
	s.Player.Veh, s.Player.Drv = true, true
	beside := Ped{Veh: true, Inpv: true}
	r := &Ride{Passenger: "player", State: "driving"}
	if !wheelIsYours(r, s, beside) {
		t.Error("you drive, they sit beside you: over")
	}
	r.State = "coming" // on their way to you in their own car
	if wheelIsYours(r, s, beside) {
		t.Error("not begun yet")
	}
	r.State = "driving"
	if at := beside; true {
		at.Drv = true
		if wheelIsYours(r, s, at) {
			t.Error("they still drive")
		}
	}
	s.Player.Drv = false
	if wheelIsYours(r, s, beside) {
		t.Error("nobody at the wheel yet")
	}
	s.Player.Drv = true
	r.Passenger = "someone"
	if wheelIsYours(r, s, beside) {
		t.Error("not your ride")
	}
}

// "Pass me the wheel" with a place marked and somebody after you: they braked, and half a second later drove on to the mark.
func TestSwapNotUndone(t *testing.T) {
	for what, give := range map[string]func(NPC) string{"the answer's action": giveWheel, "said": swapNow} {
		r, s, d, n, next := getawayRide(t, "driving")
		open := make(chan struct{})
		close(open)
		answerMarks(t, d.ID, open, 500, 500)
		r.DX, r.DY, r.HasDest, r.DestName, r.seenWp = 500, 500, true, "the prison", false
		s.Player.Speed = 20
		setWorld(s)
		if give(n) == "" {
			t.Fatal(what, "refused")
		}
		for i := 0; i < 80; i++ {
			rideMu.Lock()
			asking := r.markAsk > 0
			rideMu.Unlock()
			if !asking {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if rideLoose(r, s, d, true); r.State != "stay" {
			t.Errorf("%s: the mark already there: %s", what, r.State)
		}
		r.State = "stay"
		s.Peds = append(s.Peds[:1:1], Ped{ID: "sw-foe", Human: true, HP: 200, X: 40, Combat: true, Armed: true, Tgt: "player"})
		if rideGetaway(r, n, s, d, true, true); r.State != "stay" {
			t.Errorf("%s: attacked meanwhile: %s", what, r.State)
		}
		next()
	}
}
