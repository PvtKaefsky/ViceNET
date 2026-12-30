package main

// (2.5.4) What comes to mind, from what's going on, not only from the words said. Riding in the player's car
// again brings back the drives with them; a robbery starting brings back the last ones; being somewhere again
// brings back what happened there; the person in front of you brings back what you lived through together; a
// question about the past reaches back as far as it needs. The game state builds the cue (RecallCue); the
// episodes and beliefs answer it; the Context Compiler gives it its own small share of the prompt (never all of it).
// Nothing relevant: nothing (a greeting stays a greeting). Being put in the prompt isn't being talked about: that's
// marked only when the line about it comes out (experience_topics.go).

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

type RecallCue struct {
	SpeakerKey          string
	TargetKey           string
	Trigger             string
	Intent              string
	CurrentActivity     string
	CurrentSituation    string
	CurrentEpisodeID    string
	PresentActorKeys    []string
	PlaceID             string
	PlaceName           string
	District            string
	IsDriving           bool
	IsPassenger         bool
	DriverKey           string
	RecentOccurrenceIDs []string
	EmotionalState      string
	IsAmbient           bool
	IsDirectQuestion    bool
}

var pastQuestionRe = regexp.MustCompile(`(?i)\b(remember|recall|last time|that time|the other (day|night)|yesterday|back when|what happened (at|with|when)|you were there|we were|did we|have we ever|ever since)\b`)

// buildRecallCue: the cue, from the game state and the line.
func buildRecallCue(n NPC, s *Snapshot, target, trigger string) RecallCue {
	said := quotedPart(trigger)
	c := RecallCue{SpeakerKey: n.Key, TargetKey: target, Trigger: said, IsDirectQuestion: said != "" && pastQuestionRe.MatchString(said), IsAmbient: said == ""}
	if t := npcSnapshot(target); t.Key != "" {
		c.TargetKey = t.Key
	}
	if s != nil {
		c.PlaceName = describeLocation(s.Player.X, s.Player.Y, s.Player.Interior)
		c.District = districtAt(s.Player.X, s.Player.Y)
		if p, ok := s.ped(n.ID); ok {
			c.IsPassenger = p.Inpv && !p.Drv
			c.IsDriving = p.Drv
			if c.IsPassenger {
				c.DriverKey = "player"
				if !s.Player.Drv {
					c.DriverKey, _, _ = journeyPeople(s)
				}
			}
		}
		for _, p := range s.Peds {
			if p.Human && !p.Dead && s.distToPlayer(p) < 20 {
				if k := npcSnapshot(p.ID).Key; k != "" && k != n.Key {
					c.PresentActorKeys = append(c.PresentActorKeys, k)
				}
			}
		}
	}
	if a, ok := liveRobberyWith(n.ID); ok {
		c.CurrentActivity = a.Type
	}
	c.EmotionalState = effectiveEmotionalState(n.Key)
	return c
}

