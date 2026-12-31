package main

// (2.5.5) Autobiography: someone's evolving sense of their own life since they began living in ViceNet. Not a new
// biography (age, job, family and looks stay the bio's): what has happened since, grouped into chapters that real
// episodes and real state changes support ("becoming close friends with Jason", "a rough stretch"), the
// milestones (joining the crew, a new home, a first time), the lessons their beliefs have settled on, and the
// themes that keep coming back. Consolidated from their episodes now and then (never an AI call, never invented).

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type AutobiographicalState struct {
	SignificantEpisodes []string            `json:"significantEpisodes,omitempty"`
	LifeChapters        []LifeChapter       `json:"lifeChapters,omitempty"`
	CoreLessons         []LearnedLifeLesson `json:"coreLessons,omitempty"`
	PersonalMilestones  []PersonalMilestone `json:"personalMilestones,omitempty"`
	RecurringThemes     map[string]float64  `json:"recurringThemes,omitempty"`
	LastConsolidatedAt  time.Time           `json:"lastConsolidatedAt"`
}

type LifeChapter struct {
	ID         string    `json:"id"`
	Theme      string    `json:"theme"`
	StartedAt  time.Time `json:"startedAt"`
	EndedAt    time.Time `json:"endedAt,omitempty"`
	People     []string  `json:"people,omitempty"`
	EpisodeIDs []string  `json:"episodeIds"`
	Summary    string    `json:"summary"`
}

type LearnedLifeLesson struct {
	ID             string    `json:"id"`
	Theme          string    `json:"theme"`
	Interpretation string    `json:"interpretation"`
	Confidence     float64   `json:"confidence"`
	EvidenceIDs    []string  `json:"evidenceIds,omitempty"`
	LastUpdatedAt  time.Time `json:"lastUpdatedAt"`
}

type PersonalMilestone struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	EpisodeID string    `json:"episodeId"`
	Text      string    `json:"text"`
	At        time.Time `json:"at"`
}

// autobiographicalStateFor: a copy of theirs (empty when none yet).
func autobiographicalStateFor(key string) AutobiographicalState {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if a := expStore.Autobio[key]; a != nil {
		c := *a
		c.LifeChapters = append([]LifeChapter(nil), a.LifeChapters...)
		c.CoreLessons = append([]LearnedLifeLesson(nil), a.CoreLessons...)
		c.PersonalMilestones = append([]PersonalMilestone(nil), a.PersonalMilestones...)
		c.SignificantEpisodes = append([]string(nil), a.SignificantEpisodes...)
		c.RecurringThemes = map[string]float64{}
		for k, v := range a.RecurringThemes {
			c.RecurringThemes[k] = v
		}
		return c
	}
	return AutobiographicalState{RecurringThemes: map[string]float64{}}
}

// updateAutobiography: after a significant experience: its milestone (if it is one), its themes, and every few
// minutes a consolidation of chapters and lessons.
func updateAutobiography(key string, ep ExperienceEpisode, ap ExperienceAppraisal) {
	if ap.Significance < 0.35 && !isMilestoneEpisode(ep) {
		return
	}
	expMu.Lock()
	loadExperiencesLocked()
	a := expStore.Autobio[key]
	if a == nil {
		a = &AutobiographicalState{RecurringThemes: map[string]float64{}}
		expStore.Autobio[key] = a
	}
	k := fmt.Sprintf("auto|%s|%s", ep.ID, key)
	if expStore.Applied[k] {
		expMu.Unlock()
		return
	}
	expStore.Applied[k] = true
	if ap.Significance >= 0.5 && !containsStr(a.SignificantEpisodes, ep.ID) {
		a.SignificantEpisodes = append(a.SignificantEpisodes, ep.ID)
		if len(a.SignificantEpisodes) > 60 {
			a.SignificantEpisodes = a.SignificantEpisodes[len(a.SignificantEpisodes)-60:]
		}
	}
	for t := range a.RecurringThemes {
		a.RecurringThemes[t] *= 0.97
	}
	for _, t := range ep.Themes {
		a.RecurringThemes[t] = unit(a.RecurringThemes[t] + 0.15*max(0.3, ap.Significance))
	}
	updateLifeMilestonesLocked(a, ep)
	due := time.Since(a.LastConsolidatedAt) > 5*time.Minute
	saveExperiencesLocked()
	expMu.Unlock()
	if due {
		consolidateLifeExperiences(key)
	}
}

func isMilestoneEpisode(ep ExperienceEpisode) bool {
	return ep.Category == "milestone" || ep.Subcategory == "npc_bond_set" || ep.Subcategory == "employee_hired" || ep.Subcategory == "employee_fired"
}

// updateLifeMilestonesLocked: a milestone episode, and firsts of their kind (the first outing with someone, the
// first time someone died in front of them).
func updateLifeMilestonesLocked(a *AutobiographicalState, ep ExperienceEpisode) {
	kind := ""
	switch {
	case isMilestoneEpisode(ep):
		kind = ep.Subcategory
	case ep.Category == "death":
		kind = "first_death_seen"
	case ep.Category == "outing":
		kind = "first_outing"
	case ep.Category == "danger":
		kind = "first_danger"
	}
	if kind == "" {
		return
	}
	if !isMilestoneEpisode(ep) {
		for _, m := range a.PersonalMilestones {
			if m.Kind == kind {
				return // only the first of its kind
			}
		}
	}
	for _, m := range a.PersonalMilestones {
		if m.EpisodeID == ep.ID {
			return
		}
	}
	a.PersonalMilestones = append(a.PersonalMilestones, PersonalMilestone{ID: fmt.Sprintf("ms-%d", len(a.PersonalMilestones)+1), Kind: kind, EpisodeID: ep.ID, Text: ep.Summary, At: ep.EndedAt})
	if len(a.PersonalMilestones) > 40 {
		a.PersonalMilestones = a.PersonalMilestones[len(a.PersonalMilestones)-40:]
	}
}

