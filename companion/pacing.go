package main

import (
	"regexp"
	"strings"
	"time"
)

// (2.1.55) Companions talking too much. In one 2-minute drive, a lone companion spoke 9 times:
//   - one event (losing the cops) set off three separate reactions from her in 5 s (the built-in reaction, the
//     relief trigger, and another), each its own AI call;
//   - the Game Master's companion check-in picked her every 15 s, because there's always "something going on"
//     while driving (horns, places passed, the GPS).
// Now an unprompted line (a reaction, a trigger, a check-in) isn't asked for when that companion spoke in the last
// 15 s. A Game Master check-in also waits until 60 s after that companion's last line (90 s when they're your only
// companion: there's nobody else to share the talking). Answers to you, and anything urgent (a gun on them, a
// fight, a visit), are never held back.

// spokeWithin: id said something (any line) in the last d.
func spokeWithin(id string, d time.Duration) bool {
	lines := lastDLines(40)
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if time.Since(l.Time) > d {
			return false
		}
		if l.SpeakerID == id {
			return true
		}
	}
	return false
}

// unpromptedHeld: an unprompted line from id now would be one too many.
func unpromptedHeld(id, why string) bool {
	if spokeWithin(id, 15*time.Second) {
		docWrite("pacing", npcName(id)+" spoke in the last 15 s: no "+why+" line")
		return true
	}
	return false
}

// checkInGap: how long after a companion's last line the Game Master may have them talk unprompted again.
func checkInGap(nComps int) time.Duration {
	if nComps <= 1 {
		return 90 * time.Second
	}
	return 60 * time.Second
}

// (2.1.55) The same thing again and again ("my shoulder's still talkin' to me" in five lines out of eight): the
// body parts and aches someone has already brought up in their last lines, for their prompt, so they drop it.
var bodyTopicRe = regexp.MustCompile(`(?i)\b(shoulder|ribs?|side|leg|knee|back|head|arm|neck|wrist|ankle|hip|hand|foot|feet|stomach|gut)s?\b`)
var achyRe = regexp.MustCompile(`(?i)\b(hurt|hurts|hurtin'?|hurting|pain|ache|aches|achin'?|aching|sore|throb|throbbin'?|throbbing|wince|winces|wincing|bruise|bruised|talkin' to me|buzzin'?|kill(?:in'?|ing) me)\b`)

// harpedOn: the ache id keeps bringing up in their recent lines (their last 8, in the last 20 minutes), and in
// how many of those lines. A line counts when it has an ache word ("hurts", "sore", "still talkin' to me"), or
// when their *acting* is about a body part ("*rolls her shoulder*").
var emoteRe = regexp.MustCompile(`\*[^*]+\*`)

func harpedOn(n NPC) (string, int) {
	count, seen := 0, 0
	parts := map[string]int{}
	for i := len(n.History) - 1; i >= 0 && seen < 8; i-- {
		h := n.History[i]
		if h.Speaker != n.Name {
			continue
		}
		seen++
		if !h.Time.IsZero() && time.Since(h.Time) > 20*time.Minute {
			break
		}
		t := h.Text
		ache := achyRe.MatchString(t)
		var found []string
		if ache {
			found = bodyTopicRe.FindAllString(t, -1)
		} else {
			for _, e := range emoteRe.FindAllString(t, -1) {
				for _, m := range bodyTopicRe.FindAllString(e, -1) {
					switch strings.ToLower(m) {
					case "side", "back", "hand", "head", "foot", "feet":
					default:
						found = append(found, m)
					}
				}
			}
		}
		if !ache && len(found) == 0 {
			continue
		}
		count++
		for _, m := range found {
			parts[strings.TrimSuffix(strings.ToLower(m), "s")]++
		}
	}
	best, bn := "", 0
	for k, v := range parts {
		if v > bn {
			best, bn = k, v
		}
	}
	return best, count
}
