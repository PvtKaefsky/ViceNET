package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// (2.1.61) A live location: someone "sends you their location" (by text: ShareLocation, or the dashboard's
// Directions button for an employee). A pin with their name goes on your map at where they are and follows them as
// they move (checked every few seconds), and your GPS route is set to them and moved along when they've gone more
// than 25 m. It ends when you reach them (within 20 m), after 15 minutes, or when someone else sends theirs.
// Where they are: their body in the game when it's there (wherever it is), else where they'd be by now (an
// employee: at work on their hours, else at home; anyone else: their schedule's spot, else their home).

type livePin struct {
	Key, Name string
	X, Y, Z   float64
	Live      bool
	Until     time.Time
	gen       int
}

var (
	pinMu  sync.Mutex
	pinCur *livePin
	pinGen int
)

// livePinBlip: the pin for syncBlips ("x", "y", "z", label), or nothing.
func livePinBlip() []string {
	pinMu.Lock()
	defer pinMu.Unlock()
	if pinCur == nil || time.Now().After(pinCur.Until) {
		return nil
	}
	l := pinCur.Name + "'s location"
	if pinCur.Live {
		l += " (live)"
	}
	return []string{fmt.Sprintf("%.1f", pinCur.X), fmt.Sprintf("%.1f", pinCur.Y), fmt.Sprintf("%.1f", pinCur.Z), l}
}

// whereIsNPC: where someone is now: (x, y, z), whether that's their body in the game, and a few words for it.
func whereIsNPC(n NPC) (float64, float64, float64, bool, string) { return whereIsNPCAsk(n, true) }

// whereIsNPCAsk (2.1.92): ask=false doesn't ask the game about someone out of range (no wait), for lists.
func whereIsNPCAsk(n NPC, ask bool) (float64, float64, float64, bool, string) {
	if s := currentWorld(); s != nil && n.ID != "" {
		if p, ok := s.ped(n.ID); ok {
			return p.X, p.Y, p.Z, true, placeShort(p.X, p.Y)
		}
	}
	if ask && n.ID != "" && !n.Despawned && isConnected() {
		req, ch := newReq()
		sendCmd("EXISTS", req, n.ID)
		if b, err := awaitReply(req, ch, 3*time.Second); err == nil {
			var raw map[string]any
			if json.Unmarshal(b, &raw) == nil {
				if e, _ := raw["exists"].(bool); e {
					x, _ := raw["x"].(float64)
					y, _ := raw["y"].(float64)
					z, _ := raw["z"].(float64)
					if x != 0 || y != 0 {
						return x, y, z, true, placeShort(x, y)
					}
				}
			}
		}
	}
	if e, ok := employeeOf(n.Key); ok {
		if s := currentWorld(); s != nil && e.onDuty(s) && e.WorkX != 0 {
			return e.WorkX, e.WorkY, e.WorkZ, false, "at work (" + e.WorkName + ")"
		}
	}
	if s := currentWorld(); s != nil {
		if it, ok := scheduleNow(n, float64(s.Clock.H)+float64(s.Clock.M)/60, s.Clock.Dow); ok && (it.LocationCoords[0] != 0 || it.LocationCoords[1] != 0) {
			c := it.LocationCoords
			return c[0], c[1], c[2], false, firstNonEmpty(it.LocationName, "where their day has them")
		}
	}
	if h := homeOf(n); h != nil && h.X != 0 && !h.Homeless {
		return h.X, h.Y, h.Z, false, "at home"
	}
	return 0, 0, 0, false, ""
}

// placeShort (2.1.92): the name of where (x, y) is, for texts and the pin: the business there, else the landmark and
// area.
func placeShort(x, y float64) string {
	li := locationAt(x, y, 0, 0, 0)
	if li.Building != "" {
		return li.Building
	}
	area := li.District
	if area == "" {
		area = li.Region
	}
	if li.Landmark != "" {
		if li.LandmarkM > 120 {
			if area != "" {
				return fmt.Sprintf("about %.0f m from %s, %s", li.LandmarkM, li.Landmark, area)
			}
			return fmt.Sprintf("about %.0f m from %s", li.LandmarkM, li.Landmark)
		}
		if area != "" && !strings.Contains(li.Landmark, area) {
			return li.Landmark + ", " + area
		}
		return li.Landmark
	}
	if area != "" {
		return area
	}
	return "where they are"
}

// startLivePin: their location on your map and your GPS to it, following them. Returns what to tell you.
func startLivePin(key string) (string, error) {
	n := npcSnapshot(key)
	if n.Key == "" {
		return "", fmt.Errorf("nobody by that key")
	}
	x, y, z, live, where := whereIsNPC(n)
	if x == 0 && y == 0 {
		return "", fmt.Errorf("%s's whereabouts aren't known", n.Name)
	}
	pinMu.Lock()
	pinGen++
	p := &livePin{Key: n.Key, Name: n.Name, X: x, Y: y, Z: z, Live: live, Until: time.Now().Add(15 * time.Minute), gen: pinGen}
	pinCur = p
	pinMu.Unlock()
	werr := setWaypoint(x, y, z)
	go followPin(p)
	msg := fmt.Sprintf("%s's location is on your map (%s)", n.Name, where)
	if live {
		msg += "; the pin follows them"
	}
	if werr != nil {
		msg += "; the GPS route couldn't be set (" + werr.Error() + ")"
	} else {
		msg += ", with the GPS route to them"
	}
	docWrite("map", msg)
	return msg, nil
}

func followPin(p *livePin) {
	wx, wy := p.X, p.Y
	for {
		time.Sleep(3 * time.Second)
		pinMu.Lock()
		if pinCur != p || pinCur.gen != p.gen {
			pinMu.Unlock()
			return
		}
		if time.Now().After(p.Until) {
			pinCur = nil
			pinMu.Unlock()
			return
		}
		pinMu.Unlock()
		s := currentWorld()
		if s == nil {
			continue
		}
		n := npcSnapshot(p.Key)
		x, y, z, live, _ := whereIsNPC(n)
		if x == 0 && y == 0 {
			continue
		}
		if math.Hypot(s.Player.X-x, s.Player.Y-y) < 20 { // you're there
			pinMu.Lock()
			if pinCur == p {
				pinCur = nil
			}
			pinMu.Unlock()
			return
		}
		pinMu.Lock()
		p.X, p.Y, p.Z, p.Live = x, y, z, live
		pinMu.Unlock()
		if math.Hypot(x-wx, y-wy) > 25 {
			if setWaypointSoft(x, y, z) == nil { // (2.2.69) following them, but not over a destination you set since
				wx, wy = x, y
			}
		}
	}
}
