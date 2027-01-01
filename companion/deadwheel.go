package main

import (
	"fmt"
	"time"
)

// The driver died at the wheel with the player in the car, and a companion pulled the body out and took over (the plugin's
// deadwheel.h). They know what just happened, and the ride goes on where the dead one was taking you; with somebody on you, it's a getaway
// (rideGetaway). Nowhere to go: they stay at the wheel until you say where.

// rideLeft: where the dead driver was taking the player, when that ride went on until just now.
func rideLeft(key string) (Place, bool) {
	rideMu.Lock()
	defer rideMu.Unlock()
	r := rides[key]
	if r == nil || r.Passenger != "player" || !r.HasDest || r.State == "arrived" || time.Since(r.Started) > 25*time.Minute {
		return Place{}, false
	}
	return Place{X: r.DX, Y: r.DY, Z: r.DZ, Name: r.DestName}, true
}

func deadWheelTrig(dead, pass, dest string, after string) string {
	next := "You can ask where to now."
	switch {
	case after != "":
		next = after + " are still on you: you're getting " + pass + " out of here."
	case dest != "":
		next = "You drive on to " + dest + "."
	}
	return fmt.Sprintf("(%s was driving you and %s and just died at the wheel. You pulled the body out of the driver's seat with your own hands and you're driving now. %s Say what comes out of you, short.)", dead, pass, next)
}

func onDeadWheel(driver, dead string) {
	who := npcName(dead)
	left, on := rideLeft(npcSnapshot(dead).Key)
	docWrite("vehicle", npcName(driver)+" pulled "+who+"'s body out from behind the wheel and drives now")
	s := seatedWith(driver)
	n := npcSnapshot(driver)
	if s == nil || n.Key == "" {
		return
	}
	addMemory(n.Key, who+" died at the wheel with you and "+playerName()+" in the car. You pulled the body out and took over the driving.")
	if activeRide(n.Key) != nil {
		return
	}
	var dest *Place
	if on {
		dest = &left
	}
	if _, err := startRide(n, "player", dest, "the driver died"); err != nil {
		docWrite("ride", n.Name+": no ride ("+err.Error()+")")
		return
	}
	rideMu.Lock()
	r := rides[n.Key]
	if r != nil {
		r.Own, r.asked = true, true
		r.State = map[bool]string{true: "driving", false: "stay"}[on]
	}
	rideMu.Unlock()
	if r != nil {
		after := ""
		if m := threatMode(polNone, s, nil, time.Now()); chased(m) {
			after = whoIsAfter(m)
		}
		rideSay(r, deadWheelTrig(who, r.PassName, left.Name, after), P1Directed)
	}
}
