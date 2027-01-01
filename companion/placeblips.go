package main

// (2.2.6) Map icons through VISE's game_ui blips (the kind that draws on 1.0.2.1, with words): every place your
// people work (blue, "<place> (N working)"), and the current step of each mission in progress (yellow, "Mission:
// <title> - <step>"). The older native icons (BLIP_STYLE_LOCATION) return a handle and draw nothing on this game
// build: that's why the workplace icons of 2.2.4 never showed.

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	colorBlue   = 0x20D8288E // COLOR_BLUE
	colorYellow = 0x96085F9C // COLOR_YELLOW
)

type placeBlip struct {
	label   string
	x, y, z float64
	color   uint32
	style   string // (2.2.11) "mission" | "work:<0xRRGGBB>": a custom marker (falls back to color)
}

var (
	pbMu    sync.Mutex
	pbShown = map[string]string{}     // key -> signature
	pbSpot  = map[string][3]float64{} // (2.2.26) a workplace blip's spot, kept
)

func wantedPlaceBlips() map[string]placeBlip {
	out := map[string]placeBlip{}
	if C().WorkplaceBlips {
		// (2.2.26) a workplace's blip stays the same blip. Its colour came from the place's position in a list sorted by
		// how many work there (ties in random order) and its label carried the count, so the colour or label changed
		// every so often, and each change removed the blip and made a new one: a GPS route to it was dropped. Now the
		// colour comes from the place's name, the label is the name, and the spot is kept unless it moves 30 m.
		// (2.5.0) by the workplace's identity: the same blip whatever name the place goes by (a workplace not matched
		// to the registry yet keeps its blip by name)
		type ownedSpot struct {
			o   severBusinessLocation
			key string
		}
		var owned []ownedSpot
		for _, o := range ownedPlaceSpots() {
			k := ""
			if r := resolveWorkplaceRef(o.name, o.coords[0], o.coords[1], o.coords[2]); r.PropertyID != "" {
				k = "property:" + r.PropertyID
			}
			owned = append(owned, ownedSpot{o, k})
		}
		wpKey := func(k, name string) string {
			if k == "" || strings.HasPrefix(k, "name:") {
				return "wp:" + strings.ToLower(name)
			}
			return "wp:" + k
		}
		propOfKey := func(k string) string {
			if strings.HasPrefix(k, "property:") {
				return k
			}
			if strings.HasPrefix(k, "business:") {
				if _, p, ok := businessByID(k); ok {
					return "property:" + p.ID
				}
			}
			return ""
		}
		usedProp := map[string]bool{}
		for _, w := range workplaces() {
			if w.N < 1 || (w.X == 0 && w.Y == 0) {
				continue
			}
			key := wpKey(w.Key, w.Name)
			pk := propOfKey(w.Key)
			if pk != "" {
				usedProp[pk] = true
			}
			x, y, z := w.X, w.Y, w.Z
			for _, o := range owned { // (2.4.2) a place of yours: its floor's height (learned inside it)
				same := strings.EqualFold(o.o.name, w.Name) || (pk != "" && o.key == pk)
				if same && math.Hypot(o.o.coords[0]-x, o.o.coords[1]-y) < 60 && o.o.coords[2] != 0 {
					z = o.o.coords[2]
				}
			}
			if p, ok := pbSpot[key]; ok && math.Hypot(p[0]-x, p[1]-y) < 30 && math.Abs(p[2]-z) < 2.5 {
				x, y, z = p[0], p[1], p[2]
			} else {
				pbSpot[key] = [3]float64{x, y, z}
			}
			out[key] = placeBlip{label: blipLabel(w.Name), x: x, y: y, z: z, color: colorBlue,
				style: fmt.Sprintf("work:%d", workColorFor(strings.TrimPrefix(key, "wp:")))}
		}
		// (2.4.2) the places you own show too, before anyone works there (the same blip once someone does)
		for _, o := range owned {
			key := wpKey(o.key, o.o.name)
			if _, ok := out[key]; ok || (o.key != "" && usedProp[o.key]) {
				continue
			}
			if _, ok := out["wp:"+strings.ToLower(o.o.name)]; ok {
				continue
			}
			out[key] = placeBlip{label: blipLabel(o.o.name), x: o.o.coords[0], y: o.o.coords[1], z: o.o.coords[2], color: colorBlue,
				style: fmt.Sprintf("work:%d", workColorFor(strings.TrimPrefix(key, "wp:")))}
		}
	}
	s := currentWorld()
	for _, q := range allQuests() {
		if q.Status != QInProgress {
			continue
		}
		o := q.cur()
		if o == nil {
			continue
		}
		x, y, z, ok := stepSpot(q, o, s)
		if ok && stepPerson(q, o) != "" {
			x, y = math.Round(x/2)*2, math.Round(y/2)*2 // (2.2.9) a person: where they are (to 2 m), kept up every 2 s
			if q.Tracked {
				followWaypoint(q.ID, x, y, z)
			}
		}
		if x == 0 && y == 0 {
			continue
		}
		out["q:"+q.ID] = placeBlip{label: blipLabel(hudText("Mission:") + " " + q.Title + " - " + questTextStep(q, o)), x: x, y: y, z: z, color: colorYellow, style: "mission"}
	}
	return out
}

