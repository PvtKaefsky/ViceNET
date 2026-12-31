package main

// (2.5.5) The generalized living experience layer. Driving, robbery, death and danger (2.5.4) stay as specialized
// evidence providers; everything else that happens is now an experience candidate too: a gift, a round bought,
// a night out, a visit, an introduction, joining the crew, a hug, a promise kept or broken, words said to
// someone. Every eligible event is classified deterministically (no AI call): what kind of thing it was, the
// themes it carries (kindness, belonging, rejection, betrayal...) and its semantic dimensions. Then, for each
// person who really perceived it, whether it matters to *them*: an ordinary event can mean a lot to one person
// (a first visit somewhere with a partner) and nothing to another.
//
// Ordinary things are consolidated: one aggregate per person, place and kind ("went to the café again", count 7)
// that feeds familiarity and associations without 200 separate memories. Meaningful things become episodes of
// their own (commitEpisode), appraised by each person, with their own memory.
//
// The existing systems stay authoritative: activities and situations keep their own sessions (their episodes
// carry their ids, and an event already covered by one isn't turned into a second experience), relationships
// keep their own scores (nothing here adds relationship points), memory keeps the narrative.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type ExperienceDimensions struct {
	Agency             float64 `json:"agency,omitempty"`            // how much it was their own doing
	SocialImportance   float64 `json:"socialImportance,omitempty"`  // how much it's about people and ties
	PersonalRelevance  float64 `json:"personalRelevance,omitempty"` // how close to home it is
	Novelty            float64 `json:"novelty,omitempty"`           // a first time / unusual
	Valence            float64 `json:"valence,omitempty"`           // -1 bad .. +1 good (as it happened, before anyone's take)
	Threat             float64 `json:"threat,omitempty"`
	Achievement        float64 `json:"achievement,omitempty"`
	Loss               float64 `json:"loss,omitempty"`
	Responsibility     float64 `json:"responsibility,omitempty"`   // someone's duty or promise involved
	ExpectationMatch   float64 `json:"expectationMatch,omitempty"` // -1 broke what was expected .. +1 kept it
	EmotionalIntensity float64 `json:"emotionalIntensity,omitempty"`
}

// themeFamily: themes that remind of each other across completely different events (an abandonment and a broken
// promise both touch reliability and disappointment).
var themeFamily = map[string][]string{
	"betrayal": {"trust", "reliability", "disappointment", "loyalty"}, "rejection": {"belonging", "embarrassment", "loneliness"},
	"kindness": {"generosity", "affection", "trust"}, "generosity": {"kindness", "gratitude"}, "loyalty": {"trust", "belonging", "reliability"},
	"disappointment": {"reliability", "unfairness"}, "reconciliation": {"trust", "affection", "personal_growth"}, "humiliation": {"embarrassment", "unfairness", "rejection"},
	"achievement": {"personal_growth", "independence"}, "belonging": {"familiarity", "affection", "loyalty"}, "safety": {"trust", "familiarity"},
	"responsibility": {"reliability", "loyalty"}, "unfairness": {"humiliation", "disappointment"}, "affection": {"belonging", "kindness"},
	"discovery": {"novelty"}, "uncertainty": {"safety"}, "familiarity": {"belonging", "safety"}, "danger": {"safety", "uncertainty"},
	"loss": {"grief"}, "grief": {"loss"}, "trust": {"reliability", "loyalty", "safety"}, "reliability": {"trust", "responsibility"},
}

// relatedThemes: a theme and its family.
func relatedThemes(t string) []string { return append([]string{t}, themeFamily[t]...) }

// themeOverlap: how much two theme sets share (direct 1, through the family 0.5), 0..1.
func themeOverlap(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	score := 0.0
	for _, x := range a {
		best := 0.0
		for _, y := range b {
			switch {
			case x == y:
				best = 1
			case best < 0.5 && (containsStr(themeFamily[x], y) || containsStr(themeFamily[y], x)):
				best = 0.5
			}
		}
		score += best
	}
	return unit(score / float64(min(len(a), len(b))))
}

// expClass: what a kind of event is (deterministic, by type and words).
type expClass struct {
	Category string
	Themes   []string
	Dims     ExperienceDimensions
	Base     float64 // how much it matters to an ordinary person who was involved
	Routine  bool
	Subject  string // whose doing it was: "originator" (default) or "target"
}

