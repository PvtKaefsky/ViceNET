package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Where someone is, for prompts: country, state, region, district, street, the nearest landmark and
// building. Place data: locations.txt (gtadb.org's GTA VI landmarks, CC BY 4.0, via Kerosene), shipped in
// mods\ViceNet. Street names: the game gives a street hash (GET_STREET_NAME_AT_COORD) but this build has no
// native to turn it into a name, so ViceNet names it from the closest named road in the place data, and you
// can name any street hash yourself on Game Assets > Streets.

type LocInfo struct {
	Country   string  `json:"country"`
	State     string  `json:"state"`
	Region    string  `json:"region"`
	District  string  `json:"district"`
	Street    string  `json:"street"`
	Crossing  string  `json:"crossing,omitempty"`
	Landmark  string  `json:"landmark"`
	LandmarkM float64 `json:"landmark_m"`
	Building  string  `json:"building,omitempty"` // a business/home right here (within 30 m)
	Indoors   bool    `json:"indoors"`
}

var roadRe = regexp.MustCompile(`(?i)\b(street|st\.?|avenue|ave\.?|road|rd\.?|boulevard|blvd|drive|dr\.?|lane|way|highway|hwy|causeway|parkway|pkwy|bridge|expressway|freeway|trail|court|place|terrace|circle|plaza|interstate|route)\b`)

var (
	streetMu   sync.Mutex
	streetSeen = map[uint32]struct {
		X, Y  float64
		Count int
	}{}
)

func nearestPlaces(x, y float64, n int, keep func(p Place) bool) []Place {
	if n == 1 {
		return closestPlace(x, y, keep)
	}
	type pd struct {
		p Place
		d float64
	}
	var l []pd
	for _, p := range places {
		if keep != nil && !keep(p) {
			continue
		}
		l = append(l, pd{p, math.Hypot(p.X-x, p.Y-y)})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].d < l[j].d })
	var out []Place
	for i := 0; i < len(l) && i < n; i++ {
		out = append(out, l[i].p)
	}
	return out
}

func streetName(h uint32, x, y float64) string {
	if h == 0 {
		return ""
	}
	key := fmt.Sprintf("%08X", h)
	cfgMu.RLock()
	lbl := cfg.StreetLabels[key]
	cfgMu.RUnlock()
	streetMu.Lock()
	v := streetSeen[h]
	if v.Count == 0 {
		v.X, v.Y = x, y
	}
	v.Count++
	streetSeen[h] = v
	streetMu.Unlock()
	if lbl != "" {
		return lbl
	}
	if n := runtimeStreet(h); n != "" { // 1.15: the game's own street names (runtime data)
		return n
	}
	// a named road in the place data close by
	if l := nearestPlaces(x, y, 1, func(p Place) bool { return math.Hypot(p.X-x, p.Y-y) < 140 && roadRe.MatchString(p.Name) }); len(l) > 0 {
		return l[0].Name
	}
	return ""
}

func locationAt(x, y float64, interior int64, street, cross int64) LocInfo {
	li := LocInfo{Country: "United States", State: "Leonida", Indoors: interior != 0}
	if l := nearestPlaces(x, y, 1, func(p Place) bool { return !storyHomeName(p.Name) }); len(l) > 0 { // (2.2.1)
		p := l[0]
		li.Region, li.District, li.Landmark = p.Region, p.District, p.Name
		li.LandmarkM = math.Round(math.Hypot(p.X-x, p.Y-y))
		if li.LandmarkM > 2500 {
			li.Region, li.District, li.Landmark = "", "", ""
		}
	}
	if l := nearestPlaces(x, y, 1, func(p Place) bool {
		return !storyHomeName(p.Name) && (strings.Contains(p.Category, "Business") || strings.Contains(p.Category, "Home") || strings.Contains(p.Category, "Food") || strings.Contains(p.Category, "Shop"))
	}); len(l) > 0 && math.Hypot(l[0].X-x, l[0].Y-y) < 30 {
		li.Building = l[0].Name
	}
	li.Street = streetName(uint32(street), x, y)
	li.Crossing = streetName(uint32(cross), x, y)
	if li.Crossing == li.Street {
		li.Crossing = ""
	}
	return li
}

func (li LocInfo) Text() string {
	var p []string
	p = append(p, "Country: "+li.Country+", state of "+li.State)
	if li.Region != "" {
		r := "Area: " + li.Region
		if li.District != "" && li.District != li.Region {
			r += ", " + li.District
		}
		p = append(p, r)
	}
	if li.Street != "" {
		s := "Street: " + li.Street
		if li.Crossing != "" {
			s += " (near " + li.Crossing + ")"
		}
		p = append(p, s)
	}
	if li.Landmark != "" {
		how := "at"
		if li.LandmarkM > 120 {
			how = fmt.Sprintf("about %.0f m from", li.LandmarkM)
		}
		p = append(p, "Landmark: "+how+" "+li.Landmark)
	}
	if li.Building != "" {
		p = append(p, "Right here: "+li.Building)
	}
	if li.Indoors {
		p = append(p, "indoors")
	} else {
		p = append(p, "outdoors")
	}
	return strings.Join(p, "; ")
}

// locationOf: where an actor is (NPCs near the player share the player's street).
func locationOf(id string) LocInfo {
	s := currentWorld()
	if s == nil {
		return LocInfo{Country: "United States", State: "Leonida"}
	}
	x, y := s.Player.X, s.Player.Y
	street, cross := s.Player.Street, s.Player.Cross
	if id != "" && id != "player" {
		if p, _, ok := resolveActor(id); ok {
			x, y = p.X, p.Y
			if s.distToPlayer(p) > 60 {
				street, cross = 0, 0
			}
		}
	}
	return locationAt(x, y, s.Player.Interior, street, cross)
}

