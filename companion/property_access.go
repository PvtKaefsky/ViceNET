package main

// (2.3.6) Where the player is allowed to be, from the World Registry: a building the player owns (confirmed: a
// verified purchase, the dashboard, a mod) and the premises of a business the player owns or runs. ViceNet's own
// trespass layer (the warned-off zones, the "you're not supposed to be here" note, companion caution, quest place
// checks) treats those as the player's: never trespassing there. It goes by the property's record: the game's
// interior ID when it's known (learned the first time the owner stands inside), else its spot, within a tight
// radius and on the same level (never a broad area). Selling the building or the business takes it away at once
// (it's read from the records every time). The game's own trespass reactions (its scripted guards, the police)
// are not changed by a native (none property-scoped has been verified); instead (2.4.0, ownedstaff.go) the game's
// own staff there are taken out of the world while the player is in, so nobody the game runs is left to warn them off.

import (
	"math"
	"strings"
)

type accessSpot struct {
	propID   string
	name     string
	names    []string // the building's and its player businesses' names
	x, y, z  float64
	interior int64
	level    string   // owner | business
	bizIDs   []string // (2.4.5) the player's businesses there (their recorded premises decide)
}

var accessIdx []accessSpot

const (
	accessOwnerR    = 35.0 // a building the player owns
	accessBusinessR = 22.0 // a business's premises (not the whole building around it)
	accessLevelZ    = 8.0
)

// accessIndexLocked: the player's places, rebuilt after any registry change.
func accessIndexLocked() []accessSpot {
	if accessIdx != nil {
		return accessIdx
	}
	out := []accessSpot{}
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) || (e.X == 0 && e.Y == 0) {
			continue
		}
		a := accessSpot{propID: pid, name: e.Name, x: e.X, y: e.Y, z: e.Z, interior: e.InteriorID, names: []string{e.Name, e.Place}}
		if e.OwnerID == "player" && e.OwnerConfirmed {
			a.level = "owner"
		}
		for _, b := range e.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				if a.level == "" {
					a.level = "business"
				}
				a.names = append(a.names, b.Name)
				a.bizIDs = append(a.bizIDs, b.ID)
			}
		}
		if a.level != "" {
			out = append(out, a)
		}
	}
	accessIdx = out
	return out
}

func (a accessSpot) covers(x, y, z float64, interior int64) bool {
	// (2.4.5) a business of the player's (not their building) with recorded premises: inside those only. A matching
	// interior ID isn't enough: the shop next door can share it.
	if a.level == "business" {
		rec := false
		for _, id := range a.bizIDs {
			if p, ok := premisesRawByKey(id); ok && premisesReady(&p) { // (2.4.6) only an outline the player recorded
				rec = true
				if premisesRegionAt(p, WorkPosition{x, y, z}, interior, "", 1.0) != "" {
					return true
				}
			}
		}
		if rec {
			return false
		}
	}
	if a.interior != 0 && interior != 0 {
		return a.interior == interior
	}
	if z != 0 && a.z != 0 && math.Abs(a.z-z) > accessLevelZ {
		return false
	}
	r := accessBusinessR
	if a.level == "owner" {
		r = accessOwnerR
	}
	if a.interior != 0 && interior == 0 { // its inside is known and they're outside: only right at the door
		r = math.Min(r, 12)
	}
	return math.Hypot(a.x-x, a.y-y) <= r
}

// resolvePropertyAuthorization: the player's standing at (x, y, z) in interior (0: outside or unknown): "owner"
// (their building), "business" (their business's premises) or "" (no ViceNet authorization), with the property.
func resolvePropertyAuthorization(x, y, z float64, interior int64) (string, string, string) {
	if !C().WorldRegistry || (x == 0 && y == 0) {
		return "", "", ""
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	best, ok := accessSpotAtLocked(x, y, z, interior)
	if !ok {
		return "", "", ""
	}
	return best.level, best.propID, best.name
}

// accessSpotAtLocked: the player's place covering (x, y, z, interior), learning its interior the first time.
func accessSpotAtLocked(x, y, z float64, interior int64) (accessSpot, bool) {
	best, bestD := accessSpot{}, math.Inf(1)
	for _, a := range accessIndexLocked() {
		if !a.covers(x, y, z, interior) {
			continue
		}
		d := math.Hypot(a.x-x, a.y-y)
		if a.level == "owner" {
			d -= 1000 // ownership wins over a business's premises
		}
		if d < bestD {
			best, bestD = a, d
		}
	}
	if best.level == "" {
		return accessSpot{}, false
	}
	// the first time the owner stands inside right by it: its interior from then on
	if best.interior == 0 && interior != 0 && math.Hypot(best.x-x, best.y-y) <= 10 && (z == 0 || best.z == 0 || math.Abs(best.z-z) <= 4) {
		if p := canonicalPropertyLocked(best.propID); p != nil && p.InteriorID == 0 {
			p.InteriorID = interior
			p.Revision++
			saveWorldLocked()
			accessIdx = nil
			for _, a := range accessIndexLocked() {
				if a.propID == best.propID && a.level == best.level {
					best = a
				}
			}
		}
	}
	return best, true
}

// playerOwnsPropertyAt: a building the player owns covers (x, y, z, interior).
func playerOwnsPropertyAt(x, y, z float64, interior int64) bool {
	l, _, _ := resolvePropertyAuthorization(x, y, z, interior)
	return l == "owner"
}

// playerHasPropertyAccess: the player's building, or their business's premises.
func playerHasPropertyAccess(x, y, z float64, interior int64) bool {
	l, _, _ := resolvePropertyAuthorization(x, y, z, interior)
	return l != ""
}

// playerAuthorizedHere: where the player stands now.
func playerAuthorizedHere() bool {
	s := currentWorld()
	if s == nil {
		return false
	}
	return playerHasPropertyAccess(s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior)
}

// accessAtXY: for a spot that may be the player's (their level and interior when it's where they stand).
func accessAtXY(x, y float64) bool {
	z, in := 0.0, int64(0)
	if s := currentWorld(); s != nil && math.Hypot(s.Player.X-x, s.Player.Y-y) <= 5 {
		z, in = s.Player.Z, s.Player.Interior
	}
	return playerHasPropertyAccess(x, y, z, in)
}

// playerPlaceNamed: one of the player's buildings or businesses by name.
func playerPlaceNamed(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || !C().WorldRegistry {
		return false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, a := range accessIndexLocked() {
		for _, n := range a.names {
			if n != "" && strings.EqualFold(strings.TrimSpace(n), name) {
				return true
			}
		}
	}
	return false
}

// clearTrespassNear: the warned-off zones at a place that's now the player's are gone.
func clearTrespassNear(x, y, r float64) {
	tzMu.Lock()
	keep := tzone[:0]
	n := 0
	for _, z := range tzone {
		if math.Hypot(z.x-x, z.y-y) <= r {
			n++
			continue
		}
		keep = append(keep, z)
	}
	tzone = keep
	tzMu.Unlock()
	if n > 0 {
		docWrite("stealth", "the trespass warnings at a place that's now "+playerName()+"'s no longer count")
	}
}