var expClasses = map[string]expClass{
	"item_given":                {"gift", []string{"kindness", "generosity"}, ExperienceDimensions{SocialImportance: 0.7, Valence: 0.6}, 0.45, false, ""},
	"item_handed":               {"gift", []string{"kindness", "generosity"}, ExperienceDimensions{SocialImportance: 0.7, Valence: 0.6}, 0.45, false, ""},
	"gun_given":                 {"gift", []string{"trust", "responsibility"}, ExperienceDimensions{SocialImportance: 0.7, Valence: 0.3, Responsibility: 0.6}, 0.55, false, ""},
	"money_sent":                {"gift", []string{"generosity", "kindness"}, ExperienceDimensions{SocialImportance: 0.6, Valence: 0.6}, 0.5, false, ""},
	"player_bought":             {"outing", []string{"generosity"}, ExperienceDimensions{SocialImportance: 0.4, Valence: 0.4}, 0.25, true, ""},
	"shared_experience_created": {"outing", []string{"belonging", "familiarity"}, ExperienceDimensions{SocialImportance: 0.6, Valence: 0.5}, 0.35, true, ""},
	"npc_visit_arrived":         {"visit", []string{"affection", "belonging"}, ExperienceDimensions{SocialImportance: 0.6, Valence: 0.4}, 0.35, false, ""},
	"friend_arrived":            {"visit", []string{"belonging", "familiarity"}, ExperienceDimensions{SocialImportance: 0.5, Valence: 0.4}, 0.3, true, ""},
	"follower_changed":          {"milestone", []string{"belonging", "loyalty"}, ExperienceDimensions{SocialImportance: 0.8, Valence: 0.5, Novelty: 0.6}, 0.6, false, ""},
	"npc_introduced_self":       {"social", []string{"discovery"}, ExperienceDimensions{SocialImportance: 0.4, Novelty: 0.6, Valence: 0.2}, 0.2, true, ""},
	"npc_bond_set":              {"relationship", []string{"affection", "belonging"}, ExperienceDimensions{SocialImportance: 0.9, Valence: 0.5}, 0.6, false, ""},
	"paired_anim":               {"affection", []string{"affection"}, ExperienceDimensions{SocialImportance: 0.7, Valence: 0.6}, 0.35, false, ""},
	"hand_hold":                 {"affection", []string{"affection", "safety"}, ExperienceDimensions{SocialImportance: 0.7, Valence: 0.6}, 0.35, false, ""},
	"employee_hired":            {"milestone", []string{"achievement", "responsibility"}, ExperienceDimensions{Achievement: 0.6, Valence: 0.6, Novelty: 0.6}, 0.6, false, "target"},
	"employee_fired":            {"loss", []string{"rejection", "loss", "unfairness"}, ExperienceDimensions{Loss: 0.7, Valence: -0.7}, 0.7, false, "target"},
	"affair_revealed":           {"relationship", []string{"betrayal", "humiliation"}, ExperienceDimensions{Valence: -0.9, ExpectationMatch: -0.9, EmotionalIntensity: 0.9}, 0.85, false, ""},
	"meeting_started":           {"commitment", []string{"reliability", "affection"}, ExperienceDimensions{ExpectationMatch: 0.6, Valence: 0.4, Responsibility: 0.5}, 0.4, false, ""},
	"aid_used":                  {"care", []string{"kindness", "safety"}, ExperienceDimensions{Valence: 0.6, SocialImportance: 0.6}, 0.55, false, ""},
	"npc_arrived_home":          {"routine", []string{"familiarity"}, ExperienceDimensions{}, 0.05, true, ""},
	"npc_arrived_at_work":       {"routine", []string{"familiarity", "responsibility"}, ExperienceDimensions{}, 0.05, true, ""},
	"npc_household_set":         {"milestone", []string{"belonging", "independence"}, ExperienceDimensions{Novelty: 0.7, Valence: 0.4}, 0.55, false, ""},
	"quest_transaction":         {"commitment", []string{"reliability", "responsibility"}, ExperienceDimensions{Responsibility: 0.6}, 0.4, false, ""},
	"business_consequence":      {"work", []string{"responsibility"}, ExperienceDimensions{Responsibility: 0.6}, 0.4, false, ""},
	"carjacking":                {"crime", []string{"danger", "unfairness"}, ExperienceDimensions{Threat: 0.7, Valence: -0.7}, 0.7, false, ""},
	"police_called":             {"crime", []string{"danger", "responsibility"}, ExperienceDimensions{Threat: 0.4}, 0.4, false, ""},
	"trespass":                  {"conflict", []string{"unfairness"}, ExperienceDimensions{Threat: 0.3, Valence: -0.3}, 0.25, false, ""},
	"aim_at":                    {"conflict", []string{"danger"}, ExperienceDimensions{Threat: 0.9, Valence: -0.8, EmotionalIntensity: 0.8}, 0.8, false, ""},
}

