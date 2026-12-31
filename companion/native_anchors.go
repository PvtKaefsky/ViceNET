package main

// (2.4.6) Where the game's own staff worked: the place's first choice for the player's staff.
//
// The game puts its own workers in the right interior, on the right floor, usually right at a counter or a desk.
// So in a place the player owns, ViceNet keeps where they stood: from the asi's report when it sends one home (read
// before any task is cleared or the body moved), and from what's seen of the ones who stay (a club's staff, or with
// the clearing turned off). At most native_anchor_max positions a place (10 by default): distinct ones, a new
// floor or interior first, never movement history. They're checked with the game (its safe spot for a person
// right there must be on that floor in that interior), grouped by interior and floor, and become:
//   - where the player's staff are brought back (a free one, out of sight when one is; else beside one; else later),
//   - the areas they're kept to: within 8 m of one of those spots on that floor in that interior (never one big
//     outline joining far-apart spots: that would take in the shop next door or the street).
// The manual outline (Premises…) stays as a backup and, when recorded, is the one staff are kept to.

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

type NativeWorkAnchor struct {
	ID         string    `json:"id"`
	X          float64   `json:"x"`
	Y          float64   `json:"y"`
	Z          float64   `json:"z"` // where the worker's position was (a person's position: about 1 m above the floor)
	Heading    float64   `json:"heading"`
	InteriorID int64     `json:"interiorId"`
	StaffGroup uint32    `json:"staffGroup"`
	Scenario   bool      `json:"scenario,omitempty"` // they were at one of the game's activity spots (a counter, a desk)
	RecordedAt time.Time `json:"recordedAt"`
	FloorZ     float64   `json:"floorZ,omitempty"`  // the floor there, as the game's safe spot has it (checked)
	Valid      bool      `json:"valid,omitempty"`   // checked with the game this session
	Checked    string    `json:"checked,omitempty"` // the session it was checked in
	Bad        bool      `json:"bad,omitempty"`     // the game puts a person somewhere else from there
	Probed     bool      `json:"probed,omitempty"`  // (2.4.8) FloorZ is the game's own safe spot's floor, right there
}

const nativeRoamRadius = 8.0 // how far from a spot the staff go about at work (automatic areas)

func nativeAnchorMax() int {
	n := C().NativeAnchorMax
	if n <= 0 {
		n = 10
	}
	return int(math.Max(1, math.Min(30, float64(n))))
}

// floorKey: which floor of which interior a position is on (3.5 m floors), for grouping and coverage.
func floorKey(in int64, z float64) string { return fmt.Sprintf("%d@%d", in, int(math.Floor(z/3.5))) }

// usableNative: the anchors that place staff (checked, and not refused by the game).
func usableNative(p WorkplacePremises) []NativeWorkAnchor {
	var out []NativeWorkAnchor
	for _, a := range dedupeNative(p.Native) {
		if a.InteriorID <= 0 { // (a 2.4.6 test build set some aside as "bad": a game worker really stood there, so never)
			continue
		}
		out = append(out, a)
	}
	return withNativeFloors(out)
}

