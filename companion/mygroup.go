package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// "My Group" (2.0.33): with two or more companions around, the people strip under the text box has My Group
// next to Auto. A line said to it is said to all of them: every one of them hears it (their history), the one
// it fits best answers (named in the line, else the closest), and another may add their own take.

const groupTarget = "group"

// groupCompanions: the player's companions in earshot (closest first).
func groupCompanions(s *Snapshot) []Ped {
	if s == nil {
		return nil
	}
	var out []Ped
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && !p.Dead && s.distToPlayer(p) <= nearbyR()+10 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return s.distToPlayer(out[i]) < s.distToPlayer(out[j]) })
	return out
}

// sayToGroup: false when no companion is here (the line goes the usual way).
func sayToGroup(text, source string) bool {
	s := currentWorld()
	comps := groupCompanions(s)
	if len(comps) == 0 {
		return false
	}
	showSubtitle(playerName(), text, 0)
	var names []string
	for _, c := range comps {
		names = append(names, npcName(c.ID))
	}
	// who answers: someone named in the line, else the closest
	first, named := comps[0], false
	low := strings.ToLower(heardNames(text))
	for _, c := range comps {
		if fn := strings.ToLower(strings.Fields(npcName(c.ID) + " x")[0]); len(fn) > 2 && strings.Contains(low, fn) {
			first, named = c, true
			break
		}
	}
	var ids []string
	for _, c := range comps {
		ids = append(ids, c.ID)
	}
	if who := driverFirst(ids, playersDriver(s, ids), text, named); !named { // about the driving: the driver
		for _, c := range comps {
			if c.ID == who[0] {
				first = c
			}
		}
	}
	heard := strings.TrimSpace(text)
	for _, c := range comps {
		addHistory(c.ID, playerName(), heard+" (to all of you)")
		markPlayerTalk(c.ID)
		notePlayerSaid(c.ID, heard)
	}
	addDialogue("player", first.ID, heard, source, false, "group")
	publish("player", playerName()+" → my group ("+strings.Join(names, ", ")+")", heard, map[string]string{"why": "My Group"})
	trigger := fmt.Sprintf("%s says to all of you (the whole group: %s): \"%s\". Answer for yourself; the others hear it too.", playerName(), strings.Join(names, ", "), heard)
	a := first.ID
	since := time.Now()
	requestSpeak(P0Player, "", heard, 0, func(t *SpeechTurn) {
		npcRespondT(a, "player", trigger, 0, t)
		ensureBio(a)
	})
	// (2.1.53) one more of the group may add their own take, after hearing the first answer (or stays quiet)
	if len(comps) > 1 {
		second := comps[0]
		if second.ID == first.ID {
			second = comps[1]
		}
		answerInTurn(a, []string{second.ID}, playerName()+" says to the whole group ("+strings.Join(names, ", ")+")", heard, since)
	}
	return true
}
