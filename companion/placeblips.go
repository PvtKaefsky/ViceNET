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
	pbShown = map[string]string{} // key -> signature
)

func wantedPlaceBlips() map[string]placeBlip {
	out := map[string]placeBlip{}
	if C().WorkplaceBlips {
		for i, w := range workplaces() {
			if w.N < 1 || (w.X == 0 && w.Y == 0) {
				continue
			}
			out["wp:"+strings.ToLower(w.Name)] = placeBlip{label: blipLabel(w.Name + " " + hudText(fmt.Sprintf("(%d working)", w.N))), x: w.X, y: w.Y, z: w.Z, color: colorBlue,
				style: fmt.Sprintf("work:%d", workColors[i%len(workColors)])}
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
			sig := fmt.Sprintf("%s|%.0f,%.0f|%x|%s", b.label, b.x, b.y, b.color, b.style)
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
	go func() { _ = setWaypoint(x, y, z) }()
}