// covered: events a specialized provider already turns into experiences (the situation, the death record, the
// driving journey, the activity session, the conversation): never a second experience of the same occurrence.
var expCovered = map[string]bool{"dialogue": true, "dialogue_background": true, "dialogue_player": true, "npc_death": true, "gunfire": true,
	"shots_fired": true, "fight": true, "melee": true, "attack": true, "panic": true, "threat_response": true, "vehicle_collision": true,
	"activity_completed": true, "activity_abandoned": true, "activity_recognized": true, "activity_started": true, "activity_participant_added": true,
	"activity_resumed": true, "activity_interrupted": true, "mood_change": true, "npc_flee_changed": true, "standing_close": true, "weapon_threat": true,
	"npc_schedule_changed": true, "npc_schedule_resumed": true, "npc_arrived": true, "package_apply": true, "package_remove": true, "memory_created": true,
	"npc_name_learned": true, "locomotion_started": true, "locomotion_completed": true, "locomotion_suspended": true, "player_movement": true,
	"weather_change": true, "short_lived_event": true, "vanilla_line": true, "unseen_voice": true, "npc_thoughts": true, "player_thoughts": true,
	"diary_entry_created": true, "npc_persisted": true, "location_change": true, "hotkey": true, "mod_event": true, "direct_narration": true}

// classifyExperienceEvent: what an event is as an experience (ok false: not one).
func classifyExperienceEvent(e Event) (expClass, bool) {
	if expCovered[e.Type] {
		return expClass{}, false
	}
	c, ok := expClasses[e.Type]
	if !ok {
		return expClass{}, false
	}
	c.Themes = append([]string(nil), c.Themes...)
	txt := strings.ToLower(e.Text)
	switch e.Type {
	case "paired_anim":
		switch {
		case strings.Contains(txt, "slap") || strings.Contains(txt, "headbutt") || strings.Contains(txt, "flip off"):
			c.Category, c.Themes, c.Dims.Valence, c.Base = "conflict", []string{"humiliation", "rejection"}, -0.6, 0.5
		case strings.Contains(txt, "kiss"):
			c.Themes, c.Base = append(c.Themes, "affection"), 0.5
		case strings.Contains(txt, "hug"):
			c.Themes = append(c.Themes, "kindness")
		}
	case "follower_changed":
		if strings.Contains(txt, "left") || strings.Contains(txt, "stopped") || strings.Contains(txt, "dismiss") || strings.Contains(txt, "no longer") {
			c.Category, c.Themes, c.Dims.Valence = "milestone", []string{"loss", "independence"}, -0.2
		}
	case "player_bought":
		if v, _ := e.Data["amount"].(float64); v >= 200 {
			c.Routine, c.Base = false, 0.4 // a real round, not a coffee
		}
	}
	return c, true
}

// expMemoryWeight: what the memory system already says about how much an event matters (informs, doesn't decide).
func expMemoryWeight(e Event) float64 {
	if w, ok := memTypeImportance[e.Type]; ok {
		return float64(w) / 10
	}
	return float64(e.Importance) / 5
}

