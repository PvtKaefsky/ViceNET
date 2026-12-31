package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"
)

// (2.1.81, rebuilt 2.1.83) Your car is full: the followers left standing go in another car after you.
// ViceNet.asi says "car_full" for each companion with no seat left in the car you're sitting in. They're put in
// ONE car where they fit (carpool: a driver and up to three riders; a second car only for the ones that don't
// fit): the driver is a companion whose own car is standing near you (last time's driver first), else one of
// them at random with a car. Everybody is put straight into their seat (no walking over to it).
//
// The driving is the IntelEngine crew car's loop (crewcar.go) and nothing else: every 1.5 s a look; every 6 s
// drive_car to where you are, stopping 10 m short (15 m since 2.1.87), ",fast". The FollowInCar machinery isn't used for it any
// more (2.1.81-82 did, and its "that isn't their car" check put Natasha out of her car every 9 s).
//
// You step out: they wait in the car. You walk off (20 m from their car) or stay out 20 s: they get out and
// walk with you. You get back in and it's full again: the car still standing near you is used again.

type overflowRun struct {
	driver     string   // NPC key at the wheel
	passengers []string // NPC keys riding with them, in seat order (seats 0, 1, 2)
	veh        string
	full       bool           // someone couldn't be seated: no more riders for this car
	tries      map[string]int // passenger key -> times put in
	ended      bool
}

var (
	ofMu       sync.Mutex
	ofAssignMu sync.Mutex // one assignment at a time: a report arriving mid-way joins the car being set up
	ofPending  = map[string]time.Time{}
	ofActive   []*overflowRun
	ofLastDrv  []string
	ofWatching bool
)

func inOverflow(key string) bool {
	for _, r := range ofActive {
		if r.ended {
			continue
		}
		if r.driver == key {
			return true
		}
		for _, p := range r.passengers {
			if p == key {
				return true
			}
		}
	}
	return false
}

// onCarFull: ViceNet.asi found no seat for this companion in your car.
func onCarFull(pedID string) {
	n := npcSnapshot(pedID)
	if n.Key == "" || !(n.Following || n.Guard) || carFollowing(n.Key) {
		return
	}
	ofMu.Lock()
	if inOverflow(n.Key) {
		ofMu.Unlock()
		return
	}
	first := len(ofPending) == 0
	ofPending[n.Key] = time.Now()
	ofMu.Unlock()
	if first {
		go func() {
			// (2.1.85) the rest of them come in the same pass now (ViceNet.asi says it for everyone who won't fit
			// at once, not only after the others sat down): 0.5 s, was 1.5 s
			time.Sleep(500 * time.Millisecond)
			assignOverflow()
		}()
	}
}

