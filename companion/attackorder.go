package main

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// AttackTarget (2.1.28): a companion attacks someone ONLY when the player explicitly told them to, in their last
// line (within the last 45 s): "shoot him", "kill that guy", "light them up", "get him", "beat his ass", "take
// him out", "smoke him", "attack". Nothing else makes it eligible: not a fight going on, not an insult, not the
// companion's own anger. In a car they shoot out of it (a drive-by); on foot they fight. Never the player or
// another companion (ViceNet.asi refuses that too).

var attackOrderRe = regexp.MustCompile(`(?i)\b(attack|kill|shoot|smoke|waste|pop|blast|light (him|her|them|'?em|that \w+) up|get (him|her|them|'?em|that \w+)|take (him|her|them|'?em|that \w+) out|beat (his|her|their|that \w+'?s?) ass|fuck (him|her|them|'?em|that \w+) up|jump (him|her|them|'?em|that \w+)|go after (him|her|them|'?em|that \w+)|drive-?by|do a drive ?by|open fire|fire on|hit (him|her|them|'?em))\b`)
var attackNegRe = regexp.MustCompile(`(?i)\b(don'?t|do not|never|stop|no|quit|hold (your )?fire|stand down|cease)\b[^.!?]{0,20}\b(attack|kill|shoot|fire|hit|fight)`)

var (
	orderMu   sync.Mutex
	orderText string
	orderAt   time.Time
)

// (2.1.28) the player asking for someone's number: they decide, even someone who was against them a minute ago
var numberAskRe = regexp.MustCompile(`(?i)\b(number|digits|contact|cell|phone|socials|insta|snap|hit me up|text me)\b`)
var spokenNumberRe = regexp.MustCompile(`\b(\d{3}[-. ]?\d{4}|\(?\d{3}\)?[-. ]?\d{3}[-. ]?\d{4})\b|(?i)\b(zero|oh|one|two|three|four|five|six|seven|eight|nine)(-| )(zero|oh|one|two|three|four|five|six|seven|eight|nine)(-| )(zero|oh|one|two|three|four|five|six|seven|eight|nine)\b`)

var (
	numAskMu sync.Mutex
	numAskAt time.Time
)

func playerAskedNumber() bool {
	numAskMu.Lock()
	defer numAskMu.Unlock()
	return time.Since(numAskAt) < 60*time.Second
}

func notePlayerOrder(text string) {
	if numberAskRe.MatchString(text) {
		numAskMu.Lock()
		numAskAt = time.Now()
		numAskMu.Unlock()
	}
	orderMu.Lock()
	defer orderMu.Unlock()
	if attackOrderRe.MatchString(text) && !attackNegRe.MatchString(text) {
		orderText, orderAt = text, time.Now()
	} else {
		orderText, orderAt = "", time.Time{} // a later line that isn't an order ends the last one
	}
}

// attackOrdered: the player's explicit attack order from the last 45 s ("" = none).
func attackOrdered() string {
	orderMu.Lock()
	defer orderMu.Unlock()
	if orderText == "" || time.Since(orderAt) > 45*time.Second {
		return ""
	}
	return orderText
}

func clearAttackOrder() {
	orderMu.Lock()
	orderText, orderAt = "", time.Time{}
	orderMu.Unlock()
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "AttackTarget", Category: "Companion", DefaultOn: true, Params: `{"target": "who the player told you to attack (name or description)"}`,
		Description: "Attack the person the player EXPLICITLY just told you to attack (\"shoot him\", \"get that guy\"). Only then: never on your own. In a car you shoot out of it (drive-by).",
		Effect:      "on foot: TASK_COMBAT_PED on them; in a car: TASK_DRIVE_BY at them", When: "a companion, and the player's last line ordered an attack",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return isCompanionNPC(n) && attackOrdered() != ""
		},
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			order := attackOrdered()
			if order == "" || !isCompanionNPC(n) {
				publish("action", n.Name, "AttackTarget: skipped (no explicit order from you)", nil)
				return ""
			}
			var target Ped
			found := false
			w := strings.ToLower(strings.TrimSpace(prm["target"]))
			if w != "" {
				target, found = findPedByName(s, n.ID, w)
			}
			if !found && s.Player.Aim != "" && s.Player.Aim != noID {
				target, found = s.ped(s.Player.Aim) // the one you're pointing at
			}
			if (!found || target.Dead) && w != "" {
				target, found = findPedByDescription(s, n.ID, w)
			}
			if !found || target.ID == n.ID || target.Dead {
				publish("action", n.Name, "AttackTarget: couldn't tell who you meant", nil)
				return ""
			}
			if tn := npcSnapshot(target.ID); isCompanionNPC(tn) || target.Follower || target.Guard {
				publish("action", n.Name, "AttackTarget: refused (that's one of your companions)", nil)
				return ""
			}
			p, _ := s.ped(n.ID)
			cmd := "attack"
			if p.Veh {
				cmd = "driveby"
			}
			sendCmd("ACT", cmd, n.ID, target.ID, "")
			noteFightOrder(n.ID, target.ID, order) // (2.1.31) the combat lines know it was your order
			publish("action", n.Name, "AttackTarget: "+cmd+" on "+npcName(target.ID)+" (you said: "+truncate(order, 60)+")", nil)
			return ""
		}})
}
