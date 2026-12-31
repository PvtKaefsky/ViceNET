package main

// (2.5.4) Learned beliefs: what someone has come to expect of someone else (how they drive, how a job with them
// goes, whether they look out for others), from what they actually lived through with them. Per observer and per
// subject: Sandra's view of the player's driving is Sandra's, not Courtney's.
//
// Evidence is weighted (how they were there x how sure the facts are x how much it mattered), positive and
// negative kept apart, and older evidence counts a little less each time new evidence comes in, so better
// behaviour over time does change the expectation. One small thing moves it a little; a serious one more. Nothing
// said in a conversation is evidence: only episodes (experience.go) are.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type LearnedBelief struct {
	SubjectKey         string    `json:"subjectKey"`
	Dimension          string    `json:"dimension"`
	Value              float64   `json:"value"` // -1 (bad) .. +1 (good) for the dimension's good side
	Confidence         float64   `json:"confidence"`
	PositiveEvidence   int       `json:"positiveEvidence"`
	NegativeEvidence   int       `json:"negativeEvidence"`
	TotalEvidence      int       `json:"totalEvidence"`
	EffectiveEvidence  float64   `json:"effectiveEvidence"`
	PosWeight          float64   `json:"posWeight"`
	NegWeight          float64   `json:"negWeight"`
	EvidenceEpisodeIDs []string  `json:"evidenceEpisodeIds,omitempty"`
	FirstObservedAt    time.Time `json:"firstObservedAt"`
	LastObservedAt     time.Time `json:"lastObservedAt"`
	LastUpdatedAt      time.Time `json:"lastUpdatedAt"`
}

// beliefWords: the dimension's two ends, for prompts and the dashboard.
var beliefWords = map[string][2]string{
	"driving_safety":           {"drives dangerously", "drives safely"},
	"driving_competence":       {"can't handle a car", "handles a car well"},
	"reliability":              {"isn't reliable", "is reliable"},
	"composure_under_pressure": {"loses it under pressure", "keeps their head under pressure"},
	"criminal_risk":            {"gets you into dangerous trouble", "keeps the risks low"},
	"protectiveness":           {"doesn't look out for you", "looks out for you"},
	"concern_for_others":       {"doesn't care who gets hurt", "cares who gets hurt"},
	"follow_through":           {"doesn't finish what they start", "finishes what they start"},
	// (2.5.5) social expectations: what they've come to expect of a person from how that person treated them
	"honesty":                {"isn't honest with you", "is honest with you"},
	"respectfulness":         {"doesn't respect you", "treats you with respect"},
	"generosity":             {"is stingy", "is generous with you"},
	"emotional_availability": {"isn't there for you when it matters", "is there for you when it matters"},
	"patience":               {"is short with you", "is patient with you"},
	"competence":             {"doesn't know what they're doing", "knows what they're doing"},
	"loyalty":                {"isn't loyal", "is loyal"},
	"consideration":          {"doesn't think of you", "is considerate"},
	"fairness":               {"doesn't treat you fairly", "treats you fairly"},
	"dependability":          {"can't be depended on", "can be depended on"},
	"boundary_respect":       {"pushes past your boundaries", "respects your boundaries"},
	"discretion":             {"can't keep things to themselves", "is discreet"},
	"aggression":             {"is calm with you", "gets aggressive with you"},
	"supportiveness":         {"doesn't back you up", "backs you up"},
	"sociability":            {"keeps to themselves", "is good company"},
	"consistency":            {"is all over the place", "is consistent"},
	"affection":              {"is cold with you", "is affectionate with you"},
}