func assignOverflow() {
	ofAssignMu.Lock()
	defer ofAssignMu.Unlock()
	for {
		ofMu.Lock()
		var keys []string
		for k := range ofPending {
			if !inOverflow(k) {
				keys = append(keys, k)
			}
		}
		ofPending = map[string]time.Time{}
		last := append([]string(nil), ofLastDrv...)
		ofMu.Unlock()
		if len(keys) == 0 {
			return
		}
		s := currentWorld()
		if s == nil || !s.Player.Veh {
			ofReleaseAll(keys)
			return
		}
		if keys = takeFreeWheel(keys, s); len(keys) == 0 { // the wheel of the car you're in is free
			continue
		}
		// carpool first: a car already after you with a seat left
		ofMu.Lock()
		var left []string
		for _, k := range keys {
			placed := false
			for _, r := range ofActive {
				if !r.ended && !r.full && len(r.passengers) < 3 {
					r.passengers = append(r.passengers, k)
					placed = true
					docWrite("companion", fmt.Sprintf("%s rides with %s (your car is full)", npcName(npcSnapshot(k).ID), npcName(npcSnapshot(r.driver).ID)))
					break
				}
			}
			if !placed {
				left = append(left, k)
			}
		}
		ofMu.Unlock()
		// the rest: drivers whose car is standing near you first, then last time's, then at random
		rand.Shuffle(len(left), func(i, j int) { left[i], left[j] = left[j], left[i] })
		rank := func(k string) int {
			if carNearPlayer(npcSnapshot(k), s) {
				return 2
			}
			for _, l := range last {
				if l == k {
					return 1
				}
			}
			return 0
		}
		sort.SliceStable(left, func(i, j int) bool { return rank(left[i]) > rank(left[j]) })
		var drivers []string
		for len(left) > 0 {
			var run *overflowRun
			for i, k := range left {
				veh, _ := ownCarNear(npcSnapshot(k))
				if veh == "" {
					continue
				}
				run = &overflowRun{driver: k, veh: veh, tries: map[string]int{}}
				left = append(left[:i:i], left[i+1:]...)
				break
			}
			if run == nil {
				for _, k := range left {
					docWrite("companion", npcName(npcSnapshot(k).ID)+": your car is full and none of them has a car here: they stay on foot")
				}
				ofReleaseAll(left)
				break
			}
			for len(run.passengers) < 3 && len(left) > 0 {
				run.passengers = append(run.passengers, left[0])
				left = left[1:]
			}
			drivers = append(drivers, run.driver)
			ofMu.Lock()
			ofActive = append(ofActive, run)
			ofMu.Unlock()
			names := ""
			for _, k := range run.passengers {
				names += ", " + npcName(npcSnapshot(k).ID)
			}
			docWrite("companion", fmt.Sprintf("your car is full: %s drives their car after you%s", npcName(npcSnapshot(run.driver).ID), map[bool]string{true: ", with " + trimLead(names), false: ""}[names != ""]))
			go driveOverflow(run)
		}
		ofMu.Lock()
		if len(drivers) > 0 {
			ofLastDrv = drivers
		}
		if !ofWatching {
			ofWatching = true
			go watchOverflow()
		}
		ofMu.Unlock()
	}
}

// ofHold: (2.1.85) out of the companion loop altogether while they're in the car (OFCAR 1), the way the
// IntelEngine crew in their car are touched by nothing but their own drive loop. 2.1.83-84 used the "busy" hold:
// the companion loop still ran its fight handling on them (a fight cleared the hold and their driving task) and
// kept the ped-group logic going. The busy package stays on for the dashboard and the AI ("busy").
func ofHold(id string) {
	sendCmd("OFCAR", id, "1")
	if !hasPackage(id, BusyPackage) {
		registerPackage(id, BusyPackage, 40, 0, false, "none", "", "overflow")
	}
}

// ofRelease: back in the companion loop.
func ofRelease(id string) {
	sendCmd("OFCAR", id, "0")
	sendCmd("ACT", "unbusy", id, noID, "")
	unregisterPackage(id, BusyPackage)
}

// ofRush: (2.1.88) ",rush" (through lights, round traffic) unless "Companions' cars stop for lights and traffic"
func ofRush() string {
	if C().CompanionCarRush {
		return ",rush"
	}
	return ""
}

// ofSpeed: (2.1.85) the speed their drive task gets, from "Companions' car speed" (mph), in m/s.
func ofSpeed() float64 {
	mph := C().CompanionCarMPH
	if mph <= 0 {
		mph = 55
	}
	if mph < 12 {
		mph = 12
	}
	if mph > 134 { // ViceNet.asi takes up to 60 m/s
		mph = 134
	}
	return float64(mph) * 0.44704
}

