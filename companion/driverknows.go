package main

import (
	"fmt"
	"strings"
)

// Whoever drives the player knows they're the one driving. An event such as "a man's car was hit by the player's car" had the driver blame the
// passenger, and only companions, in a whole conversation, were told not to (driveNagNote). Here: for anyone who drives the player (companion, the
// game's own partner, somebody giving a lift), in every prompt (selfNow), with whoever is after the car.

// drivingYouNote: "" when they don't drive the player.
func drivingYouNote(p Ped, s *Snapshot) string {
	if !drivesPlayer(s, p.ID) {
		return ""
	}
	pn := playerName()
	return "YOU are the one driving, and " + pn + " is only your passenger, with no pedal and no wheel: the speed, the braking, the turns and whatever this car hits are YOUR doing. " +
		"Never tell " + pn + " to slow down or brake, and never talk as if " + pn + " drove" + chaseNote(s)
}

// chaseNote: the police, for the one at the wheel.
func chaseNote(s *Snapshot) string {
	w := s.Player.Wanted
	if w == 0 {
		return foesNote(s) // foesaway.go
	}
	stars := fmt.Sprintf("%d star%s", w, plural(w))
	around := chaseSees(s).text()
	if around != "" {
		around = "; what you see from the wheel: " + around
	}
	switch policeMode(polNone, s) {
	case polSeen:
		return "; the POLICE ARE CHASING this car right now (" + stars + "): you're at the wheel of a getaway, trying to lose them with " + playerName() + " beside you" + around
	case polLow:
		return "; you're on the run from the police together (" + stars + "): they've lost sight of the car and are searching, so you keep driving fast to get far away before they find you again" + around
	}
	return "; the police are after you two (" + stars + "), and you're the one who has to get this car away from them" + around
}

// playersCar: the player's car, or whose driving it is when they're the passenger.
func playersCar(s *Snapshot) string {
	if s.Player.Veh && !s.Player.Drv {
		return "the car " + rideDriver(s) + " is driving"
	}
	return playerName() + "'s car"
}

// forDriver: the news as the one at the wheel knows it.
func forDriver(id, text string) string {
	return strings.ReplaceAll(text, "the car "+npcName(id)+" is driving", "the car YOU are driving")
}
