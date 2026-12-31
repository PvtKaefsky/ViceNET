package main

// (2.5.4) What comes to mind, from what's going on, not only from the words said. (2.5.5) Generalized: the cue is
// built from the speaker's own situation (where *they* are, what *they're* doing, who's around *them*, who they're
// talking to, what's being said, what they're worried about, how they feel), and memories come back through any
// of several paths at once, ranked together:
//   - shared history with the person in front of them
//   - themes (a betrayal brings back another broken trust, whatever kind of event it was)
//   - associations (this place, these people, this activity)
//   - expectations (what they've learned about this person)
//   - concerns (what's still unresolved with them)
//   - the situation (riding with a driver, a robbery starting)
//   - words (a direct question about the past reaches back further)
// Then deduplicated by episode and kept small. Being included in a prompt isn't being talked about.
//
// The result is sorted by purpose, so a person isn't made to explain their mood or recite their past:
//   tone:     how recent life has left them, who they're becoming, their outlook
//   relation: what they've learned about the one in front of them
//   memory:   things they really lived through that fit now (one or two)
//   topic:    an unresolved concern they might bring up (or not)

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
	Themes              []string
	Concerns            []string
}

var pastQuestionRe = regexp.MustCompile(`(?i)\b(remember|recall|last time|that time|the other (day|night)|yesterday|back when|what happened (at|with|when)|you were there|we were|did we|have we ever|ever since)\b`)

// buildRecallCue: the cue, from the speaker's own place in the game and the line.
func buildRecallCue(n NPC, s *Snapshot, target, trigger string) RecallCue {
	said := quotedPart(trigger)
	c := RecallCue{SpeakerKey: n.Key, TargetKey: target, Trigger: said, IsDirectQuestion: said != "" && pastQuestionRe.MatchString(said), IsAmbient: said == ""}
	if t := npcSnapshot(target); t.Key != "" {
		c.TargetKey = t.Key
	}
	if s != nil {
		x, y, in := s.Player.X, s.Player.Y, s.Player.Interior
		p, ok := s.ped(n.ID)
		if ok {
			x, y, in = p.X, p.Y, intOf(p) // (2.5.5) where the speaker is, not the player
			c.IsPassenger = p.Veh && !p.Drv
			c.IsDriving = p.Drv
			if c.IsPassenger && p.Inpv {
				c.DriverKey = "player"
				if !s.Player.Drv {
					c.DriverKey, _, _ = journeyPeople(s)
				}
			}
		}
		c.PlaceName, c.District = describeLocation(x, y, in), districtAt(x, y)
		for _, o := range s.Peds {
			if o.Human && !o.Dead && o.ID != n.ID && math.Hypot(o.X-x, o.Y-y) < 20 {
				if k := npcSnapshot(o.ID).Key; k != "" {
					c.PresentActorKeys = append(c.PresentActorKeys, k)
				}
			}
		}
		if math.Hypot(s.Player.X-x, s.Player.Y-y) < 20 {
			c.PresentActorKeys = append(c.PresentActorKeys, "player")
		}
	}
	if a, ok := liveRobberyWith(n.ID); ok {
		c.CurrentActivity = a.Type
	} else if a, ok := liveActivityWith(n.ID); ok {
		c.CurrentActivity = a
	}
	c.EmotionalState = effectiveEmotionalState(n.Key)
	c.Themes = themesFromText(said)
	for _, cn := range relevantConcernsFor(n.Key, c.TargetKey) {
		c.Concerns = append(c.Concerns, cn.Theme)
		c.Themes = append(c.Themes, cn.Theme)
	}
	return c
}

// liveActivityWith: the activity they're part of right now ("" none).
func liveActivityWith(entity string) (string, bool) {
	actsMu.Lock()
	defer actsMu.Unlock()
	for _, a := range actsLive {
		if _, in := a.Involvement[entity]; in && a.Confidence >= 0.5 {
			return a.Type, true
		}
	}
	return "", false
}

// recall paths: each scores an episode 0..1 for its own reason
func recallBySharedHistory(c RecallCue, e ExperienceEpisode) float64 {
	if c.TargetKey != "" && (containsStr(e.ActorKeys, c.TargetKey) || e.ParticipantRoles[c.TargetKey] != "") {
		return 1
	}
	for _, k := range c.PresentActorKeys {
		if containsStr(e.ActorKeys, k) {
			return 0.5
		}
	}
	return 0
}

func recallByTheme(c RecallCue, e ExperienceEpisode) float64 { return themeOverlap(c.Themes, e.Themes) }

func recallByAssociation(c RecallCue, e ExperienceEpisode) float64 {
	switch {
	case e.PlaceName != "" && strings.EqualFold(e.PlaceName, c.PlaceName):
		return 1
	case e.Subcategory != "" && e.Subcategory == c.CurrentActivity:
		return 0.8
	case e.District != "" && e.District == c.District:
		return 0.25
	}
	return 0
}

func recallBySemanticSimilarity(c RecallCue, e ExperienceEpisode) float64 {
	if c.Trigger == "" {
		return 0
	}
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
	if len(kw) == 0 {
		return 0
	}
	return math.Min(1, float64(hits)/2)
}

