package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Not only the police: whoever is attacking you, or somebody in the car with you, and the companion at the wheel gets away from them in
// the same way (getaway.go). Not when you've just told somebody to attack: then you want the fight.

const (
	polFoes  = polLow + 1  // someone other than the police is on you: get away
	polAway  = polFoes + 1 // nobody any more, a moment ago there was (rideGetaway)
	polFloor = polAway + 1 // nobody: you said "floor it" (floorit.go)

	foesR    = 150.0           // m: with a gun, or in a vehicle
	foesNear = 25.0            // m: bare hands, on foot
	foesFor  = 6 * time.Second // after the last sight of them
)

// chased: somebody is on you right now.
func chased(mode int) bool { return mode == polSeen || mode == polFoes }

// fleeing: a getaway, with somebody on you or not.
func fleeing(mode int) bool { return mode != polNone }

// runs: the ride goes fast and round everything: in a getaway, unless you asked for slower with nobody on you. rideMu held.
func runs(r *Ride) bool { return chased(r.police) || fleeing(r.police) && r.pace >= 0 }

// foesOnUs: the ones fighting the player, or a person riding with him, right now, near enough to matter.
func foesOnUs(s *Snapshot) (out []Ped) {
	if s == nil || !s.Player.Veh {
		return nil
	}
	aboard := map[string]bool{"player": true}
	for _, p := range s.Peds {
		if p.Inpv && !p.Dead {
			aboard[p.ID] = true
		}
	}
	for _, p := range s.Peds {
		if !p.Combat || !p.Human || p.Dead || p.Down || p.Flee || p.Inpv || p.Follower || p.Guard || p.Tgt == noID || !aboard[p.Tgt] {
			continue
		}
		if d := s.distToPlayer(p); d < foesNear || d < foesR && (p.Armed || p.Shoot || p.Veh) {
			out = append(out, p)
		}
	}
	return
}

// threatMode: policeMode, and the others. last: when somebody was last on you (kept by the caller), nil: only right now.
func threatMode(was int, s *Snapshot, last *time.Time, now time.Time) int {
	if was == polFoes || was == polAway || was == polFloor {
		was = polNone
	}
	mode := policeMode(was, s)
	if mode == polSeen || s == nil || attackOrdered() != "" {
		return mode
	}
	if len(foesOnUs(s)) > 0 {
		if last != nil {
			*last = now
		}
		return polFoes
	}
	if last != nil && !last.IsZero() && now.Sub(*last) < foesFor {
		return polFoes
	}
	return mode
}

// inDanger: the police want you, or somebody attacks you.
func inDanger(s *Snapshot) bool { return s != nil && (s.Player.Wanted > 0 || len(foesOnUs(s)) > 0) }

// whoIsAfter: for a sentence, by the mode of the drive.
func whoIsAfter(mode int) string {
	return map[bool]string{true: "The people attacking you", false: "The police"}[mode == polFoes]
}

// foesNote: for the one at the wheel: who's after the car.
func foesNote(s *Snapshot) string {
	fs := foesOnUs(s)
	if len(fs) == 0 {
		return ""
	}
	var names []string
	cars, guns, near := 0, 0, fs[0]
	for _, p := range fs {
		if n := npcSnapshot(p.ID); n.VNID != "" && len(names) < 3 {
			names = append(names, n.Name)
		}
		if p.Veh {
			cars++
		}
		if p.Armed || p.Shoot {
			guns++
		}
		if s.distToPlayer(p) < s.distToPlayer(near) {
			near = p
		}
	}
	who := fmt.Sprintf("%d people", len(fs))
	if len(fs) == 1 {
		who = "someone"
	}
	if len(names) > 0 {
		who += " (" + strings.Join(names, ", ") + map[bool]string{true: " among them", false: ""}[len(names) < len(fs)] + ")"
	}
	if guns > 0 {
		who += ", with guns"
	}
	if cars > 0 {
		who += ", in a vehicle"
	}
	pl := s.Player
	return fmt.Sprintf("; you're UNDER ATTACK, not by the police: %s, the closest about %.0f m away (%s). You're at the wheel of a getaway, trying to lose them with %s beside you",
		who, math.Max(5, math.Round(s.distToPlayer(near)/5)*5), directionFrom(pl.X, pl.Y, pl.H, near.X, near.Y), playerName())
}
