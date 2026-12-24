package main

import (
	"fmt"
	"math"
	"sync"
	"time"
)

const (
	roadStill   = 2 * time.Second
	roadAgain   = 5 * time.Second
	roadTries   = 3
	roadSameM   = 0.5
	roadSpotM   = 40.0
	roadTalkM   = 10.0
	roadStepM   = 25.0
	roadTalkAge = 10 * time.Minute
)

// roadStand is one place where a person stands: the last footing the game named there, how often they were sent off it
// and when they may be sent again.
type roadStand struct {
	x, y, z float64
	foot    string
	due     time.Time
	tries   int
	asking  bool
}

func (st *roadStand) here(p Ped) bool {
	return !p.Veh && dist(p.X, p.Y, p.Z, st.x, st.y, st.z) <= roadSameM
}

var (
	roadMu     sync.Mutex
	roadStands = map[string]*roadStand{}
)

// clearRoad sends the people ViceNET left standing on a road to the nearest safe spot. It runs on every snapshot, counts
// time by the snapshots' own clock and asks the game for the spot in the background.
func clearRoad(cur *Snapshot) {
	if !gameActive() {
		return
	}
	roadMu.Lock()
	defer roadMu.Unlock()
	stands := make(map[string]*roadStand, len(cur.Peds))
	for _, p := range cur.Peds {
		if !p.Human || p.Veh {
			continue
		}
		st := roadStands[p.ID]
		if st == nil || !st.here(p) {
			st = &roadStand{x: p.X, y: p.Y, z: p.Z, due: cur.At.Add(roadStill)}
		}
		stands[p.ID] = st
		if p.Foot != "" {
			st.foot = p.Foot
		}
		if p.Mv != "still" {
			if again := cur.At.Add(roadStill); again.After(st.due) {
				st.due = again
			}
			continue
		}
		if st.foot != "road" || st.asking || st.tries >= roadTries || cur.At.Before(st.due) || !leftOnRoad(cur, p) {
			continue
		}
		st.tries++
		st.asking = true
		go st.sendOff(p)
	}
	roadStands = stands
}

// sendOff asks the game for a safe spot near p and sends them there, where they still stand in the same place by then and
// may still be sent.
func (st *roadStand) sendOff(p Ped) {
	x, y, z, inter, ok := pedSafeSpot(p.X, p.Y, p.Z)
	s := currentWorld()
	roadMu.Lock()
	st.asking = false
	if s != nil {
		st.due = s.At.Add(roadAgain)
	}
	roadMu.Unlock()
	if s == nil || !ok || inter != 0 || math.Hypot(x-p.X, y-p.Y) > roadSpotM {
		return
	}
	now, near := s.ped(p.ID)
	if !near || now.Mv != "still" || !st.here(now) || !leftOnRoad(s, now) {
		return
	}
	dropTalk(p.ID)
	sendCmd("ACT", "goto", p.ID, noID, fmt.Sprintf("%.1f,%.1f,%.1f,run", x, y, z))
	logf("%s steps off the road", npcSnapshot(p.ID).Name)
}

// leftOnRoad reports whether ViceNET is why p stands where they do, and nothing else holds or protects them.
func leftOnRoad(s *Snapshot, p Ped) bool {
	if s.Player.Wanted > 0 || s.Player.Aim == p.ID || p.Prot || p.Dead || p.Combat || p.Shoot || p.Mel || p.Flee || p.Cow ||
		p.Stun || p.Aimg || p.Scen || unconscious(p) || hasPackage(p.ID, InteractionPackage) || inRide(p.ID) {
		return false
	}
	n := npcSnapshot(p.ID)
	if _, works := employeeStays(n); works || n.Captive || leadNameOf(&n) != "" || customerOf(p.ID) != nil || inQuestStep(n.VNID) {
		return false
	}
	if isCompanionNPC(n) || p.Follower || p.Guard {
		return toldToStay(s, p)
	}
	return talkOver(s, p)
}

// toldToStay reports whether a companion waits, stepped out of the player's car for a while, or was told to get out and has
// not followed again or gone on an errand since. The packages of a step out and of a car exit can outlast both in the game,
// which ends a step out once the player leaves the car or is more than roadStepM away.
func toldToStay(s *Snapshot, p Ped) bool {
	gotOut, detour := false, ""
	for _, k := range packageList(p.ID) {
		switch k.Name {
		case WaitPackage:
			return true
		case StepOutPackage:
			if s.Player.Veh && s.distToPlayer(p) <= roadStepM {
				return true
			}
		case BusyPackage:
			gotOut = k.Source == "leave_vehicle"
		case DetourPackage:
			detour = k.Source
		}
	}
	return gotOut && (detour == "LeaveVehicle" || detour == "" && s.Player.Veh)
}

// talkOver reports whether p talked with the player lately and that talk has ended, or the player is too far away for it.
func talkOver(s *Snapshot, p Ped) bool {
	since := s.At.Sub(lastTalk(p.ID))
	if since > roadTalkAge || hasPackage(p.ID, TalkPackage) {
		return false
	}
	return s.distToPlayer(p) > roadTalkM || since >= talkToPlayerHold && !hasPackage(p.ID, TalkToPlayerPackage)
}

// lastTalk returns the time of the last line between the player and id face to face, zero where there is none.
func lastTalk(id string) time.Time {
	dlgMu.Lock()
	defer dlgMu.Unlock()
	for i := len(dlg) - 1; i >= 0; i-- {
		if d := dlg[i]; d.SpeakerID == "player" && d.TargetID == id || d.SpeakerID == id && d.TargetID == "player" {
			return d.Time
		}
	}
	return time.Time{}
}
