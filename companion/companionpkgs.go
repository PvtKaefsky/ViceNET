package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Companion packages (1.26). Following, being a bodyguard, waiting, stepping out of the car, a local detour
// and "busy with something else" are packages (SkyrimNet's package system), not one-off actions: the actions
// (FollowPlayer, BecomeCompanion, WaitHere, StepOutOfCar...) only apply or remove them. The highest-priority
// package decides what the person does; while one above the follow package is on, a follower is free within
// the leash (follower_leash_m, 100 m) and isn't pulled back to the player's side or out of a car.

const (
	FollowPackage    = "ViceNet_FollowPackage"
	BodyguardPackage = "ViceNet_BodyguardPackage"
	WaitPackage      = "ViceNet_WaitPackage"
	BusyPackage      = "ViceNet_BusyPackage"
	StepOutPackage   = "ViceNet_StepOutPackage"
	DetourPackage    = "ViceNet_DetourPackage"
)

func init() {
	pkgDescs[FollowPackage] = "[FOLLOWING] you go where the player goes and ride along with them"
	pkgDescs[BodyguardPackage] = "[HANGING OUT] you're spending time with the player: you stick together, ride along, and have each other's back if trouble starts"
	pkgDescs[WaitPackage] = "[WAITING] the player asked you to wait here: you stay put until they call you or come back"
	pkgDescs[BusyPackage] = "[BUSY] doing something of your own nearby; you're still with the player and rejoin them after"
	pkgDescs[StepOutPackage] = "[STEPPED OUT] standing outside the player's car; you get back in when they're ready to go"
	pkgDescs[DetourPackage] = "[DETOUR] off doing something nearby for a moment; you come back to the player after"
}

// companionPackages: apply or remove the follow / bodyguard package with the follower state.
var compPkgMu sync.Mutex // (2.5.3) one switch at a time: two at once could leave neither package on (and let them go)

func companionPackages(id string, on, guard bool) {
	compPkgMu.Lock()
	defer compPkgMu.Unlock()
	if !on {
		for _, p := range []string{FollowPackage, BodyguardPackage, WaitPackage, BusyPackage, StepOutPackage, DetourPackage} {
			unregisterPackage(id, p)
		}
		return
	}
	// (2.5.3) the new one first: taking the old one off then isn't "stopped following" (switching the companion
	// script between bodyguard and plain follow let them go)
	if guard {
		registerPackage(id, BodyguardPackage, 25, 0, true, "none", "player", "builtin")
		unregisterPackage(id, FollowPackage)
	} else {
		registerPackage(id, FollowPackage, 20, 0, true, "none", "player", "builtin")
		unregisterPackage(id, BodyguardPackage)
	}
}

// busyActs: game actions that take a follower over (anything but following itself, talking and fighting).
var busyActs = map[string]time.Duration{
	"goto": 5 * time.Minute, "drive_to": 8 * time.Minute, "sit": 4 * time.Minute, "seat_near": 4 * time.Minute,
	"use_near": 3 * time.Minute, "scenario": 2 * time.Minute, "take_car": 5 * time.Minute, "jack_car": 5 * time.Minute,
	"ride_in": 8 * time.Minute, "drive_car": 8 * time.Minute, "tail": 5 * time.Minute, "leave_vehicle": 2 * time.Minute,
	"stand": time.Minute,
}

// followerTakenOver: called for every game action; a follower or bodyguard doing one of the above gets the
// busy package (above following) for its duration, so the follow loop leaves them alone within the leash.
func followerTakenOver(game string, n NPC, target, arg string) {
	d, ok := busyActs[game]
	if !ok || !(n.Following || n.Guard) || game == "scenario" && handHeldNow() == n.ID { // hand in hand a standing emote is left out (the plugin): not busy
		return
	}
	if game == "scenario" {
		if i := strings.LastIndex(arg, ":"); i >= 0 {
			if ms, err := strconv.Atoi(arg[i+1:]); err == nil && ms > 0 {
				d = time.Duration(ms)*time.Millisecond + 10*time.Second
			}
		}
	}
	leash := C().FollowerLeashM
	if leash <= 0 {
		leash = 100
	}
	sendCmd("ACT", "busy", n.ID, noID, fmt.Sprintf("%d,%d", d.Milliseconds(), leash))
	registerPackage(n.ID, BusyPackage, 40, 0, false, "none", "", game)
	scheduleRemoval(n.ID, BusyPackage, d)
}

var oursMarked = map[string]time.Time{}

