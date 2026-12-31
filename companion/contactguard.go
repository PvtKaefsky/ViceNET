package main

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.0.61) Phone numbers reach the player only through the actions GiveContactToPlayer and ShareNumber, and
// only when they make sense:
//   - GiveContactToPlayer: a real conversation (3+ lines each way in 30 min) where numbers or plans came up;
//     never someone fighting you, against you, or who attacked you in the last 2 hours;
//   - ShareNumber: the player asked for a number in the last 5 minutes; same "not against you" rule.
// Both are checked when the action is offered and again when it runs (the AI can name an action that wasn't
// offered). A phone number said out loud by someone who isn't giving it through an action is cut from the line.

var (
	attackMu   sync.Mutex
	attackedAt = map[string]time.Time{} // NPC key -> when they last attacked the player
)

func noteAttackedPlayer(idOrKey string) {
	k := relKey(idOrKey)
	if k == "" || k == "player" {
		return
	}
	attackMu.Lock()
	attackedAt[k] = time.Now()
	attackMu.Unlock()
}

func attackedPlayerRecently(idOrKey string) bool {
	k := relKey(idOrKey)
	attackMu.Lock()
	defer attackMu.Unlock()
	t, ok := attackedAt[k]
	return ok && time.Since(t) < 2*time.Hour
}

// contactBlockedNow: fighting, against the player right now, or attacked them recently.
func contactBlockedNow(s *Snapshot, n NPC) bool {
	if attackedPlayerRecently(n.Key) {
		return true
	}
	if s != nil {
		if p, ok := s.ped(n.ID); ok && (p.Combat || againstPlayerNow(p, n)) {
			return true
		}
	}
	return false
}

// playerAskedForNumber: one of the player's last lines to them (5 min) asks for a number.
func playerAskedForNumber(n NPC) bool {
	pn := playerName()
	for i := len(n.History) - 1; i >= 0 && i >= len(n.History)-8; i-- {
		l := n.History[i]
		if time.Since(l.Time) > 5*time.Minute {
			break
		}
		if (l.Speaker == pn || l.Speaker == "player") && numberTalkRe.MatchString(l.Text) {
			return true
		}
	}
	return false
}

var spokenPhoneRe = regexp.MustCompile(`\(?\b\d{3}\)?[-. ]?\d{3}[-. ]?\d{4}\b`)

// stripSpokenNumber: a phone number in a line from someone who isn't giving one through an action is cut
// (the player only gets numbers through the actions; a number said aloud never reached the phone anyway).
func stripSpokenNumber(n NPC, speech, action string) string {
	if action == "GiveContactToPlayer" || action == "ShareNumber" || !spokenPhoneRe.MatchString(speech) {
		return speech
	}
	out := strings.TrimSpace(spokenPhoneRe.ReplaceAllString(speech, ""))
	out = strings.Join(strings.Fields(out), " ")
	docWrite("guardrail", n.Name+": phone number cut from a line (numbers only come with GiveContactToPlayer / ShareNumber)")
	return out
}

// (2.5.4) numberOwnerInLine: the line hands over a number as someone else's ("For Sherene? Sure, it's …",
// "here's Marco's number", "that's the number for Sherene Louis"): the name, when it's someone other than the
// speaker and the player.
var (
	numberForRe   = regexp.MustCompile(`\b(?:[Ff]or|[Rr]each|[Cc]all|[Rr]ing|[Tt]ext)\s+([A-Z][a-z]+(?:\s[A-Z][a-z]+)?)\b`)
	numberPossRe  = regexp.MustCompile(`\b([A-Z][a-z]+(?:\s[A-Z][a-z]+)?)(?:'s|’s)\s+(?:(?:own|personal|cell|work|direct|private)\s+)?(?:number|cell|phone|line|contact|digits)\b`)
	numberOfRe    = regexp.MustCompile(`(?i)\b(?:number|contact|cell|line|digits)\s+(?:for|of)\s+([A-Z][a-z]+(?:\s[A-Z][a-z]+)?)\b`)
	notAPersonRes = map[string]bool{"me": true, "you": true, "it": true, "that": true, "this": true, "sure": true, "work": true, "the": true, "my": true, "your": true, "emergencies": true, "business": true, "now": true, "later": true}
)

func numberOwnerInLine(n NPC, speech string) string {
	own := map[string]bool{}
	for _, w := range strings.Fields(strings.ToLower(n.Name + " " + playerName())) {
		own[w] = true
	}
	for _, re := range []*regexp.Regexp{numberPossRe, numberOfRe, numberForRe} {
		for _, m := range re.FindAllStringSubmatch(speech, -1) {
			name := strings.TrimSpace(m[1])
			first := strings.ToLower(strings.Fields(name)[0])
			if own[first] || notAPersonRes[first] {
				continue
			}
			if re == numberForRe && (ownNumberRe.MatchString(speech) || !spokenPhoneRe.MatchString(speech) && !numberTalkRe.MatchString(speech)) {
				continue // "for Sherene" with no number in the line: not about whose number it is
			}
			return name
		}
	}
	return ""
}

// fixNumberOwnership: the AI picked "give your own number" but the line says it's someone else's. When they really
// have that person's number, it becomes ShareNumber (that person is saved, with their real number in the line);
// otherwise nothing is handed over and the digits are cut, so what was said matches what happened.
func fixNumberOwnership(n NPC, speech, action string, params map[string]string) (string, string, map[string]string) {
	if action != "GiveContactToPlayer" || (params != nil && params["_forced"] == "1") {
		return speech, action, params
	}
	who := numberOwnerInLine(n, speech)
	if who == "" {
		return speech, action, params
	}
	want := strings.ToLower(who)
	for _, k := range n.Numbers {
		o, ok := personaOrNPC(k)
		if !ok || !(strings.Contains(strings.ToLower(o.Name), want) || strings.Contains(want, strings.ToLower(strings.Fields(o.Name + " x")[0]))) {
			continue
		}
		if num := phoneOf(k); num != "" {
			speech = spokenPhoneRe.ReplaceAllString(speech, num)
		}
		docWrite("guardrail", n.Name+": the number in the line was "+o.Name+"'s, so ShareNumber runs (not their own)")
		return speech, "ShareNumber", map[string]string{"whose": o.Name}
	}
	out := strings.Join(strings.Fields(spokenPhoneRe.ReplaceAllString(speech, "")), " ")
	out = danglingNumberRe.ReplaceAllString(out, "$1")
	if strings.TrimSpace(out) != "" && !strings.ContainsAny(out[len(out)-1:], ".!?") {
		out += "."
	}
	out = strings.TrimSpace(out + " Actually, I don't have " + strings.Fields(who)[0] + "'s number on me.") // so the words match: nothing was given
	docWrite("guardrail", n.Name+": said they were giving "+who+"'s number but they don't have it: nothing was handed over")
	addMemory(n.ID, "You don't have "+who+"'s number, and you didn't give "+playerName()+" any number.")
	return out, "", nil
}

var ownNumberRe = regexp.MustCompile(`(?i)\b(?:my|mine)\b(?:\s+\w+){0,2}\s+(?:number|cell|phone|line|contact|digits)\b|\b(?:call|text|reach)\s+me\b`)

var danglingNumberRe = regexp.MustCompile(`(?i)\s*,?\s*\b(?:it's|it is|here's|here it is|that's|this is|number is|at|on)\s*([.!?]|$)`)
