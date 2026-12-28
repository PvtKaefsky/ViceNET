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
	if p.Combat || p.Speed > 2 || n.Deceased {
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
		if e.Veh {
			sendCmd("ACT", "leave_vehicle", id, noID, "")
			return false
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
