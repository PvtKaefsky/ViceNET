package main

import (
	"strings"
	"time"
)

// (2.1.91) The same lines over and over in the conversations between people nearby: a scene's line that's the
// same as (or nearly: most of its words) a line said in the last 3 hours, by anyone, isn't said again. Spoken
// words only (beats in asterisks aren't compared); short lines (fewer than 4 words that count) aren't checked.

func lineWords(text string) map[string]bool {
	sp := spokenPart(text)
	out := map[string]bool{}
	for _, w := range strings.Fields(strings.ToLower(sp)) {
		w = strings.Trim(w, ".,!?;:\"()*—–-…“”‘’'")
		if len([]rune(w)) >= 3 {
			out[w] = true
		}
	}
	return out
}

// repeatsRecent: this line (or nearly) was said in the last 3 hours.
func repeatsRecent(text string) bool {
	nw := lineWords(text)
	if len(nw) < 4 {
		return false
	}
	cut := time.Now().Add(-3 * time.Hour)
	for _, d := range dialogueLog() {
		if d.Vanilla || d.Time.Before(cut) {
			continue
		}
		ow := lineWords(d.Text)
		if len(ow) < 4 {
			continue
		}
		same := 0
		for w := range nw {
			if ow[w] {
				same++
			}
		}
		small := len(nw)
		if len(ow) < small {
			small = len(ow)
		}
		if float64(same) >= 0.75*float64(small) {
			return true
		}
	}
	return false
}

// heardEvents (2.1.91): events without the silenced shots, unless both people are your companions (only they
// heard those).
func heardEvents(evs []Event, a, b Ped) []Event {
	comps := (a.Follower || a.Guard) && (b.Follower || b.Guard)
	out := evs[:0:0]
	for _, e := range evs {
		// (2.5.15) "X learned Nathan's name (heard it said)" is ViceNet's bookkeeping, not something that happened: five
		// of them were a scene's whole event list, and two men driving past made "Nathan's sudden presence" their topic
		if e.Type == "npc_name_learned" {
			continue
		}
		if comps {
			out = append(out, e)
			continue
		}
		if sil, _ := e.Data["silenced"].(bool); sil {
			continue
		}
		out = append(out, e)
	}
	return out
}
