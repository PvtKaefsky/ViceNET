package main

import (
	"regexp"
	"slices"
	"time"
)

const (
	aimGap     = time.Second
	dropFiller = `(?:(?:сво\pL+|тво\pL+|ваш\pL*|эт\pL+|на землю|на пол|тоже|сейчас|быстро) ){0,2}`
)

var (
	aimSeen   = map[string]time.Time{}
	dropGunRe = regexp.MustCompile(`(?i)\b(?:drop|put down) (?:it|(?:the|your|that) (?:gun|weapon|pistol|rifle|shotgun|piece)s?)\b|` +
		answWill + `(?:(?:брос(?:ь|ай)|кинь|положи|опус(?:ти|кай))(?:те)? ` + dropFiller + `(?:` + ruGuns + `)|(?:` + ruGuns + `) ` + dropFiller + `(?:брос(?:ь|ай)|кинь|положи|опус(?:ти|кай))(?:те)?)(?:\PL|$)`)
)

func init() {
	deco("Player", "gun_needed_for_player", "actor", "bool", "They are the player's companion, and either the player's last line (within 45 s) ordered an attack, or the player points a gun at someone else and no stranger points one.", "", func(a []any) (any, error) {
		p, _, ok := resolveActor(actorID(argOr(a, 0)))
		return ok && gunNeededForPlayer(currentWorld(), p.ID), nil
	})
	builtinRules["DropYourGun"] += "; gun_needed_for_player == false"
}

// gunNeededForPlayer reports whether a companion has to keep the gun in their hands: the player's attack order stands,
// unless the line also tells someone to drop a gun, or the only gun pointed is the player's own, at someone else.
func gunNeededForPlayer(s *Snapshot, id string) bool {
	if !isCompanionNow(s, id) {
		return false
	}
	if order := attackOrdered(); order != "" && !dropGunRe.MatchString(order) {
		return true
	}
	if aim := s.Player.Aim; !s.Player.Armed || aim == "" || aim == noID || aim == id {
		return false
	}
	for _, p := range s.Peds {
		if p.Aimg && !p.Dead && !isCompanionNow(s, p.ID) {
			return false
		}
	}
	return true
}

// keepAims forgets when the player's aim at a person began once it has been off them for aimGap, and notes who the
// player aims at now. A shorter gap, also one spent on somebody else, leaves the aim running.
func keepAims(pl Player) {
	now := time.Now()
	for id, at := range aimSeen {
		if now.Sub(at) >= aimGap {
			delete(aimSeen, id)
			delete(aimStart, id)
		}
	}
	if pl.Armed && pl.Aim != "" && pl.Aim != noID {
		aimSeen[pl.Aim] = now
	}
}

// oneAimLine starts the cooldown of the trigger that also answers a pointed gun when gunPointedAt is about to ask this
// person for a line, so that one aim gets one line. The trigger stays free where gunPointedAt gives this person no line:
// they answered a gun within the last minute, or a request of the same kind still waits, and theirs would join it.
func oneAimLine(id string) {
	psMu.Lock()
	answered := time.Since(aimedAt[id]) < time.Minute
	psMu.Unlock()
	turnMu.Lock()
	waiting := slices.ContainsFunc(turnQ, func(r *speakReq) bool { return r.prio == P2Urgent && r.key == "gun-pointed" })
	turnMu.Unlock()
	if answered || waiting {
		return
	}
	trigMu.Lock()
	if t := triggers["vicenet_aimed_at_reacts"]; t != nil {
		t.LastFired = time.Now()
	}
	trigMu.Unlock()
}
