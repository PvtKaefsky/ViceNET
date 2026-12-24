package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Companions and deaths (2.0.33): when someone dies near the player's companions (another companion, or
// anyone), the companions ALWAYS take it in: each keeps a strong memory of it, and one of them says something
// out loud right away (two deaths a moment apart make one reaction). Ambient people react through the witness
// reactions as before; the player's own people had been left out of that.

var (
	cdMu      sync.Mutex
	cdPending []string // the dead, gathered for a moment
	cdTimer   *time.Timer
)

var cdWasComp = map[string]bool{} // (2.1.40) the dead who were with the player, decided at the moment of death

func companionsSeeDeath(deadID string) {
	was := wasCompanionRecently(deadID)
	cdMu.Lock()
	if was {
		cdWasComp[deadID] = true
	}
	cdPending = append(cdPending, deadID)
	if cdTimer == nil {
		cdTimer = time.AfterFunc(2500*time.Millisecond, flushCompanionDeaths)
	}
	cdMu.Unlock()
}

func flushCompanionDeaths() {
	cdMu.Lock()
	dead := cdPending
	cdPending, cdTimer = nil, nil
	cdMu.Unlock()
	s := currentWorld()
	if s == nil || len(dead) == 0 {
		return
	}
	var deadNames []string
	var plain [][2]string // (2.1.40) named dead, for the companions' records
	anyCompanion := false
	var dx, dy, dz float64
	for _, id := range dead {
		n := npcSnapshot(id)
		name := firstNonEmpty(n.Name, "someone")
		if p, ok := s.ped(id); ok {
			dx, dy, dz = p.X, p.Y, p.Z
			if n.Name == "" {
				name = pedLabel(p)
			}
		}
		cdMu.Lock()
		was := cdWasComp[id]
		delete(cdWasComp, id)
		cdMu.Unlock()
		if n.Following || n.Guard || was {
			anyCompanion = true
			name += " (one of your crew, out with " + playerName() + " like you)"
		}
		deadNames = append(deadNames, name)
		if n.Name != "" && n.Name != "someone" {
			plain = append(plain, [2]string{n.Name, map[bool]string{true: "one of your crew, died while you were out with " + playerName(), false: "died right in front of you"}[n.Following || n.Guard || was]})
		}
	}
	what := strings.Join(deadNames, " and ")
	verb := "just died"
	if len(dead) == 1 {
		verb = "just died"
	}
	// the companions who are here and alive
	var comps []Ped
	isDead := map[string]bool{}
	for _, id := range dead {
		isDead[id] = true
	}
	for _, p := range s.Peds {
		if isDead[p.ID] || p.Dead || !(p.Follower || p.Guard) {
			continue
		}
		if dx != 0 || dy != 0 {
			if dist(p.X, p.Y, p.Z, dx, dy, dz) > 60 {
				continue
			}
		} else if s.distToPlayer(p) > 60 {
			continue
		}
		comps = append(comps, p)
	}
	// (2.1.40) a companion who died: every other companion and anyone in the crew lately has it on record,
	// even when they weren't right there
	if anyCompanion {
		here := map[string]bool{}
		for _, c := range comps {
			here[c.ID] = true
		}
		compSeenMu.Lock()
		var crew []string
		for cid, t := range compSeenAt {
			if time.Since(t) < 2*time.Hour && !isDead[cid] && !here[cid] {
				crew = append(crew, cid)
			}
		}
		compSeenMu.Unlock()
		for _, cid := range crew {
			for _, d := range plain {
				rememberDeath(firstNonEmpty(npcSnapshot(cid).Key, cid), d[0], "one of the crew, died while out with "+playerName()+" (you weren't there)")
			}
		}
	}
	if len(comps) == 0 {
		return
	}
	imp := 0.75
	if anyCompanion {
		imp = 0.95
	}
	// (2.2.13) each companion's own words for the dead: a name only if they knew it (Kavya screamed "Juana!" for a
	// stranger you'd just run over: her memory of it had been written with the name)
	whatFor := func(viewer string) (string, [][2]string) {
		var names []string
		var pl [][2]string
		for i, id := range dead {
			n := npcSnapshot(id)
			nm := deadNames[i]
			if n.Name != "" && !knowsNameOf(viewer, id) && !knowsNameOf(viewer, n.Key) {
				male := n.Male
				if p, ok := s.ped(id); ok {
					male = p.Male
				}
				g := "a woman"
				if male {
					g = "a man"
				}
				nm = strings.Replace(nm, n.Name, g+" you didn't know", 1)
			} else {
				for _, d := range plain {
					if d[0] == n.Name {
						pl = append(pl, d)
					}
				}
			}
			names = append(names, nm)
		}
		return strings.Join(names, " and "), pl
	}
	for _, c := range comps {
		n := npcSnapshot(c.ID)
		what, plain := whatFor(c.ID)
		for _, d := range plain {
			rememberDeath(firstNonEmpty(n.Key, c.ID), d[0], d[1])
		}
		mem := fmt.Sprintf("%s %s right in front of you while you were out with %s.", what, verb, playerName())
		addMemory(c.ID, mem)
		if n.Key != "" {
			storeMemory(n.Key, mem, MemoryOpts{Importance: imp, Emotion: map[bool]string{true: "grief", false: "shaken"}[anyCompanion], Tags: []string{"death", "witnessed"}, Source: "death", Actors: dead})
		}
	}
	// one of them says it out loud, now (the closest to the player)
	best := comps[0]
	for _, c := range comps[1:] {
		if s.distToPlayer(c) < s.distToPlayer(best) {
			best = c
		}
	}
	what, _ = whatFor(best.ID)
	trig := fmt.Sprintf("(%s %s right next to you. React out loud NOW, in your own way: shock, grief, anger, fear, a curse, their name if you knew it - whatever you really feel. One or two short sentences.)", what, verb)
	if anyCompanion {
		trig = fmt.Sprintf("(%s %s right next to you - someone who was with you and %s. This hits hard. React out loud NOW: shock, grief, rage, saying their name. One or two short sentences.)", what, verb, playerName())
	}
	id := best.ID
	requestSpeak(P1Directed, "companion-death", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
	docWrite("death", fmt.Sprintf("companions react: %s %s (%d companion(s) saw it)", what, verb, len(comps)))
}