// driveOverflow: the crew car's loop (crewcar.go), for one overflow car.
func driveOverflow(r *overflowRun) {
	var lastCmd, lastHold time.Time
	var missing int
	parked := false
	for {
		ofMu.Lock()
		ended := r.ended
		drvKey := r.driver
		pass := append([]string(nil), r.passengers...)
		ofMu.Unlock()
		if ended {
			return
		}
		s := currentWorld()
		if s == nil {
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		dn := npcSnapshot(drvKey)
		drv, ok := s.ped(dn.ID)
		if dn.ID != "" && !ok {
			// (2.1.85) not in the nearby list (fallen 300 m behind, stuck in traffic): asked about directly. Still
			// there: they keep driving after you. Your 11:21:29 run ended here ("their driver is gone") while
			// Dulce was still on the road behind you, and nobody followed you any more.
			if e, got := entityInfo(dn.ID); got && e.Exists {
				drv, ok, missing = Ped{ID: dn.ID, X: e.X, Y: e.Y, Z: e.Z, Veh: e.Veh}, true, 0
			} else if missing++; missing < 3 {
				time.Sleep(1500 * time.Millisecond)
				continue
			}
		}
		if dn.ID == "" || !ok || drv.Dead {
			endRun(r, "their driver is gone")
			return
		}
		hold := time.Since(lastHold) > 5*time.Second
		if hold {
			lastHold = time.Now()
			ofHold(dn.ID)
		}
		if !drv.Veh { // out of the car (a crash, the game's reaction): straight back in at the wheel
			ofHold(dn.ID)
			sendCmd("INTOVEH", dn.ID, r.veh, "-1")
			lastCmd = time.Time{}
		}
		var stranded []string
		ofMu.Lock()
		for i, k := range pass {
			pn := npcSnapshot(k)
			p, ok := s.ped(pn.ID)
			if pn.ID == "" || !ok || p.Dead {
				continue
			}
			if hold {
				ofHold(pn.ID)
			}
			if p.Veh {
				continue
			}
			if r.tries[k]++; r.tries[k] > 2 { // no seat for them in this car (a two-seater): a car of their own
				r.full = true
				stranded = append(stranded, k)
				continue
			}
			ofHold(pn.ID)
			sendCmd("INTOVEH", pn.ID, r.veh, fmt.Sprint(i)) // seat 0, 1, 2: straight in
		}
		if len(stranded) > 0 {
			keep := r.passengers[:0]
			for _, k := range r.passengers {
				gone := false
				for _, x := range stranded {
					gone = gone || x == k
				}
				if !gone {
					keep = append(keep, k)
				}
			}
			r.passengers = keep
			for _, k := range stranded {
				ofPending[k] = time.Now()
			}
		}
		ofMu.Unlock()
		if len(stranded) > 0 {
			for _, k := range stranded {
				if id := npcSnapshot(k).ID; id != "" {
					sendCmd("OFCAR", id, "0") // until their own car takes them
				}
				docWrite("companion", npcName(npcSnapshot(k).ID)+": no seat left in that car: their own car after you")
			}
			go assignOverflow()
		}
		// exactly the crew's driving: to where you are, every 6 s (not while they fight, or while you're out
		// next to the car: they wait)
		// (2.1.89) up with you and you're stopped (or on foot): they pull up and stop there (brake), instead of a
		// drive order to the spot they're already at, which had them circling round you. On again once you're
		// 35 m off or moving.
		dd := math.Hypot(drv.X-s.Player.X, drv.Y-s.Player.Y)
		// (2.2.31) the follow-in-car supervisor drives the other car too, when that's switched on (off by default
		// until it has proven itself on FollowInCar)
		if C().CarFollowSupervisorOverflow && drv.Veh && r.veh != "" {
			if time.Since(lastCmd) > 10*time.Second {
				lastCmd = time.Now()
				rush := "0"
				if C().CompanionCarRush {
					rush = "1"
				}
				sendCmd("CARFOL", dn.ID, r.veh, fmt.Sprintf("%.1f", ofSpeed()), rush, "1", fmt.Sprint(carFollowTaskKind()), "0")
			}
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		if parked && (dd > 35 || s.Player.Speed >= 4) {
			parked, lastCmd = false, time.Time{}
		}
		if drv.Veh && !drv.Combat && !parked && dd <= 25 && s.Player.Speed < 4 {
			parked = true
			sendCmd("ACT", "park", dn.ID, noID, "")
		}
		if drv.Veh && !drv.Combat && !parked && s.Player.Veh && time.Since(lastCmd) > 6*time.Second {
			lastCmd = time.Now()
			sendCmd("ACT", "drive_car", dn.ID, noID, fmt.Sprintf("%.1f,%.1f,%.1f,15,fast,%.1f%s", s.Player.X, s.Player.Y, s.Player.Z, ofSpeed(), ofRush()))
		}
		// (2.1.85) until they've set off: a look every 0.5 s (seated, then driving at once), then every 1.5 s
		if lastCmd.IsZero() {
			time.Sleep(500 * time.Millisecond)
		} else {
			time.Sleep(1500 * time.Millisecond)
		}
	}
}

// carNearPlayer: their own car is standing within 100 m of you, nobody in it.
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

// watchOverflow: you stepped out: they wait. You walked off (20 m from their car) or stayed out 20 s: every
// overflow car stops and its people get out and walk with you.
func watchOverflow() {
	defer func() {
		ofMu.Lock()
		ofWatching = false
		ofMu.Unlock()
	}()
	var outSince time.Time
	for {
		time.Sleep(time.Second)
		ofMu.Lock()
		var runs []*overflowRun
		for _, r := range ofActive {
			if !r.ended {
				runs = append(runs, r)
			}
		}
		ofActive = runs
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
			continue
		}
		if outSince.IsZero() {
			outSince = time.Now()
		}
		away := false
		for _, r := range runs {
			if dn := npcSnapshot(r.driver); dn.ID != "" {
				if p, ok := s.ped(dn.ID); ok && math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) > 20 {
					away = true
				}
			}
		}
		if away || time.Since(outSince) > 20*time.Second {
			for _, r := range runs {
				endRun(r, "")
			}
			docWrite("companion", "you got out and walked off: the people in the other car get out and walk with you")
			return
		}
	}
}