// (2.0.34) a fight going on (or just over): nobody is moved to you then. A bodyguard chasing the shooters (or
// the cops) 100 m off is doing their job; bringing them back behind you mid-shootout was the "kept teleporting".
var (
	fightMu      sync.Mutex
	fightSeenAt  = map[string]time.Time{}
	playerFought time.Time
)

func noteFights(s *Snapshot) {
	fightMu.Lock()
	defer fightMu.Unlock()
	if s.Player.Combat || s.Player.Shooting || s.Player.Wanted > 0 {
		playerFought = time.Now()
	}
	for _, p := range s.Peds {
		if p.Combat || p.Shoot || p.Aimg {
			fightSeenAt[p.ID] = time.Now()
		}
	}
	if len(fightSeenAt) > 500 {
		for k, t := range fightSeenAt {
			if time.Since(t) > 2*time.Minute {
				delete(fightSeenAt, k)
			}
		}
	}
}

// fightingNow: the player or this ped is in a fight, wanted, or was in the last 45 s.
func fightingNow(s *Snapshot, id string) bool {
	if s != nil && (s.Player.Combat || s.Player.Shooting || s.Player.Wanted > 0) {
		return true
	}
	fightMu.Lock()
	defer fightMu.Unlock()
	return time.Since(playerFought) < 45*time.Second || time.Since(fightSeenAt[id]) < 45*time.Second
}

// syncCompanionPackages: the packages follow the game (a follower made elsewhere, one lost or dismissed).
func syncCompanionPackages(s *Snapshot) {
	if s == nil {
		return
	}
	noteFights(s)
	endStepOutWhenBackIn(s)   // (2.5.9)
	switchCompanionScripts(s) // (2.0.57) bodyguard or plain follow, as Settings says
	for _, p := range s.Peds {
		if p.Dead {
			continue
		}
		// (2.0.31) one of ViceNet's people at the wheel close to the player: ViceNet.asi is reminded they're
		// "ours", so the player hops in beside them instead of pulling them out (that list overflowed on busy
		// nights and getting into their car was a carjacking again)
		if p.Veh && p.Drv && s.distToPlayer(p) < 25 && time.Since(oursMarked[p.ID]) > 20*time.Second {
			if n := npcSnapshot(p.ID); n.VNID != "" || n.Following || n.Guard || n.Persistent {
				oursMarked[p.ID] = time.Now()
				sendCmd("ACT", "keep", p.ID, noID, "")
			}
		}
		// (2.0.55) no catch-up teleport for a companion on foot any more (the 2.0.33 "over 100 m behind for 8 s:
		// brought up behind you"): ViceNet.asi has them run, then sprint, to you instead
		switch {
		case p.Guard && !hasPackage(p.ID, BodyguardPackage) && npcSnapshot(p.ID).Guard:
			companionPackages(p.ID, true, true)
		case p.Follower && !p.Guard && !hasPackage(p.ID, FollowPackage) && npcSnapshot(p.ID).Following:
			companionPackages(p.ID, true, false)
		case (p.Follower || p.Guard) && !npcSnapshot(p.ID).Following && !npcSnapshot(p.ID).Guard && followSettled(p.ID):
			// (1.31) dismissed, but the game still has them as a follower: tell it again
			sendCmd("ACT", "stop_following", p.ID, noID, "")
			followMu.Lock()
			followChanged[p.ID] = time.Now()
			followMu.Unlock()
		case !p.Follower && !p.Guard && (hasPackage(p.ID, FollowPackage) || hasPackage(p.ID, BodyguardPackage)) && followSettled(p.ID):
			// (2.0.31) the game lost them as a follower (a talk scene, a task) while they're still a companion:
			// they're told to follow again, not dropped; only someone dismissed loses the packages
			if n := npcSnapshot(p.ID); n.Following || n.Guard {
				sendCmd("ACT", map[bool]string{true: "follow", false: companionCmd()}[n.Captive], p.ID, noID, "")
				followMu.Lock()
				followChanged[p.ID] = time.Now()
				followMu.Unlock()
			} else {
				docWrite("follow", npcName(p.ID)+" is no longer your companion: "+followLost(p))
				companionPackages(p.ID, false, false)
			}
		}
	}
}

