package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"
)

// (2.1.81) Your car is full: the followers left standing go in another car after you. ViceNet.asi says
// "car_full" for each companion with no seat left in the car you're sitting in. Gathered for a moment, they
// become one overflow group: one of them (at random, among those with a car of their own) drives their car
// after you, with the same driving as the IntelEngine crews (2.1.80), and the others ride with them (up to three
// passengers to a car; more than that and a second of them drives too). You get out: they get out and walk
// with you. You get back in and it's full again: the same driver and car go again when the car is still there
// (their own car: the one ViceNet keeps for them), otherwise another one of them drives.

type overflowRun struct {
	driver     string   // NPC key at the wheel
	passengers []string // NPC keys riding with them
	veh        string
	full       bool           // (2.1.82) someone couldn't get in: no more riders for this car
	tries      map[string]int // (2.1.82) passenger key -> times told to get in
}

var (
	ofMu       sync.Mutex
	ofPending  = map[string]time.Time{} // NPC key -> when their "car_full" came
	ofActive   []*overflowRun
	ofLastDrv  []string // the drivers of the last overflow, tried first next time
	ofWatching bool
)

// onCarFull: ViceNet.asi found no seat for this companion in your car.
func onCarFull(pedID string) {
	n := npcSnapshot(pedID)
	if n.Key == "" || !(n.Following || n.Guard) || carFollowing(n.Key) {
		return
	}
	ofMu.Lock()
	for _, r := range ofActive {
		if r.driver == n.Key {
			ofMu.Unlock()
			return
		}
		for _, p := range r.passengers {
			if p == n.Key {
				ofMu.Unlock()
				return
			}
		}
	}
	// (2.1.82) carpool: an overflow car with a seat left takes them before anyone else drives
	for _, r := range ofActive {
		if len(r.passengers) < 3 && !r.full {
			r.passengers = append(r.passengers, n.Key)
			ofMu.Unlock()
			boardOverflow(n, r)
			docWrite("companion", fmt.Sprintf("%s rides with %s (your car is full)", n.Name, npcName(npcSnapshot(r.driver).ID)))
			return
		}
	}
	first := len(ofPending) == 0
	ofPending[n.Key] = time.Now()
	ofMu.Unlock()
	if first {
		go func() {
			time.Sleep(1500 * time.Millisecond) // the rest of them come in the same moment
			assignOverflow()
		}()
	}
}

func assignOverflow() {
	ofMu.Lock()
	var keys []string
	for k := range ofPending {
		keys = append(keys, k)
	}
	ofPending = map[string]time.Time{}
	last := append([]string(nil), ofLastDrv...)
	ofMu.Unlock()
	if len(keys) == 0 {
		return
	}
	s := currentWorld()
	if s == nil || !s.Player.Veh {
		return
	}
	rand.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	// (2.1.82) whose car is: 2 here near you, 1 last time's driver, 0 anyone else (in random order). A car that's
	// still standing nearby is used again rather than another one being brought.
	rank := func(k string) int {
		r := 0
		for _, l := range last {
			if l == k {
				r = 1
			}
		}
		if carNearPlayer(npcSnapshot(k), s) {
			r = 2
		}
		return r
	}
	sort.SliceStable(keys, func(i, j int) bool { return rank(keys[i]) > rank(keys[j]) })
	left := keys
	var drivers []string
	for len(left) > 0 {
		var run *overflowRun
		for i, k := range left {
			n := npcSnapshot(k)
			veh, _ := ownCarNear(n)
			if veh == "" {
				continue
			}
			run = &overflowRun{driver: k, veh: veh}
			left = append(left[:i:i], left[i+1:]...)
			break
		}
		if run == nil {
			for _, k := range left {
				docWrite("companion", npcName(npcSnapshot(k).ID)+": your car is full and none of them has a car here: they stay on foot")
			}
			break
		}
		for len(run.passengers) < 3 && len(left) > 0 {
			run.passengers = append(run.passengers, left[0])
			left = left[1:]
		}
		drivers = append(drivers, run.driver)
		startOverflow(run)
	}
	ofMu.Lock()
	ofLastDrv = drivers
	if !ofWatching {
		ofWatching = true
		go watchOverflow()
	}
	ofMu.Unlock()
}

func startOverflow(r *overflowRun) {
	ofMu.Lock()
	ofActive = append(ofActive, r)
	ofMu.Unlock()
	dn := npcSnapshot(r.driver)
	startCarFollow(dn) // their own car, after you (FollowInCar's machinery: the crew driving)
	names := ""
	for _, k := range r.passengers {
		pn := npcSnapshot(k)
		if pn.ID == "" {
			continue
		}
		boardOverflow(pn, r)
		names += ", " + pn.Name
	}
	docWrite("companion", fmt.Sprintf("your car is full: %s drives their car after you%s", dn.Name, map[bool]string{true: ", with " + trimLead(names), false: ""}[names != ""]))
}

