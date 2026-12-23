package main

// (2.2.9) Places a job must not use, and what a meeting place is for.
//
// Every quest step so far is non-violent, so no step may send you where you'd be trespassing or on hostile
// ground: police stations, prisons, military and radar bases, airport airside (runways, hangars, the tower),
// power plants, substations and yards, gated or secured sites, and anywhere someone in the game has warned you
// off in the last 15 minutes. Checked by the place's own category and name (locations.txt) and by distance
// (within 60 m of such a place counts as being there).

import (
	"math"
	"strings"
)

var offLimitWords = []string{"prison", "penitentiary", "jail", "detention", "police", "sheriff", "radar base", "military", "naval base", "air force", "barracks", "runway", "hangar", "control tower", "airside", "power plant", "substation", "refinery", "gate building", "main gate", "service gate", "restricted", "compound", "rail yard", "shipyard", "container terminal", "water treatment"}

// offLimitsPlace: why this place is off limits for a non-violent job ("" = it's fine).
func offLimitsPlace(p Place) string {
	n := strings.ToLower(p.Name)
	for _, w := range offLimitWords {
		if strings.Contains(n, w) {
			return "a restricted site (" + w + ")"
		}
	}
	switch p.Category {
	case "Industrial & Utilities":
		return "an industrial site you'd be trespassing on"
	case "Emergency & Government":
		if strings.Contains(n, "hospital") || strings.Contains(n, "medical") || strings.Contains(n, "city hall") || strings.Contains(n, "library") || strings.Contains(n, "post office") {
			return ""
		}
		return "a government or emergency site"
	}
	return ""
}

// offLimitsAt: why (x, y) (or the place by that name) is off limits for a non-violent job ("" = fine).
func offLimitsAt(x, y float64, name string) string {
	if name != "" {
		for _, p := range places {
			if strings.EqualFold(p.Name, name) {
				if why := offLimitsPlace(p); why != "" {
					return why
				}
			}
		}
	}
	if x == 0 && y == 0 {
		return ""
	}
	for _, p := range places {
		if math.Abs(p.X-x) > 60 || math.Abs(p.Y-y) > 60 || math.Hypot(p.X-x, p.Y-y) > 60 {
			continue
		}
		if why := offLimitsPlace(p); why != "" {
			return why + ": " + p.Name
		}
	}
	if trespassAt(x, y) {
		return "you were warned off there (trespassing)"
	}
	return ""
}

// mealRule: a meeting place is somewhere to meet, not a meal (the player can't sit and eat with anyone).
const mealRule = "A restaurant, diner, cafe or bar can be WHERE you meet (out front, at the door), never WHAT the meeting is for: no \"let's grab a bite\", \"come eat with me\", \"have a drink with me\" as the plan; the player can't sit down and eat or drink with anyone. Meet there for a reason: to talk, hand over news, pick someone up."
