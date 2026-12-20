package main

import (
	"fmt"
	"math"
	"time"
)

// (2.1.78) Talking to someone who's a way off, out of a fight: the speaker walks over to them first (runs when
// they're more than 20 m off, or it's urgent) and starts talking once they're there (within 3.5 m, or after
// 15 s at most). Not on the phone, not to themselves, not in a car (either of them), not in a fight, and not
// across more than 60 m (that's a shout, not a walk). A companion is held from following you while they walk
// over, and goes back to it once they're there.
func walkOverToTalk(speaker, target string) {
	if target == "" || target == "self" || target == "phone" || speaker == target {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	p, ok := s.ped(speaker)
	if !ok || p.Dead || p.Veh || p.Combat || p.Shoot || p.Flee || unconscious(p) || aimingAt(speaker) != "" {
		return
	}
	pos := func(w *Snapshot) (float64, float64, float64, bool) {
		if target == "player" {
			return w.Player.X, w.Player.Y, w.Player.Z, !w.Player.Veh
		}
		t, ok := w.ped(target)
		return t.X, t.Y, t.Z, ok && !t.Dead && !t.Veh
	}
	tx, ty, tz, ok := pos(s)
	if !ok {
		return
	}
	// (2.1.78) not when they're together: the people they're with ("Who they're with"), the same crew, or you
	// and your companions (a companion talking to you or to another companion)
	if target == "player" {
		if isCompanionID(speaker) {
			return
		}
	} else {
		if isTogether(speaker, target) || (isCompanionID(speaker) && isCompanionID(target)) {
			return
		}
		if t, ok := s.ped(target); ok && crewPair(p, t) {
			return
		}
	}
	d := dist(p.X, p.Y, p.Z, tx, ty, tz)
	if d <= 5 || d > 60 {
		return
	}
	run := d > 20 || talkUrgent(speaker)
	if hasPackage(speaker, TalkPackage) {
		unregisterPackage(speaker, TalkPackage) // its stop-and-face would cancel the walk; it's put back on arrival
	}
	comp := isCompanionID(speaker)
	if comp {
		sendCmd("ACT", "busy", speaker, noID, "20000,100")
		defer sendCmd("ACT", "unbusy", speaker, noID, "")
	}
	how := "walks"
	if run {
		how = "runs"
	}
	docWrite("turn", fmt.Sprintf("%s %s over to %s (%.0f m) to talk", npcName(speaker), how, npcName(target), d))
	var lastGo time.Time
	for t0 := time.Now(); time.Since(t0) < 15*time.Second; time.Sleep(400 * time.Millisecond) {
		w := currentWorld()
		if w == nil {
			continue
		}
		q, ok1 := w.ped(speaker)
		tx, ty, tz, ok2 := pos(w)
		if !ok1 || !ok2 || q.Dead || q.Combat || q.Veh {
			return
		}
		dd := dist(q.X, q.Y, q.Z, tx, ty, tz)
		if dd <= 3.5 {
			return
		}
		if time.Since(lastGo) > 2*time.Second { // they may move: the spot is taken again
			lastGo = time.Now()
			// stop 2 m short of them, on the speaker's side
			k := 2 / math.Max(dd, 0.1)
			arg := fmt.Sprintf("%.1f,%.1f,%.1f", tx+(q.X-tx)*k, ty+(q.Y-ty)*k, tz)
			if run && dd > 8 {
				arg += ",run"
			}
			sendCmd("ACT", "goto", speaker, noID, arg)
		}
	}
}