// updateLearnedBelief: one piece of evidence (good true/false, weight 0..1) about subject on a dimension.
func updateLearnedBelief(observer, subject, dim string, good bool, weight float64, epID string) {
	if observer == "" || subject == "" || observer == subject || weight <= 0 {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	k := subject + "|" + dim
	key := "belief|" + epID + "|" + observer + "|" + k
	if epID != "" && expStore.Applied[key] {
		return // once per episode
	}
	if expStore.Beliefs[observer] == nil {
		expStore.Beliefs[observer] = map[string]*LearnedBelief{}
	}
	b := expStore.Beliefs[observer][k]
	now := time.Now()
	if b == nil {
		b = &LearnedBelief{SubjectKey: subject, Dimension: dim, FirstObservedAt: now}
		expStore.Beliefs[observer][k] = b
	}
	// recency: what came before counts a little less with each new piece (better behaviour does count)
	b.PosWeight *= 0.93
	b.NegWeight *= 0.93
	w := math.Min(1.5, weight)
	if good {
		b.PosWeight += w
		b.PositiveEvidence++
	} else {
		b.NegWeight += w
		b.NegativeEvidence++
	}
	b.TotalEvidence++
	b.EffectiveEvidence = b.PosWeight + b.NegWeight
	// a bounded estimate: two units of prior "no opinion" keep one event from deciding it
	b.Value = (b.PosWeight - b.NegWeight) / (b.PosWeight + b.NegWeight + 2)
	b.Confidence = beliefConfidence(b)
	b.LastObservedAt, b.LastUpdatedAt = now, now
	if epID != "" {
		b.EvidenceEpisodeIDs = append(b.EvidenceEpisodeIDs, epID)
		if len(b.EvidenceEpisodeIDs) > 20 {
			b.EvidenceEpisodeIDs = b.EvidenceEpisodeIDs[len(b.EvidenceEpisodeIDs)-20:]
		}
		expStore.Applied[key] = true
	}
	saveExperiencesLocked()
	expLog("experience-learning", fmt.Sprintf("%s about %s, %s: %+.2f (confidence %.2f, %d pieces)", observer, subject, dim, b.Value, b.Confidence, b.TotalEvidence))
}

func beliefConfidence(b *LearnedBelief) float64 {
	return unit(1 - 1/(1+b.EffectiveEvidence/2))
}

// learnedBeliefFor: what observer expects of subject on dim (ok false: no evidence yet).
func learnedBeliefFor(observer, subject, dim string) (LearnedBelief, bool) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if b := expStore.Beliefs[observer][subject+"|"+dim]; b != nil {
		return *b, true
	}
	return LearnedBelief{}, false
}

