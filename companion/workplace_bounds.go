package main

// (2.4.5) A business's real premises. The game's interior ID isn't enough on its own: two businesses can share one
// interior, and one business can take up several floors or interiors. So the player records each business's
// premises, standing inside it: Use current interior starts a floor (its interior, its height), Record boundary
// point marks the outline's corners as they walk the edge, Complete boundary checks the outline (no crossed edges)
// and keeps it. Add floor / Add interior record more; a stair walked from one floor to another is recorded as the
// only way between them; Set primary entrance fixes the map marker's height. Spots to stand are learned where the
// player walked, then checked against the game (its safe spot for a person there must be on that floor and inside
// that outline). Staff at an inside-only business with recorded premises are kept to them by the asi (WORKZONE).
//
// Nothing here calls an AI. Probes of the game only run while recording or checking, a few a second at most.

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type WorkPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

type WorkPoint2D struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// WorkRegion: one floor (or part of one) of the business: its interior, its heights, its outline, its checked spots.
type WorkRegion struct {
	ID         string         `json:"id"`
	FloorID    string         `json:"floorId"`
	Label      string         `json:"label"`
	InteriorID int64          `json:"interiorId"`
	MinZ       float64        `json:"minZ"`
	MaxZ       float64        `json:"maxZ"`
	Polygon    []WorkPoint2D  `json:"polygon"`
	Anchors    []WorkPosition `json:"anchors"`
	Walked     []WorkPosition `json:"walked,omitempty"`  // where the player walked while recording it
	Learned    bool           `json:"learned,omitempty"` // its spots were checked against the game
	// (2.4.6) an automatic region (from where the game's own staff stood): within Radius of one of its spots,
	// on its floor, in its interior. No outline.
	Radius float64 `json:"radius,omitempty"`
}

// WorkConnector: a stair the player walked from one region to another: the only way staff go between them.
type WorkConnector struct {
	FromRegion string         `json:"fromRegion"`
	ToRegion   string         `json:"toRegion"`
	Points     []WorkPosition `json:"points"`
}

type WorkplacePremises struct {
	BusinessID    string          `json:"businessId"`
	PropertyID    string          `json:"propertyId,omitempty"`
	Place         string          `json:"place"`
	Mode          string          `json:"mode"` // interior
	PrimaryRegion string          `json:"primaryRegion,omitempty"`
	Entrance      *WorkPosition   `json:"entrance,omitempty"` // the primary entrance: the map marker's spot
	Regions       []WorkRegion    `json:"regions"`
	Connectors    []WorkConnector `json:"connectors,omitempty"`
	Revision      uint64          `json:"revision"`
	Draft         string          `json:"draftRegion,omitempty"` // the region whose outline is being recorded
	DraftPts      []WorkPoint2D   `json:"draftPoints,omitempty"`
	Stair         *WorkConnector  `json:"stair,omitempty"`   // a stair being walked
	Session       string          `json:"session,omitempty"` // the game session its interior IDs were checked in
	// (2.4.6) where the game's own staff stood (read before they were sent home, or while they work on at a club):
	// the place's first choice for the player's staff. Placement: auto (default) or manual (the outline only).
	Native    []NativeWorkAnchor `json:"nativeAnchors,omitempty"`
	NativeAt  time.Time          `json:"nativeObservedAt,omitempty"`
	NativeRev uint64             `json:"nativeRevision,omitempty"`
	Placement string             `json:"placement,omitempty"`
}

// ---------------------------------------------------------------- geometry (the asi has the same: workplace_bounds.h)

func finiteF(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) < 1e7 }

func segDist(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/l2))
	}
	return math.Hypot(x-(ax+t*dx), y-(ay+t*dy))
}

func edgeDist(poly []WorkPoint2D, x, y float64) float64 {
	best := math.Inf(1)
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		best = math.Min(best, segDist(x, y, poly[j].X, poly[j].Y, poly[i].X, poly[i].Y))
	}
	return best
}

// pointInPolygon: inside the outline; a point on an edge counts.
func pointInPolygon(x, y float64, poly []WorkPoint2D) bool {
	if len(poly) < 3 || !finiteF(x) || !finiteF(y) {
		return false
	}
	if edgeDist(poly, x, y) < 0.05 {
		return true
	}
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > y) != (b.Y > y) {
			if x < (b.X-a.X)*(y-a.Y)/(b.Y-a.Y)+a.X {
				in = !in
			}
		}
	}
	return in
}

func segsCross(a, b, c, d WorkPoint2D) bool {
	o := func(p, q, r WorkPoint2D) int {
		v := (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X)
		switch {
		case v > 1e-9:
			return 1
		case v < -1e-9:
			return -1
		}
		return 0
	}
	return o(a, b, c)*o(a, b, d) < 0 && o(c, d, a)*o(c, d, b) < 0
}

// polygonProblem: why an outline can't be used ("" when it can): fewer than 3 corners, a bad number, edges that
// cross, smaller than a square metre.
func polygonProblem(poly []WorkPoint2D) string {
	if len(poly) < 3 {
		return "an outline needs at least 3 corners"
	}
	area := 0.0
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		if !finiteF(poly[i].X) || !finiteF(poly[i].Y) {
			return "a corner isn't a real position"
		}
		area += poly[j].X*poly[i].Y - poly[i].X*poly[j].Y
	}
	if math.Abs(area)/2 < 1 {
		return "the outline is smaller than a square metre"
	}
	n := len(poly)
	for i := 0; i < n; i++ {
		i2 := (i + 1) % n
		for j := i + 1; j < n; j++ {
			j2 := (j + 1) % n
			if j == i2 || j2 == i {
				continue
			}
			if segsCross(poly[i], poly[i2], poly[j], poly[j2]) {
				return "the outline's edges cross (record the corners in order, walking round the edge)"
			}
		}
	}
	return ""
}

