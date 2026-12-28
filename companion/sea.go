package main

import "math"

// (2.3.9, from the pathing and boat pack) Molly's car was put on the player's boat ride: "a road you've driven" held every ride, boats too.
// She was left swimming and drowned.

// atSea: the player is swimming, on or in a boat: nothing near them or behind them is a road.
func atSea(s *Snapshot) bool {
	if s == nil {
		return false
	}
	switch s.Player.Mv {
	case "swim", "underwater", "boat":
		return true
	}
	if s.Player.VInfo != nil {
		return offRoadClass(s.Player.VInfo.Cls)
	}
	if s.Player.Veh {
		return false
	}
	for _, v := range s.Vehs { // standing on one
		if v.Cls != nil && *v.Cls == 14 && math.Hypot(v.X-s.Player.X, v.Y-s.Player.Y) < 8 && math.Abs(v.Z-s.Player.Z) < 5 {
			return true
		}
	}
	return false
}

// offRoadClass: boats (14), helicopters (15) and planes (16).
func offRoadClass(c *int) bool { return c != nil && *c >= 14 && *c <= 16 }

// offRoad: whoever drives here (the player: id "") isn't on a road.
func offRoad(s *Snapshot, id, mv string) bool {
	if mv == "boat" {
		return true
	}
	if id == "" {
		return s.Player.VInfo != nil && offRoadClass(s.Player.VInfo.Cls)
	}
	for _, v := range s.Vehs {
		if v.Driver == id {
			return offRoadClass(v.Cls)
		}
	}
	return false
}
