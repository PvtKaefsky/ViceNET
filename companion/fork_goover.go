package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	goOverStallS = 10
	goOverLimitS = 180
	goOverRoamM  = 3.0
	goOverOrderS = 60
)

// goOverWay follows how someone gets on with a GoOver errand, from its start.
type goOverWay struct {
	key, id     string
	comp        bool
	since       time.Time
	detour      time.Time
	order       time.Time
	timers      map[string]time.Time
	best        float64
	at          [3]float64
	still, secs int
	left        int
}

func newGoOverWay(key, id string) *goOverWay {
	n := npcSnapshot(key)
	return &goOverWay{key: key, id: id, comp: n.Following || n.Guard, since: time.Now(), detour: n.DetourUntil, timers: goOverTimers(id), best: math.Inf(1)}
}

func goOverTimers(id string) map[string]time.Time {
	out := map[string]time.Time{}
	for _, p := range packageList(id) {
		if p.Name != TalkPackage {
			out[p.Name] = p.RemoveAt
		}
	}
	return out
}

// second counts one second of play with the person at p, d metres from the target, and returns why they give up, or
// "". They get on while they come a metre closer than ever before or get goOverRoamM away from where they last did.
// While held they never give up.
func (w *goOverWay) second(p Ped, d float64, held bool) string {
	w.secs++
	w.still++
	if held || d < w.best-1 || math.Hypot(math.Hypot(p.X-w.at[0], p.Y-w.at[1]), p.Z-w.at[2]) > goOverRoamM {
		w.best, w.at, w.still = min(w.best, d), [3]float64{p.X, p.Y, p.Z}, 0
	}
	switch {
	case held:
		return ""
	case w.still >= goOverStallS:
		return fmt.Sprintf("no closer for %d s", w.still)
	case w.secs >= goOverLimitS:
		return fmt.Sprintf("not there after %d s", w.secs)
	}
	return ""
}

// replaced reports whether the errand is over for another reason: a newer order, a wait, a ride, or the detour ended.
// After an order that brings a companion to the player, or one they carry out on the spot, it notes in left how many
// seconds of play remain until they follow the player again.
func (w *goOverWay) replaced() bool {
	n := npcSnapshot(w.key)
	if n.Waiting || (n.Following || n.Guard) != w.comp || !n.DetourUntil.Equal(w.detour) || carFollowing(w.key) || inRide(w.id) {
		return true
	}
	for name, at := range goOverTimers(w.id) {
		if at.After(w.timers[name]) {
			return true
		}
	}
	doneMu.Lock()
	defer doneMu.Unlock()
	for _, a := range doneActs[w.key] {
		if a.At.After(w.since) && a.Name != "GoOver" && !strings.HasPrefix(a.Name, "Set") {
			d := actionByName(a.Name)
			switch {
			case d == nil:
			case w.comp && !a.At.After(w.order):
			case w.comp && inList([]string{"ApproachPlayer", "FollowOnFoot"}, a.Name):
				w.order, w.left = a.At, 0
			case w.comp && (inList([]string{"Emotes", "Fear & fight"}, d.Category) || inList([]string{"StopEmote", "Wait", "StandDown"}, a.Name)):
				w.order, w.left = a.At, goOverOrderS
			case inList([]string{"Movement", "Companion", "Combat", "Rides", "Crime", "Emotes", "Fear & fight"}, d.Category):
				return true
			}
		}
	}
	return false
}

// over is called once a second while the person at p is not there yet, d metres from the target. It reports whether the
// errand is over. Someone who can't get there stops, and a companion follows the player again and says so. A companion
// given another order follows again without a line.
func (w *goOverWay) over(p Ped, label string, d float64) bool {
	if w.replaced() {
		return true
	}
	if !gameActive() {
		return false
	}
	held := p.Aimg || p.Mel || p.Shoot || p.Flee || p.Ragdoll || p.Down || time.Now().Before(lineEndsAt(w.id))
	if !w.order.IsZero() {
		if w.left--; w.left >= 0 || held {
			return false
		}
		endDetour(w.key, w.id, "given another order")
		unregisterPackage(w.id, BusyPackage)
		return true
	}
	why := w.second(p, d, held)
	if why == "" {
		return false
	}
	if !math.IsInf(w.best, 1) {
		why += fmt.Sprintf(", %.0f m short", w.best)
	}
	why = fmt.Sprintf("couldn't get to %s (%s)", label, why)
	if !w.comp {
		sendCmd("ACT", "stand", w.id, noID, "")
		docWrite("action", npcName(w.id)+" "+why)
		return true
	}
	endDetour(w.key, w.id, why)
	unregisterPackage(w.id, BusyPackage)
	trig := fmt.Sprintf("(You set out for %s and found no way to get there. You give up and go back to %s. Tell %s so in one short line.)", label, playerName(), playerName())
	requestSpeak(P2Urgent, "go-over-"+w.id, trig, 0, func(ts *SpeechTurn) { npcRespondT(w.id, "player", trig, 1, ts) })
	return true
}
