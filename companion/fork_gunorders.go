package main

import "regexp"

var dropGunRe = regexp.MustCompile(`(?i)\b(?:drop|put down) (?:it|(?:the|your|that) (?:gun|weapon|pistol|rifle|shotgun|piece)s?)\b`)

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
