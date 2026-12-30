package main

import (
	"fmt"
	"math"
	"time"
)

const (
	visitRecoveryDelay = 45 * time.Second // (2.3.8) was 75 s
	visitArrivalLimit  = 3 * time.Minute
)

func recoverVisitArrival(v *Visit, n NPC, s *Snapshot) bool {
	p := s.Player
	if v.Target != "player" {
		// (2.3.8) a host whose interior isn't known (or who's in a car) blocked the recovery for good: then it's
		// where the player is (the host is with the player anyway)
		if host, ok := s.ped(v.Target); ok && !host.Dead && !host.Veh && host.Int != nil && *host.Int >= 0 && s.distToPlayer(host) <= 20 {
			p.X, p.Y, p.Z, p.H = host.X, host.Y, host.Z, host.H
			p.Interior, p.Combat = *host.Int, host.Combat
		}
	}
	if p.Combat || n.Deceased {
		return false
	}
	// (2.4.2) a visitor still in their car (driving over, or never got going): never told to get out far off (that
	// fought the drive-over order: Yaneisy never came). Far off: the car, them at the wheel, is set down on a road
	// out of sight behind you and drives the rest; close: out of the car to walk up.
	if e, ok := entityInfo(v.Ent); ok && e.Exists && e.Veh {
		d := math.Hypot(e.X-p.X, e.Y-p.Y)
		if d <= 60 {
			sendCmd("ACT", "leave_vehicle", v.Ent, noID, "")
			docWrite("visit", fmt.Sprintf("%s: in their car %.0f ft off and no closer: out to walk up", v.Name, d*3.28084))
			return true
		}
		if live, seen := s.ped(v.Ent); seen && onScreen(s, live.X, live.Y) {
			return false
		}
		visitMu.Lock()
		v.carRescues++
		cr := v.carRescues
		visitMu.Unlock()
		if p.Interior == 0 && cr <= 2 { // twice; then their car is left and they're brought on foot below
			bx, by, bz := spawnBehind(s, 160)
			if rx, ry, rz, _, ok := roadNode(bx, by, bz); ok && !onScreen(s, rx, ry) {
				ent := v.Ent
				sendCmd("ACT", "relocate_car", ent, noID, fmt.Sprintf("%.1f,%.1f,%.1f", rx, ry, rz+0.5))
				go func() {
					time.Sleep(time.Second)
					if w := currentWorld(); w != nil {
						sendCmd("ACT", "drive_car", ent, noID, fmt.Sprintf("%.1f,%.1f,%.1f,8,fast", w.Player.X, w.Player.Y, w.Player.Z))
					}
				}()
				visitMu.Lock()
				v.parkSet, v.lastCmd = false, time.Now()
				visitMu.Unlock()
				docWrite("visit", fmt.Sprintf("%s: no closer in their car (%.1f mi off): set down on a road out of sight behind you to drive the rest", v.Name, d/1609.34))
				return true
			}
		}
		// indoors (or no road near): their car is left, and they're brought on foot below
		sendCmd("ACT", "leave_vehicle", v.Ent, noID, "")
	}
	if p.Speed > 2 { // on foot below: not while you're on the move
		return false
	}
	if live, ok := s.ped(v.Ent); ok && !live.Dead {
		if live.Combat || live.Flee || live.Prot {
			return false
		}
		if (v.Target == "player" && live.Inpv) || (!live.Veh && math.Hypot(live.X-p.X, live.Y-p.Y) <= 5 && math.Abs(live.Z-p.Z) <= 2.5 && (live.Int == nil || *live.Int < 0 || *live.Int == p.Interior)) {
			return false
		}
		if onScreen(s, live.X, live.Y) { // (2.3.6) in view: never teleported (they keep walking)
			return false
		}
	}
	probe := *s
	probe.Player = p
	deadline := time.Now().Add(5 * time.Second)
	x, y, z, ok := playerArrivalSpot(&probe, 5, func(x, y, z float64) (float64, float64, float64, int, bool) {
		sx, sy, sz, in, ok := pedSafeSpotBefore(x, y, z, deadline)
		if ok && onScreen(s, sx, sy) { // (2.3.6) a spot in view is never used
			return 0, 0, 0, 0, false
		}
		return sx, sy, sz, in, ok
	})
	if !ok {
		return false
	}
	id := v.Ent
	if current, found := personaByKey(n.Key); found && current.ID != "" {
		if e, ok := entityInfo(current.ID); ok && e.Exists && sameModel(e.MK, n.ModelKey) {
			id = current.ID
		}
	}
	if e, exists := entityInfo(id); id != "" && exists && e.Exists && sameModel(e.MK, n.ModelKey) {
		if e.Veh { // still in a car here (indoors, no road): out of it first (placing someone seated fails)
			sendCmd("ACT", "leave_vehicle", id, noID, "")
		}
		if !placePed(id, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z)) {
			return false
		}
	} else {
		var err error
		id, err = spawnPersonAt(n, x, y, z, p.H)
		if err != nil {
			return false
		}
		linkReplace(v.Key, id)
		withNPC(v.Key, func(n *NPC) { n.Despawned = false })
	}
	visitOnWay.Delete(v.Ent)
	visitMu.Lock()
	v.Ent, v.By, v.outOfCar, v.parkSet = id, "foot", true, false
	v.lastCmd = time.Time{}
	visitMu.Unlock()
	keepAlive(id)
	docWrite("visit", v.Name+": arrival recovery at a validated spot on the meeting floor")
	return true
}

// arrivalNudge (2.3.8): someone on their way to meet the player (a friend brought along, a visitor) who stopped
// getting closer is brought the rest of the way: placed at a checked spot on the navmesh next to the one they're
// meeting (host: where they are; the player when the host isn't usable), out of the camera's view, on the same
// floor, then they walk up. Never while they're in view (they keep walking), never into a wall (the game's safe
// coordinate). Out of a parked car first. Returns true when it moved them.
func arrivalNudge(s *Snapshot, id string, n NPC, host string) bool {
	if s == nil || id == "" {
		return false
	}
	live, ok := s.ped(id)
	if !ok || live.Dead || live.Combat || live.Flee {
		return false
	}
	if onScreen(s, live.X, live.Y) {
		return false
	}
	if live.Veh {
		sendCmd("ACT", "leave_vehicle", id, noID, "")
		return false
	}
	p := s.Player
	if h, ok := s.ped(host); ok && !h.Dead && !h.Veh && s.distToPlayer(h) <= 25 {
		p.X, p.Y, p.Z, p.H = h.X, h.Y, h.Z, h.H
		if h.Int != nil && *h.Int >= 0 {
			p.Interior = *h.Int
		}
	}
	probe := *s
	probe.Player = p
	deadline := time.Now().Add(5 * time.Second)
	x, y, z, ok := playerArrivalSpot(&probe, 5, func(x, y, z float64) (float64, float64, float64, int, bool) {
		sx, sy, sz, in, ok := pedSafeSpotBefore(x, y, z, deadline)
		if ok && onScreen(s, sx, sy) {
			return 0, 0, 0, 0, false
		}
		return sx, sy, sz, in, ok
	})
	if !ok {
		return false
	}
	if !placePed(id, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z)) {
		return false
	}
	go func() {
		time.Sleep(1200 * time.Millisecond)
		act("goto", npcSnapshot(id), "", fmt.Sprintf("%.1f,%.1f,%.1f", p.X, p.Y, p.Z))
	}()
	docWrite("visit", firstNonEmpty(n.Name, npcName(id))+": stopped getting closer; brought the rest of the way (out of view, a checked spot on the same floor)")
	return true
}
