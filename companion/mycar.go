package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The player's car after they got out of it. The game marks a car as the player's only while they sit in it, so
// the one they had just parked was "a kamacho, parked" to everyone. The last cars the player drove are remembered, with
// where they were left and who saw the player in them: those people (and the player's companions) know them.

type myCar struct {
	Ent    string               `json:"ent"`
	MK     string               `json:"mk"`
	X      float64              `json:"x"`
	Y      float64              `json:"y"`
	At     time.Time            `json:"at"` // last time the player was in it
	Stolen bool                 `json:"stolen"`
	Owner  string               `json:"owner,omitempty"` // the person it belongs to, when ViceNet knows
	Knows  map[string]time.Time `json:"knows"`           // who saw the player in it
}

const (
	myCarsMax  = 4
	myCarKeeps = 12 * time.Hour
)

var (
	myCarMu   sync.Mutex
	myCars    []*myCar // the latest one first
	myCarsOf  string   // the save they belong to
	myCarIn   bool
	myCarLook time.Time
)

func myCarsFile(dir string) string { return filepath.Join(dir, "playercars.json") }

// myCarsLoad: with myCarMu held.
func myCarsLoad() {
	dir := chainDir()
	if myCarsOf == dir {
		return
	}
	myCarsOf, myCars = dir, nil
	if b, err := os.ReadFile(myCarsFile(dir)); err == nil {
		_ = json.Unmarshal(b, &myCars)
	}
}

func sameMK(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0"))
}

// noteMyCar: every snapshot (notePlayerCar). Only a car they drive: a cab they ride in isn't theirs.
func noteMyCar(s *Snapshot) {
	if !s.Player.Veh || !s.Player.Drv || s.Player.Vmk == "" {
		myCarMu.Lock()
		if myCarIn && !s.Player.Veh {
			myCarIn = false
			b, _ := json.Marshal(myCars)
			_ = os.WriteFile(myCarsFile(myCarsOf), b, 0o644)
		}
		myCarMu.Unlock()
		return
	}
	ent := playerVehEnt(s)
	if ent == "" {
		return
	}
	myCarMu.Lock()
	look := time.Since(myCarLook) > 2*time.Second || !myCarIn
	if look {
		myCarLook = time.Now()
	}
	myCarMu.Unlock()
	var owner string
	var saw []string
	stolen := false
	if look {
		if o, ok := playerCarOwner(s); ok {
			owner = o.Key
		}
		stolen = owner == "" && (csPlayerTook() || s.Player.VStl != nil && *s.Player.VStl)
		for _, p := range s.Peds {
			if p.Dead || !p.Inpv && !(p.Sees != nil && *p.Sees && s.distToPlayer(p) < 30) {
				continue
			}
			if n := npcSnapshot(p.ID); n.Key != "" {
				saw = append(saw, n.Key)
			}
		}
	}
	myCarMu.Lock()
	defer myCarMu.Unlock()
	myCarsLoad()
	at := -1
	for i, c := range myCars {
		if sameMK(c.MK, s.Player.Vmk) && (c.Ent == ent || !vehAround(s, c.Ent) && !myCarIn && math.Hypot(c.X-s.Player.X, c.Y-s.Player.Y) < 5) {
			at = i
			break
		}
	}
	var c *myCar
	if at >= 0 {
		c = myCars[at]
		myCars = append(myCars[:at], myCars[at+1:]...)
	} else {
		c = &myCar{MK: s.Player.Vmk}
	}
	if c.Knows == nil {
		c.Knows = map[string]time.Time{}
	}
	myCars = append([]*myCar{c}, myCars...)
	if len(myCars) > myCarsMax {
		myCars = myCars[:myCarsMax]
	}
	c.Ent, c.X, c.Y, c.At, myCarIn = ent, s.Player.X, s.Player.Y, time.Now(), true
	if look {
		c.Owner, c.Stolen = owner, stolen
		for _, k := range saw {
			c.Knows[k] = c.At
		}
	}
}

func vehAround(s *Snapshot, ent string) bool {
	for _, v := range s.Vehs {
		if v.ID == ent {
			return true
		}
	}
	return false
}

// knownMyCars: the player's cars this person knows, the latest one first.
func knownMyCars(n NPC) []myCar {
	myCarMu.Lock()
	defer myCarMu.Unlock()
	myCarsLoad()
	var out []myCar
	for _, c := range myCars {
		if _, saw := c.Knows[n.Key]; time.Since(c.At) < myCarKeeps && (saw || isCompanionNPC(n) || c.Owner != "" && c.Owner == n.Key) {
			out = append(out, *c)
		}
	}
	return out
}

// isVeh: this vehicle is that car. After a restart the car has a new id: the same model where it was left.
func (c myCar) isVeh(s *Snapshot, v VehInfo) bool {
	if !sameMK(c.MK, v.MK) {
		return false
	}
	return v.ID == c.Ent || !vehAround(s, c.Ent) && v.Speed < 1 && math.Hypot(c.X-v.X, c.Y-v.Y) < 5
}

// myCarLabel: "<player>'s car" for a vehicle in someone's list ("" when it isn't, or they don't know).
func myCarLabel(s *Snapshot, n NPC, v VehInfo, cars []myCar) string {
	for _, c := range cars {
		if !c.isVeh(s, v) {
			continue
		}
		switch {
		case c.Owner != "":
			return "the car " + playerName() + " drove here"
		case c.Stolen:
			return "the stolen car " + playerName() + " came in"
		}
		return playerName() + "'s car"
	}
	return ""
}

// parkedCarNote: the player is out of their car: which one around is theirs, and where they left it.
func parkedCarNote(n NPC) []string {
	s := currentWorld()
	if s == nil || s.Player.Veh {
		return nil
	}
	p, d, ok := nearPlayer(n)
	if !ok || d > 60 {
		return nil
	}
	cars := knownMyCars(n)
	for i, c := range cars {
		x, y, found, driven := c.X, c.Y, false, ""
		for _, v := range s.Vehs {
			if c.isVeh(s, v) {
				x, y, found, driven = v.X, v.Y, true, v.Driver
				break
			}
		}
		far := math.Hypot(x-p.X, y-p.Y)
		// not among the closest vehicles: only the latest car, when it's too far to be missed
		if !found && (i > 0 || far < 60 || far > 400) {
			continue
		}
		name := strings.TrimPrefix(carDesc(c.MK), "a ")
		where := "parked where " + playerName() + " left it"
		if driven == noID {
			driven = ""
		}
		if driven != "" {
			where = "with " + npcName(driven) + " at the wheel"
		}
		line := fmt.Sprintf("The %s %.0f m %s of you, %s, is ", name, far, compassDir(p.X, p.Y, x, y), where)
		switch {
		case c.Owner == n.Key && c.Owner != "":
			line += "YOUR own car: " + playerName() + " drove it here."
		case c.Owner != "":
			line += "the car " + playerName() + " drove here. It belongs to someone else, and it's not stolen."
		case c.Stolen:
			line += "the car " + playerName() + " came in: a stolen one, not theirs."
		default:
			line += playerName() + "'s car, the one they drive: \"my car\" from them means this one. You know it when you see it."
		}
		return []string{line}
	}
	return nil
}