// dedupeNative (2.4.8): one entry per position (a save from 2.4.6/2.4.7 could hold the same one twice).
func dedupeNative(l []NativeWorkAnchor) []NativeWorkAnchor {
	out := make([]NativeWorkAnchor, 0, len(l))
	for _, a := range l {
		dup := false
		for _, o := range out {
			if o.ID == a.ID && o.X == a.X && o.Y == a.Y && o.Z == a.Z {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}

// nativeFloorOf (2.4.8): the floor under a position where a game worker was, when the game's safe spot didn't give
// it. A standing person's position is about 1 m above the floor, a seated one's lower (at the Fleeca bank the
// tellers' positions were half a metre below the others': the floor taken as 1 m under them put people under the
// floor). So: 1 m under the highest position on the same floor of the same interior (within 1 m of height); with
// no other position to tell by, half a metre under it (never under the floor; a person put a little above it
// simply stands on it).
func nativeFloorOf(a NativeWorkAnchor, all []NativeWorkAnchor) float64 {
	if a.Probed && a.FloorZ != 0 {
		return a.FloorZ
	}
	top, others := a.Z, 0
	for _, o := range all {
		if o.InteriorID != a.InteriorID || math.Abs(o.Z-a.Z) > 1.0 || (o.ID == a.ID && o.X == a.X && o.Y == a.Y) {
			continue
		}
		others++
		if o.Z > top {
			top = o.Z
		}
	}
	if others == 0 {
		return a.Z - 0.5
	}
	if top-a.Z >= 0.25 {
		return top - pedRootUp
	}
	return a.Z - pedRootUp
}

func withNativeFloors(l []NativeWorkAnchor) []NativeWorkAnchor {
	out := make([]NativeWorkAnchor, len(l))
	for i, a := range l {
		a.FloorZ = nativeFloorOf(a, l)
		out[i] = a
	}
	return out
}

// autoRegions: the anchors grouped by interior and floor (never averaging floors): each a region of the spots
// within nativeRoamRadius (8 m) of them. Six at most (the asi's limit), the biggest first.
func autoRegions(p WorkplacePremises) []WorkRegion {
	groups := map[string][]NativeWorkAnchor{}
	var order []string
	for _, a := range usableNative(p) {
		k := floorKey(a.InteriorID, a.Z)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], a)
	}
	sort.SliceStable(order, func(i, j int) bool { return len(groups[order[i]]) > len(groups[order[j]]) })
	var out []WorkRegion
	for i, k := range order {
		if i >= 6 {
			break
		}
		g := groups[k]
		mn, mx := math.Inf(1), math.Inf(-1)
		r := WorkRegion{ID: fmt.Sprintf("auto%d", i+1), FloorID: k, Label: fmt.Sprintf("Automatic %d", i+1), InteriorID: g[0].InteriorID, Radius: nativeRoamRadius, Learned: true}
		for _, a := range g {
			mn, mx = math.Min(mn, a.Z), math.Max(mx, a.Z)
			fz := a.FloorZ
			if fz == 0 {
				fz = a.Z - pedRootUp
			}
			r.Anchors = append(r.Anchors, WorkPosition{a.X, a.Y, fz})
		}
		r.MinZ, r.MaxZ = mn-1.6, mx+1.6
		out = append(out, r)
	}
	return out
}

// effectivePremises: what the place's staff are kept to and placed by. The manual outline when one is recorded
// (with the automatic spots inside it added to its spots); else the automatic areas; manual placement: the outline
// only.
func effectivePremises(raw WorkplacePremises) WorkplacePremises {
	e := raw
	e.Regions = append([]WorkRegion(nil), raw.Regions...)
	e.Revision = raw.Revision*1000 + raw.NativeRev%1000
	manual := premisesReady(&raw)
	if raw.Placement == "manual" {
		return e
	}
	if manual {
		for i := range e.Regions {
			r := &e.Regions[i]
			var add []WorkPosition
			for _, a := range usableNative(raw) {
				fz := a.FloorZ
				if fz == 0 {
					fz = a.Z - pedRootUp
				}
				if regionContains(*r, WorkPosition{a.X, a.Y, a.Z}, a.InteriorID, 0.3) {
					add = append(add, WorkPosition{a.X, a.Y, fz})
				}
			}
			if len(add) > 0 {
				r.Anchors = append(add, r.Anchors...)
				if len(r.Anchors) > 25 {
					r.Anchors = r.Anchors[:25]
				}
			}
		}
		return e
	}
	if auto := autoRegions(raw); len(auto) > 0 {
		e.Regions, e.Connectors = auto, nil
	}
	return e
}

// ---------------------------------------------------------------- recording

var (
	nanchMu       sync.Mutex
	nativeDirty   bool
	nativeSavedAt time.Time
	nativeSeen    = map[string]bool{} // ped -> recorded already (one observation each)
)

// nativeKeyFor: the premises a worker of the game's at an owned place belongs to: the player's one business there,
// or the building when the player runs none in it. Several of the player's businesses in one building: only one
// whose recorded outline holds the spot (else it's not known whose they are: not recorded).
func nativeKeyFor(a accessSpot, pos WorkPosition, in int64) (string, string) {
	switch {
	case len(a.bizIDs) == 1:
		return a.bizIDs[0], firstNonEmpty(nameOfBusiness(a.bizIDs[0]), a.name)
	case len(a.bizIDs) == 0:
		return premisesKey(a.name), a.name
	}
	for _, id := range a.bizIDs {
		if p, ok := premisesRawByKey(id); ok && premisesReady(&p) && premisesContains(p, pos, in, "") {
			return id, firstNonEmpty(nameOfBusiness(id), a.name)
		}
	}
	return "", ""
}

func nameOfBusiness(id string) string {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if _, b := businessByIDLocked(id); b != nil {
		return b.Name
	}
	return ""
}

// recordNativeWorkAnchor: one position of a game worker at the place (before they're sent home, or as they work).
// Kept when it's real (inside, a known interior), theirs (in the place's outline when it has one), new (not within
// 1 m on the same floor of one kept) and either there's room or it covers a floor or interior not covered yet.
func recordNativeWorkAnchor(key, place, propID string, a NativeWorkAnchor) bool {
	if key == "" || !validNativePos(a) {
		return false
	}
	loadStaff()
	staffMu.Lock()
	defer staffMu.Unlock()
	if staff.Premises == nil {
		staff.Premises = map[string]*WorkplacePremises{}
	}
	p := staff.Premises[key]
	if p == nil {
		p = &WorkplacePremises{BusinessID: key, PropertyID: propID, Place: place, Mode: "interior"}
		staff.Premises[key] = p
	}
	if propID != "" && p.PropertyID == "" {
		p.PropertyID = propID
	}
	if premisesReady(p) && !premisesContains(*p, WorkPosition{a.X, a.Y, a.Z}, a.InteriorID, "") {
		return false // outside the outline the player recorded: another business's
	}
	for i, o := range p.Native {
		if math.Hypot(o.X-a.X, o.Y-a.Y) < 1.0 && floorKey(o.InteriorID, o.Z) == floorKey(a.InteriorID, a.Z) {
			if a.Scenario && !o.Scenario { // the same spot, now seen at work there: kept as that
				p.Native[i].Scenario, p.Native[i].Heading = true, a.Heading
			}
			return false
		}
	}
	max := nativeAnchorMax()
	if len(p.Native) >= max {
		covered := map[string]int{}
		for _, o := range p.Native {
			covered[floorKey(o.InteriorID, o.Z)]++
		}
		if covered[floorKey(a.InteriorID, a.Z)] > 0 {
			return false // full, and this floor is covered already
		}
		// a floor or interior not covered yet: it replaces the oldest spot of the best-covered floor
		bestK, bestN := "", 0
		for k, n := range covered {
			if n > bestN {
				bestK, bestN = k, n
			}
		}
		if bestN < 2 {
			return false // every floor has one spot: nothing to give up
		}
		oldest := -1
		for i, o := range p.Native {
			if floorKey(o.InteriorID, o.Z) == bestK && (oldest < 0 || o.RecordedAt.Before(p.Native[oldest].RecordedAt)) {
				oldest = i
			}
		}
		kept := make([]NativeWorkAnchor, 0, len(p.Native)) // (2.4.8) a new list: copies of the old one stay as they were
		kept = append(kept, p.Native[:oldest]...)
		p.Native = append(kept, p.Native[oldest+1:]...)
	}
	if a.ID == "" {
		a.ID = fmt.Sprintf("n%d", time.Now().UnixNano()%1e9)
	}
	if a.RecordedAt.IsZero() {
		a.RecordedAt = time.Now()
	}
	p.Native = append(p.Native, a)
	p.NativeAt = time.Now()
	p.NativeRev++
	innerFromNativeLocked(place, p)
	stationAutoInteriorLocked(place) // (2.4.6) an inside found there: Interior only, unless the player chose
	nanchMu.Lock()
	nativeDirty = true
	nanchMu.Unlock()
	premisesCacheLocked()
	go docWrite("staff", fmt.Sprintf("%s: a spot where the game's staff worked kept (%.1f, %.1f, %.1f, interior %d)%s", place, a.X, a.Y, a.Z, a.InteriorID, map[bool]string{true: ", at work there", false: ""}[a.Scenario]))
	return true
}

func validNativePos(a NativeWorkAnchor) bool {
	if !finiteF(a.X) || !finiteF(a.Y) || !finiteF(a.Z) || (a.X == 0 && a.Y == 0) || a.InteriorID <= 0 {
		return false
	}
	return a.Z > -50 // never a body already moved underground
}

// flushNativeAnchors: the positions written out together, at most every 5 s (never after each one).
func flushNativeAnchors(force bool) {
	nanchMu.Lock()
	do := nativeDirty && (force || time.Since(nativeSavedAt) > 5*time.Second)
	if do {
		nativeDirty, nativeSavedAt = false, time.Now()
	}
	nanchMu.Unlock()
	if do {
		staffMu.Lock()
		saveStaffLocked()
		staffMu.Unlock()
	}
}

// observeNativeStaff: the game's staff working at the player's place right now (seen in the snapshot): standing
// at their station or at one of the game's activity spots, not fleeing, fighting, walking or hurt. Each person once.
func observeNativeStaff(s *Snapshot, a accessSpot) int {
	n := 0
	for _, p := range s.Peds {
		if !gameStaffAt(p, a, s) || p.Dead || p.Down || p.Flee || p.Combat || p.Ragdoll || p.Veh {
			continue
		}
		if p.Mv != "" && p.Mv != "still" && !p.Scen {
			continue // on the move: not where they work
		}
		nanchMu.Lock()
		seen := nativeSeen[p.ID]
		nativeSeen[p.ID] = true
		nanchMu.Unlock()
		if seen || p.Int == nil || *p.Int <= 0 || belowPlace(a, p.Z) {
			continue
		}
		key, name := nativeKeyFor(a, WorkPosition{p.X, p.Y, p.Z}, *p.Int)
		if recordNativeWorkAnchor(key, name, a.propID, NativeWorkAnchor{X: p.X, Y: p.Y, Z: p.Z, Heading: p.H, InteriorID: *p.Int, StaffGroup: uint32(p.Grp), Scenario: p.Scen}) {
			n++
		}
	}
	return n
}

// belowPlace: far below the place's own height (a body the game already moved underground): never a position.
func belowPlace(a accessSpot, z float64) bool {
	if a.z != 0 && z < a.z-25 {
		return true
	}
	// the player is in the place: far below them is under the floor
	if w := currentWorld(); w != nil && math.Hypot(w.Player.X-a.x, w.Player.Y-a.y) < 80 && z < w.Player.Z-25 {
		return true
	}
	return false
}

// ---------------------------------------------------------------- checking and choosing

// validateNativeWorkAnchor: the game's safe spot for a person right there is on that floor in that interior (it
// then gives the floor's height); a spot the game moves somewhere else is never used.
func validateNativeWorkAnchor(a NativeWorkAnchor) (NativeWorkAnchor, bool) {
	req := WorkPosition{a.X, a.Y, a.Z - pedRootUp}
	pos, in, ok := workProbe(req)
	if !ok {
		return a, false // can't tell now (not loaded): asked again later
	}
	gs, _ := gameSess.Load().(string)
	a.Checked, a.Bad = gs, false
	// a game worker really stood there: it's never thrown out. The game's safe spot only gives the floor's exact
	// height when it's right there (it often snaps to the doorway or the pavement instead: then the floor is taken
	// as 1 m below where the worker's position was)
	if in > 0 && math.Hypot(pos.X-req.X, pos.Y-req.Y) <= 1.25 && math.Abs(pos.Z-req.Z) <= 0.75 {
		if in != a.InteriorID { // the same rooms under another ID this session: the position is kept, the ID refreshed
			a.InteriorID = in
		}
		a.FloorZ, a.Valid, a.Probed = pos.Z, true, true
		return a, true
	}
	a.FloorZ, a.Valid, a.Probed = a.Z-pedRootUp, true, false // (the floor is worked out from all of them: nativeFloorOf)
	return a, true
}

var nativeChecking sync.Map
var nativeInnerOnce sync.Once

// checkNativeAnchors: the place's positions not checked this session (the player near: the place is loaded).
func checkNativeAnchors(key string) {
	if _, busy := nativeChecking.LoadOrStore(key, true); busy {
		return
	}
	defer nativeChecking.Delete(key)
	p, ok := premisesRawByKey(key)
	if !ok {
		return
	}
	gs, _ := gameSess.Load().(string)
	done := map[string]NativeWorkAnchor{}
	for _, a := range p.Native {
		if a.Checked == gs && gs != "" {
			continue
		}
		if b, ok := validateNativeWorkAnchor(a); ok {
			done[a.ID] = b
		}
		time.Sleep(150 * time.Millisecond)
	}
	if len(done) == 0 {
		return
	}
	staffMu.Lock()
	if x := staff.Premises[key]; x != nil {
		for i := range x.Native {
			if b, ok := done[x.Native[i].ID]; ok {
				x.Native[i] = b
			}
		}
		x.Native = withNativeFloors(dedupeNative(x.Native))
		x.NativeRev++
		innerFromNativeLocked(x.Place, x)
		premisesCacheLocked()
	}
	staffMu.Unlock()
	nanchMu.Lock()
	nativeDirty = true
	nanchMu.Unlock()
}

// nativeWorkAnchors: the place's usable positions (for the employee's floor when they're kept to one: inside that
// manual region).
func nativeWorkAnchors(e Employee) []NativeWorkAnchor {
	raw, ok := premisesRawByKey(employeePremisesKey(e)) // (2.5.0) their business's, by its ID
	if !ok || raw.Placement == "manual" {
		return nil
	}
	var out []NativeWorkAnchor
	for _, a := range usableNative(raw) {
		if e.WorkRegionID != "" {
			if r := raw.region(e.WorkRegionID); r != nil && !regionContains(*r, WorkPosition{a.X, a.Y, a.Z}, a.InteriorID, 0.3) {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

var (
	nativeResMu sync.Mutex
	nativeRes   = map[string]time.Time{} // "x,y,z" -> reserved until (one spawn at a time on a spot)
)

func resKey(p WorkPosition) string { return fmt.Sprintf("%.1f,%.1f,%.1f", p.X, p.Y, p.Z) }

func reserveNativeWorkAnchor(p WorkPosition) bool {
	nativeResMu.Lock()
	defer nativeResMu.Unlock()
	k := resKey(p)
	if t, ok := nativeRes[k]; ok && time.Now().Before(t) {
		return false
	}
	nativeRes[k] = time.Now().Add(20 * time.Second)
	return true
}

func releaseNativeWorkAnchor(p WorkPosition) {
	nativeResMu.Lock()
	delete(nativeRes, resKey(p))
	nativeResMu.Unlock()
}

// pickNativeWorkAnchor: where an employee of an inside-only place comes back: one of the positions the game's own
// staff stood at (free: nobody within 0.9 m, the game's own staff still there count; out of sight first; checked
// with the game right now, on that floor in that interior). All taken: a checked spot 1.2-2.5 m beside one, same
// floor, same interior. None: not now. Returns the floor position (the spawn stands on it) and the heading.
func pickNativeWorkAnchor(e Employee, s *Snapshot) (WorkPosition, float64, bool) {
	anchors := nativeWorkAnchors(e)
	if len(anchors) == 0 {
		return WorkPosition{}, 0, false
	}
	free := func(x, y, floorZ float64) bool {
		if s == nil {
			return true
		}
		for _, q := range s.Peds {
			if !q.Dead && math.Hypot(q.X-x, q.Y-y) < 0.9 && math.Abs(q.Z-(floorZ+pedRootUp)) < 2 {
				return false
			}
		}
		return true
	}
	rand.Shuffle(len(anchors), func(i, j int) { anchors[i], anchors[j] = anchors[j], anchors[i] })
	// (2.5.2) the spots nearest the door (where the player comes in) first: at the Fleeca bank most recorded
	// positions are in back rooms behind locked doors, and the tellers' spots by the entrance were picked last
	rx, ry, hasRef := nativeDoorRef(e)
	sort.SliceStable(anchors, func(i, j int) bool {
		if anchors[i].Valid != anchors[j].Valid {
			return anchors[i].Valid
		}
		if hasRef {
			di, dj := math.Hypot(anchors[i].X-rx, anchors[i].Y-ry), math.Hypot(anchors[j].X-rx, anchors[j].Y-ry)
			if math.Abs(di-dj) > 0.5 {
				return di < dj
			}
		}
		return s != nil && !onScreen(s, anchors[i].X, anchors[i].Y) && onScreen(s, anchors[j].X, anchors[j].Y)
	})
	// a spot beside one: the game's own safe spot, right there, inside (an interior), on that floor, nobody on it
	check := func(x, y, floorZ float64, in int64) (WorkPosition, bool) {
		req := WorkPosition{x, y, floorZ}
		pos, got, ok := workProbe(req)
		if !ok || got <= 0 || math.Hypot(pos.X-x, pos.Y-y) > 1.25 || math.Abs(pos.Z-floorZ) > 0.75 || !free(pos.X, pos.Y, pos.Z) {
			return WorkPosition{}, false
		}
		return pos, true
	}
	tries := 0
	for _, a := range anchors {
		fz := a.FloorZ
		if fz == 0 {
			fz = a.Z - pedRootUp
		}
		if !free(a.X, a.Y, fz) {
			continue
		}
		// the worker's own spot: where they really stood (no check needed), when nobody's on it
		if pos := (WorkPosition{a.X, a.Y, fz}); reserveNativeWorkAnchor(pos) {
			return pos, a.Heading, true
		}
	}
	// every spot taken: beside one (same floor, same interior, the game's own walkable floor, nobody there)
	for _, a := range anchors {
		fz := a.FloorZ
		if fz == 0 {
			fz = a.Z - pedRootUp
		}
		for k := 0; k < 6; k++ {
			ang, r := rand.Float64()*2*math.Pi, 1.2+rand.Float64()*1.3
			if pos, ok := check(a.X+r*math.Cos(ang), a.Y+r*math.Sin(ang), fz, a.InteriorID); ok && reserveNativeWorkAnchor(pos) {
				return pos, a.Heading, true
			}
			if tries++; tries > 18 {
				return WorkPosition{}, 0, false
			}
		}
	}
	return WorkPosition{}, 0, false
}

// resetNativeWorkAnchors: the place's automatic positions forgotten (the business, its staff and its record stay;
// they're learned again from the game's staff next time).
func resetNativeWorkAnchors(key string) {
	staffMu.Lock()
	if p := staff.Premises[key]; p != nil {
		p.Native, p.NativeAt = nil, time.Time{}
		p.NativeRev++
		saveStaffLocked()
		premisesCacheLocked()
	}
	staffMu.Unlock()
	nanchMu.Lock()
	nativeSeen = map[string]bool{}
	nanchMu.Unlock()
}

// staffGoneAt: the asi's report of a game worker it sent home, with where they were working (read before anything
// was done to them): kept as one of the place's positions.
func staffGoneAt(id string, a accessSpot, ok bool, x, y, z, h float64, in int64, group uint32, scen, busy bool, speed float64) {
	if !ok || busy || in <= 0 || (speed > 0.3 && !scen) || belowPlace(a, z) {
		return
	}
	nanchMu.Lock()
	nativeSeen[id] = true
	nanchMu.Unlock()
	key, name := nativeKeyFor(a, WorkPosition{x, y, z}, in)
	recordNativeWorkAnchor(key, name, a.propID, NativeWorkAnchor{X: x, Y: y, Z: z, Heading: h, InteriorID: in, StaffGroup: group, Scenario: scen})
}

// nativeTick (every 2 s, with the owned-place check): positions checked with the game while the player is near,
// and written out together.
func nativeTick(s *Snapshot) {
	if s == nil {
		return
	}
	nativeInnerOnce.Do(func() { // (2.4.8) inside spots a 2.4.7 save put under a floor: set right once
		loadStaff()
		staffMu.Lock()
		for _, p := range staff.Premises {
			if p != nil && len(p.Native) > 0 {
				p.Native = withNativeFloors(dedupeNative(p.Native))
				innerFromNativeLocked(p.Place, p)
			}
		}
		premisesCacheLocked()
		staffMu.Unlock()
		nanchMu.Lock()
		nativeDirty = true
		nanchMu.Unlock()
	})
	premMu.Lock()
	var keys []string
	for k, p := range premRaw {
		for _, a := range p.Native {
			if math.Hypot(a.X-s.Player.X, a.Y-s.Player.Y) < 120 {
				keys = append(keys, k)
				break
			}
		}
	}
	premMu.Unlock()
	gs, _ := gameSess.Load().(string)
	for _, k := range keys {
		p, _ := premisesRawByKey(k)
		need := false
		for _, a := range p.Native {
			if a.Checked != gs || gs == "" {
				need = true
			}
		}
		if need && gameActive() {
			go checkNativeAnchors(k)
		}
	}
	flushNativeAnchors(false)
}

// nativeStatus: for the dashboard.
func nativeStatus(raw WorkplacePremises) map[string]any {
	floors, ints := map[string]bool{}, map[int64]bool{}
	valid := 0
	for _, a := range raw.Native {
		floors[floorKey(a.InteriorID, a.Z)] = true
		ints[a.InteriorID] = true
		if a.Valid {
			valid++
		}
	}
	st := "no positions yet: stand in the place while the game's staff are there"
	if len(raw.Native) > 0 {
		st = "automatic placement"
		if raw.Placement == "manual" {
			st = "recorded, but Manual boundaries is chosen"
		}
	}
	m := map[string]any{"status": st, "positions": raw.Native, "count": len(raw.Native), "max": nativeAnchorMax(), "floors": len(floors), "interiors": len(ints),
		"validated": valid, "manual": premisesReady(&raw), "placement": firstNonEmpty(raw.Placement, "auto")}
	if !raw.NativeAt.IsZero() {
		m["lastObserved"] = raw.NativeAt.Format("2006-01-02 15:04")
	}
	return m
}

// nativeAction: the dashboard's buttons.
func nativeAction(place, action string) (string, error) {
	key := premisesKey(place)
	switch action {
	case "record":
		s := currentWorld()
		if s == nil || !gameActive() {
			return "", fmt.Errorf("the game isn't running")
		}
		worldEnsure()
		wrMu.Lock()
		a, ok := accessSpotAtLocked(s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior)
		wrMu.Unlock()
		if !ok {
			return "", fmt.Errorf("stand inside %s (a place of yours) while the game's staff are there", place)
		}
		nanchMu.Lock()
		for _, p := range s.Peds { // looked at again, even someone seen before
			delete(nativeSeen, p.ID)
		}
		nanchMu.Unlock()
		n := observeNativeStaff(s, a)
		flushNativeAnchors(true)
		return fmt.Sprintf("%d new position(s) kept from the game's staff here", n), nil
	case "clear":
		resetNativeWorkAnchors(key)
		return "Automatic positions cleared: learned again from the game's staff next time", nil
	case "revalidate":
		staffMu.Lock()
		if p := staff.Premises[key]; p != nil {
			for i := range p.Native {
				p.Native[i].Checked = ""
			}
			premisesCacheLocked()
		}
		staffMu.Unlock()
		return "The positions are checked again with the game while you're near", nil
	case "auto", "manual":
		staffMu.Lock()
		defer staffMu.Unlock()
		p := staff.Premises[key]
		if p == nil {
			return "", fmt.Errorf("nothing recorded for %s yet", place)
		}
		if action == "auto" {
			p.Placement = ""
		} else {
			p.Placement = "manual"
		}
		p.NativeRev++
		saveStaffLocked()
		premisesCacheLocked()
		if action == "auto" {
			return "Automatic placement: the positions of the game's staff first", nil
		}
		return "Manual boundaries: only the outline you recorded", nil
	}
	return "", fmt.Errorf("unknown action %q", action)
}

// employeeKeptInside (2.4.6): an inside-only employee at work, talking to someone outside the place: they stay in
// (they don't walk out of the shop to the player 40 m off).
func employeeKeptInside(speaker, target string) bool {
	k := npcKeyFor(speaker)
	e, ok := employeeByKey(k)
	if !ok || e.Status != "active" || stationOf(e.WorkName) != stationInterior {
		return false
	}
	s := currentWorld()
	if s == nil || !e.onDuty(s) {
		return false
	}
	tx, ty, tz, tin := 0.0, 0.0, 0.0, int64(-1)
	if target == "player" || target == "" {
		tx, ty, tz, tin = s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior
	} else if p, ok := s.ped(target); ok {
		tx, ty, tz = p.X, p.Y, p.Z
		if p.Int != nil {
			tin = *p.Int
		}
	} else {
		return false
	}
	if prem, ok := confinedPremises(e); ok {
		return premisesRegionAt(prem, WorkPosition{tx, ty, tz}, tin, "", 2) == ""
	}
	if sp, ok := innerOf(e.WorkName); ok && sp.Interior > 0 {
		return tin != int64(sp.Interior)
	}
	return false
}

// innerFromNativeLocked: the place's inside spot (where staff go when nothing else is known) moved to where the
// game's own staff worked, when it isn't near any of those already (it was where the player stood: the doorway).
// staffMu held.
func innerFromNativeLocked(place string, p *WorkplacePremises) {
	k := strings.ToLower(strings.TrimSpace(place))
	l := usableNative(*p)
	if k == "" || len(l) == 0 {
		return
	}
	if sp := staff.Inner[k]; sp != nil {
		for _, a := range l {
			// (2.4.8) on that spot's floor too (2.4.7 set it 1 m under a seated teller's position: under the floor)
			if math.Hypot(sp.X-a.X, sp.Y-a.Y) < 3 && math.Abs(sp.Z-a.FloorZ) < 0.4 {
				return
			}
		}
	}
	best := l[0]
	for _, a := range l {
		if (a.Scenario && !best.Scenario) || (a.Scenario == best.Scenario && a.Z > best.Z+0.25) {
			best = a
		}
	}
	fz := best.FloorZ
	if staff.Inner == nil {
		staff.Inner = map[string]*innerSpot{}
	}
	staff.Inner[k] = &innerSpot{X: best.X, Y: best.Y, Z: fz, Interior: int(best.InteriorID), At: time.Now()}
	delete(staff.NoInner, k)
}

// nativeDoorRef (2.5.2): where the player comes into an employee's workplace: the premises' recorded entrance, the
// door they walked in by (learned from inside), else the business's registered spot (the game's own marker for it,
// at its front), else the workplace's own spot.
func nativeDoorRef(e Employee) (float64, float64, bool) {
	if raw, ok := premisesRawByKey(employeePremisesKey(e)); ok && raw.Entrance != nil {
		return raw.Entrance.X, raw.Entrance.Y, true
	}
	if r := employeeWorkplaceRef(e); r.PropertyID != "" {
		if p, ok := propertyByID(r.PropertyID); ok {
			if p.DoorX != 0 || p.DoorY != 0 {
				return p.DoorX, p.DoorY, true
			}
			if p.X != 0 || p.Y != 0 {
				return p.X, p.Y, true
			}
		}
	}
	if e.WorkX != 0 || e.WorkY != 0 {
		return e.WorkX, e.WorkY, true
	}
	return 0, 0, false
}
