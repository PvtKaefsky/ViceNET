package main

// (2.4.8) Buildings nobody registered: a private residence with a street address.
//
// The location catalogue names only some buildings (most of the mansions on Leaf Links aren't in it), and the game
// gives an ordinary building no ID that a mod can read: only interiors have IDs, and most houses have none. So a
// building is noticed the way the player meets it: on foot, standing about, either inside an interior, or with the
// camera on a tall stretch of map wall a few metres off (the camera's line of sight hits the same world geometry,
// rising at least 2 m, at much the same distance: a facade, not a slope or a kerb). When there is no property in
// the World Registry and no catalogued place there (within building_fallback_spacing_m, 20 m by default), it is
// registered as a private residence named with a three-digit number and the road it's on ("482 Leaf Links Drive";
// the district when the road has no name). The number is fixed by the spot and unique on that road. Nothing
// already registered is touched. Off on the dashboard (World Registry > Events): building_fallback.

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type bldSample struct {
	x, y, z, d float64
	at         time.Time
}

var (
	bldMu      sync.Mutex
	bldSamples []bldSample
	bldInSince time.Time
	bldInID    int64
	bldLastAt  time.Time
	bldSkip    = map[string]time.Time{} // spots looked at (30 m cells): not asked again for a while
)

func bldCell(x, y float64) string {
	return fmt.Sprintf("%d,%d", int(math.Floor(x/30)), int(math.Floor(y/30)))
}

func buildingFallbackSpacing() float64 {
	d := C().BuildingFallbackSpacing
	if d < 8 || d > 80 {
		d = 20
	}
	return d
}

// buildingFallbackLoop: once a second, from the game's state.
func buildingFallbackLoop() {
	for range time.Tick(time.Second) {
		func() {
			defer func() { recover() }()
			buildingFallbackTick(currentWorld(), time.Now())
		}()
	}
}

func bldReset() {
	bldSamples = bldSamples[:0]
	bldInSince, bldInID = time.Time{}, 0
}

func buildingFallbackTick(s *Snapshot, now time.Time) {
	bldMu.Lock()
	if s == nil || !C().BuildingFallback || !gameActive() || s.Player.Veh || s.Player.Speed > 2.5 {
		bldReset()
		bldMu.Unlock()
		return
	}
	pl := s.Player
	var cand *bldSample
	candIn := int64(0)
	// inside an interior a while: the building is where they stand
	if pl.Interior > 0 {
		if bldInID != pl.Interior {
			bldInID, bldInSince = pl.Interior, now
		} else if now.Sub(bldInSince) >= 5*time.Second {
			cand, candIn = &bldSample{x: pl.X, y: pl.Y, z: pl.Z}, pl.Interior
		}
	} else {
		bldInID, bldInSince = 0, time.Time{}
	}
	// a facade the camera is on
	if cand == nil {
		if l := pl.Look; l != nil && l.T == 0 && (l.X != 0 || l.Y != 0) {
			hd, dz := math.Hypot(l.X-pl.X, l.Y-pl.Y), l.Z-pl.Z
			if hd >= 3 && hd <= 30 && dz >= 1.0 && dz <= 25 {
				bldSamples = append(bldSamples, bldSample{x: l.X, y: l.Y, z: l.Z, d: hd, at: now})
			}
		}
		keep := bldSamples[:0]
		for _, b := range bldSamples {
			if now.Sub(b.at) <= 10*time.Second {
				keep = append(keep, b)
			}
		}
		bldSamples = keep
		if c, ok := facadeOf(bldSamples); ok {
			c.z = pl.Z
			cand = &c
		}
	}
	if cand == nil || now.Sub(bldLastAt) < 15*time.Second {
		bldMu.Unlock()
		return
	}
	cell := bldCell(cand.x, cand.y)
	if t, ok := bldSkip[cell]; ok && now.Sub(t) < 10*time.Minute {
		bldMu.Unlock()
		return
	}
	bldSkip[cell] = now
	bldLastAt = now
	bldSamples = bldSamples[:0]
	bldMu.Unlock()
	registerBuildingFallbackIn(cand.x, cand.y, cand.z, uint32(pl.Street), candIn)
}

// facadeOf: five or more hits in the last 10 s on world geometry rising 2 m or more at much the same distance
// (a slope's hits get further off as they rise; a wall's don't). The middle of them, on the ground.
func facadeOf(l []bldSample) (bldSample, bool) {
	if len(l) < 5 {
		return bldSample{}, false
	}
	// (2.5.0) one facade: the hits around the middle one (within 10 m of it); walls of other buildings the camera
	// swept over aren't averaged in
	xs, ys := make([]float64, len(l)), make([]float64, len(l))
	for i, b := range l {
		xs[i], ys[i] = b.x, b.y
	}
	sort.Float64s(xs)
	sort.Float64s(ys)
	mx, my := xs[len(xs)/2], ys[len(ys)/2]
	var near []bldSample
	for _, b := range l {
		if math.Hypot(b.x-mx, b.y-my) <= 10 {
			near = append(near, b)
		}
	}
	if len(near) < 5 {
		return bldSample{}, false
	}
	l = near
	minZ, maxZ, minD, maxD := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	var sx, sy float64
	for _, b := range l {
		minZ, maxZ = math.Min(minZ, b.z), math.Max(maxZ, b.z)
		minD, maxD = math.Min(minD, b.d), math.Max(maxD, b.d)
		sx, sy = sx+b.x, sy+b.y
	}
	if maxZ-minZ < 2.0 || maxD-minD > (maxZ-minZ)+2.0 {
		return bldSample{}, false
	}
	n := float64(len(l))
	return bldSample{x: sx / n, y: sy / n}, true
}