// experienceEligibility: how much this event matters to this observer (0..1): the event's own weight, their part
// in it, who it involved (someone close to them matters more), whether it's a first time for them, and how sure
// they could be. Not the memory filter alone: one person's ordinary is another's milestone.
func experienceEligibility(e Event, c expClass, observer string, per ExperiencePerception) float64 {
	pw := perceptionWeight(per.Perception)
	if pw == 0 {
		return 0
	}
	score := max(c.Base, expMemoryWeight(e)*0.6)
	involved := false
	for _, a := range []string{e.Originator, e.Target} {
		k := memKey(a)
		if a == "player" {
			k = "player"
		}
		if k == observer || a == observer {
			involved = true
		}
	}
	if involved {
		score += 0.15
	} else {
		score *= 0.6
	}
	other := ""
	if e.Originator != "" && memKey(e.Originator) != observer {
		other = memKey(e.Originator)
		if e.Originator == "player" {
			other = "player"
		}
	}
	if other != "" {
		if close, _ := closenessTo(observer, other); close > 0.5 {
			score += 0.15 * close
		}
		if other == "player" && isCompanionKey(observer) {
			score += 0.05
		}
	}
	if priorSimilar(observer, c.Category, "") == 0 {
		score += 0.1 // a first time for them
	}
	return unit(score * pw * max(0.5, per.Confidence))
}

// ---------------------------------------------------------------- ingestion

// expOpen: ordinary experiences being consolidated (observer|category|place -> the aggregate in progress).
type expOpen struct {
	ep     *ExperienceEpisode
	people map[string]PersonalExperience
	last   time.Time
}

var (
	expOpenMu sync.Mutex
	expOpenL  = map[string]*expOpen{}
)

// resetExperienceTransient: what's being consolidated is dropped (a chain switch: it belongs to the old chain).
func resetExperienceTransient() {
	expOpenMu.Lock()
	expOpenL = map[string]*expOpen{}
	expOpenMu.Unlock()
	convMu.Lock()
	convOpen = map[string]*convEpisode{}
	convMu.Unlock()
}

// experienceObserveEvent: every dispatched event (dispatchEvent). Cheap: a map lookup for most.
func experienceObserveEvent(e Event) {
	if !expOn() {
		return
	}
	c, ok := classifyExperienceEvent(e)
	if !ok {
		return
	}
	if e.Perceivers == nil {
		return // no capture (an old event, a replay): no experience invented for whoever is around now
	}
	people := experienceFromObservation(e, c)
	if len(people) == 0 {
		return
	}
	ep := attachExperienceEvidence(e, c)
	var big []PersonalExperience
	for _, pe := range people {
		if c.Routine && pe.PersonalImportance < 0.5 {
			consolidateRoutine(ep, pe)
			continue
		}
		big = append(big, pe)
	}
	if len(big) > 0 {
		commitEpisode(ep, big)
	}
}

// experienceFromObservation: the people who perceived it and for whom it's worth an experience (their
// eligibility kept as its first importance).
func experienceFromObservation(e Event, c expClass) []PersonalExperience {
	var out []PersonalExperience
	for _, per := range e.Perceivers {
		key := per.NPCKey
		if key == "" {
			key = memKey(per.Entity)
		}
		n, ok := personaByKey(key)
		if !ok || n.VNID == "" || n.Deceased {
			continue
		}
		el := experienceEligibility(e, c, n.Key, per)
		if el < 0.18 {
			continue
		}
		role := per.Role
		if role == "" {
			role = "witness"
		}
		out = append(out, PersonalExperience{NPCKey: n.Key, NPCUUID: n.UUID, Role: role, Perception: per.Perception, Confidence: per.Confidence, PersonalImportance: el})
	}
	return out
}

