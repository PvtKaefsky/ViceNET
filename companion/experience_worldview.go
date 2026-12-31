package main

// (2.5.5) Worldview: broader attitudes that grow out of many experiences with many people, slowly. Whether people
// can be trusted, whether being generous pays, whether their life feels secure. One person's behaviour never
// becomes a belief about everyone: a worldview needs evidence from several different people (or several kinds of
// experience), moves a little at a time, and counter-evidence pulls it back.

import (
	"fmt"
	"sort"
	"time"
)

type WorldviewBelief struct {
	Theme          string    `json:"theme"`
	Attitude       float64   `json:"attitude"` // -1 .. +1
	Confidence     float64   `json:"confidence"`
	Interpretation string    `json:"interpretation"`
	EvidenceIDs    []string  `json:"evidenceIds,omitempty"`
	Sources        []string  `json:"sources,omitempty"` // the different people (or kinds) it rests on
	Pos            float64   `json:"pos"`
	Neg            float64   `json:"neg"`
	LastUpdatedAt  time.Time `json:"lastUpdatedAt"`
}

// worldviewTheme: which broad attitude an experience's themes speak to.
var worldviewTheme = map[string]string{
	"kindness": "people_trustworthy", "generosity": "people_trustworthy", "betrayal": "people_trustworthy", "loyalty": "people_trustworthy",
	"trust": "people_trustworthy", "reliability": "people_trustworthy", "disappointment": "people_trustworthy",
	"belonging": "relationships_secure", "rejection": "relationships_secure", "affection": "relationships_secure", "reconciliation": "relationships_secure",
	"achievement": "effort_pays_off", "unfairness": "effort_pays_off", "danger": "world_safe", "safety": "world_safe", "loss": "world_safe",
	"familiarity": "life_satisfying", "humiliation": "relationships_secure",
}

var worldviewWords = map[string][2]string{
	"people_trustworthy":   {"most people will let you down if you let them", "people mostly come through for you"},
	"relationships_secure": {"the people around you could turn on you", "the people in your life are there for you"},
	"effort_pays_off":      {"the game is rigged no matter how hard you try", "putting in the work pays off"},
	"world_safe":           {"this city can take everything from you any day", "you can feel safe in your corner of the city"},
	"life_satisfying":      {"your life feels stuck", "your life is in a good place"},
}

// updateWorldviewFromExperiences: an appraised experience nudges the attitudes its themes speak to. Bounded per
// episode; confidence needs several different sources.
func updateWorldviewFromExperiences(key string, ep ExperienceEpisode, ap ExperienceAppraisal, subject string) {
	if ap.Significance < 0.3 || ep.Dimensions.Valence == 0 {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	k := fmt.Sprintf("wv|%s|%s", ep.ID, key)
	if expStore.Applied[k] {
		return
	}
	expStore.Applied[k] = true
	m := expStore.Worldview[key]
	if m == nil {
		m = map[string]*WorldviewBelief{}
		expStore.Worldview[key] = m
	}
	src := firstNonEmpty(subject, ep.Category)
	done := map[string]bool{}
	for _, t := range ep.Themes {
		w := worldviewTheme[t]
		if w == "" || done[w] {
			continue
		}
		done[w] = true
		b := m[w]
		if b == nil {
			b = &WorldviewBelief{Theme: w}
			m[w] = b
		}
		wt := 0.15 * ap.Significance
		if ep.Dimensions.Valence > 0 {
			b.Pos += wt
		} else {
			b.Neg += wt
		}
		if !containsStr(b.Sources, src) {
			b.Sources = append(b.Sources, src)
			if len(b.Sources) > 12 {
				b.Sources = b.Sources[len(b.Sources)-12:]
			}
		}
		if !containsStr(b.EvidenceIDs, ep.ID) {
			b.EvidenceIDs = append(b.EvidenceIDs, ep.ID)
			if len(b.EvidenceIDs) > 20 {
				b.EvidenceIDs = b.EvidenceIDs[len(b.EvidenceIDs)-20:]
			}
		}
		reviseWorldviewLocked(b)
	}
	saveExperiencesLocked()
}

// reviseWorldviewLocked / reviseWorldviewFromCounterEvidence: the attitude from both sides of the evidence, its
// confidence capped by how many different sources it rests on (one person: never a belief about people).
func reviseWorldviewLocked(b *WorldviewBelief) {
	b.Attitude = (b.Pos - b.Neg) / (b.Pos + b.Neg + 0.6)
	b.Confidence = worldviewConfidence(*b)
	if words, ok := worldviewWords[b.Theme]; ok {
		b.Interpretation = map[bool]string{true: words[1], false: words[0]}[b.Attitude >= 0]
	}
	b.LastUpdatedAt = time.Now()
}

func reviseWorldviewFromCounterEvidence(key, theme string, positive bool, weight float64) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if b := expStore.Worldview[key][theme]; b != nil {
		if positive {
			b.Pos += weight
		} else {
			b.Neg += weight
		}
		reviseWorldviewLocked(b)
		saveExperiencesLocked()
	}
}

// worldviewConfidence: evidence amount and diversity (three different sources before it's more than a hunch).
func worldviewConfidence(b WorldviewBelief) float64 {
	div := float64(len(b.Sources))
	amt := (b.Pos + b.Neg) / (b.Pos + b.Neg + 0.5)
	return unit(amt * min(1, div/3) * 0.9)
}

// worldviewOf: theirs, surest first (copies).
func worldviewOf(key string) []WorldviewBelief {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []WorldviewBelief
	for _, b := range expStore.Worldview[key] {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

// worldviewContext: the one or two attitudes they really hold (enough confidence, a clear direction).
func worldviewContext(key string) []string {
	var out []string
	for _, b := range worldviewOf(key) {
		if b.Confidence >= 0.45 && (b.Attitude > 0.25 || b.Attitude < -0.25) {
			out = append(out, "From what you've lived, you've come to feel "+b.Interpretation+".")
		}
		if len(out) >= 2 {
			break
		}
	}
	return out
}
