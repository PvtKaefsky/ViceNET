package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// (2.1.50) AimAt: someone pulls their gun and holds it on a person, to threaten them or to defend themselves,
// without firing (ViceNet.asi keeps the aim and drops it after the time). What follows:
//   - nobody opens fire on someone just for aiming: companions around the one aimed at (you, or one of them)
//     may answer the same way, gun on the aimer, with a line ("drop it");
//   - a person aimed at who has a gun may do the same back;
//   - the one aimed at gets shot or hit by the aimer: they go after the aimer at once (ViceNet.asi), and so do
//     the aimer's own guns;
//   - hostile visitors and ambushers aim first, say why they came, then open fire (aimThenAttack).

type aimRec struct {
	Target string // "player" or a ped id
	Until  time.Time
}

var (
	aimMu sync.Mutex
	aims  = map[string]aimRec{} // aimer ped id -> who they aim at
)

// aimingAt: who id is holding a gun on right now ("" for nobody).
func aimingAt(id string) string {
	aimMu.Lock()
	defer aimMu.Unlock()
	if a, ok := aims[id]; ok && time.Now().Before(a.Until) {
		return a.Target
	}
	return ""
}

// startAim: n holds their gun on target ("player" or a ped id) for secs; fireMs > 0: then they open fire.
func startAim(n NPC, target string, secs, fireMs int, respond bool) bool {
	s := currentWorld()
	if s == nil || n.ID == "" || target == "" || target == n.ID {
		return false
	}
	p, ok := s.ped(n.ID)
	if !ok || p.Dead || p.Veh || unconscious(p) {
		return false
	}
	if !(p.Armed || hasGameWeapon(n)) {
		return false
	}
	if isCompanionNPC(n) && (target == "player" || isCompanionID(target)) {
		return false // a companion never aims at you or another companion
	}
	t := target
	if t == "player" {
		t = noID
	}
	act("aim_at", n, t, fmt.Sprintf("%d,%d", secs, fireMs))
	aimMu.Lock()
	aims[n.ID] = aimRec{target, time.Now().Add(time.Duration(secs) * time.Second)}
	aimMu.Unlock()
	tn := playerName()
	if target != "player" {
		tn = npcName(target)
	}
	emitEvent("aim_at", map[string]any{"aimer": n.Name, "target": tn}, n.ID, target, EmitOpts{Text: n.Name + " is pointing a gun at " + tn + " (not firing)", Importance: 4})
	if respond {
		go aimResponses(n.ID, target)
	}
	go devBridgeAimCheck(n.Name, tn) // (2.1.51) a picture of it, when DevBridge is on
	return true
}

// aimResponses: the answer to a gun held on someone: their companions (or they themselves) draw on the aimer.
func aimResponses(aimer, target string) {
	time.Sleep(time.Duration(900+rand.Intn(900)) * time.Millisecond)
	s := currentWorld()
	if s == nil {
		return
	}
	ap, ok := s.ped(aimer)
	if !ok || ap.Dead {
		return
	}
	an := npcName(aimer)
	if isCompanionID(aimer) {
		an = npcName(aimer)
	}
	// the people on the target's side: your companions when it's you or one of them
	if target == "player" || isCompanionID(target) {
		drew := 0
		for _, c := range s.Peds {
			if drew >= 2 || !(c.Follower || c.Guard) || c.ID == target || c.ID == aimer || c.Dead || c.Veh || unconscious(c) {
				continue
			}
			if math.Hypot(c.X-ap.X, c.Y-ap.Y) > 35 || rand.Intn(100) >= 65 {
				continue
			}
			cn := npcSnapshot(c.ID)
			if startAim(cn, aimer, 25, 0, false) {
				drew++
				tn := playerName()
				if target != "player" {
					tn = npcName(target)
				}
				ev := an + " is pointing a gun at " + tn + ". You've drawn on them in return, your gun on " + an + ": not firing (unless they shoot). One short line at them (drop it, back off, don't even think about it)."
				go companionShout(c.ID, ev)
			}
		}
		return
	}
	// someone else aimed at: they may draw back, if they carry
	tp, ok := s.ped(target)
	if !ok || tp.Dead || tp.Veh || unconscious(tp) || rand.Intn(100) >= 50 {
		return
	}
	tn := npcSnapshot(target)
	if startAim(tn, aimer, 25, 0, false) {
		ev := an + " is pointing a gun at you. You've drawn yours on them: not firing (unless they shoot). One short line at them."
		go companionShout(target, ev)
	}
}