func recallByExpectation(c RecallCue, e ExperienceEpisode, key string) float64 {
	if c.TargetKey == "" || e.Subject != c.TargetKey {
		return 0
	}
	for _, b := range learnedBeliefsAbout(key, c.TargetKey) {
		if containsStr(b.EvidenceEpisodeIDs, e.ID) && b.Confidence >= 0.3 {
			return 1 // the evidence behind what they expect of this person
		}
	}
	return 0
}

func recallByPersonalConcern(c RecallCue, e ExperienceEpisode, key string) float64 {
	for _, cn := range relevantConcernsFor(key, c.TargetKey) {
		if containsStr(cn.SupportingEpisodes, e.ID) {
			return 1
		}
	}
	return 0
}

func recallBySituation(c RecallCue, e ExperienceEpisode) float64 {
	if c.IsPassenger && e.Category == "driving" && e.Subject == c.DriverKey {
		return 1
	}
	if c.CurrentActivity == "suspected_robbery" && e.Category == "robbery" {
		return 1
	}
	return 0
}

// recallAutobiographicalExperience: an episode that is a milestone or a chapter of their life.
func recallAutobiographicalExperience(key string, e ExperienceEpisode) float64 {
	a := autobiographicalStateFor(key)
	for _, m := range a.PersonalMilestones {
		if m.EpisodeID == e.ID {
			return 0.6
		}
	}
	return 0
}

// scoreExperienceRelevance: the paths together (never importance alone: an unrelated intense memory doesn't fit).
func scoreExperienceRelevance(c RecallCue, e ExperienceEpisode, p PersonalExperience) float64 {
	shared := recallBySharedHistory(c, e)
	theme := recallByTheme(c, e)
	assoc := recallByAssociation(c, e)
	sem := recallBySemanticSimilarity(c, e)
	expect := recallByExpectation(c, e, c.SpeakerKey)
	concern := recallByPersonalConcern(c, e, c.SpeakerKey)
	sit := recallBySituation(c, e)
	auto := recallAutobiographicalExperience(c.SpeakerKey, e)
	age := time.Since(e.EndedAt).Hours()
	recency := 1 / (1 + age/48)
	if c.IsDirectQuestion {
		recency = math.Max(recency, 0.6) // asked about the past: older ones count too
	}
	unresolved := 0.0
	if p.LastDiscussedAt.IsZero() && age < 1 {
		unresolved = 1
	}
	tie := math.Max(math.Max(shared, sit), math.Max(math.Max(theme, assoc), math.Max(sem, math.Max(expect, concern))))
	if tie == 0 && unresolved == 0 {
		return 0 // nothing ties it to now
	}
	rel := 0.18*sem + 0.14*math.Max(sit, shared) + 0.12*theme + 0.1*assoc + 0.1*expect + 0.1*concern + 0.08*p.EmotionalImpact +
		0.06*recency + 0.06*p.PersonalImportance + 0.03*auto + 0.03*unresolved
	if e.Routine && sem < 0.5 && !c.IsDirectQuestion {
		rel *= 0.5
	}
	return rel
}

type recallCand struct {
	E     ExperienceEpisode
	P     PersonalExperience
	Score float64
}