// scoreExperienceRelevance: how much an episode fits the cue (0..1): the situation it matches, the people, the
// place, the words, how much it meant, how recent, whether it's still unsaid. Importance alone never makes an
// unrelated one fit.
func scoreExperienceRelevance(c RecallCue, e ExperienceEpisode, p PersonalExperience) float64 {
	sit, act, place, sem := 0.0, 0.0, 0.0, 0.0
	if c.IsPassenger && e.Category == "driving" && e.Subject == c.DriverKey {
		sit = 1
	}
	if c.CurrentActivity == "suspected_robbery" && e.Category == "robbery" {
		sit = 1
	}
	for _, k := range c.PresentActorKeys {
		if containsStr(e.ActorKeys, k) || e.ParticipantRoles[k] != "" {
			act = 1
		}
	}
	if c.TargetKey != "" && (containsStr(e.ActorKeys, c.TargetKey) || e.ParticipantRoles[c.TargetKey] != "") {
		act = 1
	}
	if e.PlaceName != "" && strings.EqualFold(e.PlaceName, c.PlaceName) {
		place = 1
	} else if e.District != "" && e.District == c.District {
		place = 0.3
	}
	if c.Trigger != "" {
		words := map[string]bool{}
		for _, w := range tokens(strings.ToLower(c.Trigger)) {
			words[w] = true
		}
		hits := 0
		kw := episodeKeywords(e)
		for _, k := range kw {
			if words[k] {
				hits++
			}
		}
		if len(kw) > 0 {
			sem = math.Min(1, float64(hits)/2)
		}
	}
	age := time.Since(e.EndedAt).Hours()
	recency := 1 / (1 + age/48)
	if c.IsDirectQuestion {
		recency = math.Max(recency, 0.6) // asked about the past: older ones count too
	}
	emo := p.EmotionalImpact
	unresolved := 0.0
	if p.LastDiscussedAt.IsZero() && age < 1 {
		unresolved = 1
	}
	rel := 0.20*sem + 0.20*max(sit, act*0.5) + 0.15*act + 0.10*emo + 0.10*place + 0.10*recency + 0.10*p.PersonalImportance + 0.05*unresolved
	if sit == 0 && act == 0 && place < 1 && sem == 0 && unresolved == 0 {
		return 0 // nothing ties it to now
	}
	return rel
}

