package main

import (
	"fmt"
	"math/rand"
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
	// last time's drivers first (their car may still be here), then the rest in random order
	for i := len(last) - 1; i >= 0; i-- {
		for j, k := range keys {
			if k == last[i] {
				keys = append([]string{k}, append(keys[:j:j], keys[j+1:]...)...)
				break
			}
		}
	}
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
		sendCmd("ACT", "busy", pn.ID, noID, "600000,3000") // held off the walk-with-you follow while they ride
		registerPackage(pn.ID, BusyPackage, 40, 0, false, "none", "", "overflow")
		sendCmd("ACT", "ride_in", pn.ID, r.veh, "run")
		names += ", " + pn.Name
	}
	docWrite("companion", fmt.Sprintf("your car is full: %s drives their car after you%s", dn.Name, map[bool]string{true: ", with " + trimLead(names), false: ""}[names != ""]))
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
		if !s.Player.Veh {
			for _, r := range runs {
				endOverflow(r)
			}
			ofMu.Lock()
			ofActive = nil
			ofMu.Unlock()
			docWrite("companion", "you got out: the people in the other car get out and walk with you")
			return
		}
		if time.Since(retry) > 8*time.Second { // a passenger not in yet: told again
			retry = time.Now()
			for _, r := range runs {
				for _, k := range r.passengers {
					if pn := npcSnapshot(k); pn.ID != "" {
						if p, ok := s.ped(pn.ID); ok && !p.Veh && !p.Dead {
							sendCmd("ACT", "ride_in", pn.ID, r.veh, "run")
						}
					}
				}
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
