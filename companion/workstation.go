package main

// (2.2.55) Where at a workplace the staff are stationed: outside only, inside only, or both (per place, on the
// Employees page's Locations tab), and its height: a spot two floors up or down isn't "at work".
//
// Inside / outside is the game's own interior at the spot (GET_INTERIOR_FROM_ENTITY for a person,
// GET_INTERIOR_AT_COORDS for a point; 0 is outside). For "inside only", ViceNet finds a walkable spot inside the
// building near the work spot (the game's ped navmesh, PEDSAFE, in an interior): that's where they stand and
// wander, and the plugin walks anyone who ends up outside back in. A building the game has no interior for (a
// facade) can't have anyone inside: the page says so, and they stay outside.

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	stationBoth     = "both"
	stationExterior = "exterior"
	stationInterior = "interior"
)

// stationOf: the place's setting (both when it's not set).
func stationOf(place string) string {
	staffMu.Lock()
	defer staffMu.Unlock()
	if v := staff.Station[strings.ToLower(strings.TrimSpace(place))]; v == stationExterior || v == stationInterior {
		return v
	}
	return stationBoth
}

func setStation(place, mode string) error {
	switch mode {
	case stationBoth, stationExterior, stationInterior:
	default:
		return fmt.Errorf("station is both, exterior or interior")
	}
	k := strings.ToLower(strings.TrimSpace(place))
	staffMu.Lock()
	if staff.Station == nil {
		staff.Station = map[string]string{}
	}
	if staff.StationSet == nil {
		staff.StationSet = map[string]bool{}
	}
	staff.StationSet[k] = true // (2.4.6) the player's choice: never changed by itself
	if mode == stationBoth {
		delete(staff.Station, k)
	} else {
		staff.Station[k] = mode
	}
	saveStaffLocked()
	staffMu.Unlock()
	wpInnerMu.Lock()
	delete(wpInnerTry, k) // looked for again
	wpInnerMu.Unlock()
	_ = mode
	return nil
}

// stationCode: what the plugin's STAFF command takes (0 both, 1 outside, 2 inside).
func stationCode(mode string) int {
	switch mode {
	case stationExterior:
		return 1
	case stationInterior:
		return 2
	}
	return 0
}

// workMaxDz: how far above or below the work spot still counts as at work (Settings; 8 m, about two floors).
func workMaxDz() float64 {
	if v := C().WorkMaxHeightM; v >= 2 && v <= 60 {
		return v
	}
	return 8
}

// atWorkHeight: z is on the workplace's floors.
func atWorkHeight(z, workZ float64) bool {
	if workZ == 0 || z == 0 {
		return true // a height that isn't known isn't held against them
	}
	return math.Abs(z-workZ) <= workMaxDz()
}

// innerSpot: an inside spot for a place, once found.
type innerSpot struct {
	X, Y, Z  float64
	Interior int
	At       time.Time
}

var (
	wpInnerMu  sync.Mutex
	wpInnerTry = map[string]time.Time{} // place -> last search
)

func innerOf(place string) (innerSpot, bool) {
	staffMu.Lock()
	defer staffMu.Unlock()
	v, ok := staff.Inner[strings.ToLower(strings.TrimSpace(place))]
	if !ok || v == nil {
		return innerSpot{}, false
	}
	return *v, true
}

