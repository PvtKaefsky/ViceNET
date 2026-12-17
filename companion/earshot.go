package main

import (
	"fmt"
	"strings"
)

// (2.1.45) Within earshot: who's close enough to hear a line. People don't talk about someone in the third
// person while that person stands right there and hears every word ("he's been acting weird" with him two
// steps away): they talk to them, or about something else.

const earshotM = 15.0

// earshotPeople: the player (when close enough to any of the speakers) and the other people around them,
// nearest first, by how the first speaker knows them (a name they know, otherwise the look). The speakers
// themselves aren't listed.
func earshotPeople(s *Snapshot, speakers []string) (playerNear bool, playerM float64, others []string) {
	if s == nil || len(speakers) == 0 {
		return false, 0, nil
	}
	var sp []Ped
	skip := map[string]bool{}
	for _, id := range speakers {
		skip[id] = true
		if id == "player" {
			continue
		}
		if p, ok := s.ped(id); ok {
			sp = append(sp, p)
		}
	}
	if len(sp) == 0 {
		return false, 0, nil
	}
	near := func(x, y, z float64) float64 {
		best := 1e9
		for _, p := range sp {
			if d := dist3(p.X, p.Y, p.Z, x, y, z); d < best {
				best = d
			}
		}
		return best
	}
	if !skip["player"] {
		if d := near(s.Player.X, s.Player.Y, s.Player.Z); d <= earshotM {
			playerNear, playerM = true, d
		}
	}
	first := speakers[0]
	for _, x := range s.Peds {
		if len(others) >= 5 {
			break
		}
		if skip[x.ID] || !x.Human || x.Dead || x.Down {
			continue
		}
		if near(x.X, x.Y, x.Z) > earshotM {
			continue
		}
		name := npcName(x.ID)
		if !knowsNameOf(first, x.ID) || name == "" || name == "someone" {
			name = lookOf(x)
		}
		if name != "" {
			others = append(others, name)
		}
	}
	return
}

// earshotNote: the rule, for a line or a scene the speakers say out loud. Empty when nobody's close.
func earshotNote(s *Snapshot, speakers []string, talkingTo string) string {
	pn, pm, others := earshotPeople(s, speakers)
	var who []string
	if pn && talkingTo != "player" {
		who = append(who, fmt.Sprintf("%s (right here, %.0f m away)", playerName(), pm))
	}
	for _, o := range others {
		if o != npcName(talkingTo) {
			who = append(who, o)
		}
	}
	if len(who) == 0 {
		return ""
	}
	return "Within earshot (they hear every word): " + strings.Join(who, ", ") + ". Never talk about someone who's within earshot in the third person as if they weren't there (no \"he's been...\", \"she always...\", gossip, judging them, guessing what they're up to): say it to them, include them, or talk about something else."
}