// recallExperienceCandidates: their episodes that fit the cue, the best first (scored).
func recallExperienceCandidates(c RecallCue, limit int) []struct {
	E     ExperienceEpisode
	P     PersonalExperience
	Score float64
} {
	type sc = struct {
		E     ExperienceEpisode
		P     PersonalExperience
		Score float64
	}
	var out []sc
	for _, x := range episodesOf(c.SpeakerKey) {
		if r := scoreExperienceRelevance(c, x.E, x.P); r >= 0.18 {
			out = append(out, sc{x.E, x.P, r})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// diversifyRecalledMemories: one per situation (not five lines of one fight), one of a kind unless the cue is
// about that kind, and a good one beside a bad one when both fit (counterevidence).
func diversifyRecalledMemories(l []struct {
	E     ExperienceEpisode
	P     PersonalExperience
	Score float64
}, max int) []ExperienceEpisode {
	var out []ExperienceEpisode
	seenSit, seenCat := map[string]bool{}, map[string]int{}
	for _, x := range l {
		if len(out) >= max {
			break
		}
		if x.E.SituationID != "" && seenSit[x.E.SituationID] || x.E.ActivityID != "" && seenSit[x.E.ActivityID] {
			continue
		}
		if seenCat[x.E.Category] >= 2 {
			continue
		}
		seenSit[x.E.SituationID+"|"+x.E.ActivityID] = true
		if x.E.SituationID != "" {
			seenSit[x.E.SituationID] = true
		}
		if x.E.ActivityID != "" {
			seenSit[x.E.ActivityID] = true
		}
		seenCat[x.E.Category]++
		out = append(out, x.E)
	}
	return out
}

// relevantExperienceFacts: the facts of an episode for the prompt (what they know of it).
func relevantExperienceFacts(key string, epID string) []string {
	var out []string
	for _, f := range experienceFactsFor(key, epID) {
		t := f.Text
		if f.Confidence < 0.8 {
			t = "probably: " + t
		}
		out = append(out, t)
	}
	return out
}

// recentSignificantExperiences: what's still on their mind (the last hour, significant, not talked about).
func recentSignificantExperiences(key string) []ExperienceEpisode {
	var out []ExperienceEpisode
	for _, x := range episodesOf(key) {
		if time.Since(x.E.EndedAt) > time.Hour {
			break
		}
		if x.P.PersonalImportance >= 0.55 && x.P.LastDiscussedAt.IsZero() {
			out = append(out, x.E)
		}
	}
	return out
}

// recallForContext / buildExperienceContext: the lines for [YOUR RELEVANT EXPERIENCES], and the episodes in them.
func buildExperienceContext(n NPC, s *Snapshot, speaker, target, trigger string, combat bool) ([]string, []string) {
	if !expOn() || !C().ExpRecall || n.Key == "" || n.VNID == "" || combat {
		return nil, nil // in a fight: the fight comes first
	}
	c := buildRecallCue(n, s, target, trigger)
	var lines, ids []string
	used := map[string]bool{}
	tname := npcName(target)
	if target == "player" {
		tname = playerName()
	}
	// riding with someone at the wheel: what they've learned about that driver
	if c.IsPassenger {
		for _, l := range drivingExperienceNote(n, s) {
			lines = append(lines, "Riding with them: "+l)
		}
	}
	// a robbery starting: the earlier ones
	if c.CurrentActivity == "suspected_robbery" {
		for _, l := range preActivityExperienceNote(n) {
			lines = append(lines, "This reminds you of: "+l)
		}
		for _, e := range relevantPastRobberies(n.Key, 2) {
			used[e.ID] = true
			ids = append(ids, e.ID)
		}
	}
	// what fits otherwise (the place, the people, the words, still unsaid)
	limit := max(4, C().ExpCandidateLimit)
	for _, e := range diversifyRecalledMemories(recallExperienceCandidates(c, limit), 3) {
		if used[e.ID] {
			continue
		}
		p, _ := experienceForNPC(n.Key, e.ID)
		cool := time.Duration(max(60, C().ExpTopicCooldownS)) * time.Second
		if !c.IsDirectQuestion && time.Since(p.LastDiscussedAt) < cool {
			continue // just talked about it: not again
		}
		used[e.ID] = true
		ids = append(ids, e.ID)
		lead := "You remember"
		switch {
		case p.Perception == "told_later":
			lead = "You were told (by " + firstNonEmpty(npcName(p.Source), "someone") + ", not there yourself)"
		case c.TargetKey != "" && experienceKnownByBoth(e.ID, n.Key, c.TargetKey):
			lead = "You and " + tname + " were both there"
		case e.PlaceName != "" && strings.EqualFold(e.PlaceName, c.PlaceName):
			lead = "Here, " + humanAgo(e.EndedAt)
		}
		line := fmt.Sprintf("%s (%s): %s", lead, humanAgo(e.EndedAt), e.Summary)
		if p.SubjectiveMeaning != "" {
			line += " " + p.SubjectiveMeaning
		}
		lines = append(lines, line)
	}
	// what they've learned about the one in front of them (the surest, when it's sure enough)
	if c.TargetKey != "" && !c.IsPassenger {
		subj := c.TargetKey
		if target == "player" {
			subj = "player"
		}
		for _, b := range learnedBeliefsAbout(n.Key, subj) {
			if t := beliefText(b, tname); t != "" && b.Confidence >= 0.45 {
				lines = append(lines, "About "+tname+": "+t)
				break
			}
		}
	}
	if m := experienceMoodNote(n.Key); m != "" {
		lines = append(lines, m)
	}
	if d := personalityDevelopmentNote(n); d != "" {
		lines = append(lines, d)
	}
	if C().ExpDebug && len(lines) > 0 {
		expLog("experience-recall", fmt.Sprintf("%s: %d lines (%d episodes) for %q", n.Name, len(lines), len(ids), truncate(c.Trigger, 60)))
	}
	return lines, ids
}

// experienceContextBudget: the experience section's own share of a prompt, by its profile (inside the profile's
// budget, not on top of it).
func experienceContextBudget(p ctxProfile) int {
	c := C()
	switch p {
	case profSimple:
		return 80
	case profAmbient:
		return clampInt(c.ExpAmbientBudget, 60, 600, 300)
	case profTask:
		return 300
	case profComplex:
		return clampInt(c.ExpComplexBudget, 100, 1200, 700)
	}
	return clampInt(c.ExpStandardBudget, 80, 800, 400)
}

// compactExperienceContext: the lines that fit the share, in order (the first ones matter most).
func compactExperienceContext(lines []string, budget int) []string {
	var out []string
	used := 0
	for _, l := range lines {
		t := estTokens(l) + 2
		if used+t > budget && len(out) > 0 {
			break
		}
		out = append(out, l)
		used += t
	}
	return out
}