// attachExperienceEvidence: the episode the event makes (its facts, people, place, themes).
func attachExperienceEvidence(e Event, c expClass) *ExperienceEpisode {
	ep := &ExperienceEpisode{Category: c.Category, Subcategory: e.Type, StartedAt: e.Time, EndedAt: e.Time, GameEndedAt: e.GameOccurredAt,
		OccurrenceIDs: []string{e.OccurrenceID}, Factors: map[string]bool{}, ParticipantRoles: map[string]string{}, OutcomeConfidence: 1,
		Importance: c.Base, Summary: strings.TrimSpace(e.Text), Themes: c.Themes, Dimensions: c.Dims, Routine: c.Routine, Count: 1}
	if ep.EndedAt.IsZero() {
		ep.EndedAt, ep.StartedAt = time.Now(), time.Now()
	}
	if e.X != 0 || e.Y != 0 {
		ep.PlaceName, ep.District = describeLocation(e.X, e.Y, 0), districtAt(e.X, e.Y)
	}
	subj := e.Originator
	if c.Subject == "target" {
		subj = e.Target
	}
	if subj == "player" {
		ep.Subject = "player"
	} else if k := memKey(subj); k != "" {
		ep.Subject = k
	}
	for i, a := range []string{e.Originator, e.Target} {
		k := memKey(a)
		if a == "player" {
			k = "player"
		}
		if k == "" {
			continue
		}
		ep.ActorKeys = append(ep.ActorKeys, k)
		ep.ParticipantRoles[k] = map[int]string{0: "actor", 1: "recipient"}[i]
	}
	ep.Facts = []ExperienceFact{{ID: "f1", Type: e.Type, SubjectKey: ep.Subject, Text: ep.Summary, Confidence: 1, Source: "observed", OccurrenceID: e.OccurrenceID}}
	ep.ID = "ep-" + c.Category + "-" + strings.TrimPrefix(e.OccurrenceID, "occ-")
	return ep
}

// consolidateRoutine: an ordinary thing joins this person's aggregate for the place and kind (finished after
// 20 quiet minutes, or the next time it's read).
func consolidateRoutine(ep *ExperienceEpisode, pe PersonalExperience) {
	k := pe.NPCKey + "|" + ep.Category + "|" + firstNonEmpty(ep.PlaceName, ep.District)
	expOpenMu.Lock()
	o := expOpenL[k]
	if o == nil {
		cp := *ep
		cp.ID = fmt.Sprintf("ep-routine-%s-%d", expSession, expEpSeq.Add(1))
		o = &expOpen{ep: &cp, people: map[string]PersonalExperience{}}
		expOpenL[k] = o
	} else {
		o.ep.Count++
		o.ep.EndedAt = ep.EndedAt
		o.ep.OccurrenceIDs = append(o.ep.OccurrenceIDs, ep.OccurrenceIDs...)
		for _, a := range ep.ActorKeys {
			if !containsStr(o.ep.ActorKeys, a) {
				o.ep.ActorKeys = append(o.ep.ActorKeys, a)
			}
		}
	}
	o.people[pe.NPCKey] = pe
	o.last = time.Now()
	expOpenMu.Unlock()
	go finalizeOpenExperiences(false)
}

// finalizeExperienceEpisode / finalizeOpenExperiences: aggregates quiet for 20 minutes (or all, now) are
// committed: one episode for the lot, its associations and familiarity, no story of each time.
func finalizeOpenExperiences(all bool) {
	expOpenMu.Lock()
	var done []*expOpen
	for k, o := range expOpenL {
		if all || time.Since(o.last) > 20*time.Minute {
			done = append(done, o)
			delete(expOpenL, k)
		}
	}
	expOpenMu.Unlock()
	for _, o := range done {
		finalizeExperienceEpisode(o)
	}
}

func finalizeExperienceEpisode(o *expOpen) {
	if o == nil || len(o.people) == 0 {
		return
	}
	ep := o.ep
	if ep.Count > 1 {
		ep.Summary = fmt.Sprintf("%s (%d times%s)", strings.TrimSuffix(ep.Summary, "."), ep.Count, map[bool]string{true: " at " + ep.PlaceName, false: ""}[ep.PlaceName != ""])
	}
	var people []PersonalExperience
	for _, p := range o.people {
		people = append(people, p)
	}
	sort.Slice(people, func(i, j int) bool { return people[i].NPCKey < people[j].NPCKey })
	commitEpisode(ep, people)
}