func endRun(r *overflowRun, why string) {
	ofMu.Lock()
	if r.ended {
		ofMu.Unlock()
		return
	}
	r.ended = true
	keys := append([]string{r.driver}, r.passengers...)
	ofMu.Unlock()
	for _, k := range keys {
		n := npcSnapshot(k)
		if n.ID == "" {
			continue
		}
		ofRelease(n.ID)
		sendCmd("CARFOL", n.ID, "off", "0") // (2.2.31) the supervisor lets go of the driver
		sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
	}
	if why != "" {
		docWrite("companion", "overflow car stopped: "+why)
	}
}

// forgetOverflow: they were told to follow in their car themselves (FollowInCar): no longer part of an
// overflow car, so you getting out doesn't stop them.
func forgetOverflow(key string) {
	ofMu.Lock()
	defer ofMu.Unlock()
	for _, r := range ofActive {
		if r.ended {
			continue
		}
		if r.driver == key {
			r.ended = true // the car is theirs now (FollowInCar drives it); riders stay aboard
			for _, k := range append([]string{key}, r.passengers...) {
				if id := npcSnapshot(k).ID; id != "" {
					ofRelease(id)
				}
			}
			return
		}
		for j, p := range r.passengers {
			if p == key {
				r.passengers = append(r.passengers[:j:j], r.passengers[j+1:]...)
				if id := npcSnapshot(key).ID; id != "" {
					ofRelease(id)
				}
				return
			}
		}
	}
}

// leaveOverflow: (2.1.85) told to get out (FollowOnFoot, "get out"): the driver told: the whole car stops and
// everyone in it walks with you; a rider: out of that car, the rest drive on. Before, the overflow loop put them
// straight back in their seat.
func leaveOverflow(key string) {
	ofMu.Lock()
	var run *overflowRun
	for _, r := range ofActive {
		if r.ended {
			continue
		}
		if r.driver == key {
			run = r
			break
		}
		for j, p := range r.passengers {
			if p == key {
				r.passengers = append(r.passengers[:j:j], r.passengers[j+1:]...)
				ofMu.Unlock()
				if id := npcSnapshot(key).ID; id != "" {
					ofRelease(id)
				}
				return
			}
		}
	}
	ofMu.Unlock()
	if run != nil {
		endRun(run, "you told the driver to get out")
	}
}
