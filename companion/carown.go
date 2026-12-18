package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Whose car is this? (2.0.16) Everyone in a vehicle knows whether it's their own: the same entity ViceNet
// spawned or tagged as theirs this session, or the same make and model as the car on their record; else it's
// someone else's (the player's, a friend's, a cab, one they took). In their prompt while they're in one.

func carOwnNote(id string) []string {
	s := currentWorld()
	if s == nil {
		return nil
	}
	p, ok := s.ped(id)
	if !ok || !p.Veh || p.Vmk == "" {
		return nil
	}
	n := npcSnapshot(id)
	what := vehicleInfo(p.Vmk)
	if what == "" {
		what = "this vehicle"
	} else {
		what = "the " + what
	}
	// the entity: the vehicle within 6 m of them with the same model
	ent := ""
	best := 6.0
	for _, v := range s.Vehs {
		if strings.EqualFold(strings.TrimLeft(v.MK, "0"), strings.TrimLeft(p.Vmk, "0")) {
			if d := math.Hypot(v.X-p.X, v.Y-p.Y); d < best {
				best, ent = d, v.ID
			}
		}
	}
	mine := ent != "" && ent == ownCarEnt(n)
	sameModel := n.Car != nil && n.Car.MK != "" && strings.EqualFold(strings.TrimLeft(n.Car.MK, "0"), strings.TrimLeft(p.Vmk, "0"))
	switch {
	case p.Inpv && mine: // (2.1.49) the player got into their car
		if s.Player.Drv {
			return []string{fmt.Sprintf("You're in %s: YOUR own car, and %s is driving it.", what, playerName())}
		}
		return []string{fmt.Sprintf("You're in %s: your own car, with %s in it.", what, playerName())}
	case p.Inpv:
		return []string{fmt.Sprintf("You're in %s: the car %s is in, not yours.", what, playerName())} // (2.0.56) whether it's stolen: playerCarNote
	case mine || (sameModel && (ownCarEnt(n) == "" || ent == "")):
		return []string{fmt.Sprintf("You're in %s: your own car.", what)}
	case n.Car != nil:
		return []string{fmt.Sprintf("You're in %s: NOT your car (yours is a %s%s).", what, strings.TrimSpace(n.Car.Color+" "+n.Car.Name), map[bool]string{true: ", the same model, but a different one", false: ""}[sameModel])}
	}
	if p.Drv {
		return []string{fmt.Sprintf("You're driving %s. You don't own a car of your own; whose this is, is your call from who you are (borrowed, a work car, taken).", what)}
	}
	return []string{fmt.Sprintf("You're riding in %s, someone else's.", what)}
}

// carConditionNote (2.0.18): riding with the player: a flat tyre, a door left open (the game's own state).
func carConditionNote(id string) []string {
	s := currentWorld()
	if s == nil || !s.Player.Veh {
		return nil
	}
	p, ok := s.ped(id)
	if !ok || !p.Inpv {
		return nil
	}
	var b []string
	switch {
	case s.Player.VFlat == 1:
		b = append(b, "the car has a flat tyre (you can feel it)")
	case s.Player.VFlat > 1:
		b = append(b, fmt.Sprintf("the car has %d flat tyres, it's riding on the rims", s.Player.VFlat))
	}
	names := []string{"the driver's door", "the front passenger door", "a back door", "a back door", "the hood", "the trunk"}
	var open []string
	for i, nm := range names {
		if s.Player.VDoors&(1<<i) != 0 && (len(open) == 0 || open[len(open)-1] != nm) {
			open = append(open, nm)
		}
	}
	if len(open) > 0 && s.Player.Speed > 2 {
		b = append(b, strings.Join(open, " and ")+" is open while you're moving")
	}
	// (2.1.28) the fuel gauge and how the engine sounds: everyone in the car can tell
	if vc := s.Player.VCare; vc != nil && vc.In {
		if vc.Fuel != nil {
			switch f := *vc.Fuel; {
			case f <= 0.03:
				b = append(b, "the tank is empty: you're running on fumes")
			case f <= 0.12:
				b = append(b, fmt.Sprintf("the fuel light is on (about %.0f%% left): you need gas soon", f*100))
			case f <= 0.25:
				b = append(b, fmt.Sprintf("fuel is getting low (about a quarter tank, %.0f%%)", f*100))
			default:
				b = append(b, fmt.Sprintf("fuel: about %.0f%% of a tank", f*100))
			}
		}
		if vc.EH != nil {
			switch e := *vc.EH; {
			case e <= 0.15:
				b = append(b, "the engine is wrecked: smoking and about to die")
			case e <= 0.35:
				b = append(b, "the engine is in bad shape (smoke, knocking)")
			case e <= 0.65:
				b = append(b, "the engine sounds rough: it's taken damage")
			}
		}
		if vc.BH != nil && *vc.BH <= 0.4 {
			b = append(b, "the body is badly banged up")
		}
	}
	var out []string
	if len(b) > 0 {
		out = append(out, "The car: "+strings.Join(b, "; ")+".")
	}
	// (2.1.49) riding while the player drives: bumps, jolts, crashes and a bit of health lost on the way are rough
	// driving, never "you hit me" (the game counts the car's knocks against the people inside)
	if s.Player.Drv {
		out = append(out, "Bumps, jolts, hard stops and crashes while "+playerName()+" drives are rough driving: nobody hit you, and a knock you took in the car is nothing to complain about as if you'd been hit. Comment on the driving if you like, but you weren't hit by anyone.")
	}
	return out
}

// Car colours (2.0.20): an NPC's own car, when ViceNet spawns it, gets the colour on their record (SET_VEHICLE_TINT_RGB,
// documented by VIper). Which painted surface the game's tint colours isn't confirmed; it's applied, not promised.
var carColorRGB = map[string][3]int{
	"black": {12, 12, 12}, "white": {235, 235, 235}, "silver": {170, 172, 176}, "grey": {110, 110, 115}, "gray": {110, 110, 115},
	"red": {165, 20, 20}, "dark red": {95, 10, 15}, "maroon": {90, 15, 20}, "blue": {25, 55, 150}, "dark blue": {15, 25, 70},
	"navy": {15, 25, 70}, "light blue": {110, 160, 210}, "teal": {20, 120, 125}, "green": {30, 100, 45}, "dark green": {15, 55, 25},
	"lime": {130, 200, 40}, "yellow": {230, 195, 30}, "gold": {190, 150, 60}, "orange": {225, 105, 20}, "brown": {85, 55, 35},
	"beige": {200, 185, 150}, "tan": {180, 150, 105}, "cream": {230, 220, 190}, "purple": {85, 40, 120}, "pink": {225, 120, 170},
	"hot pink": {240, 50, 140}, "champagne": {205, 190, 160}, "bronze": {140, 95, 50}, "copper": {160, 90, 50},
}

func paintOwnCar(n NPC, veh string) {
	if n.Car == nil || veh == "" || n.Car.Police {
		return // (2.0.66) a police car keeps its livery
	}
	c := strings.ToLower(strings.TrimSpace(n.Car.Color))
	rgb, ok := carColorRGB[c]
	if !ok {
		for k, v := range carColorRGB {
			if strings.Contains(c, k) && len(k) > 3 {
				rgb, ok = v, true
			}
		}
	}
	if !ok {
		return
	}
	time.Sleep(1500 * time.Millisecond) // after it's settled in the world
	sendCmd("ACT", "tint", noID, veh, fmt.Sprintf("%d,%d,%d", rgb[0], rgb[1], rgb[2]))
}
