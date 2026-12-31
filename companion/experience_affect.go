package main

// (2.5.4) How each person takes what happened (appraisal), what stays with them for a while (emotional residue),
// and the slow, bounded change in who they are (personality development). All deterministic: no AI call.
//
// The same death is a shock to one, grief to another, and barely a flinch to someone hardened to it; a fearful
// person can become more sensitive with every one instead of used to it; a friend's death hits hard however used to
// violence they are. Residue fades (no faster for being looked at, no jump after a long pause: time is capped);
// people recover. Development moves a trait a point or two after a significant episode, never past the limit
// (Settings), never on a person whose traits were set by hand, and never randomly.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type ExperienceAppraisal struct {
	EpisodeID         string  `json:"episodeId"`
	NPCKey            string  `json:"npcKey"`
	Fear              float64 `json:"fear"`
	Anger             float64 `json:"anger"`
	Sadness           float64 `json:"sadness"`
	Relief            float64 `json:"relief"`
	Disgust           float64 `json:"disgust"`
	Guilt             float64 `json:"guilt"`
	Pride             float64 `json:"pride"`
	Attachment        float64 `json:"attachment"`
	Significance      float64 `json:"significance"`
	Surprise          float64 `json:"surprise"`
	PersonalRelevance float64 `json:"personalRelevance"`
	SubjectiveMeaning string  `json:"subjectiveMeaning"`
	// (2.5.5) the wider range of what something can mean to someone
	Joy              float64 `json:"joy,omitempty"`
	Gratitude        float64 `json:"gratitude,omitempty"`
	Affection        float64 `json:"affection,omitempty"`
	Hope             float64 `json:"hope,omitempty"`
	Disappointment   float64 `json:"disappointment,omitempty"`
	Embarrassment    float64 `json:"embarrassment,omitempty"`
	Loneliness       float64 `json:"loneliness,omitempty"`
	Belonging        float64 `json:"belonging,omitempty"`
	Nostalgia        float64 `json:"nostalgia,omitempty"`
	Satisfaction     float64 `json:"satisfaction,omitempty"`
	Frustration      float64 `json:"frustration,omitempty"`
	Security         float64 `json:"security,omitempty"`
	ExpectationShift float64 `json:"expectationShift,omitempty"` // -1 worse than they expected of them .. +1 better
}

// trait: -1..1 from their own baseline traits (never the developed ones: no feedback loop).
func traitF(n NPC, k string) float64 {
	return float64(traitsOfRaw(n)[k]) / 100
}

// priorSimilar: how many episodes of this kind they lived through before this one (the last 30 days).
func priorSimilar(key, cat, epID string) int {
	n := 0
	for _, x := range episodesOf(key) {
		if x.E.ID != epID && x.E.Category == cat && x.P.Perception != "told_later" && time.Since(x.E.EndedAt) < 30*24*time.Hour {
			n++
		}
	}
	return n
}

// closenessTo: how close they were to someone (0 a stranger .. 1 family or a partner).
func closenessTo(key, other string) (float64, string) {
	if other == "" || other == "player" {
		return 0, ""
	}
	best, what := 0.0, ""
	for _, b := range bondsOf(key) {
		if b.A != other && b.B != other {
			continue
		}
		v, w := 0.6, b.Kind
		switch b.Kind {
		case "parent", "child", "sibling", "family", "spouse", "partner":
			v = 0.95
		case "friend":
			v = 0.75
		case "coworker", "roommate":
			v = 0.55
		}
		if v > best {
			best, what = v, w
		}
	}
	r := getRelation(key, other)
	if a := r.Affinity / 100; a > 0 {
		if v := 0.25 + 0.6*a; v > best {
			best, what = v, "friend"
		}
	} else if r.Familiarity > 0.2 && best < 0.35 {
		best, what = 0.35, "acquaintance"
	}
	if isCompanionKey(other) && best < 0.7 {
		best, what = 0.7, "fellow companion"
	}
	return best, what
}

// appraiseExperience: how this one person takes it.
func appraiseExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	switch ep.Category {
	case "death":
		return appraiseDeathExperience(n, ep, pe)
	case "driving":
		return appraiseDrivingExperience(n, ep, pe)
	case "danger", "robbery":
		return appraiseConflictExperience(n, ep, pe)
	}
	return appraiseGeneralExperience(n, ep, pe) // (2.5.5) everything else: from its themes, through who they are
}

