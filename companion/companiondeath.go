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
	living := expOn()
	for _, c := range comps {
		n := npcSnapshot(c.ID)
		what, plain := whatFor(c.ID)
		for _, d := range plain {
			rememberDeath(firstNonEmpty(n.Key, c.ID), d[0], d[1])
		}
		mem := fmt.Sprintf("%s %s right in front of you while you were out with %s.", what, verb, playerName())
		addMemory(c.ID, mem)
		if n.Key != "" && !living {
			storeMemory(n.Key, mem, MemoryOpts{Importance: imp, Emotion: map[bool]string{true: "grief", false: "shaken"}[anyCompanion], Tags: []string{"death", "witnessed"}, Source: "death", Actors: dead})
		}
	}
	if living { // (2.5.4) each death its own episode; each witness their own appraisal and memory of it
		go recordDeathAftermath(dead, comps, verb)
	}
	// one of them says it out loud, now: (2.5.4) the one it means most to (who knew them best), else the closest
	best := selectDeathReactionSpeaker(s, dead, comps)
	what, _ = whatFor(best.ID)
	if living {
		if n := npcSnapshot(best.ID); n.Key != "" {
			if prior := deathExposureFor(n.Key); prior >= 2 && !anyCompanion {
				what += fmt.Sprintf(" (you've seen %d deaths up close lately: react as that leaves you, which may not be shock any more)", prior)
			}
		}
	}
	trig := fmt.Sprintf("(%s %s right next to you. React out loud NOW, in your own way: shock, grief, anger, fear, a curse, their name if you knew it - whatever you really feel. One or two short sentences.)", what, verb)
	if anyCompanion {
		trig = fmt.Sprintf("(%s %s right next to you - someone who was with you and %s. This hits hard. React out loud NOW: shock, grief, rage, saying their name. One or two short sentences.)", what, verb, playerName())
	}
	id := best.ID
	requestSpeak(P1Directed, "companion-death", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
	docWrite("death", fmt.Sprintf("companions react: %s %s (%d companion(s) saw it)", what, verb, len(comps)))
}

// (2.5.4) deaths as experiences

// deathExposureFor: how many deaths they saw up close in the last 30 days.
func deathExposureFor(key string) int { return priorSimilar(key, "death", "") }

// deathRelationshipImpact: how close they were to the dead (0 stranger .. 1 family), and as what.
func deathRelationshipImpact(key, deadKey string) (float64, string) { return closenessTo(key, deadKey) }

// selectDeathReactionSpeaker: the companion it means most to (a much closer bond outranks standing nearest); a
// tie: the closest to the player.
func selectDeathReactionSpeaker(s *Snapshot, dead []string, comps []Ped) Ped {
	best, bestScore := comps[0], -1.0
	for _, c := range comps {
		n := npcSnapshot(c.ID)
		sc := 0.0
		for _, d := range dead {
			if v, _ := closenessTo(n.Key, npcSnapshot(d).Key); v > sc {
				sc = v
			}
		}
		sc -= s.distToPlayer(c) / 1000 // a hair: the closest wins a tie
		if sc > bestScore {
			best, bestScore = c, sc
		}
	}
	return best
}

// planDeathReaction is the trigger above; the reaction later (after a fight) is a pending reaction
// (experience_topics.go).

// recordDeathAftermath: an episode per death: the witnesses here, and the crew who weren't (told later).
func recordDeathAftermath(dead []string, comps []Ped, verb string) {
	for _, d := range dead {
		dn := npcSnapshot(d)
		ep := &ExperienceEpisode{Category: "death", Subcategory: "stranger", Factors: map[string]bool{"violent": gunfireLately()},
			ParticipantRoles: map[string]string{"dead": dn.Key}, Importance: 0.7, OutcomeConfidence: 1}
		if dn.Key != "" {
			ep.ActorKeys = []string{dn.Key}
			if dn.Following || dn.Guard || wasCompanionRecently(d) {
				ep.Subcategory, ep.Importance = "companion", 0.95
			} else if dn.Persistent {
				ep.Subcategory = "known"
			}
		}
		if s := currentWorld(); s != nil {
			ep.PlaceName = describeLocation(s.Player.X, s.Player.Y, s.Player.Interior)
			ep.District, ep.GameEndedAt = districtAt(s.Player.X, s.Player.Y), clockText(s)
		}
		var people []PersonalExperience
		allKnow := dn.Name != ""
		for _, c := range comps {
			n, ok := experienceKeyOf(c.ID)
			if !ok {
				continue
			}
			if dn.Name != "" && !knowsNameOf(c.ID, d) && !knowsNameOf(c.ID, dn.Key) {
				allKnow = false
			}
			people = append(people, PersonalExperience{NPCKey: n.Key, Role: "witness", Perception: "direct_witness", Confidence: 1})
		}
		if len(people) == 0 {
			continue
		}
		// the facts in words everyone there can have: the name only when they all knew it
		who := "Someone you didn't know"
		if allKnow {
			who = dn.Name
		}
		if ep.Subcategory == "companion" {
			who += " (one of the crew)"
		}
		ep.Summary = fmt.Sprintf("%s %s right in front of you while you were out with %s.", who, verb, playerName())
		commitEpisode(ep, people)
	}
}
