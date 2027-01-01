package main

import (
	"regexp"
	"sync"
	"time"
)

// An action waits for the end of the spoken answer, which can be 20 s and more. An order to the one driving you that's plain by itself (stop, faster,
// slower) is carried out as you say it; the same action coming with their answer then has nothing left to do.

const wheelLateFor = 60 * time.Second

type wheelDone struct {
	act string
	at  time.Time
}

var (
	wheelDidMu sync.Mutex
	wheelDid   = map[string]wheelDone{} // driver key -> the order carried out last

	// with somebody after you
	runAskRe = regexp.MustCompile(`(?i)^\W*(run|go|drive|move)\b.{0,14}$|\bget (us|me) (the (fuck|hell) )?(out|away)\b|\blose (them|em|'em|him|the cops)\b`)
)

// wheelSaid: a line of the player's, before anyone answers it. target: who it was said to ("" or the group: everyone).
func wheelSaid(said, target string) {
	s := currentWorld()
	if s == nil || !s.Player.Veh || s.Player.Drv {
		return
	}
	toDriver := target == "" || target == noID || target == groupTarget || drivesPlayer(s, target)
	noteCarLine(said, toDriver) // floorhold.go
	for _, p := range s.Peds {
		if !drivesPlayer(s, p.ID) || target != "" && target != noID && target != groupTarget && target != p.ID {
			continue
		}
		n := npcSnapshot(p.ID)
		if !isCompanionNPC(n) { // somebody else's car: they decide
			return
		}
		act := wheelAsked(said, "")
		if act == "" && inDanger(s) && runAskRe.MatchString(said) && !askNotRe.MatchString(said) {
			act = "DriveFaster"
		}
		if act == "" && swapSaid(said) { // wheelswap.go
			act = "GiveWheel"
		}
		if act != "GiveWheel" && act != "PullOver" && act != "DriveFaster" && act != "DriveSlower" && act != "IgnoreLights" && act != "ObeyLights" && act != "FloorIt" {
			return
		}
		done := wheelDone{act, time.Now()}
		wheelDidMu.Lock()
		wheelDid[n.Key] = done
		wheelDidMu.Unlock()
		if !gameTakesOrders() {
			go wheelOnceRunning(n, done, gameTakesOrders)
			return
		}
		docWrite("ride", n.Name+" does it at once ("+act+"): "+truncate(said, 60))
		wheelAct(n, act)
		return
	}
}

// The menu you say it in pauses the game, and nothing is sent to a paused game (sendCmd): the order waits for the game to go on.
func gameTakesOrders() bool {
	st := gameState()
	return st != "paused" && st != "in the background"
}

const wheelWaitFor = 30 * time.Second

// wheelOnceRunning: false: another order came meanwhile, or the game stayed paused (then the answer's action counts again).
func wheelOnceRunning(n NPC, done wheelDone, running func() bool) bool {
	for !running() {
		if time.Since(done.at) > wheelWaitFor {
			wheelDidMu.Lock()
			if wheelDid[n.Key] == done {
				delete(wheelDid, n.Key)
			}
			wheelDidMu.Unlock()
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	wheelDidMu.Lock()
	same := wheelDid[n.Key] == done
	wheelDidMu.Unlock()
	if !same {
		return false
	}
	docWrite("ride", n.Name+" does it now the game goes on ("+done.act+")")
	wheelAct(n, done.act)
	return true
}

func wheelAct(n NPC, act string) string {
	switch act {
	case "GiveWheel":
		return swapNow(n)
	case "PullOver":
		return rideMode(n, "stay")
	case "DriveFaster":
		return ridePace(n, 1)
	case "FloorIt":
		return rideFloor(n)
	case "IgnoreLights", "ObeyLights":
		return rideLights(n, act == "IgnoreLights")
	}
	return ridePace(n, -1)
}

// wheelLate: the action from an answer. Done when you said it: nothing more, whatever has been asked for since.
func wheelLate(n NPC, act string) string {
	wheelDidMu.Lock()
	d := wheelDid[n.Key]
	wheelDidMu.Unlock()
	if d.act == "FloorIt" && act == "DriveFaster" { // the answer's word for the same
		d.act = act
	}
	if d.act == act && time.Since(d.at) < wheelLateFor {
		return map[string]string{"PullOver": n.Name + " pulls over", "DriveFaster": n.Name + " drives faster", "DriveSlower": n.Name + " slows down",
			"IgnoreLights": n.Name + lightsWord(true), "ObeyLights": n.Name + lightsWord(false), "FloorIt": n.Name + floorWord}[act]
	}
	return wheelAct(n, act)
}

var playerLineRe = regexp.MustCompile(`(?s)(?:says|whispers) to you: "(.*)"`)

// playerJustSaid: the player's line they're answering, "" when it isn't one.
func playerJustSaid(trigger string) string {
	if m := playerLineRe.FindStringSubmatch(trigger); m != nil {
		return m[1]
	}
	return ""
}