func perceptionWeight(p string) float64 {
	switch p {
	case "told_later":
		return 0.45
	case "overheard":
		return 0.7
	}
	return 1
}

func appraiseDeathExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	ap := ExperienceAppraisal{EpisodeID: ep.ID, NPCKey: n.Key}
	close, rel := closenessTo(n.Key, ep.ParticipantRoles["dead"]) // who died (their key; "" unknown)
	prior := priorSimilar(n.Key, "death", ep.ID)
	af := affectStateFor(n.Key)
	sens, emp, thrill, temper := traitF(n, "sensitive"), traitF(n, "empathetic"), traitF(n, "thrill_seeker"), traitF(n, "hot_tempered")
	ap.Surprise = 1 / (1 + 0.45*float64(prior))
	fearful := thrill < -0.2 || af.DangerSensitivity > 0.5
	fear := 0.45 + 0.25*sens - 0.25*thrill
	if fearful && prior > 0 {
		fear *= 1 + 0.12*math.Min(5, float64(prior)) // more sensitive with every one, not used to it
	} else {
		fear *= 0.4 + 0.6*ap.Surprise // used to it, a little more each time
	}
	ap.Fear = unit(fear)
	ap.Sadness = unit(close*0.95 + 0.15*emp*(1-close))
	ap.Attachment = close
	ap.Anger = unit(0.15 + 0.35*temper + 0.3*close*b2f(ep.Factors["violent"]))
	ap.Disgust = unit(0.2 * emp * b2f(ep.Factors["violent"]) * ap.Surprise)
	ap.PersonalRelevance = unit(0.3 + close)
	ap.Significance = unit(math.Max(ap.Fear*0.8, ap.Sadness) * perceptionWeight(pe.Perception))
	if close >= 0.7 {
		ap.Significance = math.Max(ap.Significance, 0.85*perceptionWeight(pe.Perception)) // a friend's death matters however used to death they are
	}
	switch {
	case close >= 0.85:
		ap.SubjectiveMeaning = "It was someone close to you (" + rel + "): it hit you hard."
	case close >= 0.55:
		ap.SubjectiveMeaning = "You knew them (" + rel + "): it hurt."
	case prior >= 3 && !fearful && ap.Fear < 0.35:
		ap.SubjectiveMeaning = fmt.Sprintf("You've seen this too many times lately (%d before this): it doesn't shock you the way it used to, and that bothers you a little.", prior)
	case prior >= 2 && fearful:
		ap.SubjectiveMeaning = fmt.Sprintf("Another one (%d before this): each one shakes you more.", prior)
	case ap.Fear >= 0.55:
		ap.SubjectiveMeaning = "It shook you badly."
	default:
		ap.SubjectiveMeaning = "It stayed with you."
	}
	return ap
}

func appraiseDrivingExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	ap := ExperienceAppraisal{EpisodeID: ep.ID, NPCKey: n.Key}
	serious, meaningful := ep.count("serious_collision"), ep.count("collision")
	thrill, sens, reck := traitF(n, "thrill_seeker"), traitF(n, "sensitive"), traitF(n, "reckless_driver")
	prior := 0
	if b, ok := learnedBeliefFor(n.Key, ep.Subject, "driving_safety"); ok {
		prior = b.NegativeEvidence
	}
	hit := float64(serious) + 0.4*float64(meaningful-serious)
	if ep.Factors["injury"] {
		hit += 1.5
	}
	ap.Fear = unit(hit * (0.35 + 0.2*sens - 0.2*thrill - 0.1*reck))
	ap.Anger = unit(hit * 0.15 * (1 + 0.3*float64(prior)))
	if hit == 0 && ep.Factors["safe"] {
		ap.Relief = 0.2
	}
	if ep.Factors["escape"] && ep.Factors["got_away"] {
		ap.Relief, ap.Pride = 0.6, 0.3+0.3*thrill
	}
	ap.Significance = unit(math.Max(ap.Fear, ap.Anger) + 0.25*ap.Relief)
	switch {
	case hit >= 1 && prior >= 2:
		ap.SubjectiveMeaning = fmt.Sprintf("Not the first time in that car (%d bad ones before this).", prior)
	case hit >= 1 && thrill > 0.4:
		ap.SubjectiveMeaning = "A rush, honestly."
	case hit >= 1:
		ap.SubjectiveMeaning = "It scared you."
	case ep.Factors["escape"] && ep.Factors["got_away"]:
		ap.SubjectiveMeaning = "You got away."
	}
	return ap
}

func appraiseConflictExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	ap := ExperienceAppraisal{EpisodeID: ep.ID, NPCKey: n.Key}
	prior := priorSimilar(n.Key, ep.Category, ep.ID)
	thrill, sens, crime, emp := traitF(n, "thrill_seeker"), traitF(n, "sensitive"), traitF(n, "crime_loving"), traitF(n, "empathetic")
	danger := 0.35 + 0.3*b2f(ep.Factors["escalated"]) + 0.25*b2f(ep.Factors["injured"]) + 0.2*b2f(ep.Factors["police"]) + 0.3*b2f(ep.Factors["they_were_hurt"])
	ap.Surprise = 1 / (1 + 0.35*float64(prior))
	ap.Fear = unit(danger * (0.7 + 0.3*sens - 0.4*thrill) * (0.5 + 0.5*ap.Surprise))
	if ep.Category == "robbery" {
		ap.Disgust = unit(-crime * 0.5)
		ap.Guilt = unit((-crime*0.4 + emp*0.2) * b2f(pe.Role == "participant"))
		ap.Pride = unit(crime * 0.4 * b2f(!ep.Factors["escalated"]))
	}
	if ep.Factors["escaped"] || ep.Factors["safe"] {
		ap.Relief = unit(0.3 + ap.Fear*0.5)
	}
	ap.Significance = unit(math.Max(ap.Fear, math.Max(ap.Disgust, ap.Guilt))*perceptionWeight(pe.Perception) + 0.15*ap.Relief)
	switch {
	case ep.Category == "robbery" && ep.Factors["escalated"]:
		ap.SubjectiveMeaning = "It got out of hand."
	case ep.Category == "robbery" && crime < -0.3:
		ap.SubjectiveMeaning = "You didn't like being part of it."
	case ap.Relief >= 0.5:
		ap.SubjectiveMeaning = "You were relieved to get out of it."
	case ap.Fear >= 0.55:
		ap.SubjectiveMeaning = "It frightened you."
	}
	return ap
}

func appraiseSocialExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	ap := ExperienceAppraisal{EpisodeID: ep.ID, NPCKey: n.Key, Significance: unit(ep.Importance * perceptionWeight(pe.Perception))}
	if ep.Outcome == "completed" {
		ap.Relief, ap.Attachment = 0.1, 0.2
	}
	return ap
}

// dominantExperienceEmotion: the one word for it.
func dominantExperienceEmotion(ap ExperienceAppraisal) string {
	type kv struct {
		k string
		v float64
	}
	l := []kv{{"afraid", ap.Fear}, {"angry", ap.Anger}, {"grief", ap.Sadness}, {"relieved", ap.Relief}, {"disgusted", ap.Disgust}, {"guilty", ap.Guilt}, {"proud", ap.Pride},
		{"happy", ap.Joy}, {"grateful", ap.Gratitude}, {"warm", ap.Affection}, {"hopeful", ap.Hope}, {"disappointed", ap.Disappointment}, {"embarrassed", ap.Embarrassment},
		{"lonely", ap.Loneliness}, {"included", ap.Belonging}, {"nostalgic", ap.Nostalgia}, {"satisfied", ap.Satisfaction}, {"frustrated", ap.Frustration}, {"safe", ap.Security}}
	sort.SliceStable(l, func(i, j int) bool { return l[i].v > l[j].v })
	if l[0].v < 0.2 {
		return ""
	}
	if l[0].k == "afraid" && l[0].v >= 0.6 {
		return "shaken"
	}
	return l[0].k
}

func experienceSignificance(ap ExperienceAppraisal) float64 { return ap.Significance }

// ---------------------------------------------------------------- residue

