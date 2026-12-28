package main

// (2.2.61) The shared visual perception cache: the latest OmniSight frame and a short history, in memory only.
// People in the picture are tied to game peds only by projecting the peds' positions with the camera as it was when
// the picture was taken (the size has to fit the distance too, and only one ped may fit): anything else stays an
// anonymous observation. Native data always wins (identity, health, combat, ownership, money, quests); the picture
// adds what natives don't say (what someone looks like they're wearing or doing, damage, furniture, signs).
// Each NPC only gets what they could have seen from where they were: the camera isn't everybody's eyes.

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type omniCapture struct {
	Cam      struct{ X, Y, Z, RX, RZ float64 }
	HasCam   bool
	Peds     []Ped
	Player   Player
	W, H     int
	Interior int64
}

// captureState: what the game said at the moment of the screenshot (the frame is matched against this, never
// against who is on screen seconds later).
func captureState(s *Snapshot, w, h int) omniCapture {
	var c omniCapture
	if s == nil {
		return c
	}
	c.Cam.X, c.Cam.Y, c.Cam.Z, c.Cam.RX, c.Cam.RZ = s.Cam.X, s.Cam.Y, s.Cam.Z, s.Cam.RX, s.Cam.RZ
	c.HasCam = s.Cam.X != 0 || s.Cam.Y != 0
	c.Peds = append([]Ped(nil), s.Peds...)
	c.Player, c.W, c.H, c.Interior = s.Player, w, h, s.Player.Interior
	return c
}

const omniVFOV = 50.0 // degrees: the game's usual on-foot camera (an assumption: matches need a fitting size too)

// project: where a world point lands in the picture (0..1), and whether it's in front of the camera.
func (c omniCapture) project(x, y, z float64) (float64, float64, float64, bool) {
	dx, dy, dz := x-c.Cam.X, y-c.Cam.Y, z-c.Cam.Z
	yaw, pitch := c.Cam.RZ*math.Pi/180, c.Cam.RX*math.Pi/180
	// forward (GTA: heading 0 = +y, counter-clockwise), right, up
	fx, fy, fz := -math.Sin(yaw)*math.Cos(pitch), math.Cos(yaw)*math.Cos(pitch), math.Sin(pitch)
	rx, ry := math.Cos(yaw), math.Sin(yaw)
	ux, uy, uz := math.Sin(yaw)*math.Sin(pitch), -math.Cos(yaw)*math.Sin(pitch), math.Cos(pitch)
	depth := dx*fx + dy*fy + dz*fz
	if depth < 0.5 {
		return 0, 0, depth, false
	}
	right := dx*rx + dy*ry
	up := dx*ux + dy*uy + dz*uz
	aspect := 16.0 / 9
	if c.W > 0 && c.H > 0 {
		aspect = float64(c.W) / float64(c.H)
	}
	t := math.Tan(omniVFOV * math.Pi / 360)
	sx := 0.5 + right/(depth*t*aspect)/2
	sy := 0.5 - up/(depth*t)/2
	return sx, sy, depth, sx > -0.1 && sx < 1.1 && sy > -0.1 && sy < 1.1
}

// bindPeople: each person in the picture to the one game ped whose projected body fits their box (position and
// size for the distance). Two that fit, or none: unbound. Never by looks.
func bindPeople(f *OmniFrame) {
	c := f.cap
	for i := range f.People {
		p := &f.People[i]
		if !c.HasCam {
			p.Bind = "no_camera"
			continue
		}
		var hits []string
		for _, q := range c.Peds {
			if !q.Human || q.Dead {
				continue
			}
			if q.Int != nil && *q.Int != c.Interior && c.Interior != 0 {
				continue
			}
			fx, fy, d, okf := c.project(q.X, q.Y, q.Z-0.9) // feet
			hx, hy, _, okh := c.project(q.X, q.Y, q.Z+0.8) // head
			if !okf || !okh || d > 45 {
				continue
			}
			cx := (fx + hx) / 2
			hgt := math.Abs(fy - hy)
			bx := p.Box[2] - p.Box[0]
			bh := p.Box[3] - p.Box[1]
			if cx < p.Box[0]-bx*0.25 || cx > p.Box[2]+bx*0.25 {
				continue
			}
			if hy > p.Box[3] || fy < p.Box[1] {
				continue
			}
			if hgt <= 0 || bh/hgt > 1.8 || hgt/bh > 1.8 { // the box doesn't fit someone at that distance
				continue
			}
			hits = append(hits, q.ID)
		}
		switch len(hits) {
		case 1:
			p.Entity, p.Bind, p.EntityName = hits[0], "projection", npcName(hits[0])
		case 0:
			p.Bind = "none"
		default:
			p.Bind = "ambiguous"
		}
	}
	// one ped, one box: a ped two boxes both claim belongs to neither
	count := map[string]int{}
	for _, p := range f.People {
		if p.Entity != "" {
			count[p.Entity]++
		}
	}
	for i := range f.People {
		if e := f.People[i].Entity; e != "" && count[e] > 1 {
			f.People[i].Entity, f.People[i].Bind, f.People[i].EntityName = "", "ambiguous", ""
		}
	}
}

