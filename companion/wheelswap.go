package main

import (
	"regexp"
	"time"
	"unicode/utf8"
)

// A quick way to change places with the one driving you: E in the car (plugin/src/carstop.h, swapTick), or said in plain words. At once, moving or
// not, without waiting for the AI's answer.

// said about later, not now: "when we get there I'll drive"
var swapLaterRe = regexp.MustCompile(`(?i)\b(when|after|later|next|if|once|tomorrow|tonight|then|until|till)\b|\?`)

func swapSaid(said string) bool {
	return utf8.RuneCountInString(said) <= 60 && giveWheelRe.MatchString(said) && !askNotRe.MatchString(said) && !swapLaterRe.MatchString(said)
}

func swapNow(n NPC) string {
	if !drivesPlayer(currentWorld(), n.ID) {
		return ""
	}
	standForSwap(n.Key)
	sendCmd("ACT", "give_wheel", n.ID, noID, "now")
	return n.Name + " gives you the wheel"
}

// standForSwap: no more orders to drive while you change places; the ride ends by itself once they aren't driving. As when told to stop (rideMode):
// neither the mark already on the map nor somebody after you makes them drive off again before you have the wheel.
func standForSwap(key string) {
	rideMu.Lock()
	defer rideMu.Unlock()
	delete(wheelOffered, key)
	r := rides[key]
	if r == nil || r.State == "arrived" || r.State == "failed" {
		return
	}
	now := time.Now()
	r.State, r.in, r.stayAt, r.toldStop = "stay", nil, now, now
	r.markAsk++
	go noteMark(r)
}

// wheelIsYours: you drive, and the one who drove you sits beside you: that ride is over. It went on ("driving"), with orders to drive every 12 s.
func wheelIsYours(r *Ride, s *Snapshot, dp Ped) bool {
	if r.Passenger != "player" || !s.Player.Veh || !s.Player.Drv || !dp.Veh || !dp.Inpv || dp.Drv {
		return false
	}
	switch r.State {
	case "driving", "cruising", "stay", "where_to", "garage":
		return true
	}
	return false
}
