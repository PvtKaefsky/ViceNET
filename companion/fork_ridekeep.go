package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	rideTakenAfter = 5 * time.Second
	rideTellGap    = 20 * time.Second
)

var (
	errRideProtected = errors.New("the game needs them for its own story or ride right now")
	rideLimit        = 25 * time.Minute
	rideTold         = map[string]time.Time{}
)

// rideProtected reports whether the game keeps the person for itself, so that they take no order from ViceNET.
func rideProtected(n NPC) bool {
	id, ok := inWorld(currentWorld(), n)
	return ok && pedProtected(id)
}

// rideRefused reports whether a ride asked of n is refused because the game needs them, and has them say so.
func rideRefused(n NPC, prm map[string]string) bool {
	if !rideProtected(n) {
		return false
	}
	rideWont(n, prm, errRideProtected.Error(), "(You can't drive "+playerName()+" where they asked: you have a job of your own to finish first. Tell them no, politely. One short line.)")
	return true
}

// ridePlace returns the place a ride goes to for the words name. Where there is no such place, n says so.
func ridePlace(n NPC, name string, prm map[string]string) (Place, bool) {
	said := saidPlace(strings.TrimSpace(name), lastSaidTo(n.ID))
	if said == "" {
		prm["_failed"] = "no place was named"
		return Place{}, false
	}
	pl, ok := resolvePlace(said, n.ID)
	if !ok {
		rideWont(n, prm, "no place called "+said, fmt.Sprintf("(You don't know any place called %q, so you can't drive there. Tell %s, and ask for another place or a mark on the map. One short line.)", said, playerName()))
	}
	return pl, ok
}

// rideWont marks a ride action as failed for the reason why and has n say the line trig asks for, at most once in
// rideTellGap for each reason.
func rideWont(n NPC, prm map[string]string, why, trig string) {
	prm["_failed"] = why
	docWrite("ride", n.Name+": no ride ("+why+")")
	publish("action", n.Name, "no ride: "+why, nil)
	key := n.Key + "|" + why
	rideMu.Lock()
	again := time.Since(rideTold[key]) < rideTellGap
	if !again {
		rideTold[key] = time.Now()
	}
	rideMu.Unlock()
	if !again {
		requestSpeak(P1Directed, "ride", trig, 0, func(t *SpeechTurn) { npcRespondT(n.ID, "player", trig, 1, t) })
	}
}

// rideBusyNote is for the prompt of a driver the game keeps for itself while the player rides with them.
func rideBusyNote(key string) []string {
	n, s := npcSnapshot(key), currentWorld()
	if s == nil || !s.Player.Veh {
		return nil
	}
	if p, ok := s.ped(n.ID); !ok || !p.Prot || !p.Drv || !p.Inpv {
		return nil
	}
	return []string{playerName() + " is in your car, but you're on a job of your own and can't take them anywhere else. If they ask to go somewhere, say no in one short line. Don't promise to drive there."}
}

// ridePin puts the map marker at the ride's destination, and remembers it as the ride's own unless the player's marker
// was there already.
func ridePin(key string, pl Place) {
	x, y, _, on := waypointNow()
	if on && math.Hypot(x-pl.X, y-pl.Y) <= markerMove || setWaypoint(pl.X, pl.Y, pl.Z) != nil {
		return
	}
	rideMu.Lock()
	if r := rides[key]; r != nil {
		r.pin = &[2]float64{pl.X, pl.Y}
	}
	rideMu.Unlock()
}

// rideUnpin takes the map marker off where the ride r ended before it arrived and the marker is still its own.
func rideUnpin(r *Ride) {
	rideMu.Lock()
	pin, there := r.pin, r.State == "arrived"
	rideMu.Unlock()
	if pin == nil || there || activeRide(r.Key) != nil {
		return
	}
	if x, y, _, on := waypointNow(); on && math.Hypot(x-pin[0], y-pin[1]) <= markerMove {
		req, ch := newReq()
		sendCmd("WAYPOINT", req, "off")
		_, _ = awaitReply(req, ch, 3*time.Second)
	}
}

// followLost says why the game no longer has a companion as a follower.
func followLost(p Ped) string {
	if p.Prot {
		return "the game needs them for its own story or ride"
	}
	return "the game doesn't have them as a follower"
}
