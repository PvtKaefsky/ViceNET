package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// (2.1.47) You got wasted or busted: your companions know it. What happened is noted the moment it happens (a
// shootout with the police, a fight with a few people, an arrest at N stars); once you're back on your feet (the
// game moved you to a hospital or a police station, or you got up where you fell), every companion with you is
// back to full health, and the first thing one of them says is about it: you being okay, the fight you lost or
// the cops who took you in, and trying again when that makes sense. For 15 minutes after, it's part of what
// they know in every line.

type defeatRec struct {
	kind string // "wasted" or "busted"
	what string // one line: what happened
	at   time.Time
}

var (
	defeatMu   sync.Mutex
	lastDefeat defeatRec
)

func noteDefeat(s *Snapshot, kind string, stars int) {
	p := playerName()
	what := ""
	cops, foes := 0, 0
	if s != nil {
		for _, q := range s.Peds {
			if q.Dead || !q.Human || q.Follower || q.Guard || s.distToPlayer(q) > 60 {
				continue
			}
			if !(q.Combat || q.Shoot) || !(q.Tgt == "player" || isCompanionID(q.Tgt) || q.Rel >= 5) {
				continue
			}
			if q.Grp == 0xA49E591C {
				cops++
			} else {
				foes++
			}
		}
	}
	switch kind {
	case "busted":
		what = p + " got arrested by the police"
		if stars > 0 {
			what += fmt.Sprintf(" with %d star%s on him", stars, plural(stars))
		}
		if cops > 1 {
			what += fmt.Sprintf(" (%d cops closed in)", cops)
		}
		what += "; he's out again now"
	default:
		switch {
		case cops > 0 && foes == 0:
			what = fmt.Sprintf("%s got shot down in a shootout with the police (%d cop%s)", p, cops, plural(cops))
		case foes > 0:
			what = fmt.Sprintf("%s got taken down in a fight with %d %s", p, foes, map[bool]string{true: "person", false: "people"}[foes == 1])
			if cops > 0 {
				what += " and the police"
			}
		default:
			what = p + " went down hard (wasted)"
		}
		what += "; he's been patched up and is back on his feet now"
	}
	if s != nil && !s.Player.Male {
		what = strings.NewReplacer(" him", " her", " he's", " she's", " his", " her").Replace(what)
	}
	defeatMu.Lock()
	lastDefeat = defeatRec{kind, what, time.Now()}
	defeatMu.Unlock()
	// (2.1.84) busted or wasted wipes the slate: the wanted level is gone and the cops aren't after anyone any
	// more. What the police had seen this chase (the car, the clothes) and the laying-low state are cleared, so
	// nobody talks about a chase that's over.
	polSawMu.Lock()
	psCar, psCarMK, psOutfit, psOutKey = "", "", "", 0
	psCarAt, psOutAt, psEnded = time.Time{}, time.Time{}, time.Time{}
	polSawMu.Unlock()
	llActive, llSaid, llStars, wantedMax = false, false, 0, 0
	for _, n := range personas() {
		if (n.Following || n.Guard) && !n.Deceased {
			addMemory(n.Key, "That day "+what+".")
		}
	}
}

func recentDefeat() (defeatRec, bool) {
	defeatMu.Lock()
	defer defeatMu.Unlock()
	return lastDefeat, lastDefeat.kind != "" && time.Since(lastDefeat.at) < 15*time.Minute
}

// defeatNote: part of a companion's context for 15 minutes after.
func defeatNote(speaker string) []string {
	d, ok := recentDefeat()
	if !ok || !isCompanionID(speaker) {
		return nil
	}
	out := []string{fmt.Sprintf("Not long ago (%s) %s. You were with them; you know.", ago(d.at), d.what)}
	// (2.1.84) the slate is clean after it (unless they're wanted again since)
	if s := currentWorld(); s != nil && s.Player.Wanted == 0 {
		why := "getting wasted"
		if d.kind == "busted" {
			why = "the arrest"
		}
		out = append(out, "Since "+why+" the slate is wiped: "+playerName()+"'s wanted level is gone, no cops are after you now, and the old chase is over. Don't talk as if the police are still looking for you, still on your tail or know your car: that ended with it.")
	}
	return out
}

// afterDefeat: everyone with you back to full health, then one of them speaks first, about it.
func afterDefeat() {
	d, ok := recentDefeat()
	if !ok {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	var first Ped
	for _, p := range s.Peds {
		if !(p.Follower || p.Guard) || p.Dead || s.distToPlayer(p) > 40 {
			continue
		}
		act("heal_full", npcSnapshot(p.ID), "", "")
		if first.ID == "" || s.distToPlayer(p) < s.distToPlayer(first) {
			first = p
		}
	}
	if first.ID == "" {
		return
	}
	about := "the fight you lost"
	if d.kind == "busted" {
		about = "the cops who arrested you"
	}
	trig := "(You're back with " + playerName() + ": " + d.what + ". The first thing you say is about that: how they're feeling now, " + about +
		", and, if it makes sense, going back to try again (or not). The wanted level and the chase are wiped by it: nobody's after you now. Say it to " + playerName() + ", in your own words.)"
	id := first.ID
	time.Sleep(1500 * time.Millisecond)
	requestSpeak(P1Directed, "defeat", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 0, t) })
}