// onPackageRemoved: a package taken off by hand (dashboard, API) ends what it stands for in the game.
func onPackageRemoved(actor, name string) {
	switch name {
	case FollowPackage, BodyguardPackage:
		// (1.31) removed by hand (dashboard, API): they stop following / guarding for real. (2.5.3) Not when the
		// other of the two is on them now (the bodyguard / plain follow switch).
		if hasPackage(actor, FollowPackage) || hasPackage(actor, BodyguardPackage) {
			break
		}
		if n := npcSnapshot(actor); n.Following || n.Guard {
			sendCmd("ACT", "stop_following", actor, noID, "")
			setFollowing(actor, false, false)
			markDismissed(actor)
			publish("action", n.Name, n.Name+" stopped following (package removed)", nil)
		}
	case StepOutPackage:
		// (2.5.9) they're already back in a car (at its wheel, even: Take the Wheel, a ride), or another order or
		// ride took them since: nothing to undo. Santiago, driving, was told "get back in" when his 2 minutes of
		// stepping out ran out, climbed out of the driver's seat into the passenger's and left the car driverless.
		if stepOutQuiet(actor) || inAnyVehicleNow(actor) {
			break
		}
		sendCmd("ACT", "unbusy", actor, noID, "")
		sendCmd("ACT", "enter_vehicle", actor, noID, "")
	case BusyPackage, DetourPackage:
		sendCmd("ACT", "unbusy", actor, noID, "")
	case WaitPackage:
		if n := npcSnapshot(actor); n.Waiting {
			sendCmd("ACT", "unbusy", actor, noID, "")
			sendCmd("ACT", "come_along", actor, noID, "")
			withNPC(actor, func(x *NPC) { x.Waiting = false })
		}
	}
}

// followSettled: their follower state hasn't changed in the last few seconds.
func followSettled(id string) bool {
	followMu.Lock()
	defer followMu.Unlock()
	t, ok := followChanged[id]
	return ok && time.Since(t) > 4*time.Second
}

// placePed (2.0.47): every "place" (moving someone on foot straight to a spot) goes through here. Your companions
// are moved at most once every 4 minutes, whatever asks for it (the catch-up, a visit, a recall): they were being
// popped next to you over and over. Others aren't limited. false when it was held back.
var (
	placeMu      sync.Mutex
	placeLast    = map[string]time.Time{}
	placeHeldLog = map[string]time.Time{}
)

func placePed(id, at string) bool {
	n := npcSnapshot(id)
	comp := n.Following || n.Guard
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(id); ok && (p.Follower || p.Guard) {
			comp = true
		}
	}
	if comp {
		placeMu.Lock()
		last := placeLast[id]
		if time.Since(last) < 4*time.Minute {
			quiet := time.Since(placeHeldLog[id]) < time.Minute
			placeHeldLog[id] = time.Now()
			placeMu.Unlock()
			if quiet {
				return false
			}
			docWrite("follow", fmt.Sprintf("%s: not moved (your companion was last moved %.0f s ago; at most once every 4 minutes)", npcName(id), time.Since(last).Seconds()))
			return false
		}
		placeLast[id] = time.Now()
		placeMu.Unlock()
		docWrite("follow", npcName(id)+": moved to you (companion; next move allowed in 4 minutes)")
	}
	sendCmd("ACT", "place", id, noID, at)
	return true
}

// ---- (2.5.9) stepping out of the car ends when they're back in

var (
	stepOutQuietMu sync.Mutex
	stepOutQuietAt = map[string]time.Time{}
)

// dropStepOutQuietly: the step-out package goes without its "get back in" (another order or a ride has them).
func dropStepOutQuietly(actor string) {
	if !hasPackage(actor, StepOutPackage) {
		return
	}
	stepOutQuietMu.Lock()
	stepOutQuietAt[pkgActor(actor)] = time.Now()
	stepOutQuietMu.Unlock()
	unregisterPackage(actor, StepOutPackage)
}

func stepOutQuiet(actor string) bool {
	stepOutQuietMu.Lock()
	defer stepOutQuietMu.Unlock()
	t, ok := stepOutQuietAt[pkgActor(actor)]
	delete(stepOutQuietAt, pkgActor(actor))
	return ok && time.Since(t) < 5*time.Second
}

func inAnyVehicleNow(actor string) bool {
	s := currentWorld()
	if s == nil {
		return false
	}
	p, ok := s.ped(pkgActor(actor))
	return ok && p.Veh
}

// endStepOutWhenBackIn: someone who stepped out and is sitting in a car again (8 s after stepping out, so the
// getting-out itself isn't taken for it) has the package taken off, quietly: they're back in.
func endStepOutWhenBackIn(s *Snapshot) {
	for _, p := range s.Peds {
		if !p.Veh || p.Dead {
			continue
		}
		if pk := packageOf(p.ID, StepOutPackage); pk != nil && time.Since(pk.Added) > 8*time.Second {
			dropStepOutQuietly(p.ID)
		}
	}
}