func blipLabel(l string) string {
	if curLang().Code != "ru" {
		l = asciiOnly(l)
	}
	if r := []rune(l); len(r) > 100 {
		l = strings.TrimSpace(string(r[:97])) + "..."
	}
	return l
}

// runPlaceBlips keeps those icons in step (every 4 s).
func runPlaceBlips() {
	for {
		time.Sleep(2 * time.Second)
		if !gameConnected() || !guiOK() {
			continue
		}
		want := wantedPlaceBlips()
		pbMu.Lock()
		for key := range pbShown {
			if _, ok := want[key]; !ok {
				sendCmd("UI", "unblip", key, "-", "0", "", "", "")
				delete(pbShown, key)
			}
		}
		for key, b := range want {
			sig := fmt.Sprintf("%s|%.0f,%.0f,%.0f|%x|%s", b.label, b.x, b.y, b.z, b.color, b.style) // (2.4.2) a new height moves it too
			if pbShown[key] == sig {
				continue
			}
			pbShown[key] = sig
			sendCmd("UI", "blip", b.label, fmt.Sprintf("%s|%.2f,%.2f,%.2f|%d|%s", key, b.x, b.y, b.z, b.color, b.style), "0", "", "", "")
		}
		pbMu.Unlock()
	}
}

// resetPlaceBlips: a fresh game start has none of ours on the map.
func resetPlaceBlips() {
	pbMu.Lock()
	pbShown = map[string]string{}
	pbMu.Unlock()
}

// followWaypoint (2.2.9): the tracked step's waypoint stays on its person as they move (re-set when they've
// moved 8 m from where it was put).
var (
	wpMu   sync.Mutex
	wpLast = map[string][2]float64{}
)

func followWaypoint(qid string, x, y, z float64) {
	wpMu.Lock()
	l, ok := wpLast[qid]
	if ok && math.Hypot(l[0]-x, l[1]-y) < 8 {
		wpMu.Unlock()
		return
	}
	wpLast[qid] = [2]float64{x, y}
	wpMu.Unlock()
	go func() { _ = setWaypointSoft(x, y, z) }() // (2.2.69) not over your own destination
}

// workColorFor (2.2.26): a workplace's colour, from its name (the same every time).
func workColorFor(name string) uint32 {
	h := uint32(2166136261)
	for _, c := range []byte(strings.ToLower(strings.TrimSpace(name))) {
		h ^= uint32(c)
		h *= 16777619
	}
	return workColors[h%uint32(len(workColors))]
}
