package main

import (
	"math"
	"sync"
	"time"
)

// The player's parked car, also right after a loaded save. The plugin only knows "the car you were last in", and a loaded game has none. ViceNet
// remembers the player's cars, but the game may put the car near them with a new id, not where it was left. So: the car with the id we know, else the
// one where it was left, else, with none of their cars around, the same model as the one they drove last, empty, not locked, right beside them.

const (
	lookalikeKeeps = 7 * 24 * time.Hour
	lookalikeNear  = 12.0
	myParkedNear   = 40.0
)

var (
	parkedMu   sync.Mutex
	parkedMine string    // the one found, kept while it's around
	parkedSent string    // what the plugin was told
	parkedAt   time.Time // when
)

func myCarList() []myCar {
	myCarMu.Lock()
	defer myCarMu.Unlock()
	myCarsLoad()
	out := make([]myCar, 0, len(myCars))
	for _, c := range myCars {
		out = append(out, *c)
	}
	return out
}

// myParkedCar: its entity, the player on foot within 40 m of it; "" else.
func myParkedCar(s *Snapshot) string {
	if s == nil || s.Player.Veh {
		return ""
	}
	dist := func(v VehInfo) float64 { return math.Hypot(v.X-s.Player.X, v.Y-s.Player.Y) }
	cars := myCarList()
	parkedMu.Lock()
	defer parkedMu.Unlock()
	for i, c := range cars { // the latest one first
		for _, v := range s.Vehs {
			if (v.ID == c.Ent || i == 0 && c.isVeh(s, v)) && sameMK(c.MK, v.MK) {
				if dist(v) > myParkedNear {
					return ""
				}
				parkedMine = v.ID
				return v.ID
			}
		}
	}
	for _, v := range s.Vehs {
		if v.ID == parkedMine && dist(v) <= myParkedNear {
			return v.ID
		}
	}
	if len(cars) == 0 || time.Since(cars[0].At) > lookalikeKeeps {
		return ""
	}
	best, bd := "", lookalikeNear
	for _, v := range s.Vehs {
		if d := dist(v); d < bd && sameMK(cars[0].MK, v.MK) && noDriver(v.Driver) && v.Pax == 0 && v.Speed < 1 && (v.Lock == nil || *v.Lock < 2) {
			best, bd = v.ID, d
		}
	}
	if best != "" {
		parkedMine = best
	}
	return best
}

// tellMyCar: every snapshot; the plugin hears of a change, and again every 10 s (it may have been reloaded).
func tellMyCar(s *Snapshot) {
	if s == nil || s.Player.Veh {
		return
	}
	car := myParkedCar(s)
	parkedMu.Lock()
	send := car != parkedSent || car != "" && time.Since(parkedAt) > 10*time.Second
	if send {
		parkedSent, parkedAt = car, time.Now()
	}
	parkedMu.Unlock()
	if !send {
		return
	}
	if car == "" {
		car = noID
	}
	sendCmd("ACT", "my_car", noID, car, "")
}