// learnedBeliefsAbout: everything observer has learned about subject, the surest first.
func learnedBeliefsAbout(observer, subject string) []LearnedBelief {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []LearnedBelief
	for _, b := range expStore.Beliefs[observer] {
		if b.SubjectKey == subject {
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

// beliefEvidenceFor: the episodes behind a belief.
func beliefEvidenceFor(observer, subject, dim string) []string {
	b, ok := learnedBeliefFor(observer, subject, dim)
	if !ok {
		return nil
	}
	return b.EvidenceEpisodeIDs
}

// reconcileBeliefEvidence: evidence from episodes that no longer exist (pruned, a rolled-back chain) is dropped
// from the lists (the weights stay: they were real when they came in).
func reconcileBeliefEvidence() {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, m := range expStore.Beliefs {
		for _, b := range m {
			keep := b.EvidenceEpisodeIDs[:0]
			for _, id := range b.EvidenceEpisodeIDs {
				if expStore.Episodes[id] != nil {
					keep = append(keep, id)
				}
			}
			b.EvidenceEpisodeIDs = keep
		}
	}
}

// beliefText: a belief in words, with how sure and what it rests on ("" when too unsure to matter).
func beliefText(b LearnedBelief, subjectName string) string {
	w, ok := beliefWords[b.Dimension]
	if !ok || b.Confidence < 0.25 || math.Abs(b.Value) < 0.12 {
		return ""
	}
	side := w[1]
	if b.Value < 0 {
		side = w[0]
	}
	strength := "you're starting to think"
	switch {
	case b.Confidence >= 0.65 && math.Abs(b.Value) >= 0.4:
		strength = "you've learned"
	case b.Confidence >= 0.45:
		strength = "you've come to feel"
	}
	return fmt.Sprintf("%s %s %s (from %d time%s you were there for yourself)", strength, subjectName, side, b.TotalEvidence, map[bool]string{true: "", false: "s"}[b.TotalEvidence == 1])
}

// relevantBeliefsForContext: the beliefs about subject that matter to what's going on (dims), in words.
func relevantBeliefsForContext(observer, subject, subjectName string, dims ...string) []string {
	var out []string
	for _, d := range dims {
		if b, ok := learnedBeliefFor(observer, subject, d); ok {
			if t := beliefText(b, subjectName); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// learnFromExperience: what this episode teaches the person who lived it (never one who was only told: they
// can repeat it, it isn't their own evidence).
func learnFromExperience(key string, ep ExperienceEpisode, pe PersonalExperience) {
	if subj := experienceSubjectFor(ep, pe); pe.Perception == "told_later" || pe.Perception == "unaware" || subj == "" || subj == key {
		return
	}
	conf := unit(pe.Confidence * max(0.3, ep.OutcomeConfidence))
	if conf == 0 {
		conf = 0.7
	}
	switch ep.Category {
	case "driving":
		serious, meaningful := ep.count("serious_collision"), ep.count("collision")
		hurt := ep.Factors["injury"]
		switch {
		case serious > 0 || hurt:
			updateLearnedBelief(key, ep.Subject, "driving_safety", false, conf*math.Min(1.5, 0.8+0.35*float64(serious)), ep.ID)
		case meaningful > 0:
			updateLearnedBelief(key, ep.Subject, "driving_safety", false, conf*0.45, ep.ID)
		case ep.Factors["safe"] && ep.Factors["long_enough"]:
			updateLearnedBelief(key, ep.Subject, "driving_safety", true, conf*0.5, ep.ID)
		}
		if ep.Factors["escape"] && ep.Factors["got_away"] {
			updateLearnedBelief(key, ep.Subject, "driving_competence", true, conf*0.7, ep.ID)
		}
	case "robbery":
		switch {
		case ep.Factors["escalated"] || ep.Factors["injured"] || ep.Factors["police"]:
			updateLearnedBelief(key, ep.Subject, "criminal_risk", false, conf*(0.6+0.3*b2f(ep.Factors["injured"])), ep.ID)
		case ep.Outcome == "abandoned" || ep.Outcome == "interrupted":
			updateLearnedBelief(key, ep.Subject, "follow_through", false, conf*0.3, ep.ID)
		default:
			updateLearnedBelief(key, ep.Subject, "criminal_risk", true, conf*0.35, ep.ID)
		}
	default:
		// (2.5.5) everything else: what this episode shows about the one whose doing it was (evidence must be about
		// the dimension it updates: a nice evening isn't proof of reliability)
		updateSocialExpectations(key, ep, pe, conf)
		return
	case "danger":
		if ep.Factors["escaped"] || ep.Factors["safe"] {
			updateLearnedBelief(key, ep.Subject, "composure_under_pressure", true, conf*0.4, ep.ID)
		}
		if ep.Factors["they_were_hurt"] && ep.Subject == "player" {
			updateLearnedBelief(key, ep.Subject, "protectiveness", false, conf*0.4, ep.ID)
		}
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// count: how many facts of a type the episode has.
func (e ExperienceEpisode) count(typ string) int {
	n := 0
	for _, f := range e.Facts {
		if f.Type == typ || typ == "collision" && strings.HasSuffix(f.Type, "collision") && f.Type != "minor_collision" {
			n++
		}
	}
	return n
}

// learnedBeliefsAll: all of their beliefs (copies).
func learnedBeliefsAll(observer string) []LearnedBelief {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []LearnedBelief
	for _, b := range expStore.Beliefs[observer] {
		out = append(out, *b)
	}
	return out
}

// behaviourEvidence: one piece of social evidence: dimension, good or bad, weight.
type behaviourEvidence struct {
	Dim    string
	Good   bool
	Weight float64
}

// extractBehavioralEvidence: what an episode shows about subject's behaviour toward this person. Only evidence
// that's about the dimension: a gift is generosity, a promise kept is reliability, an insult is respect, a
// refusal they respected is boundary respect.
func extractBehavioralEvidence(ep ExperienceEpisode, listener, subject string) []behaviourEvidence {
	var out []behaviourEvidence
	add := func(d string, good bool, w float64) { out = append(out, behaviourEvidence{d, good, w}) }
	switch ep.Category {
	case "gift":
		add("generosity", true, 0.6)
		if ep.Subcategory == "gun_given" {
			add("loyalty", true, 0.4)
		}
	case "care":
		add("supportiveness", true, 0.6)
		add("emotional_availability", true, 0.4)
	case "commitment":
		switch ep.Subcategory {
		case "kept":
			add("reliability", true, 0.7)
			add("dependability", true, 0.4)
		case "broken":
			add("reliability", false, 0.8)
			add("dependability", false, 0.5)
		}
	case "conversation":
		for _, a := range speechEvidenceFor(ep, listener) {
			switch a.Act {
			case "insult":
				add("respectfulness", false, 0.6)
				add("aggression", true, 0.3)
			case "compliment":
				add("respectfulness", true, 0.3)
				add("affection", true, 0.2)
			case "apology":
				add("respectfulness", true, 0.3)
				add("fairness", true, 0.2)
			case "reassurance", "concern":
				add("emotional_availability", true, 0.4)
				add("supportiveness", true, 0.3)
			case "disclosure", "confession":
				add("honesty", true, 0.4)
			case "invitation":
				add("sociability", true, 0.3)
			case "disagreement":
				add("consistency", true, 0.1) // telling you straight: not agreeing isn't disrespect
			}
		}
	case "affection":
		if ep.Dimensions.Valence >= 0 {
			add("affection", true, 0.4)
		} else {
			add("respectfulness", false, 0.5)
		}
	case "conflict":
		add("aggression", true, 0.5)
		add("respectfulness", false, 0.4)
	case "relationship":
		if containsStr(ep.Themes, "betrayal") {
			add("loyalty", false, 0.9)
			add("honesty", false, 0.7)
		}
	case "outing", "visit":
		add("sociability", true, 0.3)
		if containsStr(ep.Themes, "reliability") {
			if ep.Dimensions.ExpectationMatch > 0 {
				add("reliability", true, 0.5)
			} else if ep.Dimensions.ExpectationMatch < 0 {
				add("reliability", false, 0.5)
			}
		}
		if ep.Factors["they_paid"] || containsStr(ep.Themes, "generosity") {
			add("generosity", true, 0.4)
		}
	case "milestone":
		if containsStr(ep.Themes, "belonging") {
			add("loyalty", true, 0.3)
		}
	}
	return out
}

// evaluateSocialEvidence: how much a piece counts for this listener (how sure they could be).
func evaluateSocialEvidence(ev behaviourEvidence, pe PersonalExperience, conf float64) float64 {
	return ev.Weight * conf * max(0.3, pe.Confidence)
}

// updateSocialExpectations: the episode's evidence into their beliefs about the other one (accumulated, with
// counter-evidence: one good evening is never a settled opinion). Nothing here touches relationship scores.
func updateSocialExpectations(key string, ep ExperienceEpisode, pe PersonalExperience, conf float64) {
	subject := experienceSubjectFor(ep, pe)
	if subject == "" || subject == key {
		return
	}
	for _, ev := range extractBehavioralEvidence(ep, key, subject) {
		if w := evaluateSocialEvidence(ev, pe, conf); w > 0 {
			updateLearnedBelief(key, subject, ev.Dim, ev.Good, w, ep.ID)
		}
	}
}

// expectationForPerson: what they expect of someone on a dimension (value, confidence; ok false: no view).
func expectationForPerson(observer, subject, dim string) (float64, float64, bool) {
	b, ok := learnedBeliefFor(observer, subject, dim)
	if !ok {
		return 0, 0, false
	}
	return b.Value, b.Confidence, true
}

// relevantSocialExpectations: their surest expectations of someone, in words (at most n).
func relevantSocialExpectations(observer, subject, name string, n int) []string {
	bl := learnedBeliefsAbout(observer, subject)
	sort.Slice(bl, func(i, j int) bool {
		return bl[i].Confidence*math.Abs(bl[i].Value) > bl[j].Confidence*math.Abs(bl[j].Value)
	})
	var out []string
	for _, b := range bl {
		if t := beliefText(b, name); t != "" {
			out = append(out, t)
		}
		if len(out) >= n {
			break
		}
	}
	return out
}

// compareExpectedAndActualOutcome: how an outcome compares with what they expected of someone (-1 worse .. +1
// better; 0 no expectation).
func compareExpectedAndActualOutcome(observer, subject, dim string, good bool) float64 {
	v, c, ok := expectationForPerson(observer, subject, dim)
	if !ok || c < 0.25 {
		return 0
	}
	actual := map[bool]float64{true: 1, false: -1}[good]
	return max(-1, min(1, (actual-v)/2))
}
