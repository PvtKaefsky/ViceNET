package main

import (
	"regexp"
	"strings"
	"time"
)

// Slow to start driving. Said to everyone, an order about the driving is answered by the driver first; a line dropped for being much like another's
// still has its ACTION carried out; and a car that doesn't move at all isn't taken for one at a red light.

// ---- a line that isn't said still does what it says

// needWords: what makes no sense without the words, or once more after somebody else.
var needWords = map[string]bool{"callambulance": true, "givenickname": true, "createhangoutquest": true}

// unsaidActs: the line to the player was dropped for being much the same as somebody else's; what comes with it is still done.
func unsaidActs(target, action, speech string) bool {
	a := strings.ToLower(strings.TrimSpace(action))
	return target == "player" && a != "" && a != "none" && !needWords[a] && !strings.HasSuffix(a, "hangout") && !soundsLikeDecline(speech)
}

// doUnsaid: their answer without the words.
func doUnsaid(n NPC, speaker, target string, chain int, action, speech string, params map[string]string, turn *SpeechTurn) {
	if turn.Cancelled() || !unsaidActs(target, action, speech) {
		return
	}
	if turn != nil && turn.CompanionActivity != nil { // (2.5.8) an Activities choice needs their answer heard: never without the words
		docWrite("activity", "[ACTIVITY] "+n.Name+"'s answer was dropped: "+turn.CompanionActivity.Activity+" not started")
		return
	}
	docWrite("action", n.Name+" does it without the words: "+action)
	runActionLLM(currentWorld(), npcSnapshot(speaker), action, params)
}

// ---- said to the group, about the driving: the driver answers first

var driveAskRe = regexp.MustCompile(`(?i)\b(drive|driving|drivin|the wheel|the gas|step on it|floor it|punch it|speed up|slow down|pull over|u-?turn|the (ping|pin|waypoint|gps))\b` +
	`|^\W*((ok|okay|aight|alright|yo|come on|c'mon|now|just|so|then|please|bro|man|guys|well|fuck|fuckin'?|fucking)\W+)*` +
	`(go|move|roll|hit it|head|let'?s (go|roll|move|ride|head|bounce|dip)|(take|get|bring) (us|me)|turn (left|right|around|here)|stop( the car| here)?|(follow|lose) (that|the|him|her|them|this|those))\b` +
	`|\b(dirige|dirija|dirigir|acelera|volante|encosta|para o carro|pisa fundo|leva a gente|me leva)\b|^\W*(vai|vamos|bora|anda|toca)\b`)

// driverFirst: who, with the driver at the front when the line is about the driving and calls nobody by name.
func driverFirst(who []string, driver, text string, named bool) []string {
	if driver == "" || named || !driveAskRe.MatchString(text) {
		return who
	}
	out := []string{driver}
	for _, id := range who {
		if id != driver {
			out = append(out, id)
		}
	}
	return out
}

// playersDriver: which of them drives the car the player sits in; "" for none.
func playersDriver(s *Snapshot, ids []string) string {
	for _, id := range ids {
		if drivesPlayer(s, id) {
			return id
		}
	}
	return ""
}

// ---- the car that never got going (trafficJam.next)
//
// Behind somebody in a car it's a queue: no 8 s then (jamAfter, and the light).

const (
	jamStart  = 8 * time.Second // standing where the drive began, not moved at all
	jamStartR = 1.5             // m: moved
)

// crewOnFoot: one of the player's people is outside, near the car: still getting in.
func crewOnFoot(s *Snapshot) bool {
	if s == nil {
		return false
	}
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && !p.Veh && !p.Dead && s.distToPlayer(p) < 15 {
			return true
		}
	}
	return false
}