// recallExperienceCandidates: their episodes that fit the cue, best first, one per episode.
func recallExperienceCandidates(c RecallCue, limit int) []recallCand {
	var out []recallCand
	for _, x := range episodesOf(c.SpeakerKey) {
		if r := scoreExperienceRelevance(c, x.E, x.P); r >= 0.12 {
			out = append(out, recallCand{x.E, x.P, r})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// diversifyRecalledMemories: one per situation or activity, at most two of a kind, best first.
func diversifyRecalledMemories(l []recallCand, max int) []ExperienceEpisode {
	var out []ExperienceEpisode
	seenSrc, seenCat := map[string]bool{}, map[string]int{}
	for _, x := range l {
		if len(out) >= max {
			break
		}
		if (x.E.SituationID != "" && seenSrc[x.E.SituationID]) || (x.E.ActivityID != "" && seenSrc[x.E.ActivityID]) {
			continue
		}
		if seenCat[x.E.Category] >= 2 {
			continue
		}
		if x.E.SituationID != "" {
			seenSrc[x.E.SituationID] = true
		}
		if x.E.ActivityID != "" {
			seenSrc[x.E.ActivityID] = true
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

// buildExperienceContext: the lines for the prompt and, aligned with them, the episode each line is about ("" for
// a line about none). The compiler keeps or trims lines; only the episodes of lines that stay count as exposed.
func buildExperienceContext(n NPC, s *Snapshot, speaker, target, trigger string, combat bool) ([]string, []string) {
	if !expOn() || !C().ExpRecall || n.Key == "" || n.VNID == "" || combat {
		return nil, nil // in a fight: the fight comes first
	}
	return buildPersonalContinuityContext(n, s, target, trigger)
}

// buildPersonalContinuityContext / compilePersonalContinuity: who they've become and what fits now, by purpose.
func buildPersonalContinuityContext(n NPC, s *Snapshot, target, trigger string) ([]string, []string) {
	c := buildRecallCue(n, s, target, trigger)
	var lines, refs []string
	add := func(l, ref string) {
		if l != "" {
			lines, refs = append(lines, l), append(refs, ref)
		}
	}
	tname := npcName(target)
	if target == "player" {
		tname = playerName()
	}
	// memory: what they lived through that fits now (situation first: riding with a driver, a robbery starting)
	if c.IsPassenger {
		for _, l := range drivingExperienceNote(n, s) {
			add("[memory] Riding with them: "+l, "")
		}
	}
	if c.CurrentActivity == "suspected_robbery" {
		for _, l := range preActivityExperienceNote(n) {
			add("[memory] This reminds you of: "+l, "")
		}
	}
	limit := max(4, C().ExpCandidateLimit)
	cool := time.Duration(max(60, C().ExpTopicCooldownS)) * time.Second
	for _, e := range diversifyRecalledMemories(recallExperienceCandidates(c, limit), 2) {
		p, _ := experienceForNPC(n.Key, e.ID)
		if !c.IsDirectQuestion && time.Since(p.LastDiscussedAt) < cool {
			continue // just talked about it: not again
		}
		lead := "You remember"
		switch {
		case p.Perception == "told_later":
			lead = "You were told (by " + firstNonEmpty(speakerWords(p.Source), "someone") + ", not there yourself)"
		case c.TargetKey != "" && experienceKnownByBoth(e.ID, n.Key, c.TargetKey):
			lead = "You and " + tname + " were both there"
		case e.PlaceName != "" && strings.EqualFold(e.PlaceName, c.PlaceName):
			lead = "Here"
		}
		body := e.Summary
		if p.Perception == "told_later" || len(experienceFactsFor(n.Key, e.ID)) < len(e.Facts) {
			if r := renderPersonalExperienceSummary(n.Key, e.ID); r != "" {
				body = r // only what they know of it
			}
		}
		line := fmt.Sprintf("[memory] %s (%s): %s", lead, humanAgo(e.EndedAt), body)
		if p.SubjectiveMeaning != "" {
			line += " " + p.SubjectiveMeaning
		}
		add(line, e.ID)
	}
	// relation: what they've learned about the one in front of them (surest first), and what that person means
	if c.TargetKey != "" && !c.IsPassenger {
		subj := c.TargetKey
		if target == "player" {
			subj = "player"
		}
		for _, t := range relevantSocialExpectations(n.Key, subj, tname, 2) {
			add("[relation] About "+tname+": "+t, "")
		}
	}
	for _, l := range relevantAssociationContext(n.Key, c.PlaceName, append([]string{c.TargetKey}, c.PresentActorKeys...), c.CurrentActivity) {
		add("[tone] "+l, "")
	}
	// topic: something unresolved with them they might bring up (or not)
	for _, cn := range relevantConcernsFor(n.Key, c.TargetKey) {
		if time.Since(cn.LastAddressedAt) < cool {
			continue
		}
		ref := ""
		if len(cn.SupportingEpisodes) > 0 {
			ref = cn.SupportingEpisodes[len(cn.SupportingEpisodes)-1]
		}
		add("[topic] On your mind: "+cn.Description+" (bring it up only if it fits)", ref)
		break
	}
	// tone: how recent life has left them, who they're becoming, how they see things
	add(prefixed("[tone] ", experienceMoodNote(n.Key)), "")
	add(prefixed("[tone] ", personalityDevelopmentNote(n)), "")
	for _, l := range worldviewContext(n.Key) {
		add("[tone] "+l, "")
		break
	}
	for _, l := range relevantAutobiographicalContext(n.Key, c.TargetKey) {
		add("[tone] "+l, "")
	}
	if C().ExpDebug && len(lines) > 0 {
		expLog("experience-recall", fmt.Sprintf("%s: %d lines for %q", n.Name, len(lines), truncate(c.Trigger, 60)))
	}
	return lines, refs
}

func prefixed(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

// compilePersonalContinuity: the lines as they go into the prompt (the purpose tags made readable).
func compilePersonalContinuity(lines []string) []string {
	out := make([]string, 0, len(lines))
	r := strings.NewReplacer("[memory] ", "", "[relation] ", "", "[tone] ", "(how you are, not something to say) ", "[topic] ", "")
	for _, l := range lines {
		out = append(out, r.Replace(l))
	}
	return out
}

// summarizeCurrentPersonalityState: who they are right now in one line (for bios and the dashboard).
func summarizeCurrentPersonalityState(n NPC) string {
	var l []string
	if m := effectiveEmotionalState(n.Key); m != "" {
		l = append(l, "lately "+m)
	}
	if d := personalityDevelopmentNote(n); d != "" {
		l = append(l, strings.TrimSuffix(d, "."))
	}
	return strings.Join(l, "; ")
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

// compactExperienceContext: the lines that fit the share, in order of purpose (memories and the relation first,
// tone last: the first lines matter most).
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