// placeFloorZ (2.4.5): the height of the place's own floor: its World Registry record's (learned where the player
// stood inside it, or its primary entrance) when that's on another floor than z; otherwise z. Mezzasega is upstairs:
// its staff were put at the door downstairs.
func placeFloorZ(place string, z float64) float64 {
	if !C().WorldRegistry || place == "" {
		return z
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if p, ok := propertyNamedLocked(place, x, y); ok && p.Z != 0 && math.Abs(p.Z-z) > 2.5 {
		return p.Z
	}
	return z
}

// learnInnerFromPlayer (2.4.5): the player stood 10 s inside a place of theirs: that's its inside spot (on that
// floor, in that interior) for each of its names, unless one on that floor in that interior is saved already.
func learnInnerFromPlayer(names []string, x, y, z float64, interior int64) {
	if interior <= 0 {
		return
	}
	sp := innerSpot{X: x, Y: y, Z: z - 1.0, Interior: int(interior), At: time.Now()}
	staffMu.Lock()
	defer staffMu.Unlock()
	changed := false
	for _, n := range names {
		k := strings.ToLower(strings.TrimSpace(n))
		if k == "" {
			continue
		}
		if old := staff.Inner[k]; old != nil && old.Interior == sp.Interior && math.Abs(old.Z-sp.Z) < 2.5 {
			continue
		}
		if staff.Inner == nil {
			staff.Inner = map[string]*innerSpot{}
		}
		c := sp
		staff.Inner[k] = &c
		delete(staff.NoInner, k)
		stationAutoInteriorLocked(n) // (2.4.6)
		changed = true
	}
	if changed {
		saveStaffLocked()
		go docWrite("staff", fmt.Sprintf("%s: inside spot from where %s stood (%.0f, %.0f, %.0f), interior %d", strings.Join(names, " / "), playerName(), x, y, z, interior))
	}
}

// findInner: a walkable spot inside the building at (x,y,z): points around it, nearest first, on the game's
// ped navmesh and in an interior, on the work spot's floors. ok=false: none (no interior here, or not loaded).
func findInner(x, y, z float64) (innerSpot, bool) {
	if !gameActive() {
		return innerSpot{}, false
	}
	dirs := [8][2]float64{{1, 0}, {0.707, 0.707}, {0, 1}, {-0.707, 0.707}, {-1, 0}, {-0.707, -0.707}, {0, -1}, {0.707, -0.707}}
	tries := 0
	for _, r := range []float64{0, 4, 8, 12, 17, 23, 30} {
		for i, d := range dirs {
			if r == 0 && i > 0 {
				break
			}
			for _, dz := range []float64{0.5, 3.5} {
				tries++
				px, py, pz := x+d[0]*r, y+d[1]*r, z+dz
				req, ch := newReq()
				sendCmd("PEDSAFE", req, fmt.Sprintf("%.2f,%.2f,%.2f", px, py, pz), "8") // not in water
				b, err := awaitReply(req, ch, 3*time.Second)
				if err != nil {
					return innerSpot{}, false
				}
				var rr struct {
					OK      bool `json:"ok"`
					X, Y, Z float64
					Int     float64 `json:"int"`
				}
				_ = json.Unmarshal(b, &rr)
				// (2.4.5) on the place's own floor (2.5 m), not just within the floor range: a shop downstairs is
				// an interior too
				if rr.OK && rr.Int > 0 && math.Hypot(rr.X-x, rr.Y-y) <= 35 && math.Abs(rr.Z-z) <= 2.5 {
					return innerSpot{rr.X, rr.Y, rr.Z, int(rr.Int), time.Now()}, true
				}
			}
		}
	}
	_ = tries
	return innerSpot{}, false
}

// ensureInner: every workplace near you (the game has it loaded) is checked once for an inside: an inside-only
// place needs one to put the staff in, and the dashboard warns about a place the game has no interior for. Looked
// for once a minute until found; "none" is only recorded when you're close (100 m), so the game had it loaded.
func ensureInner(place string, x, y, z float64, s *Snapshot) {
	z = placeFloorZ(place, z) // (2.4.5) the place's own floor
	if sp, ok := innerOf(place); ok {
		if math.Abs(sp.Z-z) <= 3.5 {
			return
		}
		// (2.4.5) saved on another floor (the shop downstairs): looked for again on the place's own floor
		staffMu.Lock()
		delete(staff.Inner, strings.ToLower(strings.TrimSpace(place)))
		saveStaffLocked()
		staffMu.Unlock()
	}
	if s == nil {
		return
	}
	d := math.Hypot(s.Player.X-x, s.Player.Y-y)
	if d > 150 {
		return
	}
	k := strings.ToLower(strings.TrimSpace(place))
	staffMu.Lock()
	_, none := staff.NoInner[k]
	staffMu.Unlock()
	wait := time.Minute
	if none {
		wait = 30 * time.Minute // checked again now and then (a door the game opens later)
	}
	wpInnerMu.Lock()
	if time.Since(wpInnerTry[k]) < wait {
		wpInnerMu.Unlock()
		return
	}
	wpInnerTry[k] = time.Now()
	wpInnerMu.Unlock()
	go func() {
		sp, ok := findInner(x, y, z)
		staffMu.Lock()
		defer staffMu.Unlock()
		if !ok {
			if d <= 100 && gameActive() {
				if staff.NoInner == nil {
					staff.NoInner = map[string]time.Time{}
				}
				if _, had := staff.NoInner[k]; !had {
					staff.NoInner[k] = time.Now()
					saveStaffLocked()
					go func() {
						wplMu.Lock()
						wpNote(place + ": no inside found near the work spot: the game may have no interior for this building")
						wplMu.Unlock()
					}()
				}
			}
			return
		}
		if staff.Inner == nil {
			staff.Inner = map[string]*innerSpot{}
		}
		staff.Inner[k] = &sp
		delete(staff.NoInner, k)
		stationAutoInteriorLocked(place) // (2.4.6) an inside found: Interior only, unless the player chose
		saveStaffLocked()
		go func() {
			wplMu.Lock()
			wpNote(fmt.Sprintf("%s: inside spot found (%.0f, %.0f, %.0f), interior %d", place, sp.X, sp.Y, sp.Z, sp.Interior))
			wplMu.Unlock()
		}()
	}()
}

// stationArgs: the extra STAFF fields: station code, the floors (m) and the inside spot ("-" when none).
func stationArgs(place string) (string, string, string) {
	mode := stationOf(place)
	in := "-"
	if mode == stationInterior {
		if sp, ok := innerOf(place); ok {
			in = fmt.Sprintf("%.1f,%.1f,%.1f", sp.X, sp.Y, sp.Z)
		}
		// (2.4.4) no inside spot found (yet): still inside only. The asi keeps them in the work spot's own interior
		// when the spot is indoors (it used to be "both" here, and an inside-only worker walked out into the street)
	}
	return fmt.Sprint(stationCode(mode)), fmt.Sprintf("%.0f", workMaxDz()), in
}

// innerIDArg (2.4.4): the game's interior of the inside spot (0: not known): the asi keeps an inside-only worker in
// that interior, not just indoors (the shop next door is indoors too).
func innerIDArg(place string) int {
	if stationOf(place) != stationInterior {
		return 0
	}
	if sp, ok := innerOf(place); ok && sp.Interior > 0 {
		return sp.Interior
	}
	return 0
}

// spotFits: a learned activity spot suits the place's station and floors.
func spotFits(pt *scenPoint, workZ float64, mode string) bool {
	if !atWorkHeight(pt.Z, workZ) {
		return false
	}
	switch mode {
	case stationInterior:
		return pt.Inside != nil && *pt.Inside
	case stationExterior:
		return pt.Inside != nil && !*pt.Inside
	}
	return true
}

// stationStatus: for the dashboard: the setting and, for inside, whether an inside spot was found.
func stationStatus(place string) map[string]any {
	m := map[string]any{"station": stationOf(place)}
	if sp, ok := innerOf(place); ok {
		m["inside"] = map[string]any{"x": math.Round(sp.X), "y": math.Round(sp.Y), "z": math.Round(sp.Z), "interior": sp.Interior}
	} else {
		staffMu.Lock()
		_, none := staff.NoInner[strings.ToLower(strings.TrimSpace(place))]
		staffMu.Unlock()
		m["no_interior"] = none
	}
	return m
}

// stationAutoInterior (2.4.6): an inside was found for the place (the game's own staff worked there, or an inside
// spot): it's Interior only from now on, unless the player chose its stationing on the dashboard. staffMu held.
func stationAutoInteriorLocked(place string) bool {
	k := strings.ToLower(strings.TrimSpace(place))
	if k == "" || staff.StationSet[k] {
		return false
	}
	if staff.Station == nil {
		staff.Station = map[string]string{}
	}
	if staff.Station[k] == stationInterior {
		return false
	}
	staff.Station[k] = stationInterior
	go docWrite("staff", place+": an inside was found there: its staff are stationed Interior only (change it under Enterprises → Locations)")
	return true
}