type ExperienceAffectState struct {
	Stress               float64   `json:"stress"`
	Grief                float64   `json:"grief"`
	Resentment           float64   `json:"resentment"`
	Anxiety              float64   `json:"anxiety"`
	Confidence           float64   `json:"confidence"`
	EmotionalFatigue     float64   `json:"emotionalFatigue"`
	ViolenceFamiliarity  float64   `json:"violenceFamiliarity"`
	DangerSensitivity    float64   `json:"dangerSensitivity"`
	Contentment          float64   `json:"contentment,omitempty"` // (2.5.5) warmth left from good times with people
	Loneliness           float64   `json:"loneliness,omitempty"`
	LastUpdatedAt        time.Time `json:"lastUpdatedAt"`
	ContributingEpisodes []string  `json:"contributingEpisodes,omitempty"`
}

// decayAffect: faded by the time since it was last updated: real time, capped at 6 hours a step (a long pause or a
// clock change isn't a cure), never backwards. Reading doesn't store the fade (looking at it doesn't speed it up).
func decayAffect(a ExperienceAffectState, now time.Time) ExperienceAffectState {
	if a.LastUpdatedAt.IsZero() {
		a.LastUpdatedAt = now
		return a
	}
	dt := now.Sub(a.LastUpdatedAt).Hours()
	if dt <= 0 {
		return a
	}
	dt = math.Min(dt, 6)
	f := func(v, halfH float64) float64 { return v * math.Pow(0.5, dt/halfH) }
	a.Stress, a.Anxiety = f(a.Stress, 1.5), f(a.Anxiety, 3)
	a.Grief, a.Resentment = f(a.Grief, 24), f(a.Resentment, 12)
	a.EmotionalFatigue = f(a.EmotionalFatigue, 6)
	a.Confidence = f(a.Confidence, 12)
	a.Contentment, a.Loneliness = f(a.Contentment, 18), f(a.Loneliness, 24) // (2.5.5)
	a.ViolenceFamiliarity, a.DangerSensitivity = f(a.ViolenceFamiliarity, 24*14), f(a.DangerSensitivity, 24*10)
	a.LastUpdatedAt = a.LastUpdatedAt.Add(time.Duration(dt * float64(time.Hour)))
	if a.LastUpdatedAt.After(now) {
		a.LastUpdatedAt = now
	}
	return a
}

func decayExperienceAffect(key string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if a := expStore.Affect[key]; a != nil {
		d := decayAffect(*a, time.Now())
		*a = d
		saveExperiencesLocked()
	}
}

// affectStateFor: how they are now (faded to now; nothing stored).
func affectStateFor(key string) ExperienceAffectState {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if a := expStore.Affect[key]; a != nil {
		return decayAffect(*a, time.Now())
	}
	return ExperienceAffectState{}
}

