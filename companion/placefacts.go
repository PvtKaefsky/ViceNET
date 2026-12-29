package main

// (2.4.4) What a building really is, from the World Registry: its designation (what the player uses it for), who
// owns and runs it, who may go in, where it is. It overrides the game's name and kind of place: Leaf Links Golf Club
// bought and made a private residence is a home, so nobody comes to sell a golf-club contract there, and Paige,
// visiting, knows it's Jason's house.

import (
	"fmt"
	"math"
	"strings"
)

var designations = []string{"Private Residence", "Secondary Residence", "Corporate Headquarters", "Private Office", "Crew Headquarters",
	"Warehouse", "Investment Property", "Security Headquarters", "Commercial Property", "Entertainment Venue", "Vacant Property", "Other"}

func isResidenceDesignation(d string) bool {
	return strings.Contains(strings.ToLower(d), "residence")
}

// propertyResidential: a home now (its designation, or its access, or its type).
func propertyResidential(p WRProperty) bool {
	if p.Designation != "" {
		return isResidenceDesignation(p.Designation)
	}
	return p.Access == "private_residence" || strings.Contains(strings.ToLower(p.Type), "residen")
}

// registryFactsLocked: one plain line about the building.
func registryFactsLocked(p WRProperty) string {
	var b strings.Builder
	what := strings.ReplaceAll(firstNonEmpty(p.Type, "building"), "_", " ")
	if p.Designation != "" {
		what = strings.ToLower(p.Designation)
	}
	owner := ownerNameLocked(p.OwnerID)
	if p.OwnerID == "player" {
		owner = playerName()
	}
	fmt.Fprintf(&b, "%s is a %s", p.Name, what)
	if owner != "" {
		fmt.Fprintf(&b, ", owned by %s", owner)
		if p.OwnerType != "" && p.OwnerType != "player" && p.OwnerType != "individual" {
			fmt.Fprintf(&b, " (%s)", strings.ReplaceAll(p.OwnerType, "_", " "))
		}
	}
	if p.ManagerID != "" && p.ManagerID != p.OwnerID {
		if m := ownerNameLocked(p.ManagerID); m != "" {
			fmt.Fprintf(&b, ", run by %s", m)
		}
	}
	if p.Access != "" {
		fmt.Fprintf(&b, "; access: %s", strings.ReplaceAll(p.Access, "_", " "))
	}
	if p.District != "" {
		fmt.Fprintf(&b, "; in %s", p.District)
	}
	b.WriteString(".")
	if p.DesignationNote != "" {
		b.WriteString(" " + strings.TrimSpace(p.DesignationNote))
	}
	return b.String()
}

// propertyNamed: the registry building of a place, by name (and where it is, when known).
func propertyNamedLocked(place string, x, y float64) (WRProperty, bool) {
	k := strings.ToLower(workplaceName(place))
	var best WRProperty
	bestD := math.Inf(1)
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) {
			continue
		}
		hit := strings.EqualFold(workplaceName(p.Name), k) || strings.EqualFold(workplaceName(p.Place), k)
		for _, b := range p.Businesses {
			hit = hit || strings.EqualFold(workplaceName(b.Name), k)
		}
		if !hit {
			continue
		}
		d := 0.0
		if x != 0 || y != 0 {
			d = math.Hypot(p.X-x, p.Y-y)
		}
		if d < bestD {
			best, bestD = p, d
		}
	}
	return best, bestD < math.Inf(1) && bestD < 400
}

// registryPlaceInfo: the facts for a place by name (for IntelEngine's visits).
func registryPlaceInfo(place string) string {
	if !C().WorldRegistry || place == "" {
		return ""
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	p, ok := propertyNamedLocked(place, x, y)
	if !ok {
		return ""
	}
	return registryFactsLocked(p)
}

// placeIsResidence: the place is a home now (by the registry).
func placeIsResidence(place string) bool {
	if !C().WorldRegistry || place == "" {
		return false
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	p, ok := propertyNamedLocked(place, x, y)
	return ok && propertyResidential(p)
}

// worldPlaceNote: for someone at (or by) a building the player owns or has designated: what it is now.
func worldPlaceNote(n NPC) []string {
	s := currentWorld()
	if s == nil || n.ID == "" || !C().WorldRegistry {
		return nil
	}
	me, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var best WRProperty
	bestD := 70.0
	for _, a := range accessIndexLocked() { // the player's own places first (few)
		if d := math.Hypot(a.x-me.X, a.y-me.Y); d < bestD {
			var p WRProperty
			if effectiveLocked("property", a.propID, &p) {
				best, bestD = p, d
			}
		}
	}
	if best.ID == "" {
		return nil
	}
	line := "[THIS PLACE] " + registryFactsLocked(best) + " That's what it is now, whatever it used to be called or used for (a sign, the map or its old name don't change that)."
	if best.OwnerID == "player" && propertyResidential(best) {
		line += " It's " + playerName() + "'s home, where " + playerName() + " lives."
	}
	if best.OwnerID == "player" {
		var ts []string
		for _, t := range tenantsLocked(best) {
			ts = append(ts, t.Name)
		}
		if len(ts) > 0 {
			line += " " + playerName() + " is the landlord: " + strings.Join(ts, ", ") + " rent their space from " + playerName() + "."
		}
	}
	return []string{line}
}
