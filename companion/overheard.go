package main

// (2.3.9) A group conversation is heard by everyone in it. A line said in person (yours or anyone's) went into
// the history of the one who said it and the one it was said to only: a companion standing right there, or the
// third person in the talk, never had it, so their next lines, their memories and their diary missed it, and when
// you texted them later they didn't remember being with the others. Now the people close enough to hear it (the
// ones who matter: companions, persistent people, anyone in a conversation lately) get it in their history too,
// marked with who it was said to.

import (
	"math"
	"time"
)

const overhearR = 12.0 // metres from the one speaking

// overhearers: the people who'd hear a line said by `from` (a ped ID, or "player") to `to`.
func overhearers(s *Snapshot, from, to string) []string {
	if s == nil {
		return nil
	}
	x, y := s.Player.X, s.Player.Y
	if from != "player" {
		p, ok := s.ped(from)
		if !ok {
			return nil
		}
		x, y = p.X, p.Y
	}
	var out []string
	for _, p := range s.Peds {
		if p.ID == from || p.ID == to || p.Dead || !p.Human || math.Hypot(p.X-x, p.Y-y) > overhearR {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" || n.Deceased {
			continue
		}
		if !(n.Persistent || isCompanionNPC(n) || time.Since(n.LastTalk) < 10*time.Minute) {
			continue
		}
		out = append(out, p.ID)
	}
	return out
}

// shareLine: the line goes into the history of everyone close enough to hear it (not the speaker or the one it
// was for: they have it already).
func shareLine(from, to, speakerName, toName, text string) {
	if text == "" {
		return
	}
	for _, id := range overhearers(currentWorld(), from, to) {
		line := text
		if toName != "" {
			line = text + " (to " + toName + ")"
		}
		addHistory(id, speakerName, line)
	}
}