// consolidateLifeExperiences: chapters from their episodes (several significant ones sharing a person or a theme
// within a few weeks), and lessons from their settled beliefs and worldview.
func consolidateLifeExperiences(key string) {
	eps := episodesOf(key)
	var sig []ExperienceEpisode
	pers := map[string]PersonalExperience{}
	for _, x := range eps {
		if x.P.PersonalImportance >= 0.4 && x.P.Perception != "told_later" {
			sig = append(sig, x.E)
			pers[x.E.ID] = x.P
		}
	}
	sort.Slice(sig, func(i, j int) bool { return sig[i].EndedAt.Before(sig[j].EndedAt) })
	chapters := identifyLifeChapter(key, sig)
	beliefs := learnedBeliefsAll(key)
	var lessons []LearnedLifeLesson
	for _, b := range beliefs {
		if b.Confidence < 0.55 || b.TotalEvidence < 3 {
			continue
		}
		who := speakerWords(b.SubjectKey)
		lessons = append(lessons, LearnedLifeLesson{ID: "ls-" + b.SubjectKey + "-" + b.Dimension, Theme: b.Dimension,
			Interpretation: beliefText(b, who), Confidence: b.Confidence, EvidenceIDs: append([]string(nil), b.EvidenceEpisodeIDs...), LastUpdatedAt: b.LastUpdatedAt})
	}
	for _, w := range worldviewOf(key) {
		if w.Confidence >= 0.5 {
			lessons = append(lessons, LearnedLifeLesson{ID: "wv-" + w.Theme, Theme: w.Theme, Interpretation: w.Interpretation, Confidence: w.Confidence, EvidenceIDs: w.EvidenceIDs, LastUpdatedAt: w.LastUpdatedAt})
		}
	}
	sort.Slice(lessons, func(i, j int) bool { return lessons[i].Confidence > lessons[j].Confidence })
	if len(lessons) > 8 {
		lessons = lessons[:8]
	}
	expMu.Lock()
	loadExperiencesLocked()
	a := expStore.Autobio[key]
	if a == nil {
		a = &AutobiographicalState{RecurringThemes: map[string]float64{}}
		expStore.Autobio[key] = a
	}
	a.LifeChapters, a.CoreLessons, a.LastConsolidatedAt = chapters, lessons, time.Now()
	saveExperiencesLocked()
	expMu.Unlock()
}

// identifyLifeChapter: chapters supported by at least three significant episodes: about one person (the bond
// they built), or one theme (a rough stretch, good times).
func identifyLifeChapter(key string, sig []ExperienceEpisode) []LifeChapter {
	byPerson := map[string][]ExperienceEpisode{}
	byTheme := map[string][]ExperienceEpisode{}
	for _, e := range sig {
		for _, a := range e.ActorKeys {
			if a != key {
				byPerson[a] = append(byPerson[a], e)
			}
		}
		for _, t := range e.Themes {
			byTheme[t] = append(byTheme[t], e)
		}
	}
	var out []LifeChapter
	mk := func(id, theme string, l []ExperienceEpisode, people []string, summary string) {
		if len(l) < 3 {
			return
		}
		ch := LifeChapter{ID: id, Theme: theme, StartedAt: l[0].EndedAt, People: people, Summary: summary}
		for _, e := range l {
			ch.EpisodeIDs = append(ch.EpisodeIDs, e.ID)
		}
		if time.Since(l[len(l)-1].EndedAt) > 14*24*time.Hour {
			ch.EndedAt = l[len(l)-1].EndedAt
		}
		out = append(out, ch)
	}
	for p, l := range byPerson {
		val := 0.0
		for _, e := range l {
			val += e.Dimensions.Valence
		}
		val /= float64(len(l))
		what := "a lot happening with " + speakerWords(p)
		switch {
		case val > 0.25:
			what = "growing closer to " + speakerWords(p)
		case val < -0.25:
			what = "a hard time with " + speakerWords(p)
		}
		mk("ch-person-"+p, map[bool]string{true: "closeness", false: "conflict"}[val >= 0], l, []string{p}, capFirst(what)+fmt.Sprintf(" (%d things you went through together)", len(l)))
	}
	for t, l := range byTheme {
		if t == "familiarity" {
			continue
		}
		mk("ch-theme-"+t, t, l, nil, fmt.Sprintf("A stretch marked by %s (%d times)", strings.ReplaceAll(t, "_", " "), len(l)))
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i].EpisodeIDs) > len(out[j].EpisodeIDs) })
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// updateLifeMilestones: the exported name of the milestone step (for the API and tests).
func updateLifeMilestones(key string, ep ExperienceEpisode) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	a := expStore.Autobio[key]
	if a == nil {
		a = &AutobiographicalState{RecurringThemes: map[string]float64{}}
		expStore.Autobio[key] = a
	}
	updateLifeMilestonesLocked(a, ep)
	saveExperiencesLocked()
}

// relevantAutobiographicalContext: a line about their life since (only when it has something supported to say).
func relevantAutobiographicalContext(key, target string) []string {
	a := autobiographicalStateFor(key)
	var out []string
	for _, ch := range a.LifeChapters {
		if ch.EndedAt.IsZero() && (target == "" || containsStr(ch.People, target) || len(ch.People) == 0) {
			out = append(out, "Lately in your life: "+ch.Summary+".")
			break
		}
	}
	if len(a.CoreLessons) > 0 && a.CoreLessons[0].Confidence >= 0.6 {
		out = append(out, "What experience has taught you: "+a.CoreLessons[0].Interpretation)
	}
	return out
}
