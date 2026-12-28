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

var offLimitWords = []string{"prison", "penitentiary", "jail", "detention", "police", "sheriff", "radar base", "military", "naval base", "air force", "barracks", "runway", "hangar", "control tower", "airside", "power plant", "substation", "refinery", "gate building", "main gate", "service gate", "restricted", "compound", "rail yard", "shipyard", "container terminal", "water treatment",
	// (2.2.26) gang ground ("Casa segura em Watson Bay", a Polilla Negra safehouse, was a job's meeting place)
	"casa segura", "safehouse", "safe house", "stash house", "trap house", "drug spot", "drug lab", "hideout", "gang "}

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
	if playerPlaceNamed(name) || ((x != 0 || y != 0) && playerHasPropertyAccess(x, y, 0, 0)) { // (2.3.6) the player's own
		return ""
	}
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
	if g := gangGroundAt(x, y, name); g != "" {
		return "gang ground (" + g + ")"
	}
	return ""
}

// gangGroundAt (2.2.26): a place gang members hold: someone ViceNet keeps from a gang's relationship group was first
// met there, or a gang guard was last seen within 60 m of it.
func gangGroundAt(x, y float64, name string) string {
	for _, n := range personas() {
		if !strings.HasPrefix(n.Group, "REL_GANG") || n.Deceased {
			continue
		}
		if name != "" && n.FirstPlace != "" && strings.EqualFold(n.FirstPlace, name) {
			return strings.TrimPrefix(n.Group, "REL_GANG_")
		}
		guard := strings.Contains(n.PedType, "grd") || strings.Contains(strings.ToLower(n.Occupation), "guard")
		if guard && (x != 0 || y != 0) && (n.LastPos[0] != 0 || n.LastPos[1] != 0) && math.Hypot(n.LastPos[0]-x, n.LastPos[1]-y) <= 60 {
			return strings.TrimPrefix(n.Group, "REL_GANG_")
		}
	}
	return ""
}

// questPersonOK (2.2.26): someone a job may send the player to, and why not. Randy Allen, a Polilla Negra guard
// the player had knocked out at the gang's safehouse, was the man to "have a quiet word with" there.
func questPersonOK(n NPC, s *Snapshot) string {
	if n.Deceased {
		return "dead"
	}
	if _, ok := employeeByKey(n.Key); !ok && (strings.HasPrefix(n.Group, "REL_GANG") || strings.HasPrefix(n.PedType, "gang member")) {
		return "a gang member"
	}
	if s != nil && n.ID != "" {
		if p, ok := s.ped(n.ID); ok && (p.Dead || p.Down || p.Wr || unconscious(p)) {
			return "down or dead right now"
		}
	}
	nemMu.Lock()
	nemLoadLocked()
	nm := nemData.Nemeses[n.Key]
	hate := nm != nil && nm.Score >= 10
	nemMu.Unlock()
	if hate {
		return "holds a grudge against " + playerName()
	}
	return ""
}

// mealRule: a meeting place is somewhere to meet, not a meal (the player can't sit and eat with anyone).
const mealRule = "A restaurant, diner, cafe or bar can be WHERE you meet (out front, at the door), never WHAT the meeting is for: no \"let's grab a bite\", \"come eat with me\", \"have a drink with me\" as the plan; the player can't sit down and eat or drink with anyone. Meet there for a reason: to talk, hand over news, pick someone up."
