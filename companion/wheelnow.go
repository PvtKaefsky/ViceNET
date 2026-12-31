package main

import (
	"math"
	"strings"
	"sync"
	"time"
)

// "You drive", said to a companion, counts by itself, whatever becomes of the answer: they are the driver for now (E picks them; the places kept for
// good aren't touched), and they go to the wheel of the standing car at once. Whoever sits there changes seats with them (the plugin's wheelAhead,
// passengerkey.h). While it moves: once it stands.

const (
	wheelNowKeeps = 30 * time.Minute
	wheelNowWaits = 90 * time.Second
)

var (
	wheelNowMu  sync.Mutex
	wheelNowKey string
	wheelNowAt  time.Time
)

func setWheelNow(key string) {
	wheelNowMu.Lock()
	wheelNowKey, wheelNowAt = key, time.Now()
	wheelNowMu.Unlock()
}

// wheelNow: who was told to drive for now, "" for nobody.
func wheelNow() string {
	wheelNowMu.Lock()
	defer wheelNowMu.Unlock()
	if wheelNowKey == "" || time.Since(wheelNowAt) > wheelNowKeeps {
		return ""
	}
	return wheelNowKey
}

// wheelNowOver: they were given another place since.
func wheelNowOver(key string) {
	wheelNowMu.Lock()
	if wheelNowKey == key {
		wheelNowKey = ""
	}
	wheelNowMu.Unlock()
}

// wheelNowOrder: what to send for it now. car: "" is the one they sit in. wait: it moves, or there is nothing to do yet.
func wheelNowOrder(n NPC, s *Snapshot) (car string, wait, ok bool) {
	p, in := s.ped(n.ID)
	if !in || p.Dead || p.Down || p.Drv || s.Player.Drv {
		return "", false, false
	}
	if p.Veh {
		if s.Player.Veh && !p.Inpv {
			return "", false, false // each in a car of their own
		}
		return "", p.Vs > 1, true
	}
	if !s.Player.Veh {
		car = theirCarNear(p, n, s)
		return car, false, car != ""
	}
	car = playerVehEnt(s)
	for _, v := range s.Vehs {
		if v.ID == car && car != "" {
			return car, v.Speed > 1, math.Hypot(v.X-p.X, v.Y-p.Y) < 40
		}
	}
	return "", false, false
}

func driveNow(key string) {
	n := npcSnapshot(key)
	if n.Key == "" || !isCompanionNPC(n) {
		return
	}
	setWheelNow(n.Key)
	sendCarSeats()
	docWrite("companion", n.Name+" is told to drive: the driver of your car for now")
	go func() {
		told := false
		for end := time.Now().Add(wheelNowWaits); time.Now().Before(end) && wheelNow() == n.Key; time.Sleep(500 * time.Millisecond) {
			s := currentWorld()
			if s == nil {
				return
			}
			car, wait, ok := wheelNowOrder(npcSnapshot(n.Key), s)
			if !ok {
				return
			}
			if wait {
				if !told {
					told = true
					uiHintMsg(n.Name + " takes the wheel when the car stops")
				}
				continue
			}
			endRidesBut(n.Key)
			sendCmd("ACT", "my_wheel", n.ID, firstNonEmpty(car, noID), "")
			return
		}
	}()
}

// endRidesBut: whoever else was driving you isn't any more.
func endRidesBut(key string) {
	rideMu.Lock()
	defer rideMu.Unlock()
	for k, r := range rides {
		if k != key && r != nil && r.Passenger == "player" {
			r.State = "failed"
		}
	}
}

// saidDriveNow: this part of the player's line gives them the wheel of his car, now.
func saidDriveNow(part string) bool {
	return !strings.Contains(part, "?") && driveMineAsked(part, "")
}