// ---------------------------------------------------------------- the cache

type visObs struct {
	ID      string    `json:"observationId"`
	Frame   int       `json:"frameId"`
	At      time.Time `json:"capturedAt"`
	Kind    string    `json:"kind"` // appearance | activity | vehicle | hazard | facility | sign | change
	Entity  string    `json:"entity,omitempty"`
	Text    string    `json:"text"`
	Source  string    `json:"source"`  // vision
	Quality string    `json:"quality"` // bound | unbound
	Scope   []string  `json:"scope"`   // who could see it (record keys)
	TTL     float64   `json:"ttlSeconds"`
}

var (
	visMu      sync.Mutex
	visFrames  []OmniFrame // newest last, at most 6
	visObsList []visObs    // at most 120
	visSeq     int
	visAppear  = map[string]visAppearance{} // entity -> last bound look
	visStats   = map[string]int{}
	visEmitted = map[string]time.Time{} // dedup key -> when
)

type visAppearance struct {
	Clothing []string
	Activity string
	Cond     string
	At       time.Time
	Frame    int
}

// visLifetime: how long each kind stays usable (configurable starting points, never a reason for more pictures).
func visLifetime(kind string) time.Duration {
	c := C()
	switch kind {
	case "activity", "vehicle_motion", "unbound":
		return time.Duration(maxI(5, c.VisionLiveS)) * time.Second
	case "hazard":
		return time.Duration(maxI(10, c.VisionHazardS)) * time.Second
	case "appearance", "vehicle":
		return time.Duration(maxI(60, c.VisionAppearanceS)) * time.Second
	}
	return 10 * time.Minute
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// visScope: who could see something at x,y in the frame: the people within 30 m of it, in the same building (a
// wall blocks the view; a car doesn't), and the player.
func visScope(f OmniFrame, x, y, z float64) []string {
	out := []string{"player"}
	for _, q := range f.cap.Peds {
		if !q.Human || q.Dead {
			continue
		}
		if math.Hypot(q.X-x, q.Y-y) > 30 {
			continue
		}
		in := int64(0)
		if q.Int != nil {
			in = *q.Int
		}
		if in != f.Interior && !(q.Int == nil || *q.Int < 0) { // another building (a car doesn't block the view)
			continue
		}
		if k := memKey(q.ID); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func pedByID(peds []Ped, id string) (Ped, bool) {
	for _, p := range peds {
		if p.ID == id {
			return p, true
		}
	}
	return Ped{}, false
}

// absorbFrame: a new frame into the cache: observations, appearance per bound ped, local change detection, the
// few events worth publishing, and visual evidence for an active dangerous situation.
func absorbFrame(f OmniFrame) {
	px, py, pz := f.Player[0], f.Player[1], f.Player[2]
	placeScope := visScope(f, px, py, pz)
	var obs []visObs
	add := func(kind, entity, text, quality string, scope []string) {
		visSeq++
		obs = append(obs, visObs{ID: fmt.Sprintf("vo_%d", visSeq), Frame: f.ID, At: f.CapturedAt, Kind: kind, Entity: entity, Text: text, Source: "vision", Quality: quality, Scope: scope, TTL: visLifetime(kind).Seconds()})
	}
	visMu.Lock()
	var events []func()
	for _, p := range f.People {
		look := strings.Join(p.Clothing, ", ")
		if p.Entity == "" {
			if p.Activity != "" || look != "" {
				add("unbound", "", strings.TrimSpace("someone "+firstNonEmpty(p.Activity, "")+map[bool]string{true: " in " + look, false: ""}[look != ""]), "unbound", placeScope)
			}
			continue
		}
		q, _ := pedByID(f.cap.Peds, p.Entity)
		sc := visScope(f, q.X, q.Y, q.Z)
		if k := memKey(p.Entity); k != "" && !containsStr(sc, k) {
			sc = append(sc, k) // they know what they're wearing
		}
		if look != "" {
			add("appearance", p.Entity, "wearing "+look, "bound", sc)
		}
		if p.Activity != "" {
			add("activity", p.Entity, p.Activity, "bound", sc)
		}
		prev, had := visAppear[p.Entity]
		if look != "" && had && len(prev.Clothing) > 0 && clothingChanged(prev.Clothing, p.Clothing) && time.Since(prev.At) < 20*time.Minute {
			ent, from, to := p.Entity, strings.Join(prev.Clothing, ", "), look
			add("change", ent, "changed clothes: now "+to, "bound", sc)
			events = append(events, func() { visEvent("visual_appearance_changed", ent, map[string]any{"from": from, "to": to}, sc, f) })
		}
		if look != "" {
			visAppear[p.Entity] = visAppearance{Clothing: p.Clothing, Activity: p.Activity, Cond: p.Cond, At: f.CapturedAt, Frame: f.ID}
		}
	}
	for _, v := range f.Vehicles {
		t := strings.TrimSpace(v.Color + " " + firstNonEmpty(v.Type, "vehicle"))
		if v.Cond != "" {
			t += ", " + v.Cond
			if visDamageRe.MatchString(v.Cond) {
				key := "veh|" + strings.ToLower(t)
				if time.Since(visEmitted[key]) > 5*time.Minute {
					visEmitted[key] = time.Now()
					tt := t
					events = append(events, func() {
						visEvent("visual_vehicle_damage_observed", "", map[string]any{"vehicle": tt}, placeScope, f)
					})
				}
			}
		}
		add("vehicle", v.Entity, t, map[bool]string{true: "bound", false: "unbound"}[v.Entity != ""], placeScope)
	}
	for _, h := range f.Hazards {
		add("hazard", "", h, "unbound", placeScope)
	}
	for _, o := range f.Objects {
		if visFacilityRe.MatchString(o.Name) || o.Use == "sit" {
			add("facility", "", o.Name+map[bool]string{true: " (" + o.Pos + ")", false: ""}[o.Pos != ""], "place", placeScope)
		}
	}
	visFrames = append(visFrames, f)
	if len(visFrames) > 6 {
		visFrames = visFrames[len(visFrames)-6:]
	}
	visObsList = append(visObsList, obs...)
	visPruneLocked()
	visStats["frames"]++
	visStats["observations"] += len(obs)
	for range f.Invalid {
		visStats["invalid_sections"]++
	}
	for _, p := range f.People {
		switch p.Bind {
		case "projection":
			visStats["people_bound"]++
		default:
			visStats["people_unbound"]++
		}
	}
	visMu.Unlock()
	for _, e := range events {
		e()
	}
	visOutfitCheck(f)
	visSituationEvidence(f)
}

var visDamageRe = regexp.MustCompile(`(?i)damag|dent|broken|smash|crash|burn|wreck|bullet|shot|flat tire|shattered`)
var visFacilityRe = regexp.MustCompile(`(?i)chair|sofa|couch|bench|stool|table|counter|bar\b|booth|desk|lounger|sun ?bed|pool|bed|treadmill|weights|gym|tv|screen|jukebox|pool table|dance floor|ashtray|smoking|grill|vending`)

// clothingChanged: two looks share no garment word at all (a different angle or lighting usually keeps one).
func clothingChanged(a, b []string) bool {
	words := func(l []string) map[string]bool {
		m := map[string]bool{}
		for _, x := range l {
			for _, w := range strings.Fields(strings.ToLower(x)) {
				if len(w) > 3 {
					m[w] = true
				}
			}
		}
		return m
	}
	wa, wb := words(a), words(b)
	if len(wa) < 2 || len(wb) < 2 {
		return false
	}
	for w := range wa {
		if wb[w] {
			return false
		}
	}
	return true
}

func visPruneLocked() {
	keep := visObsList[:0]
	for _, o := range visObsList {
		if time.Since(o.At) < time.Duration(o.TTL)*time.Second {
			keep = append(keep, o)
		}
	}
	visObsList = keep
	if len(visObsList) > 120 {
		visObsList = visObsList[len(visObsList)-120:]
	}
}

// visReset: the save chain changed: nothing seen before carries over.
func visReset() {
	visMu.Lock()
	visFrames, visObsList, visAppear, visEmitted = nil, nil, map[string]visAppearance{}, map[string]time.Time{}
	visMu.Unlock()
}

// latestFrame: the newest frame, if it's still about where the player is (same interior, within 60 m).
func latestFrame() (OmniFrame, bool) {
	visMu.Lock()
	defer visMu.Unlock()
	if len(visFrames) == 0 {
		return OmniFrame{}, false
	}
	f := visFrames[len(visFrames)-1]
	if s := currentWorld(); s != nil {
		if s.Player.Interior != f.Interior || math.Hypot(s.Player.X-f.Player[0], s.Player.Y-f.Player[1]) > 60 {
			return f, false
		}
	}
	return f, true
}

// visKnownTo: the live observations someone could have seen (by their record key), newest first.
func visKnownTo(key string, kinds ...string) []visObs {
	visMu.Lock()
	defer visMu.Unlock()
	visPruneLocked()
	var out []visObs
	for i := len(visObsList) - 1; i >= 0; i-- {
		o := visObsList[i]
		if len(kinds) > 0 && !containsStr(kinds, o.Kind) {
			continue
		}
		if key != "" && !containsStr(o.Scope, key) {
			continue
		}
		out = append(out, o)
	}
	return out
}

// visAppearanceOf: the last bound look of a ped (only while it's fresh enough).
func visAppearanceOf(id string) (visAppearance, bool) {
	visMu.Lock()
	defer visMu.Unlock()
	a, ok := visAppear[id]
	if !ok || time.Since(a.At) > visLifetime("appearance") {
		return visAppearance{}, false
	}
	return a, true
}

// visEvent: one of the few visual events, deduplicated, never a memory by itself.
func visEvent(typ, entity string, data map[string]any, scope []string, f OmniFrame) {
	key := typ + "|" + entity + "|" + fmt.Sprint(data)
	visMu.Lock()
	if time.Since(visEmitted[key]) < 5*time.Minute {
		visMu.Unlock()
		return
	}
	visEmitted[key] = time.Now()
	visStats["events"]++
	visMu.Unlock()
	if data == nil {
		data = map[string]any{}
	}
	data["frameId"], data["capturedAt"], data["source"], data["witnessScope"] = f.ID, f.CapturedAt.Format(time.RFC3339), "vision", scope
	emitEvent(typ, data, firstNonEmpty(entity, "player"), "", EmitOpts{Text: visEventText(typ, entity, data), Importance: 1})
}

func visEventText(typ, entity string, d map[string]any) string {
	who := "someone"
	if entity != "" {
		who = npcName(entity)
	}
	switch typ {
	case "visual_appearance_changed":
		return fmt.Sprintf("%s looks like they changed clothes (now %v)", who, d["to"])
	case "visual_outfit_mismatch":
		return fmt.Sprintf("%s doesn't look like they're wearing what they meant to (%v)", who, d["seen"])
	case "visual_vehicle_damage_observed":
		return fmt.Sprintf("a damaged vehicle in view: %v", d["vehicle"])
	}
	return typ
}

// ---------------------------------------------------------------- outfit verification

var garmentRe = regexp.MustCompile(`(?i)\b(skirt|dress|gown|trousers|pants|jeans|slacks|shorts|leggings|suit|bikini|swimsuit|tank top|t-shirt|shirt|blouse|hoodie|jacket|coat|sweater|crop top)s?\b`)

var garmentGroup = map[string]string{"skirt": "lower-skirt", "dress": "full-dress", "gown": "full-dress", "trousers": "lower-pants", "pants": "lower-pants",
	"jeans": "lower-pants", "slacks": "lower-pants", "leggings": "lower-pants", "shorts": "lower-shorts", "bikini": "swim", "swimsuit": "swim"}

func garmentOf(m string) string {
	if g := garmentGroup[m]; g != "" {
		return g
	}
	return garmentGroup[strings.TrimSuffix(m, "s")]
}

// outfitVisualState: verified_by_native | visually_consistent | visually_inconsistent | partially_visible | unverified
func outfitVisualState(requested string, seen []string) (string, string) {
	want := map[string]bool{}
	for _, m := range garmentRe.FindAllString(strings.ToLower(requested), -1) {
		if g := garmentOf(m); g != "" {
			want[g] = true
		}
	}
	if len(want) == 0 || len(seen) == 0 {
		return "unverified", ""
	}
	got := map[string]bool{}
	for _, m := range garmentRe.FindAllString(strings.ToLower(strings.Join(seen, ", ")), -1) {
		if g := garmentOf(m); g != "" {
			got[g] = true
		}
	}
	if len(got) == 0 {
		return "partially_visible", ""
	}
	for g := range want {
		if got[g] {
			return "visually_consistent", ""
		}
	}
	var gs []string
	for g := range got {
		gs = append(gs, strings.SplitN(g, "-", 2)[len(strings.SplitN(g, "-", 2))-1])
	}
	sort.Strings(gs)
	return "visually_inconsistent", strings.Join(gs, ", ")
}

var (
	visOutfitMu sync.Mutex
	visOutfit   = map[string]map[string]any{} // record key -> state
)

// visOutfitCheck: a reliably matched person whose agreed outfit doesn't show: noted (and one event), the saved
// outfit itself left alone.
func visOutfitCheck(f OmniFrame) {
	for _, p := range f.People {
		if p.Entity == "" || len(p.Clothing) == 0 {
			continue
		}
		n := npcSnapshot(p.Entity)
		req, result := lastOutfitRequest(n)
		if n.Key == "" || req == "" {
			continue
		}
		st, seen := outfitVisualState(req, p.Clothing)
		native := strings.Contains(strings.ToLower(result), "applied") || strings.Contains(strings.ToLower(result), "verified") || strings.Contains(strings.ToLower(result), "ok")
		if native && (st == "visually_consistent" || st == "unverified" || st == "partially_visible") {
			st = "verified_by_native"
		}
		visOutfitMu.Lock()
		visOutfit[n.Key] = map[string]any{"state": st, "requested": req, "nativeResult": result, "seen": strings.Join(p.Clothing, ", "), "at": f.CapturedAt, "frameId": f.ID}
		visOutfitMu.Unlock()
		if st == "visually_inconsistent" {
			visEvent("visual_outfit_mismatch", p.Entity, map[string]any{"requested": req, "nativeResult": result, "seen": strings.Join(p.Clothing, ", "), "shows": seen, "state": st}, []string{"player", n.Key}, f)
		}
	}
}

func visOutfitState(key string) (map[string]any, bool) {
	visOutfitMu.Lock()
	defer visOutfitMu.Unlock()
	m, ok := visOutfit[key]
	if !ok {
		return nil, false
	}
	if at, _ := m["at"].(time.Time); time.Since(at) > visLifetime("appearance") {
		return nil, false
	}
	return m, true
}

// ---------------------------------------------------------------- situations

// visSituationEvidence: during an active dangerous situation near where the picture was taken, what it shows
// (damage, hazards, people hurt) becomes a fact of that situation, from vision, known only to who could see it.
// Sides and roles never come from it.
func visSituationEvidence(f OmniFrame) {
	var facts []string
	for _, h := range f.Hazards {
		facts = append(facts, h)
	}
	for _, v := range f.Vehicles {
		if visDamageRe.MatchString(v.Cond) {
			facts = append(facts, strings.TrimSpace(v.Color+" "+firstNonEmpty(v.Type, "vehicle")+", "+v.Cond))
		}
	}
	for _, p := range f.People {
		if p.Entity != "" && regexp.MustCompile(`(?i)injur|bleed|blood|hurt|limp`).MatchString(p.Cond) {
			facts = append(facts, npcName(p.Entity)+" looks "+p.Cond)
		}
	}
	if len(facts) == 0 {
		return
	}
	scope := visScope(f, f.Player[0], f.Player[1], f.Player[2])
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	if d == nil || (d.X != 0 && math.Hypot(d.X-f.Player[0], d.Y-f.Player[1]) > 120) {
		return
	}
	n := 0
	for _, t := range facts {
		if n >= 3 {
			break
		}
		txt := "visible: " + t
		dup := false
		for _, x := range d.Facts {
			if x.Text == txt {
				dup = true
			}
		}
		if dup {
			continue
		}
		d.Facts = append(d.Facts, SitFact{Text: txt, Level: "confirmed", At: f.CapturedAt, Source: "vision", ObsFrame: f.ID, Scope: scope, Quality: "visual"})
		n++
	}
}

// ---------------------------------------------------------------- prompts

var visAskRe = map[string]*regexp.Regexp{
	"outfit":  regexp.MustCompile(`(?i)wear|outfit|dress|skirt|clothes|look(ing)? (good|nice|hot|great)|shirt|shoes|jacket`),
	"vehicle": regexp.MustCompile(`(?i)\bcar\b|truck|van|bike|vehicle|ride|that suv|damage|dent`),
	"seat":    regexp.MustCompile(`(?i)\bsit\b|seat|chair|bench|table|booth|stool|lounger|sofa|couch`),
	"buy":     regexp.MustCompile(`(?i)how much|price|cost|buy|menu|order|sell`),
	"that":    regexp.MustCompile(`(?i)\b(that|this|those|over there)\b`),
	"place":   regexp.MustCompile(`(?i)this place|here\b|around here|look around|what('s| is) (this|that)`),
}

// visualNote: the few visual facts this line is about, that this NPC could know. Nothing for "hello".
func visualNote(n NPC, said string) []string {
	if !C().VisionFacts || n.Key == "" || said == "" {
		return nil
	}
	var parts []string
	if visAskRe["outfit"].MatchString(said) {
		if a, ok := visAppearanceOf(n.ID); ok {
			parts = append(parts, "YOU (as you look right now): wearing "+strings.Join(a.Clothing, ", "))
		}
		if st, ok := visOutfitState(n.Key); ok && st["state"] == "visually_inconsistent" {
			parts = append(parts, fmt.Sprintf("NOTE: you meant to wear %v, but what shows is %v: don't claim the planned outfit", st["requested"], st["seen"]))
		}
		for _, o := range visKnownTo(n.Key, "appearance") {
			if o.Entity == "" || o.Entity == n.ID {
				continue
			}
			parts = append(parts, strings.ToUpper(npcName(o.Entity))+": "+o.Text)
			if len(parts) > 3 {
				break
			}
		}
	}
	if visAskRe["vehicle"].MatchString(said) {
		for i, o := range visKnownTo(n.Key, "vehicle") {
			if i >= 2 {
				break
			}
			parts = append(parts, "VEHICLE IN VIEW: "+o.Text)
		}
	}
	if visAskRe["seat"].MatchString(said) {
		var f []string
		for _, o := range visKnownTo(n.Key, "facility") {
			if !containsStr(f, o.Text) && len(f) < 4 {
				f = append(f, o.Text)
			}
		}
		if len(f) > 0 {
			parts = append(parts, "SEATING / FACILITIES SEEN: "+strings.Join(f, "; ")+" (seen, not a promise there's a free spot)")
		}
	}
	if fr, ok := latestFrame(); ok && containsStr(visScope(fr, fr.Player[0], fr.Player[1], fr.Player[2]), n.Key) {
		if visAskRe["buy"].MatchString(said) && len(fr.Signs) > 0 {
			parts = append(parts, "SIGNS: "+strings.Join(fr.Signs[:minI(3, len(fr.Signs))], " | ")+" (what the signs say, not what you can sell)")
		}
		if visAskRe["that"].MatchString(said) {
			if l := thatReference(); l != "" {
				parts = append(parts, "WHAT "+strings.ToUpper(playerName())+" IS LOOKING AT: "+l+" (if it's unclear what they mean, ask)")
			}
		}
		if visAskRe["place"].MatchString(said) && fr.Scene.Type != "" && fr.Scene.Type != "other" {
			parts = append(parts, "HERE: "+strings.ReplaceAll(fr.Scene.Type, "_", " ")+map[bool]string{true: " (" + fr.Scene.Condition + ")", false: ""}[fr.Scene.Condition != "" && fr.Scene.Condition != "normal"])
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{"[WHAT YOU CAN SEE] " + strings.Join(parts, ". ") + "."}
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// thatReference: what the player is pointing the camera at: the game's own target first, then the centre object.
func thatReference() string {
	if s := currentWorld(); s != nil && s.Player.Look != nil && s.Player.Look.D < 25 {
		l := s.Player.Look
		switch l.T {
		case 1:
			return npcName(l.ID)
		case 2:
			if n := thingAt(l.X, l.Y, l.Z, 2); n != "" {
				return n
			}
			return "a vehicle"
		case 3:
			if n := learnedName(l.MK); n != "" {
				return n
			}
		}
	}
	if f, ok := latestFrame(); ok && f.Center != "" && !ofCenterJunk.MatchString(f.Center) && time.Since(f.CapturedAt) < 30*time.Second {
		return f.Center + " (from the last picture)"
	}
	return ""
}

// visCategories: the visual categories of where the player is (for the job, hangout and event prompts): one line.
func visCategories() []string {
	f, ok := latestFrame()
	if !ok || time.Since(f.CapturedAt) > 5*time.Minute {
		return nil
	}
	var out []string
	if f.Scene.Type != "" && f.Scene.Type != "other" {
		out = append(out, f.Scene.Type)
	}
	has := func(re string) bool {
		r := regexp.MustCompile(re)
		for _, o := range f.Objects {
			if r.MatchString(strings.ToLower(o.Name)) {
				return true
			}
		}
		return false
	}
	if has(`outdoor|patio|terrace`) || (f.Interior == 0 && has(`table|chair|bench`)) {
		out = append(out, "outdoor_seating")
	}
	if has(`counter|register|shelf|menu|display`) {
		out = append(out, "commercial_facilities")
	}
	if has(`pool table|jukebox|dance|tv|arcade|stage`) {
		out = append(out, "entertainment")
	}
	if visDamageRe.MatchString(f.Scene.Condition) || len(f.Hazards) > 0 {
		out = append(out, "property_damage")
	}
	return uniqStrings(out)
}

func visCategoriesLine() string {
	l := visCategories()
	if len(l) == 0 {
		return ""
	}
	return "WHAT THE PLAYER'S SURROUNDINGS LOOK LIKE (from the last picture: context, not proof of ownership or what a business does): " + strings.Join(l, ", ") + "\n"
}

// ---------------------------------------------------------------- API (cached only: never a picture or a request)

func apiVision(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/v1/vision/scene", func(w http.ResponseWriter, r *http.Request) {
		f, cur := latestFrame()
		ok2(w, map[string]any{"frame": f, "current": cur, "ageSeconds": visAge(f)})
	})
	h("GET /api/v1/vision/actors/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, okp := apiPerson(r.PathValue("id"))
		if !okp {
			fail(w, 404, "no such person")
			return
		}
		a, ok := visAppearanceOf(n.ID)
		var obs []visObs
		for _, o := range visKnownTo("") {
			if o.Entity == n.ID {
				obs = append(obs, o)
			}
		}
		st, _ := visOutfitState(n.Key)
		ok2(w, map[string]any{"person": personRef(n), "appearance": map[bool]any{true: a, false: nil}[ok], "observations": orEmptyObs(obs), "outfit": st, "knows": orEmptyObs(visKnownTo(n.Key))})
	})
	h("GET /api/v1/vision/objects", func(w http.ResponseWriter, r *http.Request) {
		f, _ := latestFrame()
		ok2(w, map[string]any{"frameId": f.ID, "objects": f.Objects, "signs": f.Signs, "center": f.Center, "facilities": orEmptyObs(visKnownTo("", "facility"))})
	})
	h("GET /api/v1/vision/vehicles", func(w http.ResponseWriter, r *http.Request) {
		ok2(w, orEmptyObs(visKnownTo("", "vehicle")))
	})
	h("GET /api/v1/vision/observations", func(w http.ResponseWriter, r *http.Request) {
		ok2(w, orEmptyObs(visKnownTo("")))
	})
	h("GET /api/v1/vision/stats", func(w http.ResponseWriter, r *http.Request) { ok2(w, visUsage()) })
}

func orEmptyObs(l []visObs) []visObs {
	if l == nil {
		return []visObs{}
	}
	return l
}

func visAge(f OmniFrame) float64 {
	if f.CapturedAt.IsZero() {
		return -1
	}
	return time.Since(f.CapturedAt).Seconds()
}

// visUsage: the usage panel: captures, requests (and per screenshot), tokens from the AI call log, reuse.
func visUsage() map[string]any {
	visMu.Lock()
	st := map[string]int{}
	for k, v := range visStats {
		st[k] = v
	}
	visMu.Unlock()
	calls, in, out := 0, 0, 0
	for _, c := range listCalls() {
		if c.Role == "vision" && strings.HasPrefix(c.Who, "Omnisight") {
			calls++
			in += c.PromptTok
			out += c.OutTok
		}
	}
	per := 0.0
	if st["captures"] > 0 {
		per = float64(st["requests"]) / float64(st["captures"])
	}
	return map[string]any{"screenshots": st["captures"], "visionRequests": st["requests"], "requestsPerScreenshot": per,
		"requestsAvoided": st["avoided"], "framesStructured": st["frames"], "observations": st["observations"], "invalidSections": st["invalid_sections"],
		"peopleBound": st["people_bound"], "peopleUnbound": st["people_unbound"], "events": st["events"], "reused": st["reused"],
		"promptNotesWithVisualFacts": st["notes"], "logCalls": calls, "visionInputTokens": in, "visionOutputTokens": out,
		"consumers": []string{"dialogue (relevant facts only)", "situations", "outfit check", "scene inventory", "object names", "jobs, hangouts and events (categories)"}}
}

func visCount(k string, n int) {
	visMu.Lock()
	visStats[k] += n
	visMu.Unlock()
}

// lastOutfitRequest: the clothes someone was last asked to put on (the outfit system's own record, the last two
// hours), and what the game said about it.
func lastOutfitRequest(n NPC) (string, string) {
	txMu.Lock()
	defer txMu.Unlock()
	for i := len(txRing) - 1; i >= 0; i-- {
		t := txRing[i]
		if t == nil || time.Since(t.Started) > 2*time.Hour {
			continue
		}
		if (n.Key != "" && t.Key == n.Key) || (n.ID != "" && (t.OrigPID == n.ID || t.CurPID == n.ID)) {
			t.mu.Lock()
			req, res := strings.Join(t.Requested, ", "), t.Result
			t.mu.Unlock()
			return req, res
		}
	}
	return "", ""
}

// lastSaidTo: what the player just said to them (the last 90 s), for picking the relevant visual facts.
func lastSaidTo(n NPC) string {
	t, at := lastPlayerLineTo(firstNonEmpty(n.ID, n.Key))
	if t == "" || time.Since(at) > 90*time.Second {
		return ""
	}
	return t
}

// (2.2.61) the visual decorators: cached results only (never a picture or a request)
func init() {
	deco("Vision", "get_visual_scene", "", "object", "The latest OmniSight frame's scene (type, description, condition, lighting), if it's about where the player is now.", "{{ get_visual_scene().type }}",
		func(a []any) (any, error) {
			f, ok := latestFrame()
			if !ok {
				return map[string]any{}, nil
			}
			return map[string]any{"type": f.Scene.Type, "description": f.Scene.Desc, "condition": f.Scene.Condition, "lighting": f.Scene.Lighting, "age_s": visAge(f)}, nil
		})
	deco("Vision", "get_visual_observations", "actor", "array", "What this actor could have seen in recent pictures (texts).", "{{ get_visual_observations(npc.UUID) }}",
		func(a []any) (any, error) {
			var out []any
			for _, o := range visKnownTo(memKey(actorID(argOr(a, 0)))) {
				out = append(out, o.Text)
			}
			return out, nil
		})
	deco("Vision", "get_visual_appearance", "actor", "string", "What this actor was last seen wearing (a reliably matched picture), or empty.", "{{ get_visual_appearance(npc.UUID) }}",
		func(a []any) (any, error) {
			if ap, ok := visAppearanceOf(actorID(argOr(a, 0))); ok {
				return strings.Join(ap.Clothing, ", "), nil
			}
			return "", nil
		})
	deco("Vision", "get_visible_objects", "actor", "array", "Objects in the latest picture this actor could see.", "{{ get_visible_objects(npc.UUID) }}",
		func(a []any) (any, error) {
			f, ok := latestFrame()
			var out []any
			if ok && containsStr(visScope(f, f.Player[0], f.Player[1], f.Player[2]), memKey(actorID(argOr(a, 0)))) {
				for _, o := range f.Objects {
					out = append(out, o.Name)
				}
			}
			return out, nil
		})
	deco("Vision", "get_visible_facilities", "actor", "array", "Seating and other facilities seen where this actor is.", "{{ get_visible_facilities(npc.UUID) }}",
		func(a []any) (any, error) {
			var out []any
			for _, o := range visKnownTo(memKey(actorID(argOr(a, 0))), "facility") {
				out = append(out, o.Text)
			}
			return out, nil
		})
	deco("Vision", "get_visual_vehicle_condition", "", "array", "Vehicles seen recently, with their condition.", "{{ get_visual_vehicle_condition() }}",
		func(a []any) (any, error) {
			var out []any
			for _, o := range visKnownTo("", "vehicle") {
				out = append(out, o.Text)
			}
			return out, nil
		})
	deco("Vision", "get_center_object", "", "string", "What the player's camera is on: the game's target, else the last picture's centre object.", "{{ get_center_object() }}",
		func(a []any) (any, error) { return thatReference(), nil })
	deco("Vision", "get_visual_observation_age", "", "number", "Seconds since the latest picture (-1: none).", "{{ get_visual_observation_age() }}",
		func(a []any) (any, error) { f, _ := latestFrame(); return visAge(f), nil })
}

// sceneSeenBy: whether someone was where the last picture was taken (same interior, within 40 m, not shut away):
// the scene description is only theirs then. With no frame yet, the old rule (the description's own 60 m check).
func sceneSeenBy(id string) bool {
	f, ok := latestFrame()
	if !ok || f.cap.Peds == nil {
		return true
	}
	s := currentWorld()
	if s == nil {
		return true
	}
	p, okp := s.ped(id)
	if !okp {
		return true
	}
	in := int64(0)
	if p.Int != nil {
		in = *p.Int
	}
	if p.Int != nil && *p.Int >= 0 && in != f.Interior {
		return false // another building
	}
	return math.Hypot(p.X-f.Player[0], p.Y-f.Player[1]) <= 40
}
