package main

import (
	"fmt"
	"strings"
)

// A long gun on someone's back is in plain view (ViceNet.asi shows a companion's put-away gun there, the game
// the player's): "bwpn" in the snapshot, only while it can really be seen. The one who wears it knows, the people they
// walk with are used to it, and whoever else sees it notices.

// backGunText: for the "what they're doing" lines.
func backGunText(h int64) string {
	w := weaponText(h)
	switch w {
	case "":
		return ""
	case "a weapon":
		return "with a long gun slung on their back in plain view"
	}
	return "with a long gun (" + w + ") slung on their back in plain view"
}

const backGunNear = 25 // metres: as far as people make out what someone carries

// backGunNotes: the lines for one person's prompt.
func backGunNotes(n NPC) []string {
	s := currentWorld()
	if s == nil {
		return nil
	}
	p, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	var out []string
	if w := weaponText(p.Bwpn); w != "" && !p.Veh {
		if w == "a weapon" {
			w = "long gun"
		}
		out = append(out, "Your "+w+" is slung on your back on its strap right now, not in your hands. It's in plain view: anyone near you can see you're walking around with it. You know that and you're used to it; bring it up only when it matters (someone asks, stares, gets scared, or you may need it).")
	}
	ours := func(follower, guard bool) bool { return follower || guard }
	mine := ours(p.Follower || n.Following, p.Guard || n.Guard)
	var who []string
	if s.Player.Bwpn != 0 && !s.Player.Veh && s.distToPlayer(p) <= backGunNear && awareOfPlayer(n.ID) {
		who = append(who, playerName())
	}
	for _, q := range s.Peds {
		if q.ID == p.ID || q.Bwpn == 0 || q.Veh || q.Dead || pedDist(p, q) > backGunNear {
			continue
		}
		if !mine && !seesSpot(p, q.X, q.Y, intOf(q)) {
			continue
		}
		if who = append(who, otherFor(n.ID, q)); len(who) == 4 {
			break
		}
	}
	if len(who) == 0 {
		return out
	}
	has, back := "has", "a long gun slung on their back"
	if len(who) > 1 {
		has, back = "have", "long guns slung on their backs"
	}
	line := fmt.Sprintf("%s %s %s, in plain view.", strings.Join(who, " and "), has, back)
	if mine {
		return append(out, line+" That's how you all go around: it's nothing new to you, so don't remark on it unless it matters.")
	}
	return append(out, line+" You can see it and you know what it means: they're armed. It isn't pointed at anyone. Let it colour how you act with them, the way someone like you would take it; say something about it once at most, and not if you already did.")
}
