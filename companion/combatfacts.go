package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// (2.1.31) What the combat model knows about a fight. It used to get one line ("you got into a fight with Todd
// Price"), so it made up the rest: Dex, sent at Todd by the player, shouted that Todd had put his hands on her.
// Now its prompt carries the facts: how it started (an order from the player, who hit whom first), who the
// opponent is and what state they're in (fighting back, running, knocked out, armed or not), who's on their side,
// and a rule to claim nothing beyond them.

type fightOrder struct {
	target, order string
	at            time.Time
}

var (
	fightOrderMu sync.Mutex
	fightOrders  = map[string]fightOrder{} // companion id -> the attack the player ordered
)

func noteFightOrder(id, target, order string) {
	fightOrderMu.Lock()
	fightOrders[id] = fightOrder{target, order, time.Now()}
	fightOrderMu.Unlock()
}

// orderedFight: the player's attack order this person is carrying out (the last 3 minutes).
func orderedFight(id string) (fightOrder, bool) {
	fightOrderMu.Lock()
	defer fightOrderMu.Unlock()
	o, ok := fightOrders[id]
	return o, ok && time.Since(o.at) < 3*time.Minute
}

// combatFacts: the facts of id's fight, for the combat model.
func combatFacts(s *Snapshot, id string) string {
	if s == nil {
		return ""
	}
	self, ok := s.ped(id)
	if !ok {
		return ""
	}
	mask := npcNameMasker(s, id)
	combatMu.Lock()
	var st combatState
	if c := combats[id]; c != nil {
		st = *c
	}
	combatMu.Unlock()
	var f []string
	if o, ok := orderedFight(id); ok {
		f = append(f, fmt.Sprintf("You went after %s because %s told you to (\"%s\"): YOU started this, on their order; %s hadn't attacked you.",
			npcName(o.target), playerName(), truncate(o.order, 60), npcName(o.target)))
	} else if st.Started != "" {
		f = append(f, "How it started: "+st.Started+".")
	}
	if st.Hits > 0 {
		f = append(f, fmt.Sprintf("You've been hit %d time%s.", st.Hits, plural(st.Hits)))
	} else {
		f = append(f, "Nobody has hit you yet.")
	}
	if st.Target != "" && st.Target != "car" {
		f = append(f, "Your opponent: "+opponentState(s, self, st.Target)+".")
	}
	if isCompanionID(id) {
		switch {
		case s.Player.Shooting || s.Player.Combat:
			f = append(f, playerName()+" is fighting too, on your side.")
		default:
			f = append(f, playerName()+" isn't fighting right now.")
		}
	}
	f = append(f, "Only what's written here happened: don't say anyone hit, grabbed, insulted or started on you unless it says so.")
	return mask(strings.Join(f, " "))
}

// opponentState: who they fight and how that person is doing right now.
func opponentState(s *Snapshot, self Ped, target string) string {
	if target == "player" {
		st := playerName()
		if s.Player.Shooting && playerHasGun(s) {
			st += ", shooting"
		} else if playerHasGun(s) {
			st += ", armed"
		}
		return st
	}
	o, ok := s.ped(target)
	if !ok {
		return npcName(target) + ", out of sight now"
	}
	who := npcName(target)
	var st []string
	switch {
	case o.Dead:
		st = append(st, "dead")
	case unconscious(o):
		st = append(st, "knocked out, on the ground: no threat now")
	case o.Flee:
		st = append(st, "running away from the fight")
	case o.Shoot:
		st = append(st, "shooting")
	case o.Combat || o.Mel:
		if o.Tgt == self.ID {
			st = append(st, "fighting you")
		} else if o.Tgt == "player" {
			st = append(st, "fighting "+playerName())
		} else {
			st = append(st, "fighting")
		}
	default:
		st = append(st, "not fighting back")
	}
	if !o.Dead && !unconscious(o) {
		if o.Armed {
			st = append(st, "armed")
		} else {
			st = append(st, "unarmed")
		}
	}
	st = append(st, roughDist(math.Hypot(o.X-self.X, o.Y-self.Y))) // (2.1.74) no exact metres for the AI to repeat
	return who + " (" + strings.Join(st, ", ") + ")"
}

// opponentOut: the one they're fighting is down, dead or gone: nothing left to fight.
func opponentOut(s *Snapshot, target string) bool {
	if target == "" || target == "player" || target == "car" {
		return false
	}
	o, ok := s.ped(target)
	return !ok || o.Dead || unconscious(o)
}
