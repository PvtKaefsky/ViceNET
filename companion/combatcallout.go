package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// (2.1.47) Companions talk in a fight. Before, their fight lines went through the dialogue path, which drops
// every line while a companion's in a fight ("is in a fight: no dialogue line"), so they never said a word.
// Now each callout goes to the combat model with what that companion can see right now (ViceNet's own scan, all
// the way round): how many are after you, where the nearest is from them (in front, behind, left, right) and how
// far, someone coming up behind another companion, who's hurt, the enemy running off, the police. Each time
// it's one kind of line: a tactical call (cover, flank, push, fall back, stick together), a warning to someone
// by name, a callout of where they are, a taunt at the enemy, or checking on a hurt friend.

func companionCallout(s *Snapshot, p Ped, fighting []Ped) {
	if s == nil || unconscious(p) || p.Dead {
		return
	}
	isFoe := func(q Ped) bool {
		if q.Dead || !q.Human || q.Follower || q.Guard || q.ID == p.ID || unconscious(q) {
			return false
		}
		return q.Tgt == "player" || (q.Tgt != "" && isCompanionID(q.Tgt)) || q.Rel >= 5
	}
	look := func(q Ped) string {
		if knowsNameOf(p.ID, q.ID) {
			if n := npcName(q.ID); n != "" && n != "someone" {
				return n
			}
		}
		return lookOf(q)
	}
	var foes []Ped
	cops := 0
	for _, q := range fighting {
		if isFoe(q) && math.Hypot(q.X-p.X, q.Y-p.Y) < 50 {
			foes = append(foes, q)
			if q.Grp == 0xA49E591C {
				cops++
			}
		}
	}
	var facts []string
	var near Ped
	nd := 1e9
	for _, q := range foes {
		if d := math.Hypot(q.X-p.X, q.Y-p.Y); d < nd {
			near, nd = q, d
		}
	}
	behindMe := 0
	for _, q := range foes {
		if math.Hypot(q.X-p.X, q.Y-p.Y) < 25 && directionFrom(p.X, p.Y, p.H, q.X, q.Y) == "behind" {
			behindMe++
		}
	}
	switch {
	case len(foes) == 0:
		facts = append(facts, "nobody's right on you this second; the fight's still on")
	case cops == len(foes):
		facts = append(facts, fmt.Sprintf("%d cop%s after you", cops, plural(cops)))
	default:
		facts = append(facts, fmt.Sprintf("%d %s after you", len(foes), map[bool]string{true: "person", false: "people"}[len(foes) == 1]))
		if cops > 0 {
			facts = append(facts, fmt.Sprintf("%d of them cops", cops))
		}
	}
	if near.ID != "" {
		facts = append(facts, fmt.Sprintf("the nearest (%s) is %s of you, %.0f m away", look(near), directionFrom(p.X, p.Y, p.H, near.X, near.Y), nd))
		if near.Flee {
			facts = append(facts, "they're running off")
		}
	}
	if behindMe > 0 {
		facts = append(facts, fmt.Sprintf("%d coming up behind you", behindMe))
	}
	// the others on your side: someone coming up behind them, someone hurt
	var warnWho, warnWhat, hurtWho string
	mates := []string{playerName()}
	for _, m := range s.Peds {
		if !(m.Follower || m.Guard) || m.ID == p.ID || m.Dead || s.distToPlayer(m) > 40 {
			continue
		}
		mates = append(mates, npcName(m.ID))
		if m.HP > 0 && m.HP < 140 && hurtWho == "" {
			hurtWho = npcName(m.ID)
		}
		for _, q := range foes {
			if warnWho == "" && math.Hypot(q.X-m.X, q.Y-m.Y) < 15 && directionFrom(m.X, m.Y, m.H, q.X, q.Y) == "behind" {
				warnWho, warnWhat = m.ID, "someone's coming up behind "+npcName(m.ID)
			}
		}
	}
	pl := s.Player
	if warnWho == "" && near.ID != "" {
		for _, q := range foes {
			if math.Hypot(q.X-pl.X, q.Y-pl.Y) < 15 && directionFrom(pl.X, pl.Y, pl.H, q.X, q.Y) == "behind" {
				warnWho, warnWhat = "player", "someone's coming up behind "+playerName()
				break
			}
		}
	}
	if pl.MaxHP > 0 && float64(pl.HP) < float64(pl.MaxHP)*0.4 {
		facts = append(facts, playerName()+" is badly hurt")
		if hurtWho == "" {
			hurtWho = playerName()
		}
	} else if hurtWho != "" {
		facts = append(facts, hurtWho+" is hurt")
	}
	if p.HP > 0 && p.HP < 140 {
		facts = append(facts, "you're hurt yourself")
	}
	if len(mates) > 1 {
		facts = append(facts, "on your side: "+strings.Join(mates, ", "))
	}
	// one kind of line this time
	var kind string
	r := rand.Intn(100)
	switch {
	case warnWhat != "" && r < 70:
		facts = append(facts, warnWhat)
		who := playerName()
		if warnWho != "player" {
			who = npcName(warnWho)
		}
		kind = "warn " + who + " by name, right now (watch your back, behind you, on your six)"
	case behindMe > 0 && r < 60:
		kind = "a call about the one behind you (turning on them, telling the others)"
	case hurtWho != "" && r < 35:
		kind = "check on " + hurtWho + " or cover them (\"stay down\", \"I got you\", \"get back\")"
	case near.ID != "" && r < 45:
		kind = "a taunt or a threat shouted at " + look(near) + " (in your own style; no slurs)"
	case near.ID != "" && r < 75:
		kind = "a tactical call to your side: where they are, take cover, flank, push, fall back, stick together, reload, cover me"
	default:
		kind = "a quick callout of what you see (how many, where, someone down, someone running)"
	}
	ev := "What you see right now: " + strings.Join(facts, "; ") + ". Say " + kind + ". At most ten words, shouted in the moment; not a conversation, no narration."
	id := p.ID
	go requestSpeak(P2Urgent, "combat-"+id, ev, 0, func(t *SpeechTurn) {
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
		reactAs(w, q, "YOU are in a fight right now, at "+playerName()+"'s side. "+ev, true)
	})
}