// regionContains: in the region: its interior (unknown never counts), its heights, inside its outline (or within
// tol of it: someone in the doorway while walking).
func anchorDist(r WorkRegion, x, y float64) float64 {
	best := math.Inf(1)
	for _, a := range r.Anchors {
		best = math.Min(best, math.Hypot(x-a.X, y-a.Y))
	}
	return best
}

func regionContains(r WorkRegion, pos WorkPosition, interior int64, tol float64) bool {
	if interior <= 0 || interior != r.InteriorID || !finiteF(pos.Z) {
		return false
	}
	if pos.Z < r.MinZ-tol/2 || pos.Z > r.MaxZ+tol/2 {
		return false
	}
	if r.Radius > 0 { // (2.4.6) automatic: near one of its spots
		return finiteF(pos.X) && finiteF(pos.Y) && anchorDist(r, pos.X, pos.Y) <= r.Radius+tol
	}
	if pointInPolygon(pos.X, pos.Y, r.Polygon) {
		return true
	}
	return tol > 0 && len(r.Polygon) >= 3 && edgeDist(r.Polygon, pos.X, pos.Y) <= tol
}

// regionDest: a spot to send someone to: inside by margin.
func regionDest(r WorkRegion, pos WorkPosition, interior int64, margin float64) bool {
	if r.Radius > 0 {
		return regionContains(r, pos, interior, 0) && anchorDist(r, pos.X, pos.Y) <= r.Radius-margin
	}
	return regionContains(r, pos, interior, 0) && edgeDist(r.Polygon, pos.X, pos.Y) >= margin
}

// premisesRegionAt: the region (ID) holding pos ("" outside). assigned: that region only; otherwise a stair walked
// between floors counts too ("stairs").
func premisesRegionAt(p WorkplacePremises, pos WorkPosition, interior int64, assigned string, tol float64) string {
	for _, r := range p.Regions {
		if assigned != "" && r.ID != assigned {
			continue
		}
		if regionContains(r, pos, interior, tol) {
			return r.ID
		}
	}
	if assigned == "" {
		for _, c := range p.Connectors {
			for _, q := range c.Points {
				if math.Hypot(pos.X-q.X, pos.Y-q.Y) <= 1.5 && math.Abs(pos.Z-q.Z) <= 1.5 {
					return "stairs"
				}
			}
		}
	}
	return ""
}

func premisesContains(p WorkplacePremises, pos WorkPosition, interior int64, assigned string) bool {
	return premisesRegionAt(p, pos, interior, assigned, 0) != ""
}