// applyExperienceAffect: what the episode leaves with them (once per episode).
func applyExperienceAffect(n NPC, ep ExperienceEpisode, ap ExperienceAppraisal) {
	s := C().ExpAffectStrength
	if s <= 0 {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	k := "affect|" + ep.ID + "|" + n.Key
	if expStore.Applied[k] {
		return
	}
	expStore.Applied[k] = true
	cur := ExperienceAffectState{}
	if a := expStore.Affect[n.Key]; a != nil {
		cur = decayAffect(*a, time.Now())
	}
	add := func(v *float64, d float64) { *v = unit(*v + d*s*(1-*v*0.5)) }
	add(&cur.Stress, ap.Fear*0.6+ap.Anger*0.2)
	add(&cur.Anxiety, ap.Fear*0.35)
	add(&cur.Grief, ap.Sadness*0.7)
	add(&cur.Resentment, ap.Anger*0.3)
	add(&cur.EmotionalFatigue, ap.Significance*0.25)
	add(&cur.Confidence, ap.Pride*0.4+ap.Relief*0.15+ap.Satisfaction*0.2)
	add(&cur.Contentment, ap.Joy*0.3+ap.Belonging*0.25+ap.Affection*0.2+ap.Gratitude*0.15) // (2.5.5)
	add(&cur.Loneliness, ap.Loneliness*0.4)
	add(&cur.Resentment, ap.Disappointment*0.15+ap.Frustration*0.1)
	if ap.Belonging+ap.Affection > 0.6 {
		cur.Loneliness *= 0.7 // company eases it
	}
	if ep.Category == "death" || ep.Category == "danger" || ep.Category == "robbery" {
		thrill := traitF(n, "thrill_seeker")
		if thrill < -0.2 || cur.DangerSensitivity > 0.4 {
			add(&cur.DangerSensitivity, 0.12*ap.Fear) // the fearful get more sensitive
		} else {
			add(&cur.ViolenceFamiliarity, 0.1) // the others get used to it
		}
	}
	cur.LastUpdatedAt = time.Now()
	cur.ContributingEpisodes = append(cur.ContributingEpisodes, ep.ID)
	if len(cur.ContributingEpisodes) > 12 {
		cur.ContributingEpisodes = cur.ContributingEpisodes[len(cur.ContributingEpisodes)-12:]
	}
	expStore.Affect[n.Key] = &cur
	saveExperiencesLocked()
	expLog("experience-affect", fmt.Sprintf("%s: stress %.2f anxiety %.2f grief %.2f fatigue %.2f", n.Name, cur.Stress, cur.Anxiety, cur.Grief, cur.EmotionalFatigue))
}

// effectiveEmotionalState: the residue in a few words, "" when nothing notable is left.
func effectiveEmotionalState(key string) string {
	a := affectStateFor(key)
	var l []string
	if a.Grief >= 0.3 {
		l = append(l, "grieving")
	}
	if a.Stress >= 0.35 || a.Anxiety >= 0.35 {
		l = append(l, map[bool]string{true: "still shaken", false: "a bit on edge"}[a.Stress >= 0.55])
	}
	if a.EmotionalFatigue >= 0.45 {
		l = append(l, "worn out by everything lately")
	}
	if a.Resentment >= 0.35 {
		l = append(l, "carrying some resentment")
	}
	if a.Loneliness >= 0.35 {
		l = append(l, "a bit lonely")
	}
	if a.Confidence >= 0.4 && len(l) == 0 {
		l = append(l, "feeling confident")
	}
	if a.Contentment >= 0.35 && len(l) == 0 {
		l = append(l, "in a good place lately")
	}
	return strings.Join(l, ", ")
}

// experienceMoodNote: [HOW RECENT EVENTS HAVE AFFECTED YOU], below any danger right now in priority.
func experienceMoodNote(key string) string {
	st := effectiveEmotionalState(key)
	if st == "" {
		return ""
	}
	return "You're " + st + " from what happened recently (it colours how you are; you don't need to explain it)."
}

// ---------------------------------------------------------------- development

type PersonalityDevelopment struct {
	TraitDeltas        map[string]float64  `json:"traitDeltas"`
	EvidenceCounts     map[string]int      `json:"evidenceCounts"`
	LastChangedAt      time.Time           `json:"lastChangedAt"`
	SupportingEpisodes []string            `json:"supportingEpisodes,omitempty"`
	Sources            map[string][]string `json:"sources,omitempty"` // (2.5.5) per trait: the different people / kinds it rests on
}

// experienceTraitDelta: what one appraised episode pushes, per trait (only traits that exist).
func experienceTraitDelta(n NPC, ep ExperienceEpisode, ap ExperienceAppraisal) map[string]float64 {
	d := map[string]float64{}
	if ap.Significance < 0.45 {
		return d
	}
	switch {
	case ap.Fear >= 0.55 && traitF(n, "thrill_seeker") < 0.5:
		d["thrill_seeker"] = -1.5 * ap.Fear // more careful
		if ep.Category == "driving" {
			d["trusting"] = -0.7
		}
	case ap.Pride >= 0.4 || ap.Relief >= 0.5 && ap.Fear < 0.3:
		d["optimistic"] = 0.8
	}
	if ap.Sadness >= 0.7 {
		d["optimistic"] += -1.2
		d["sensitive"] = 0.6
	}
	if ap.Disgust >= 0.4 {
		d["crime_loving"] = -1
	}
	if ap.Guilt >= 0.4 {
		d["empathetic"] = 0.6
	}
	// (2.5.5) social experiences shape people too, both ways (and can undo each other): warmth, belonging and
	// kindness make people more open, trusting, friendly and hopeful; rejection, humiliation and betrayal the
	// opposite. A belief about one person changes first: global traits only move once the evidence comes from
	// several different people (assessTraitDevelopmentEvidence).
	if ap.Belonging >= 0.4 || ap.Affection >= 0.4 || ap.Gratitude >= 0.5 {
		d["friendly"] += 0.5
		d["affectionate"] += 0.4
		d["extroverted"] += 0.3
		d["optimistic"] += 0.3
		if ap.Gratitude >= 0.5 {
			d["trusting"] += 0.4
		}
	}
	if ap.Satisfaction >= 0.5 && ap.Security >= 0.3 {
		d["trusting"] += 0.4
		d["patient"] += 0.2
	}
	if ap.Embarrassment >= 0.45 || ap.Disappointment >= 0.5 {
		d["trusting"] -= 0.6
		d["sensitive"] += 0.3
		if ap.Anger >= 0.4 {
			d["confrontational"] += 0.4
			d["patient"] -= 0.3
		}
	}
	if ap.Loneliness >= 0.4 {
		d["extroverted"] -= 0.3
		d["optimistic"] -= 0.3
	}
	if ap.Pride >= 0.5 && ap.Significance >= 0.5 {
		d["dominant"] += 0.3 // confidence and assertiveness
	}
	for k := range d { // only the traits ViceNet has, and at most 3 points an episode
		if !traitExists(k) {
			delete(d, k)
			continue
		}
		d[k] = math.Max(-3, math.Min(3, d[k]))
	}
	return d
}

func traitExists(k string) bool {
	for _, t := range traitDefs {
		if t.Key == k {
			return true
		}
	}
	return false
}

// updatePersonalityDevelopment: the slow drift, bounded (experience_max_trait_delta), never for traits set by
// hand, once per episode.
func updatePersonalityDevelopment(n NPC, ep ExperienceEpisode, ap ExperienceAppraisal) {
	if n.TraitsByHand {
		return
	}
	d := aggregateTraitDevelopment(n, ep, experienceTraitDelta(n, ep, ap))
	if len(d) == 0 {
		return
	}
	lim := float64(max(0, C().ExpMaxTraitDelta))
	str := C().ExpDevelopmentStrength
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	k := "dev|" + ep.ID + "|" + n.Key
	if expStore.Applied[k] {
		return
	}
	expStore.Applied[k] = true
	pd := expStore.Development[n.Key]
	if pd == nil {
		pd = &PersonalityDevelopment{TraitDeltas: map[string]float64{}, EvidenceCounts: map[string]int{}}
		expStore.Development[n.Key] = pd
	}
	for t, v := range d {
		cur := pd.TraitDeltas[t]
		if cur != 0 && (cur > 0) != (v > 0) {
			v *= 1.3 // (2.5.5) recovery: going back toward who they were comes a little easier than drifting further
		}
		pd.TraitDeltas[t] = math.Max(-lim, math.Min(lim, cur+v*str))
		pd.EvidenceCounts[t]++
	}
	if pd.Sources == nil {
		pd.Sources = map[string][]string{}
	}
	for t := range d {
		if src := traitEvidenceSource(ep); src != "" && !containsStr(pd.Sources[t], src) {
			pd.Sources[t] = append(pd.Sources[t], src)
			if len(pd.Sources[t]) > 12 {
				pd.Sources[t] = pd.Sources[t][len(pd.Sources[t])-12:]
			}
		}
	}
	pd.LastChangedAt = time.Now()
	pd.SupportingEpisodes = append(pd.SupportingEpisodes, ep.ID)
	if len(pd.SupportingEpisodes) > 30 {
		pd.SupportingEpisodes = pd.SupportingEpisodes[len(pd.SupportingEpisodes)-30:]
	}
	saveExperiencesLocked()
}

// developmentOf: their overlay (whole points), nil when none.
func developmentOf(key string) map[string]int {
	if !expOn() || !C().ExpDevelopment {
		return nil
	}
	expMu.Lock()
	defer expMu.Unlock()
	if expStore == nil || expPath != expFile() {
		loadExperiencesLocked()
	}
	pd := expStore.Development[key]
	if pd == nil || len(pd.TraitDeltas) == 0 {
		return nil
	}
	out := map[string]int{}
	for k, v := range pd.TraitDeltas {
		if r := int(math.Round(v)); r != 0 {
			out[k] = r
		}
	}
	return out
}

// effectiveTraitsOf: the baseline with what they've become on top (-100..100).
func effectiveTraitsOf(n NPC, base map[string]int) map[string]int {
	dev := developmentOf(n.Key)
	if len(dev) == 0 || n.TraitsByHand {
		return base
	}
	out := make(map[string]int, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, d := range dev {
		out[k] = max(-100, min(100, out[k]+d))
	}
	return out
}

// personalityDevelopmentNote: how they've changed, in a line ("" when barely).
func personalityDevelopmentNote(n NPC) string {
	dev := developmentOf(n.Key)
	var l []string
	for _, t := range traitDefs {
		d := dev[t.Key]
		if d >= 4 {
			l = append(l, "more "+strings.ToLower(t.Pos))
		} else if d <= -4 {
			l = append(l, "more "+strings.ToLower(t.Neg))
		}
	}
	if len(l) == 0 {
		return ""
	}
	return "What you've been through lately has made you " + strings.Join(l, ", ") + " than you used to be (you don't remark on it)."
}

// traitEvidenceSource (2.5.5): what a piece of development rests on (the other person, or the kind of event).
func traitEvidenceSource(ep ExperienceEpisode) string {
	if ep.Subject != "" {
		return ep.Subject
	}
	if len(ep.ActorKeys) > 0 {
		return ep.ActorKeys[0]
	}
	return ep.Category
}

// assessTraitDevelopmentEvidence (2.5.5): how far a trait may move on the evidence so far: a few points on one
// source, more with two, the full range only with three or more different sources (a bad time with one person
// is a belief about them, not a new personality).
func assessTraitDevelopmentEvidence(pd *PersonalityDevelopment, trait, newSource string) float64 {
	n := 0
	if pd != nil {
		n = len(pd.Sources[trait])
		if !containsStr(pd.Sources[trait], newSource) {
			n++
		}
	} else {
		n = 1
	}
	switch {
	case n >= 3:
		return 1
	case n == 2:
		return 0.5
	}
	return 0.2
}

// aggregateTraitDevelopment (2.5.5): the episode's push, scaled by how diverse the evidence is, and capped so one
// source alone moves a trait at most a few points in all.
func aggregateTraitDevelopment(n NPC, ep ExperienceEpisode, d map[string]float64) map[string]float64 {
	if len(d) == 0 {
		return d
	}
	expMu.Lock()
	loadExperiencesLocked()
	pd := expStore.Development[n.Key]
	var cp *PersonalityDevelopment
	if pd != nil {
		c := *pd
		c.Sources = map[string][]string{}
		for k, v := range pd.Sources {
			c.Sources[k] = append([]string(nil), v...)
		}
		c.TraitDeltas = map[string]float64{}
		for k, v := range pd.TraitDeltas {
			c.TraitDeltas[k] = v
		}
		cp = &c
	}
	expMu.Unlock()
	src := traitEvidenceSource(ep)
	out := map[string]float64{}
	for t, v := range d {
		f := assessTraitDevelopmentEvidence(cp, t, src)
		v *= f
		if cp != nil && f < 1 {
			cap := 10.0 // two sources: at most 10 points
			if f <= 0.2 {
				cap = 4 // one source: at most 4
			}
			cur := cp.TraitDeltas[t]
			if (v > 0 && cur+v > cap) || (v < 0 && cur+v < -cap) {
				v = math.Max(-cap, math.Min(cap, cur+v)) - cur
			}
		}
		if math.Abs(v) > 0.01 {
			out[t] = v
		}
	}
	return out
}

// reviseTraitDevelopment / recoverPersonalityDevelopment (2.5.5): with nothing new for a long time, development
// eases a little back toward who they were (once a game week has passed without evidence for a trait).
func recoverPersonalityDevelopment(key string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	pd := expStore.Development[key]
	if pd == nil || time.Since(pd.LastChangedAt) < 7*24*time.Hour {
		return
	}
	for t, v := range pd.TraitDeltas {
		pd.TraitDeltas[t] = v * 0.9
	}
	pd.LastChangedAt = time.Now()
	saveExperiencesLocked()
}

func reviseTraitDevelopment(key string) { recoverPersonalityDevelopment(key) }