// resolveExperienceEpisode: the episode an occurrence already belongs to (an activity or situation's), so the same
// thing isn't experienced twice ("" none).
func resolveExperienceEpisode(occ string) string {
	if occ == "" {
		return ""
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for id, e := range expStore.Episodes {
		if containsStr(e.OccurrenceIDs, occ) {
			return id
		}
	}
	return ""
}

// experienceFromMemorySegment: a memory segment the memory system wrote (a conversation, a stretch of events) for
// someone: its themes become a light experience for them when it's meaningful (no AI call: the segment exists).
func experienceFromMemorySegment(key, text string, importance float64, occ []string, memID int64) {
	if !expOn() || importance < 0.6 || key == "" {
		return
	}
	for _, o := range occ {
		if resolveExperienceEpisode(o) != "" {
			return // already an experience
		}
	}
	themes := themesFromText(text)
	if len(themes) == 0 {
		return
	}
	n, ok := personaByKey(key)
	if !ok || n.VNID == "" {
		return
	}
	ep := &ExperienceEpisode{Category: "social", Subcategory: "segment", Summary: text, Themes: themes, Importance: importance * 0.8,
		OccurrenceIDs: occ, Factors: map[string]bool{}, ParticipantRoles: map[string]string{}, OutcomeConfidence: 0.7,
		Dimensions: ExperienceDimensions{SocialImportance: 0.6, Valence: themeValence(themes)}}
	// the segment memory itself is the episode's memory (linked): no second one
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, NPCUUID: n.UUID, Role: "participant", Perception: "participant", Confidence: 0.8, MemoryID: memID}})
}

var themeWordRe = map[string]*regexp.Regexp{
	"kindness":       regexp.MustCompile(`(?i)\b(kind|sweet of|helped me|looked out for|took care of)\b`),
	"generosity":     regexp.MustCompile(`(?i)\b(bought (me|us)|paid for|gave me|treated (me|us)|on (him|her|them))\b`),
	"betrayal":       regexp.MustCompile(`(?i)\b(betray|stabbed (me|us) in the back|sold (me|us) out|lied to me|went behind)\b`),
	"rejection":      regexp.MustCompile(`(?i)\b(rejected|turned (me )?down|ignored me|brushed (me )?off|left me)\b`),
	"belonging":      regexp.MustCompile(`(?i)\b(one of (us|them)|part of the (crew|group|family)|welcomed)\b`),
	"achievement":    regexp.MustCompile(`(?i)\b(pulled it off|made it|promotion|promoted|won|nailed it)\b`),
	"humiliation":    regexp.MustCompile(`(?i)\b(humiliat|embarrass|laughed at me|made a fool)\b`),
	"reconciliation": regexp.MustCompile(`(?i)\b(made up|forgave|apologi[sz]ed|patched (it|things) up|back on good terms)\b`),
	"disappointment": regexp.MustCompile(`(?i)\b(let (me|us) down|never showed|stood (me|us) up|didn't come|broke (his|her|their) (promise|word))\b`),
	"affection":      regexp.MustCompile(`(?i)\b(hugged|kissed|held my hand|love (him|her|them|you))\b`),
	"loss":           regexp.MustCompile(`(?i)\b(lost (my|our)|passed away|died|gone for good)\b`),
}

func themesFromText(t string) []string {
	var out []string
	for th, re := range themeWordRe {
		if re.MatchString(t) {
			out = append(out, th)
		}
	}
	sort.Strings(out)
	return out
}

// themeValence: the usual direction of a set of themes.
func themeValence(th []string) float64 {
	pos := map[string]bool{"kindness": true, "generosity": true, "belonging": true, "achievement": true, "reconciliation": true, "affection": true, "loyalty": true, "trust": true, "safety": true, "familiarity": true, "gratitude": true, "personal_growth": true, "discovery": true}
	neg := map[string]bool{"betrayal": true, "rejection": true, "humiliation": true, "disappointment": true, "loss": true, "unfairness": true, "embarrassment": true, "danger": true, "grief": true}
	v := 0.0
	for _, t := range th {
		if pos[t] {
			v += 0.4
		}
		if neg[t] {
			v -= 0.5
		}
	}
	return max(-1, min(1, v))
}

// ---------------------------------------------------------------- activities