// premisesReady: every region has a checked outline and at least one checked spot.
func premisesReady(p *WorkplacePremises) bool {
	if p == nil || len(p.Regions) == 0 {
		return false
	}
	for _, r := range p.Regions {
		if (r.Radius <= 0 && polygonProblem(r.Polygon) != "") || r.InteriorID <= 0 || !(r.MaxZ > r.MinZ) || len(r.Anchors) == 0 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- the store

var (
	premMu    sync.Mutex
	premCache = map[string]WorkplacePremises{} // what staff are kept to and placed by (premMu is never held with another lock)
	premRaw   = map[string]WorkplacePremises{} // (2.4.6) as recorded (the dashboard, recording, the manual outline)
)

func premisesCacheLocked() { // staffMu held
	m, raw := map[string]WorkplacePremises{}, map[string]WorkplacePremises{}
	for k, p := range staff.Premises {
		if p != nil {
			raw[k] = *p
			m[k] = effectivePremises(*p)
		}
	}
	premMu.Lock()
	premCache, premRaw = m, raw
	premMu.Unlock()
}

// premisesRawByKey (2.4.6): the premises as recorded (manual regions only).
func premisesRawByKey(key string) (WorkplacePremises, bool) {
	premMu.Lock()
	defer premMu.Unlock()
	p, ok := premRaw[key]
	return p, ok
}

// premisesKey: the premises' key: the World Registry business ID of the place, else "place:<name>".
func premisesKey(place string) string {
	place = strings.TrimSpace(place)
	if place == "" {
		return ""
	}
	if C().WorldRegistry {
		x, y, _ := bizPlaceXY(place)
		worldEnsure()
		wrMu.Lock()
		best, bd := "", math.Inf(1)
		k := strings.ToLower(workplaceName(place))
		for _, pid := range wrSortedPropIDsLocked() {
			var e WRProperty
			if !effectiveLocked("property", pid, &e) {
				continue
			}
			for _, b := range e.Businesses {
				if b.ID == "" {
					continue
				}
				// (2.5.0) the business by its name or any it's known by ("Mezzasega Espresso - Tequesta" is the
				// business "Mezzasega Espresso" when that's what the two records became)
				named := false
				for _, n := range businessNamesOf(&b) {
					named = named || strings.EqualFold(workplaceName(n), k)
				}
				if !named && !(x != 0 || y != 0) {
					continue
				}
				if !named {
					named = equivalentPlaceName(b.Name, place, e.District) && math.Hypot(e.X-x, e.Y-y) <= 30
					for _, n := range b.Aliases {
						named = named || (equivalentPlaceName(n, place, e.District) && math.Hypot(e.X-x, e.Y-y) <= 30)
					}
				}
				if !named {
					continue
				}
				d := 0.0
				if x != 0 || y != 0 {
					d = math.Hypot(e.X-x, e.Y-y)
				}
				if d < bd {
					best, bd = b.ID, d
				}
			}
		}
		wrMu.Unlock()
		if best != "" && bd < 400 {
			return best
		}
	}
	return "place:" + strings.ToLower(place)
}

// premisesOf: the place's premises (a copy), by name.
func premisesOf(place string) (WorkplacePremises, bool) {
	key := premisesKey(place)
	premMu.Lock()
	defer premMu.Unlock()
	p, ok := premCache[key]
	return p, ok
}

// premisesByKey: by key (a business ID or "place:...").
func premisesByKey(key string) (WorkplacePremises, bool) {
	premMu.Lock()
	defer premMu.Unlock()
	p, ok := premCache[key]
	return p, ok
}

// confinedPremises: the premises an employee is kept to now: the place is inside only and its premises are ready.
func confinedPremises(e Employee) (WorkplacePremises, bool) {
	if e.WorkName == "" || stationOf(e.WorkName) != stationInterior {
		return WorkplacePremises{}, false
	}
	p, ok := premisesByKey(employeePremisesKey(e)) // (2.5.0) their business's, by its ID
	if !ok || !premisesReady(&p) {
		return WorkplacePremises{}, false
	}
	return p, true
}

func premisesEdit(place string, f func(p *WorkplacePremises) error) (WorkplacePremises, error) {
	key := premisesKey(place)
	if key == "" {
		return WorkplacePremises{}, errors.New("which place?")
	}
	propID := ""
	if strings.HasPrefix(key, "business:") || !strings.HasPrefix(key, "place:") {
		worldEnsure()
		wrMu.Lock()
		if pr, _ := businessByIDLocked(key); pr != nil {
			propID = pr.ID
		}
		wrMu.Unlock()
	}
	loadStaff()
	staffMu.Lock()
	defer staffMu.Unlock()
	if staff.Premises == nil {
		staff.Premises = map[string]*WorkplacePremises{}
	}
	p := staff.Premises[key]
	fresh := p == nil
	if fresh {
		p = &WorkplacePremises{BusinessID: key, Place: place, Mode: "interior"}
	}
	cp := *p
	cp.Regions = append([]WorkRegion(nil), p.Regions...)
	cp.Connectors = append([]WorkConnector(nil), p.Connectors...)
	if propID != "" {
		cp.PropertyID = propID
	}
	if err := f(&cp); err != nil {
		return *p, err
	}
	cp.Revision++
	staff.Premises[key] = &cp
	saveStaffLocked()
	premisesCacheLocked()
	return cp, nil
}

func (p *WorkplacePremises) region(id string) *WorkRegion {
	for i := range p.Regions {
		if p.Regions[i].ID == id {
			return &p.Regions[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------- checking spots with the game

// workProbe: the game's safe spot for a person right at pos (inside interiors too) and its interior (-1 unknown).
var workProbe = func(pos WorkPosition) (WorkPosition, int64, bool) {
	if !gameActive() {
		return WorkPosition{}, -1, false
	}
	req, ch := newReq()
	sendCmd("WORKPROBE", req, fmt.Sprintf("%.3f,%.3f,%.3f", pos.X, pos.Y, pos.Z))
	raw, err := awaitReply(req, ch, 3*time.Second)
	if err != nil {
		return WorkPosition{}, -1, false
	}
	var r struct {
		OK      bool `json:"ok"`
		X, Y, Z float64
		Int     float64 `json:"int"`
	}
	if json.Unmarshal(raw, &r) != nil || !r.OK {
		return WorkPosition{}, -1, false
	}
	return WorkPosition{r.X, r.Y, r.Z}, int64(r.Int), true
}

// pedRootUp: how far a person's position is above the floor they stand on (the game's safe spots are on the floor)
const pedRootUp = 1.0

// strictWorkSafeSpot: the game's safe spot at a requested floor spot, only when it stays put (1.25 m across, 0.75 m
// up or down: never snapped to the walkway outside or the floor below) and is inside the premises' region.
func strictWorkSafeSpot(req WorkPosition, p WorkplacePremises, regionID string) (WorkPosition, bool) {
	pos, in, ok := workProbe(req)
	if !ok || in <= 0 {
		return WorkPosition{}, false
	}
	if math.Hypot(pos.X-req.X, pos.Y-req.Y) > 1.25 || math.Abs(pos.Z-req.Z) > 0.75 {
		return WorkPosition{}, false
	}
	root := WorkPosition{pos.X, pos.Y, pos.Z + pedRootUp} // the regions' heights are where a person's position is
	if regionID != "" {
		r := p.region(regionID)
		if r == nil || !regionDest(*r, root, in, 0.4) {
			return WorkPosition{}, false
		}
		return pos, true
	}
	for _, r := range p.Regions {
		if regionDest(r, root, in, 0.4) {
			return pos, true
		}
	}
	return WorkPosition{}, false
}

func nearAny(ps []WorkPosition, q WorkPosition, d float64) bool {
	for _, p := range ps {
		if math.Hypot(p.X-q.X, p.Y-q.Y) < d && math.Abs(p.Z-q.Z) < 1.5 {
			return true
		}
	}
	return false
}

var premLearning sync.Map // key -> true while its spots are being checked

// learnRegion: checked spots for a region: where the player walked first, then a grid inside the outline; each
// checked with the game. At most 40 probes, a few a second. Only while the player is near (the place loaded).
func learnRegion(key, regionID string) {
	if _, busy := premLearning.LoadOrStore(key+"|"+regionID, true); busy {
		return
	}
	defer premLearning.Delete(key + "|" + regionID)
	p, ok := premisesRawByKey(key)
	if !ok {
		return
	}
	r := p.region(regionID)
	if r == nil || polygonProblem(r.Polygon) != "" {
		return
	}
	var cands []WorkPosition
	for _, w := range r.Walked {
		cands = append(cands, WorkPosition{w.X, w.Y, w.Z - pedRootUp})
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, v := range r.Polygon {
		minX, minY, maxX, maxY = math.Min(minX, v.X), math.Min(minY, v.Y), math.Max(maxX, v.X), math.Max(maxY, v.Y)
	}
	step := math.Max(1.5, math.Sqrt((maxX-minX)*(maxY-minY)/30))
	floorZ := (r.MinZ+r.MaxZ)/2 - pedRootUp
	var grid []WorkPosition
	for x := minX + step/2; x < maxX; x += step {
		for y := minY + step/2; y < maxY; y += step {
			if pointInPolygon(x, y, r.Polygon) && edgeDist(r.Polygon, x, y) >= 0.6 {
				grid = append(grid, WorkPosition{x, y, floorZ})
			}
		}
	}
	rand.Shuffle(len(grid), func(i, j int) { grid[i], grid[j] = grid[j], grid[i] })
	cands = append(cands, grid...)
	var got []WorkPosition
	probes := 0
	for _, c := range cands {
		if len(got) >= 25 || probes >= 40 {
			break
		}
		if nearAny(got, c, 1.0) {
			continue
		}
		probes++
		if pos, ok := strictWorkSafeSpot(c, p, regionID); ok && !nearAny(got, pos, 1.0) {
			got = append(got, pos)
		}
		time.Sleep(150 * time.Millisecond)
	}
	if probes == 0 {
		return
	}
	_, _ = premisesEdit(p.Place, func(q *WorkplacePremises) error {
		x := q.region(regionID)
		if x == nil {
			return errors.New("gone")
		}
		if len(got) > 0 {
			x.Anchors = got
		}
		x.Learned = true
		return nil
	})
	docWrite("staff", fmt.Sprintf("%s, %s: %d checked spots to stand (of %d tried)", p.Place, firstNonEmpty(r.Label, r.ID), len(got), probes))
}

// recheckInteriors: a new game session: each region's interior ID checked again at one of its spots (the game's ID
// for the same rooms can differ between sessions); a different one found exactly there is taken.
func recheckInteriors(key string) {
	if _, busy := premLearning.LoadOrStore(key+"|session", true); busy {
		return
	}
	defer premLearning.Delete(key + "|session")
	p, ok := premisesRawByKey(key)
	if !ok {
		return
	}
	gs, _ := gameSess.Load().(string)
	ids := map[string]int64{}
	for _, r := range p.Regions {
		if len(r.Anchors) == 0 {
			continue
		}
		a := r.Anchors[0]
		pos, in, ok := workProbe(a)
		if ok && in > 0 && math.Hypot(pos.X-a.X, pos.Y-a.Y) < 1.25 && math.Abs(pos.Z-a.Z) < 0.75 {
			ids[r.ID] = in
		}
		time.Sleep(150 * time.Millisecond)
	}
	_, _ = premisesEdit(p.Place, func(q *WorkplacePremises) error {
		for i := range q.Regions {
			if in, ok := ids[q.Regions[i].ID]; ok && in != q.Regions[i].InteriorID {
				docWrite("staff", fmt.Sprintf("%s, %s: the game's interior is %d now (was %d)", q.Place, q.Regions[i].ID, in, q.Regions[i].InteriorID))
				q.Regions[i].InteriorID = in
			}
		}
		q.Session = gs
		return nil
	})
}

// premisesTick (every 2 s): while a floor's outline or a stair is being recorded, where the player walks; spots
// checked for a region not checked yet, and interiors checked in a new session, while the player is near.
func premisesTick(s *Snapshot) {
	if s == nil || !gameActive() {
		return
	}
	premMu.Lock()
	all := make([]WorkplacePremises, 0, len(premRaw))
	keys := make([]string, 0, len(premRaw))
	for k, p := range premRaw {
		all, keys = append(all, p), append(keys, k)
	}
	premMu.Unlock()
	gs, _ := gameSess.Load().(string)
	me := WorkPosition{s.Player.X, s.Player.Y, s.Player.Z}
	for i, p := range all {
		key := keys[i]
		if p.Draft != "" || p.Stair != nil {
			if !s.Player.Veh {
				_, _ = premisesEditKey(key, func(q *WorkplacePremises) error {
					changed := false
					if r := q.region(q.Draft); r != nil && s.Player.Interior == r.InteriorID && me.Z >= r.MinZ && me.Z <= r.MaxZ && !nearAny(r.Walked, me, 1.5) && len(r.Walked) < 40 {
						r.Walked = append(r.Walked, me)
						changed = true
					}
					if q.Stair != nil && len(q.Stair.Points) < 16 && (len(q.Stair.Points) == 0 || !nearAny(q.Stair.Points[len(q.Stair.Points)-1:], me, 1.2)) {
						q.Stair.Points = append(q.Stair.Points, me)
						changed = true
					}
					if !changed {
						return errNoChange
					}
					return nil
				})
			}
		}
		near := false
		for _, r := range p.Regions {
			if len(r.Polygon) > 0 && math.Hypot(r.Polygon[0].X-me.X, r.Polygon[0].Y-me.Y) < 120 {
				near = true
			}
		}
		if !near {
			continue
		}
		for _, r := range p.Regions {
			if !r.Learned && polygonProblem(r.Polygon) == "" {
				go learnRegion(key, r.ID)
			}
		}
		if gs != "" && p.Session != gs && premisesReady(&p) {
			go recheckInteriors(key)
		}
	}
}

var errNoChange = errors.New("no change")

func premisesEditKey(key string, f func(p *WorkplacePremises) error) (WorkplacePremises, error) {
	loadStaff()
	staffMu.Lock()
	defer staffMu.Unlock()
	p := staff.Premises[key]
	if p == nil {
		return WorkplacePremises{}, errors.New("no premises")
	}
	cp := *p
	cp.Regions = make([]WorkRegion, len(p.Regions))
	for i, r := range p.Regions {
		cp.Regions[i] = r
		cp.Regions[i].Walked = append([]WorkPosition(nil), r.Walked...)
	}
	if p.Stair != nil {
		st := *p.Stair
		st.Points = append([]WorkPosition(nil), p.Stair.Points...)
		cp.Stair = &st
	}
	if err := f(&cp); err != nil {
		return *p, err
	}
	staff.Premises[key] = &cp // walking samples don't change the revision: the asi's copy needs no resend
	saveStaffLocked()
	premisesCacheLocked()
	return cp, nil
}

// ---------------------------------------------------------------- recording (the dashboard's buttons)

// premisesCapture: one recording step, from where the player is now.
func premisesCapture(place, action, label string) (string, WorkplacePremises, error) {
	s := currentWorld()
	if action != "reset" && action != "revalidate" {
		if s == nil || !gameActive() {
			return "", WorkplacePremises{}, errors.New("the game isn't running: stand inside the business in the game")
		}
		if s.Player.Veh {
			return "", WorkplacePremises{}, errors.New("get out of the vehicle first: stand inside the business")
		}
	}
	var me WorkPosition
	var in int64
	if s != nil {
		me, in = WorkPosition{s.Player.X, s.Player.Y, s.Player.Z}, s.Player.Interior
	}
	msg := ""
	newRegion := func(p *WorkplacePremises, kind string) error {
		if in <= 0 {
			return errors.New("you're not inside an interior the game knows: stand inside the business")
		}
		if p.Draft != "" {
			return errors.New("finish the outline you're recording first (Complete boundary), or Reset")
		}
		for _, r := range p.Regions {
			if r.InteriorID == in && me.Z >= r.MinZ && me.Z <= r.MaxZ && (len(r.Polygon) < 3 || pointInPolygon(me.X, me.Y, r.Polygon)) {
				return fmt.Errorf("you're in %s already: go to the other floor or room first", firstNonEmpty(r.Label, r.ID))
			}
		}
		// the game's safe spot right here must be on this floor in this interior
		if pos, pin, ok := workProbe(WorkPosition{me.X, me.Y, me.Z - pedRootUp}); ok && (pin != in || math.Abs(pos.Z-(me.Z-pedRootUp)) > 0.75 || math.Hypot(pos.X-me.X, pos.Y-me.Y) > 1.25) {
			return errors.New("the game puts a person somewhere else from here (another floor or interior): stand on open floor inside the business and try again")
		}
		if len(p.Regions) >= 6 {
			return errors.New("6 floors or rooms at most")
		}
		n := len(p.Regions) + 1
		id := fmt.Sprintf("r%d", n)
		for p.region(id) != nil {
			n++
			id = fmt.Sprintf("r%d", n)
		}
		lab := strings.TrimSpace(label)
		if lab == "" {
			lab = fmt.Sprintf("%s %d", kind, n)
		}
		floor := fmt.Sprintf("z%.0f", me.Z)
		p.Regions = append(p.Regions, WorkRegion{ID: id, FloorID: floor, Label: lab, InteriorID: in, MinZ: me.Z - 1.6, MaxZ: me.Z + 1.6, Walked: []WorkPosition{me}})
		if p.PrimaryRegion == "" {
			p.PrimaryRegion = id
		}
		p.Draft, p.DraftPts = id, nil
		p.Session, _ = gameSess.Load().(string)
		msg = fmt.Sprintf("%s started (interior %d, at this height). Walk to each corner of the business's own floor space and press Record boundary point at each, then Complete boundary.", lab, in)
		return nil
	}
	p, err := premisesEdit(place, func(p *WorkplacePremises) error {
		switch action {
		case "use_current_interior":
			if len(p.Regions) > 0 {
				return errors.New("premises are recorded already: use Add floor or Add interior, or Reset")
			}
			return newRegion(p, "Floor")
		case "add_floor":
			return newRegion(p, "Floor")
		case "add_interior":
			return newRegion(p, "Room")
		case "boundary_point":
			r := p.region(p.Draft)
			if r == nil {
				return errors.New("start a floor first (Use current interior or Add floor)")
			}
			if in != r.InteriorID || me.Z < r.MinZ || me.Z > r.MaxZ {
				return fmt.Errorf("you're not on %s (another floor or interior): go back to it", r.Label)
			}
			if len(p.DraftPts) >= 24 {
				return errors.New("24 corners at most: Complete boundary")
			}
			pt := WorkPoint2D{me.X, me.Y}
			if k := len(p.DraftPts); k > 0 && math.Hypot(p.DraftPts[k-1].X-pt.X, p.DraftPts[k-1].Y-pt.Y) < 0.4 {
				return errors.New("that's the corner you just recorded: walk to the next one")
			}
			p.DraftPts = append(p.DraftPts, pt)
			msg = fmt.Sprintf("Corner %d recorded.", len(p.DraftPts))
		case "complete_boundary":
			r := p.region(p.Draft)
			if r == nil {
				return errors.New("no outline is being recorded")
			}
			if why := polygonProblem(p.DraftPts); why != "" {
				return errors.New(why)
			}
			r.Polygon = append([]WorkPoint2D(nil), p.DraftPts...)
			r.Anchors, r.Learned = nil, false
			for _, w := range r.Walked { // where the player stood inside it: the first spots (checked with the game next)
				if pointInPolygon(w.X, w.Y, r.Polygon) && edgeDist(r.Polygon, w.X, w.Y) >= 0.4 && !nearAny(r.Anchors, WorkPosition{w.X, w.Y, w.Z - pedRootUp}, 1.0) && len(r.Anchors) < 25 {
					r.Anchors = append(r.Anchors, WorkPosition{w.X, w.Y, w.Z - pedRootUp})
				}
			}
			p.Draft, p.DraftPts = "", nil
			msg = fmt.Sprintf("%s's outline is kept (%d corners). Spots to stand in it are checked with the game now, while you're here.", r.Label, len(r.Polygon))
		case "stair_start":
			rid := premisesRegionAt(*p, me, in, "", 0)
			if rid == "" || rid == "stairs" {
				return errors.New("stand inside a recorded floor first, at the top or bottom of the stairs")
			}
			p.Stair = &WorkConnector{FromRegion: rid, Points: []WorkPosition{me}}
			msg = "Walk up or down the stairs to the other floor, then press Finish stair connection there."
		case "stair_end":
			if p.Stair == nil {
				return errors.New("press Record stair connection at the start of the stairs first")
			}
			rid := premisesRegionAt(*p, me, in, "", 0)
			if rid == "" || rid == "stairs" || rid == p.Stair.FromRegion {
				return errors.New("finish on the other recorded floor")
			}
			st := *p.Stair
			st.ToRegion = rid
			st.Points = append(st.Points, me)
			if len(st.Points) > 16 {
				st.Points = st.Points[len(st.Points)-16:]
			}
			p.Connectors = append(p.Connectors, st)
			p.Stair = nil
			msg = "Stair connection recorded: staff who may use every floor go between those two this way."
		case "primary_entrance":
			rid := premisesRegionAt(*p, me, in, "", 0.6)
			if rid == "" || rid == "stairs" {
				return errors.New("stand inside a recorded floor of the business, by its main entrance")
			}
			e := me
			p.Entrance, p.PrimaryRegion = &e, rid
			msg = "Primary entrance set: the map marker uses this floor."
		case "reset":
			p.Regions, p.Connectors, p.Draft, p.DraftPts, p.Stair, p.Entrance, p.PrimaryRegion = nil, nil, "", nil, nil, nil, ""
			msg = "Premises cleared."
		case "revalidate":
			for i := range p.Regions {
				p.Regions[i].Learned = false
			}
			p.Session = ""
			msg = "The spots and interiors are checked again with the game while you're near."
		default:
			return fmt.Errorf("unknown step %q", action)
		}
		return nil
	})
	if err != nil {
		return "", p, err
	}
	if action == "primary_entrance" && p.Entrance != nil {
		go premisesMarker(p)
	}
	if action == "use_current_interior" { // the inside spot too, right away (staff go there before the outline is done)
		learnInnerFromPlayer([]string{place}, me.X, me.Y, me.Z, in)
	}
	return msg, p, nil
}

// premisesMarker: the business's map marker at the primary entrance's height (it stays there, whatever floor the
// player is on).
func premisesMarker(p WorkplacePremises) {
	if p.Entrance == nil || !C().WorldRegistry {
		return
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, pid := range wrSortedPropIDsLocked() {
		pr := canonicalPropertyLocked(pid)
		if pr == nil {
			continue
		}
		for _, b := range pr.Businesses {
			if b.ID == p.BusinessID {
				if math.Abs(pr.Z-p.Entrance.Z) > 0.5 {
					pr.Z = p.Entrance.Z
					pr.Revision++
					saveWorldLocked()
				}
				return
			}
		}
	}
}

// premisesFixedHeight: the place's map height is set by its premises (a primary entrance, or more than one floor):
// the height isn't learned from where the player stands.
func premisesFixedHeight(propID string) bool {
	premMu.Lock()
	defer premMu.Unlock()
	for _, p := range premCache {
		if p.PropertyID == propID {
			if p.Entrance != nil || len(p.Regions) > 1 {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------- to the asi

var (
	zoneMu     sync.Mutex
	zoneAcked  = map[string]uint64{}    // zone -> the revision the asi took
	zoneSentAt = map[string]time.Time{} // zone -> when it was last sent (resent if no answer in 10 s)
	zoneSentRv = map[string]uint64{}
	zoneAssign = map[string]string{} // ped -> "zone|region|rev" last assigned
)

func zoneID(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return fmt.Sprintf("z%08x", h.Sum32())
}

// resetWorkZones: a fresh ViceNet.asi: everything is sent again.
func resetWorkZones() {
	zoneMu.Lock()
	zoneAcked, zoneSentAt, zoneSentRv, zoneAssign = map[string]uint64{}, map[string]time.Time{}, map[string]uint64{}, map[string]string{}
	zoneMu.Unlock()
}

func onWorkZoneAck(line []byte) {
	var a struct {
		Biz string `json:"biz"`
		Rev uint64 `json:"rev"`
		OK  bool   `json:"ok"`
		Why string `json:"why"`
	}
	if json.Unmarshal(line, &a) != nil {
		return
	}
	zoneMu.Lock()
	if a.OK {
		zoneAcked[a.Biz] = a.Rev
	}
	zoneMu.Unlock()
	if !a.OK {
		docWrite("staff", "premises "+a.Biz+" refused by the asi: "+a.Why)
	}
}

// sendZone: the premises to the asi (only when it doesn't have this revision).
func sendZone(key string, p WorkplacePremises) (string, bool) {
	z := zoneID(key)
	rev := p.Revision & 0xffffffff
	zoneMu.Lock()
	acked := zoneAcked[z] == rev
	recent := zoneSentRv[z] == rev && time.Since(zoneSentAt[z]) < 10*time.Second
	if !acked && !recent {
		zoneSentRv[z], zoneSentAt[z] = rev, time.Now()
	}
	zoneMu.Unlock()
	if acked {
		return z, true
	}
	if recent {
		return z, false
	}
	r := fmt.Sprint(rev)
	sendCmd("WORKZONE_BEGIN", z, r)
	pts := wpPointsInPremises(p)
	for _, rg := range p.Regions {
		rad := ""
		if rg.Radius > 0 {
			rad = fmt.Sprintf("%.1f", rg.Radius) // (2.4.6) an automatic area
		}
		sendCmd("WORKZONE_REGION", z, rg.ID, rg.FloorID, fmt.Sprint(rg.InteriorID), fmt.Sprintf("%.2f", rg.MinZ), fmt.Sprintf("%.2f", rg.MaxZ), rad)
		for _, v := range rg.Polygon {
			sendCmd("WORKZONE_VERTEX", z, rg.ID, fmt.Sprintf("%.2f,%.2f,0", v.X, v.Y))
		}
		for _, a := range rg.Anchors {
			sendCmd("WORKZONE_ANCHOR", z, rg.ID, fmt.Sprintf("%.2f,%.2f,%.2f", a.X, a.Y, a.Z))
		}
		n := 0
		for _, sp := range pts[rg.ID] {
			if n++; n > 16 {
				break
			}
			sendCmd("WORKZONE_SCEN", z, rg.ID, fmt.Sprintf("%.2f,%.2f,%.2f", sp.X, sp.Y, sp.Z))
		}
	}
	for _, c := range p.Connectors {
		for _, q := range c.Points {
			sendCmd("WORKZONE_CONNECTOR", z, c.FromRegion, c.ToRegion, fmt.Sprintf("%.2f,%.2f,%.2f", q.X, q.Y, q.Z))
		}
	}
	sendCmd("WORKZONE_COMMIT", z, r)
	return z, false
}

// zoneStaff: an employee's premises assignment to the asi (with STAFF, every few seconds; only sent when it
// changes or every 30 s). atWork false: released.
func zoneStaff(e Employee, ped string, atWork bool) {
	p, ok := confinedPremises(e)
	zoneMu.Lock()
	had := zoneAssign[ped]
	zoneMu.Unlock()
	if !ok || !atWork {
		if had != "" {
			sendCmd("WORKZONE_REMOVE", ped)
			zoneMu.Lock()
			delete(zoneAssign, ped)
			zoneMu.Unlock()
		}
		return
	}
	key := employeePremisesKey(e) // (2.5.0)
	z, live := sendZone(key, p)
	if !live {
		return // assigned once the asi has the premises
	}
	reg := "all"
	if e.WorkRegionID != "" && p.region(e.WorkRegionID) != nil {
		reg = e.WorkRegionID
	}
	line := fmt.Sprintf("%s|%s|%d", z, reg, p.Revision&0xffffffff)
	if line == had {
		return
	}
	sendCmd("WORKZONE_ASSIGN", ped, z, reg, fmt.Sprint(p.Revision&0xffffffff))
	zoneMu.Lock()
	zoneAssign[ped] = line
	zoneMu.Unlock()
}

// ---------------------------------------------------------------- activity spots and respawns

// wpPointsInPremises: the game's activity spots seen used inside each region (by their own interior).
func wpPointsInPremises(p WorkplacePremises) map[string][]WorkPosition {
	out := map[string][]WorkPosition{}
	wplMu.Lock()
	defer wplMu.Unlock()
	for _, pt := range wpPoints {
		if pt.BusinessID != p.BusinessID || pt.InteriorID <= 0 || pt.Archived || pt.Fails >= 3 {
			continue
		}
		pos := WorkPosition{pt.X, pt.Y, pt.Z}
		if rid := premisesRegionAt(p, pos, pt.InteriorID, "", 0); rid != "" && rid != "stairs" {
			out[rid] = append(out[rid], pos)
		}
	}
	return out
}

// pointInWorkPremises: an activity spot an employee may use: when their place has recorded premises (and is
// inside only), it must have been seen in the same business's own floor space (its interior known), on the
// employee's floor when they're kept to one.
func pointInWorkPremises(work, region string, pt *scenPoint) bool {
	if stationOf(work) != stationInterior {
		return true
	}
	p, ok := premisesOf(work)
	if !ok || !premisesReady(&p) {
		return true
	}
	if pt.InteriorID <= 0 || pt.BusinessID != p.BusinessID {
		return false
	}
	return premisesContains(p, WorkPosition{pt.X, pt.Y, pt.Z}, pt.InteriorID, region)
}

// pickWorkSpawnAnchor: where a confined employee comes back: one of their floor's checked spots, free (nobody
// within 0.9 m), out of the player's sight when one is, and still the game's safe spot in that interior right now.
func pickWorkSpawnAnchor(p WorkplacePremises, e Employee, s *Snapshot) (WorkPosition, bool) {
	var cands []WorkPosition
	for _, r := range p.Regions {
		if e.WorkRegionID != "" && r.ID != e.WorkRegionID {
			continue
		}
		cands = append(cands, r.Anchors...)
	}
	rand.Shuffle(len(cands), func(i, j int) { cands[i], cands[j] = cands[j], cands[i] })
	free := func(a WorkPosition) bool {
		if s == nil {
			return true
		}
		for _, q := range s.Peds {
			if math.Hypot(q.X-a.X, q.Y-a.Y) < 0.9 && math.Abs(q.Z-(a.Z+pedRootUp)) < 2 {
				return false
			}
		}
		return true
	}
	sort.SliceStable(cands, func(i, j int) bool { // out of sight first
		return s != nil && !onScreen(s, cands[i].X, cands[i].Y) && onScreen(s, cands[j].X, cands[j].Y)
	})
	tries := 0
	for _, a := range cands {
		if !free(a) {
			continue
		}
		if tries++; tries > 5 {
			break
		}
		if pos, ok := strictWorkSafeSpot(a, p, e.WorkRegionID); ok && free(pos) {
			return pos, true
		}
	}
	return WorkPosition{}, false
}

// ---------------------------------------------------------------- the dashboard

func premisesStatus(key string) map[string]any {
	p, ok := premisesRawByKey(key)
	m := map[string]any{"key": key, "recorded": ok && len(p.Regions) > 0}
	if !ok {
		return m
	}
	pts := wpPointsInPremises(p)
	var regs []map[string]any
	anchors, scen := 0, 0
	ints := map[int64]bool{}
	for _, r := range p.Regions {
		anchors += len(r.Anchors)
		scen += len(pts[r.ID])
		ints[r.InteriorID] = true
		regs = append(regs, map[string]any{"id": r.ID, "label": r.Label, "floorId": r.FloorID, "interiorId": r.InteriorID, "minZ": r.MinZ, "maxZ": r.MaxZ,
			"corners": len(r.Polygon), "polygon": r.Polygon, "anchors": r.Anchors, "scenarioPoints": pts[r.ID], "checked": r.Learned, "outlineOK": polygonProblem(r.Polygon) == ""})
	}
	var il []int64
	for k := range ints {
		il = append(il, k)
	}
	sort.Slice(il, func(i, j int) bool { return il[i] < il[j] })
	m["premises"] = p
	m["native"] = nativeStatus(p) // (2.4.6) the game's staff positions
	if eff, ok := premisesByKey(key); ok {
		m["confinedBy"] = map[bool]string{true: "automatic", false: "manual"}[len(eff.Regions) > 0 && eff.Regions[0].Radius > 0]
		m["effectiveReady"] = premisesReady(&eff)
	}
	m["regions"] = regs
	m["interiors"] = il
	m["anchors"], m["scenarioPoints"] = anchors, scen
	m["ready"] = premisesReady(&p)
	m["floors"] = len(p.Regions)
	m["recording"] = p.Draft
	m["draftCorners"] = len(p.DraftPts)
	m["stairRecording"] = p.Stair != nil
	// the staff there: their floor, and where they are now
	s := currentWorld()
	var emps []map[string]any
	for _, e := range activeEmployees() {
		if employeePremisesKey(e) != key { // (2.5.0)
			continue
		}
		row := map[string]any{"key": e.Key, "name": e.Name, "role": e.Role, "region": e.WorkRegionID}
		if s != nil {
			if pd, ok := s.ped(entOf(e.Key)); ok {
				in := int64(-1)
				if pd.Int != nil {
					in = *pd.Int
				}
				row["now"] = firstNonEmpty(premisesRegionAt(p, WorkPosition{pd.X, pd.Y, pd.Z}, in, "", 0), "outside")
				row["x"], row["y"] = pd.X, pd.Y
			}
		}
		emps = append(emps, row)
	}
	m["employees"] = emps
	return m
}

func premisesAssign(key, empKey, region string) error {
	p, ok := premisesRawByKey(key)
	if !ok {
		return errors.New("no premises recorded")
	}
	if region != "" && p.region(region) == nil {
		return errors.New("no such floor")
	}
	cur, ok := employeeByKey(empKey)
	if !ok || employeePremisesKey(cur) != key { // (no staff lock held here: premisesKey reads the staff)
		return errors.New("they don't work there")
	}
	staffMu.Lock()
	defer staffMu.Unlock()
	e := staff.Employees[empKey]
	if e == nil {
		return errors.New("they don't work there")
	}
	e.WorkRegionID = region
	e.BusinessID = p.BusinessID
	saveStaffLocked()
	return nil
}

func webPremises(mux *http.ServeMux) {
	resolve := func(r *http.Request) string {
		id := r.PathValue("id")
		if _, ok := premisesByKey(id); ok || strings.HasPrefix(id, "place:") || strings.HasPrefix(id, "business:") {
			return id
		}
		return premisesKey(id)
	}
	mux.HandleFunc("GET /api/v1/world/premises", func(w http.ResponseWriter, r *http.Request) { // ?place=
		writeJSON(w, premisesStatus(premisesKey(r.URL.Query().Get("place"))))
	})
	mux.HandleFunc("GET /api/v1/world/businesses/{id}/premises", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, premisesStatus(resolve(r)))
	})
	mux.HandleFunc("PUT /api/v1/world/businesses/{id}/premises", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Labels map[string]string `json:"labels"` // region -> label
			Assign map[string]string `json:"assign"` // employee key -> region ("" every floor)
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		key := resolve(r)
		if len(body.Labels) > 0 {
			if _, err := premisesEditKey(key, func(p *WorkplacePremises) error {
				for id, l := range body.Labels {
					if x := p.region(id); x != nil && strings.TrimSpace(l) != "" {
						x.Label = strings.TrimSpace(l)
					}
				}
				return nil
			}); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		for k, reg := range body.Assign {
			if err := premisesAssign(key, k, reg); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		writeJSON(w, premisesStatus(key))
	})
	mux.HandleFunc("POST /api/v1/world/businesses/{id}/premises/capture", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Place  string `json:"place"`
			Action string `json:"action"`
			Label  string `json:"label"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Place == "" {
			fail(w, 400, "place and action needed")
			return
		}
		msg, _, err := premisesCapture(body.Place, body.Action, body.Label)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"message": msg, "status": premisesStatus(premisesKey(body.Place))})
	})
	mux.HandleFunc("POST /api/v1/world/businesses/{id}/premises/native", func(w http.ResponseWriter, r *http.Request) { // (2.4.6)
		var body struct {
			Place  string `json:"place"`
			Action string `json:"action"` // record | clear | revalidate | auto | manual
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Place == "" {
			fail(w, 400, "place and action needed")
			return
		}
		msg, err := nativeAction(body.Place, body.Action)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"message": msg, "status": premisesStatus(premisesKey(body.Place))})
	})
	mux.HandleFunc("POST /api/v1/world/businesses/{id}/premises/revalidate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Place string `json:"place"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		place := body.Place
		if place == "" {
			if p, ok := premisesRawByKey(resolve(r)); ok {
				place = p.Place
			}
		}
		msg, _, err := premisesCapture(place, "revalidate", "")
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"message": msg})
	})
}

// empInPremises: the employee's place has recorded premises they're kept to (conf), and they're inside them.
func empInPremises(e Employee, p Ped) (conf, in bool) {
	prem, ok := confinedPremises(e)
	if !ok {
		return false, false
	}
	it := int64(-1)
	if p.Int != nil {
		it = *p.Int
	}
	return true, premisesRegionAt(prem, WorkPosition{p.X, p.Y, p.Z}, it, e.WorkRegionID, 1.0) != ""
}

// nearestPremisesAnchor: the checked spot nearest someone, 2 m off them at least (not on top of them).
func nearestPremisesAnchor(p WorkplacePremises, by Ped) (WorkPosition, bool) {
	best, bd, got := WorkPosition{}, math.Inf(1), false
	for _, r := range p.Regions {
		for _, a := range r.Anchors {
			d := math.Hypot(a.X-by.X, a.Y-by.Y) + 3*math.Abs(a.Z+pedRootUp-by.Z)
			if math.Hypot(a.X-by.X, a.Y-by.Y) >= 2 && d < bd {
				best, bd, got = a, d, true
			}
		}
	}
	return best, got
}