// companionShout: one quick line from id about ev (the combat model; nothing if they're busy talking).
func companionShout(id, ev string) {
	requestSpeak(P2Urgent, "aim-"+id, ev, 0, func(t *SpeechTurn) {
		if !claim(id) {
			return
		}
		defer release(id)
		w := currentWorld()
		if w == nil {
			return
		}
		q, ok := w.ped(id)
		if !ok || q.Dead || unconscious(q) {
			return
		}
		reactAs(w, q, ev, true)
	})
}

// aimThenAttack: a hostile visitor or ambusher holds their gun on the target, says their piece, then opens fire
// (about 7 s in, sooner if they get hurt). Without a gun they go straight for them; if the aim doesn't take,
// they attack anyway once the time's up.
func aimThenAttack(id, target string) {
	if _, ok := aggressorOf(id); !ok {
		markAggressor(id, target, "")
	}
	n := npcSnapshot(id)
	if n.ID == "" {
		n.ID = id
	}
	// (2.1.59) they open fire after they've said their piece (a couple of seconds after their line), not on a clock
	// that ran out before the line was even made; 25 s at most (the game side fires then anyway)
	fire := 25000
	since := time.Now()
	far := false
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(id); ok {
			tx, ty := s.Player.X, s.Player.Y
			if target != "player" {
				if q, ok := s.ped(target); ok {
					tx, ty = q.X, q.Y
				}
			}
			far = math.Hypot(p.X-tx, p.Y-ty) > 35 // too far to hold someone at gunpoint: they close in shooting
		}
	}
	if far || !startAim(n, target, 30, fire, true) {
		t := target
		if t == "player" {
			t = ""
		}
		act("attack", n, t, "")
		return
	}
	go func() {
		// (2.1.74) they open fire the moment their line is over (half a second after its last word), not 2-4 s
		// after it started, and not left out when the game's own threat reaction already had them "in a fight":
		// Tammy Ortiz's threat reaction counted as fighting, the attack was skipped, the game's fight ended 12 s
		// later, and she never did come at you.
		for t0 := time.Now(); time.Since(t0) < 23*time.Second; time.Sleep(200 * time.Millisecond) {
			if saidSince(id, since) {
				for w0 := time.Now(); time.Since(w0) < 15*time.Second && time.Now().Before(lineEndsAt(id)); {
					time.Sleep(150 * time.Millisecond)
				}
				time.Sleep(time.Duration(400+rand.Intn(400)) * time.Millisecond)
				break
			}
		}
		if s := currentWorld(); s != nil {
			if p, ok := s.ped(id); ok && !p.Dead && !p.Shoot {
				t := target
				if t == "player" {
					t = ""
				}
				act("attack", n, t, "")
			}
		}
	}()
}

// aimNote: what a person knows about guns being held on people around them right now.
func aimNote(speaker string) []string {
	aimMu.Lock()
	defer aimMu.Unlock()
	var out []string
	for a, r := range aims {
		if time.Now().After(r.Until) {
			delete(aims, a)
			continue
		}
		tn := playerName()
		if r.Target != "player" {
			tn = npcName(r.Target)
		}
		switch {
		case a == speaker:
			out = append(out, "You're holding your gun on "+tn+" right now (not firing unless they make you).")
		case r.Target == speaker:
			out = append(out, npcName(a)+" is pointing a gun at YOU right now.")
		default:
			out = append(out, npcName(a)+" is pointing a gun at "+tn+" right now (not firing yet).")
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

var _ = strings.TrimSpace

// saidSince (2.1.59): id has said a line since t.
func saidSince(id string, t time.Time) bool {
	for _, d := range lastDLines(20) {
		if d.SpeakerID == id && d.Time.After(t) {
			return true
		}
	}
	return false
}
