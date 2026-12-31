package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// (2.1.40) In a fight, all talk is about the fight. "A fight around you" is: you fighting or shooting, one of
// your companions in a fight, or gunshots within 80 m; it lasts 20 s after the last of those.
//   - Everyone's prompt says so, and what they say stays on the fight (or close to it): no small talk, plans for
//     later, or old topics.
//   - The Game Master starts no scenes or check-ins and Agency lines nothing up while it lasts.
//   - A scene already playing stops when a fight starts, or when one of the two gets hurt, knocked down or hit
//     by a car (they react to that instead of finishing their lines).
var (
	cfMu       sync.Mutex
	cfGunAt    time.Time
	cfLastSeen time.Time
)

func noteGunfireNear() {
	cfMu.Lock()
	cfGunAt = time.Now()
	cfMu.Unlock()
}

// fightAroundNow: a fight right now (no lingering).
func fightAroundNow(s *Snapshot) bool {
	if s == nil {
		return false
	}
	if s.Player.Combat || s.Player.Shooting || combatActive("player") {
		return true
	}
	cfMu.Lock()
	gun := time.Since(cfGunAt) < 8*time.Second
	cfMu.Unlock()
	if gun {
		return true
	}
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && !p.Dead && (combatActive(p.ID) || p.Shoot) {
			return true
		}
	}
	return false
}

// fightAround: a fight now or within the last 20 s.
func fightAround(s *Snapshot) bool {
	if fightAroundNow(s) {
		cfMu.Lock()
		cfLastSeen = time.Now()
		cfMu.Unlock()
		return true
	}
	cfMu.Lock()
	defer cfMu.Unlock()
	return !cfLastSeen.IsZero() && time.Since(cfLastSeen) < 20*time.Second
}

// fightFocusNote: for anyone's prompt while a fight is around.
func fightFocusNote(n NPC) []string {
	s := currentWorld()
	if !fightAround(s) {
		return nil
	}
	var what []string
	if s.Player.Combat || s.Player.Shooting || combatActive("player") {
		what = append(what, playerName()+" is fighting")
	}
	cfMu.Lock()
	if time.Since(cfGunAt) < 20*time.Second {
		what = append(what, "shots are being fired")
	}
	cfMu.Unlock()
	if s.Player.Wanted > 0 && knowsWanted(n.ID) { // (2.1.58)
		what = append(what, fmt.Sprintf("the police are on you (%d star%s)", s.Player.Wanted, plural(s.Player.Wanted)))
	}
	w := "there's fighting"
	if len(what) > 0 {
		w = strings.Join(what, ", ")
	}
	return []string{"A FIGHT IS GOING ON right here, right now (" + w + "). Whatever you say is about it, or close to it: the shooting, who's hurt or dead, where they are, getting down, getting out, staying alive, what just happened. No small talk, no plans for later, no picking up an earlier topic. Short."}
}

// (2.1.40) An action someone just did comes first: a scene they're in stops (they react to it instead of
// finishing their lines), and for 25 s their prompt says what they just did: if it matters, that's what they
// talk about, not the earlier topic.
var (
	cfActMu   sync.Mutex
	cfActLast = map[string]struct {
		what string
		at   time.Time
	}{}
)

func noteActorAction(id, what string) {
	what = strings.TrimSpace(strings.TrimSuffix(what, "."))
	if id == "" || what == "" {
		return
	}
	cfActMu.Lock()
	cfActLast[id] = struct {
		what string
		at   time.Time
	}{what, time.Now()}
	cfActMu.Unlock()
}

func actorActedSince(id string, t time.Time) bool {
	cfActMu.Lock()
	defer cfActMu.Unlock()
	a, ok := cfActLast[id]
	return ok && a.at.After(t)
}

// recentActionNote: for their prompt, 25 s after an action of theirs.
func recentActionNote(id string) []string {
	cfActMu.Lock()
	a, ok := cfActLast[id]
	cfActMu.Unlock()
	if !ok || time.Since(a.at) > 25*time.Second {
		return nil
	}
	return []string{fmt.Sprintf("You just did this (%s): %s. If it matters, what you say now is about that (doing it, why, how it went), ahead of whatever you were talking about before.", agoText(time.Since(a.at)), a.what)}
}

// (2.1.40) someone just hit by a car (or similar) gets to say it even while the game counts it as a fight
var (
	hurtSpeakMu    sync.Mutex
	hurtSpeakUntil = map[string]time.Time{}
)

func allowHurtLine(id string) {
	hurtSpeakMu.Lock()
	hurtSpeakUntil[id] = time.Now().Add(8 * time.Second)
	hurtSpeakMu.Unlock()
}

func hurtLineAllowed(id string) bool {
	hurtSpeakMu.Lock()
	defer hurtSpeakMu.Unlock()
	return time.Now().Before(hurtSpeakUntil[id])
}

// sceneInterrupted: a scene between a and b should stop now (a fight started, one of them got hurt, or one of
// them did an action since the scene started).
func sceneInterrupted(a, b string, hp map[string]int, since time.Time) (bool, string) {
	s := currentWorld()
	if s == nil {
		return false, ""
	}
	if fightAroundNow(s) {
		return true, "a fight broke out"
	}
	for _, id := range []string{a, b} {
		if actorActedSince(id, since) {
			return true, npcName(id) + " did something"
		}
		p, ok := s.ped(id)
		if !ok {
			continue
		}
		if p.Dead || unconscious(p) || p.Ragdoll || p.Hitv || p.Combat || p.Flee {
			return true, npcName(id) + " got hurt or knocked down"
		}
		if h, ok := hp[id]; ok && p.HP < h-5 {
			return true, npcName(id) + " got hurt"
		}
		if why, ch := moodChangedSince(id, since); ch { // (2.5.5) something happened to them: they react to it instead
			return true, npcName(id) + " is suddenly " + why
		}
		if s0 := currentWorld(); s0 != nil && recklessRideNow(s0, p) {
			return true, npcName(id) + " is in a wild ride"
		}
		if why, af := afraidState(id); af { // (2.5.5) frightened (running, cowering, a gun on them): no small talk
			return true, npcName(id) + " is frightened (" + why + ")"
		}
	}
	return false, ""
}