// registerBuildingFallback: the building as a private residence, unless something is registered or catalogued there.
func registerBuildingFallback(x, y, z float64, street uint32) (string, bool) {
	return registerBuildingFallbackIn(x, y, z, street, 0)
}

// bigPlaceRe (2.5.0): kinds of named place that cover a large site (a hotel's tower, a club, a mall): an
// observation within 60 m of one could be part of it.
var bigPlaceRe = regexp.MustCompile(`(?i)\b(hotel|resort|tower|towers|mall|plaza|club|country club|stadium|arena|hospital|casino|marina|condos|apartments|center|centre|campus|airport|port)\b`)

// namedPlaceCovers (2.5.0): a named place or recorded workplace plausibly covers the spot: the 20 m setting for
// any place, 60 m for a large site; a workplace's recorded staff positions (within 25 m, or the same interior).
// A candidate search, not a merge: nothing is joined, only no new residence is made there.
func namedPlaceCovers(x, y float64, in int64) bool {
	sp := buildingFallbackSpacing()
	for _, p := range nearestPlaces(x, y, 12, nil) {
		d := math.Hypot(p.X-x, p.Y-y)
		if d < sp {
			return true // a catalogued place: it's that
		}
		if d <= 60 && placeKindGroup(p.Category) != "home" && (bigPlaceRe.MatchString(p.Name) || strings.Contains(strings.ToLower(p.Category), "hotel")) {
			return true
		}
	}
	loadStaff()
	staffMu.Lock()
	defer staffMu.Unlock()
	for _, prem := range staff.Premises {
		if prem == nil {
			continue
		}
		for _, a := range prem.Native {
			if (in > 0 && a.InteriorID == in) || math.Hypot(a.X-x, a.Y-y) <= 25 {
				return true
			}
		}
	}
	return false
}

// findNamedPropertyForObservationLocked (2.5.0): a property already registered there: its interior (the same
// one), the nearest within the spacing, or an equivalent record. Verified or Possible both stop a new residence.
func findNamedPropertyForObservationLocked(x, y, z float64, interiorID int64) PlaceIdentityMatch {
	if interiorID > 0 {
		for _, id := range propertyIdentityIndexLocked().ByInterior[interiorID] {
			return PlaceIdentityMatch{Confidence: PlaceMatchVerified, PropertyID: id, Reason: "the same interior"}
		}
	}
	return resolvePropertyLocked(PropertyLookup{X: x, Y: y, Z: z, Near: buildingFallbackSpacing()})
}

func registerBuildingFallbackIn(x, y, z float64, street uint32, interiorID int64) (string, bool) {
	sp := buildingFallbackSpacing()
	if namedPlaceCovers(x, y, interiorID) {
		return "", false
	}
	road := strings.TrimSpace(streetName(street, x, y))
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if m := findNamedPropertyForObservationLocked(x, y, z, interiorID); m.Confidence != PlaceMatchNone {
		return "", false
	}
	_ = sp
	district := districtAt(x, y)
	if road == "" {
		road = district
	}
	if road == "" {
		return "", false
	}
	n := int(seeded(chainSeed()+fmt.Sprintf("%d,%d", int(x/5), int(y/5)), "address")%900) + 100
	taken := func(name string) bool {
		for _, p := range wr.Props {
			if p != nil && (strings.EqualFold(p.Name, name) || strings.EqualFold(p.Place, name)) {
				return true
			}
		}
		return false
	}
	name := fmt.Sprintf("%d %s", n, road)
	for i := 0; i < 900 && taken(name); i++ {
		n = (n-100+37)%900 + 100
		name = fmt.Sprintf("%d %s", n, road)
	}
	id := wrNewIDLocked("prop")
	p := &WRProperty{ID: id, Name: name, Type: "residence", Access: "private_residence", X: x, Y: y, Z: z, District: district, Place: name,
		Source: "procedural", Persistent: true, CreatedAt: wrNow(), OwnershipSource: "procedural", DiscoverySource: "automatic_building", InteriorID: interiorID}
	proceduralOwnerLocked(p)
	wr.Props[id] = p
	saveWorldLocked()
	go worldEvent("property.registered", map[string]any{"propertyId": id, "name": name, "ownerType": p.OwnerType, "source": "building"}, "")
	go docWrite("world", fmt.Sprintf("a building nobody registered: %s, a private residence (%.0f, %.0f)", name, x, y))
	return id, true
}