func streetsSeen() []map[string]any {
	streetMu.Lock()
	defer streetMu.Unlock()
	out := []map[string]any{}
	labels := C().StreetLabels
	for h, v := range streetSeen {
		k := fmt.Sprintf("%08X", h)
		guess := ""
		for _, p := range nearestPlaces(v.X, v.Y, 3, nil) {
			guess += p.Name + " · "
		}
		out = append(out, map[string]any{"hash": k, "label": labels[k], "near": strings.TrimSuffix(guess, " · "), "x": v.X, "y": v.Y, "seen": v.Count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["seen"].(int) > out[j]["seen"].(int) })
	return out
}

// resolvePlace: a place name an NPC said ("the beach", "Ocean Beach", "my place") -> a point.
func resolvePlace(name, actor string) (Place, bool) {
	q := strings.ToLower(strings.TrimSpace(name))
	if q == "" {
		return Place{}, false
	}
	s := currentWorld()
	// (2.2.1) "here" in any of its spellings, including the name a "here" was given ("where Jason is"): that
	// name's "jason" matched the story's "Jason's House" in the place list, so every meet-up "at my location" was
	// set at Jason's House
	if hereWords[q] || (strings.HasPrefix(q, "where ") && strings.Contains(q, strings.ToLower(playerName()))) {
		q = "here"
	}
	switch q {
	case "here", "player", "me", "you":
		if s != nil {
			return Place{X: s.Player.X, Y: s.Player.Y, Z: s.Player.Z, Name: "where " + playerName() + " is"}, true
		}
	}
	// (2.4.5) one of the player's own properties: "your office", "Jason's house", "the warehouse of yours"
	if pl, _, ok := playerPropertyPlace(q, false); ok {
		return pl, true
	}
	if p, ok := kindPlace(q, true, s); ok { // "the closest mechanic"
		return p, true
	}
	if p, ok := plainPlace(q, s); ok {
		return p, true
	}
	best, bs := Place{}, 0.0
	qt := tokens(q)
	for _, p := range places {
		n := strings.ToLower(p.Name)
		if storyHomeName(n) && n != q {
			continue // (2.2.1) the story's homes ("Jason's House") only when asked for by their exact name
		}
		sc := 0.0
		switch {
		case n == q:
			sc = 10
		case strings.Contains(n, q):
			sc = 6
		default:
			hay := tokens(n + " " + strings.ToLower(p.District+" "+p.Area+" "+p.Region+" "+p.Category)) // (2.0.65) + the region ("Palomino Highlands")
			hit := 0
			for _, t := range qt {
				for _, h := range hay {
					if t == h {
						hit++
						break
					}
				}
			}
			if len(qt) > 0 {
				sc = 4 * float64(hit) / float64(len(qt))
			}
		}
		if sc > 0 && s != nil {
			sc -= math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) / 20000 // the nearer of equal matches
		}
		if sc > bs {
			best, bs = p, sc
		}
	}
	if bs < 6 { // (2.4.5) a property of the player's by its own name (a name given on the dashboard)
		if pl, _, ok := playerPropertyByName(q); ok {
			return pl, true
		}
	}
	if bs < 1.5 {
		// (2.0.65) a district or area by name ("Palomino Highlands"): the game's own district points, the one
		// nearest the player (not in the place list, so a GPS request for one found nothing)
		if d, ok := districtPlace(q, s); ok {
			return d, true
		}
	}
	return best, bs >= 1.5
}

func districtPlace(q string, s *Snapshot) (Place, bool) {
	q = strings.TrimSpace(strings.TrimPrefix(q, "the "))
	var best rtSpot
	bd := math.MaxFloat64
	found := false
	for _, d := range rtDistricts {
		n := strings.ToLower(d.Name)
		if n == "" || !(n == q || strings.Contains(n, q) || (len(q) >= 5 && strings.Contains(q, n))) {
			continue
		}
		dist := 0.0
		if s != nil {
			dist = math.Hypot(d.X-s.Player.X, d.Y-s.Player.Y)
		}
		if dist < bd {
			best, bd, found = d, dist, true
		}
	}
	if !found {
		return Place{}, false
	}
	return Place{X: best.X, Y: best.Y, Name: best.Name, District: best.Name, Category: "district"}, true
}

// hereWords (2.2.1): ways of saying "where the player is".
var hereWords = map[string]bool{"here": true, "player": true, "me": true, "you": true, "my location": true, "your location": true,
	"where i am": true, "where you are": true, "my spot": true, "your spot": true, "my pin": true, "your pin": true,
	"the pin": true, "my current location": true, "your current location": true, "right here": true}

// storyHomeName (2.2.1): a place named after a story character's home ("Jason's House", "Lucia's apartment"):
// the game's map names, not where the player lives now (after the story it isn't even their house), so never
// picked by a loose match or offered as a place to meet.
func storyHomeName(n string) bool {
	n = strings.ToLower(n)
	for _, who := range []string{strings.ToLower(playerName()), "jason", "lucia"} {
		if who == "" {
			continue
		}
		for _, x := range []string{"'s house", "'s home", "'s apartment", "'s place", "'s safehouse", "'s motel", "’s house", "’s home"} {
			if strings.Contains(n, who+x) {
				return true
			}
		}
	}
	return false
}
