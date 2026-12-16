package main

import (
	"fmt"
	"regexp"
	"sync"
	"time"
)

// (2.1.32) Calm Down: companions stop fighting. Three ways in:
//   - "Calm Down" under My Group (all companions) and in a companion's own options row
//   - saying it: "relax, calm down guys, we're good now", "stand down", "hold your fire", "chill"... any line of
//     yours like that calms every companion within 60 m at once (no AI decision in between)
//   - the StandDown action (companions; CalmDown is everyone else's), for when the AI hears it in words the pattern doesn't catch
// A calmed companion drops their fight, doesn't react to threats or join fights for 20 s, and follows you again.

var calmRe = regexp.MustCompile(`(?i)\b(calm (it )?down|relax|chill( out)?|stand down|hold (your|ur) fire|cease ?fire|stop (fighting|shooting)|cool it|ease up|we'?re (good|cool|straight|fine)( now)?|it'?s over|that'?s enough|let (him|her|them|it) go|leave (him|her|them) (alone|be)|put (it|them|the guns?) (down|away))\b`)

var (
	calmMu   sync.Mutex
	calmText string
	calmAt   time.Time
)

// noteCalmOrder: a line of the player's; if it tells people to calm down, every companion near them does now.
func noteCalmOrder(text string) bool {
	if !calmRe.MatchString(text) {
		return false
	}
	calmMu.Lock()
	calmText, calmAt = text, time.Now()
	calmMu.Unlock()
	clearAttackOrder() // whatever attack you ordered before is off
	if n := calmCompanions(60); n > 0 {
		publish("action", playerName(), fmt.Sprintf("Calm down: %d companion%s stop fighting (you said: %s)", n, plural(n), truncate(text, 60)), nil)
	}
	return true
}

func calmOrdered() bool {
	calmMu.Lock()
	defer calmMu.Unlock()
	return calmText != "" && time.Since(calmAt) < 45*time.Second
}

// calmCompanions: every companion of yours within r m (0: any distance) stops fighting. Returns how many.
func calmCompanions(r float64) int {
	s := currentWorld()
	if s == nil {
		return 0
	}
	n := 0
	for _, p := range s.Peds {
		if p.Dead || !p.Human {
			continue
		}
		if !(p.Follower || p.Guard || isCompanionNPC(npcSnapshot(p.ID))) {
			continue
		}
		if r > 0 && s.distToPlayer(p) > r {
			continue
		}
		calmOne(p.ID)
		n++
	}
	return n
}

// calmOne: this companion stops fighting (the game side, ViceNet's fight state and any attack order for them).
func calmOne(id string) {
	sendCmd("ACT", "calm_down", id, noID, "20")
	combatMu.Lock()
	delete(combats, id)
	combatMu.Unlock()
	fightOrderMu.Lock()
	delete(fightOrders, id)
	fightOrderMu.Unlock()
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "StandDown", Category: "Companion", DefaultOn: true,
		Description: "The player told you (and the others) to calm down, relax, stand down, stop fighting (\"relax guys, we're good now\"): you stop fighting and follow them again. Only when they said so.",
		Effect:      "drops the fight: no reacting to threats or joining fights for 20 s, then follows the player again (every companion within 60 m)",
		When:        "a companion, and the player's last line told you to calm down / stop fighting",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return isCompanionNPC(n) && calmOrdered()
		},
		run: func(s *Snapshot, n NPC, _ map[string]string) string {
			if !isCompanionNPC(n) {
				return ""
			}
			c := calmCompanions(60)
			if c == 0 {
				calmOne(n.ID)
				c = 1
			}
			return fmt.Sprintf("%d companion%s stand down", c, plural(c))
		}})
}
