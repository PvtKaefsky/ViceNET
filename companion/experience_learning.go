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
	if pe.Perception == "told_later" || pe.Perception == "unaware" || ep.Subject == "" || ep.Subject == key {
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