// boardOverflow: held off the walk-with-you follow while they ride, and into the car.
func boardOverflow(pn NPC, r *overflowRun) {
	sendCmd("ACT", "busy", pn.ID, noID, "600000,3000")
	registerPackage(pn.ID, BusyPackage, 40, 0, false, "none", "", "overflow")
	sendCmd("ACT", "ride_in", pn.ID, r.veh, "run")
}

// carNearPlayer (2.1.82): their own car is standing within 100 m of you, nobody in it.
func carNearPlayer(n NPC, s *Snapshot) bool {
	id := ownCarEnt(n)
	if id == "" {
		return false
	}
	for _, v := range s.Vehs {
		if v.ID == id && v.Driver == "" && math.Hypot(v.X-s.Player.X, v.Y-s.Player.Y) < 100 {
			return true
		}
	}
	return false
}

func trimLead(s string) string {
	if len(s) > 2 {
		return s[2:]
	}
	return s
}

// watchOverflow: you got out: every overflow car stops; its people get out and walk with you again. Their
// passengers keep trying to get into the car until they're in.
func watchOverflow() {
	defer func() {
		ofMu.Lock()
		ofWatching = false
		ofMu.Unlock()
	}()
	retry := time.Now()
	var outSince time.Time
	for {
		time.Sleep(time.Second)
		ofMu.Lock()
		runs := append([]*overflowRun(nil), ofActive...)
		ofMu.Unlock()
		if len(runs) == 0 {
			return
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		if s.Player.Veh {
			outSince = time.Time{}
		} else if outSince.IsZero() {
			outSince = time.Now()
		}
		// (2.1.82) you only stepped out: they stay in their car. On foot and walking off (20 m from their car)
		// or out for 20 s: they get out and walk with you.
		away := false
		if !s.Player.Veh {
			for _, r := range runs {
				if dn := npcSnapshot(r.driver); dn.ID != "" {
					if p, ok := s.ped(dn.ID); ok && math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) > 20 {
						away = true
					}
				}
			}
		}
		if !s.Player.Veh && (away || time.Since(outSince) > 20*time.Second) {
			for _, r := range runs {
				endOverflow(r)
			}
			ofMu.Lock()
			ofActive = nil
			ofMu.Unlock()
			docWrite("companion", "you got out and walked off: the people in the other car get out and walk with you")
			return
		}
		if time.Since(retry) > 8*time.Second { // a passenger not in yet: told again; after 3 tries (no seat left
			retry = time.Now() // in that car: a two-seater) they get a car of their own
			var stranded []string
			ofMu.Lock()
			for _, r := range runs {
				if r.tries == nil {
					r.tries = map[string]int{}
				}
				keep := r.passengers[:0]
				for _, k := range r.passengers {
					pn := npcSnapshot(k)
					p, ok := s.ped(pn.ID)
					if pn.ID == "" || !ok || p.Veh || p.Dead {
						keep = append(keep, k)
						continue
					}
					if r.tries[k]++; r.tries[k] > 3 {
						r.full = true
						stranded = append(stranded, k)
						sendCmd("ACT", "unbusy", pn.ID, noID, "")
						unregisterPackage(pn.ID, BusyPackage)
						continue
					}
					keep = append(keep, k)
					sendCmd("ACT", "ride_in", pn.ID, r.veh, "run")
				}
				r.passengers = keep
			}
			ofMu.Unlock()
			for _, k := range stranded {
				docWrite("companion", npcName(npcSnapshot(k).ID)+": no seat left in that car either: their own car after you")
				ofMu.Lock()
				ofPending[k] = time.Now()
				ofMu.Unlock()
			}
			if len(stranded) > 0 {
				go assignOverflow()
			}
		}
	}
}

func endOverflow(r *overflowRun) {
	stopCarFollow(r.driver)
	for _, k := range append([]string{r.driver}, r.passengers...) {
		n := npcSnapshot(k)
		if n.ID == "" {
			continue
		}
		if k != r.driver {
			sendCmd("ACT", "unbusy", n.ID, noID, "")
			unregisterPackage(n.ID, BusyPackage)
		}
		sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
	}
}

// forgetOverflow: they were told to follow in their car themselves (FollowInCar): no longer part of an
// overflow group, so you getting out doesn't stop them.
func forgetOverflow(key string) {
	ofMu.Lock()
	defer ofMu.Unlock()
	for i, r := range ofActive {
		if r.driver == key {
			ofActive = append(ofActive[:i:i], ofActive[i+1:]...)
			return
		}
		for j, p := range r.passengers {
			if p == key {
				r.passengers = append(r.passengers[:j:j], r.passengers[j+1:]...)
				return
			}
		}
	}
}