// generalExperienceFromActivity: any activity that ended (dining, drinks, shopping, time together, a ride, a
// medical visit, a hangout, a meeting, a business visit...) as an experience of the people in it. The robbery
// adapter stays for suspected robberies.
func generalExperienceFromActivity(a ActivitySession) {
	if !expOn() || a.Type == "suspected_robbery" || a.Confidence < 0.5 {
		return
	}
	ep := &ExperienceEpisode{ID: "ep-act-" + a.ID, Category: activityCategory(a.Type), Subcategory: a.Type, StartedAt: a.Started, EndedAt: firstTime(a.Ended, time.Now()),
		PlaceName: a.Place, District: districtAt(a.X, a.Y), ActivityID: a.ID, SourceIDs: []string{"activity:" + a.ID}, Factors: map[string]bool{},
		ParticipantRoles: map[string]string{}, OutcomeConfidence: a.Confidence}
	ep.Outcome, ep.OutcomeConfidence = resolveActivityExperienceOutcome(a)
	ep.Dimensions, ep.Themes = activityExperienceDimensions(a, ep.Outcome)
	ep.Importance = unit(0.25 + 0.4*a.Significance + map[bool]float64{true: 0.15, false: 0}[a.OfferID != ""])
	if a.Initiator == "player" {
		ep.Subject = "player"
	} else if k := memKey(a.Initiator); k != "" {
		ep.Subject = k
	}
	var names []string
	for ent, role := range a.Involvement {
		k := memKey(ent)
		if ent == "player" {
			k = "player"
		}
		if k == "" {
			continue
		}
		ep.ActorKeys = append(ep.ActorKeys, k)
		ep.ParticipantRoles[k] = role
		if k != "player" {
			names = append(names, firstNonEmpty(a.Names[ent], npcName(ent)))
		}
	}
	sort.Strings(names)
	what := strings.ReplaceAll(a.Type, "_", " ")
	ep.Summary = fmt.Sprintf("%s: %s%s", capFirst(what), map[string]string{"completed": "it went fine", "abandoned": "it was cut short", "interrupted": "it was interrupted"}[ep.Outcome], map[bool]string{true: " at " + a.Place, false: ""}[a.Place != ""])
	if len(names) > 0 {
		ep.Summary += " (with " + joinAnd(names) + ")"
	}
	ep.Summary += "."
	ep.Facts = []ExperienceFact{{ID: "f1", Type: "activity", Text: ep.Summary, Confidence: a.Confidence, Source: "activity"}}
	people := activityPersonalExperience(a, ep)
	if len(people) > 0 {
		commitEpisode(ep, people)
	}
}

func activityCategory(t string) string {
	switch t {
	case "dining", "drinks", "time_together", "hangout", "nightlife", "date":
		return "outing"
	case "shopping":
		return "errand"
	case "medical":
		return "care"
	case "business", "meeting", "work":
		return "work"
	case "ride", "transport", "driving_together":
		return "outing"
	}
	return "activity"
}

// resolveActivityExperienceOutcome: what the session says (never more than it knows).
func resolveActivityExperienceOutcome(a ActivitySession) (string, float64) {
	switch a.Status {
	case "completed":
		return "completed", max(0.6, a.Confidence)
	case "abandoned":
		return "abandoned", 0.7
	}
	return "unknown", 0.5
}

func activityExperienceDimensions(a ActivitySession, outcome string) (ExperienceDimensions, []string) {
	d := ExperienceDimensions{SocialImportance: 0.5, Valence: 0.3}
	th := []string{"familiarity"}
	switch a.Type {
	case "dining", "drinks", "time_together", "hangout", "nightlife", "date":
		th = append(th, "belonging")
		d.SocialImportance = 0.7
	case "medical":
		th, d.Valence = []string{"safety", "kindness"}, 0.4
	case "business", "work", "meeting":
		th, d.Responsibility = []string{"responsibility"}, 0.6
	}
	if a.OfferID != "" { // a plan agreed: it happening (or not) is about reliability
		th = append(th, "reliability")
		d.Responsibility = max(d.Responsibility, 0.5)
		d.ExpectationMatch = map[string]float64{"completed": 0.7, "abandoned": -0.4}[outcome]
	}
	if outcome == "abandoned" {
		d.Valence = -0.2
		th = append(th, "disappointment")
	}
	return d, th
}

// activityPersonalExperience: each kept person in it (by their part).
func activityPersonalExperience(a ActivitySession, ep *ExperienceEpisode) []PersonalExperience {
	var out []PersonalExperience
	for ent, role := range a.Involvement {
		if ent == "player" {
			continue
		}
		n, ok := personaByKey(memKey(ent))
		if !ok || n.VNID == "" || n.Deceased {
			continue
		}
		out = append(out, PersonalExperience{NPCKey: n.Key, NPCUUID: n.UUID, Role: firstNonEmpty(role, "participant"), Perception: "participant", Confidence: a.Confidence})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NPCKey < out[j].NPCKey })
	return out
}
