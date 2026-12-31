package main

// (2.5.5) Personal associations: what people, places, activities and groups come to mean to someone through what
// they lived there or with them. A café visited again and again becomes familiar; a corner where a friend died
// carries loss; a person who keeps helping becomes support. Built only from their own episodes (never told to
// them), bounded, fading without new evidence, and reported with the episodes that support them. They colour
// talk and decisions; they never force anyone to go somewhere or avoid it.

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type PersonalAssociation struct {
	EntityType         string    `json:"entityType"` // person, place, activity, group
	EntityID           string    `json:"entityId"`
	Name               string    `json:"name,omitempty"`
	Theme              string    `json:"theme"`
	Valence            float64   `json:"valence"`
	Significance       float64   `json:"significance"`
	Confidence         float64   `json:"confidence"`
	Count              int       `json:"count"`
	SupportingEpisodes []string  `json:"supportingEpisodes,omitempty"`
	LastUpdatedAt      time.Time `json:"lastUpdatedAt"`
}

// updatePersonalAssociations: an episode's mark on what was involved (places, people, the activity). Once per
// episode version (idempotent).
func updatePersonalAssociations(key string, ep ExperienceEpisode, ap ExperienceAppraisal, pe PersonalExperience) {
	if pe.Perception == "told_later" || pe.Perception == "unaware" {
		return
	}
	val := ep.Dimensions.Valence
	if ap.Joy+ap.Gratitude+ap.Affection > ap.Fear+ap.Anger+ap.Sadness+ap.Disappointment {
		val = max(val, 0.3)
	} else if ap.Fear+ap.Anger+ap.Sadness+ap.Disappointment > 0.6 {
		val = min(val, -0.3)
	}
	theme := "familiarity"
	if len(ep.Themes) > 0 {
		theme = ep.Themes[0]
	}
	w := max(0.1, ap.Significance)
	if ep.Routine {
		w = 0.08 * float64(max(1, ep.Count)) // familiarity grows with repeats, slowly
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	k := fmt.Sprintf("assoc|%s|%s", ep.ID, key) // once per episode (a revision never counts twice)
	if expStore.Applied[k] {
		return
	}
	expStore.Applied[k] = true
	m := expStore.Assoc[key]
	if m == nil {
		m = map[string]*PersonalAssociation{}
		expStore.Assoc[key] = m
	}
	add := func(typ, id, name, th string, v float64) {
		if id == "" || id == key {
			return
		}
		ak := typ + "|" + id + "|" + th
		a := m[ak]
		if a == nil {
			a = &PersonalAssociation{EntityType: typ, EntityID: id, Name: name, Theme: th}
			m[ak] = a
		}
		a.Count++
		a.Valence = (a.Valence*a.Significance + v*w) / (a.Significance + w)
		a.Significance = unit(a.Significance*0.95 + w*0.5)
		a.Confidence = unit(float64(a.Count) / 5)
		if !containsStr(a.SupportingEpisodes, ep.ID) {
			a.SupportingEpisodes = append(a.SupportingEpisodes, ep.ID)
			if len(a.SupportingEpisodes) > 12 {
				a.SupportingEpisodes = a.SupportingEpisodes[len(a.SupportingEpisodes)-12:]
			}
		}
		a.LastUpdatedAt = time.Now()
	}
	if ep.PlaceName != "" {
		add("place", strings.ToLower(ep.PlaceName), ep.PlaceName, theme, val)
		if ep.Routine || ep.Count > 1 {
			add("place", strings.ToLower(ep.PlaceName), ep.PlaceName, "familiarity", 0.2)
		}
	}
	for _, a := range ep.ActorKeys {
		if a != key {
			add("person", a, speakerWords(a), theme, val)
		}
	}
	if ep.Subcategory != "" && (ep.Category == "outing" || ep.Category == "errand" || ep.Category == "activity" || ep.Category == "work" || ep.Category == "care") {
		add("activity", ep.Subcategory, strings.ReplaceAll(ep.Subcategory, "_", " "), theme, val)
	}
	if len(m) > 200 { // bounded: the weakest go
		type kv struct {
			k string
			s float64
		}
		var l []kv
		for k, a := range m {
			l = append(l, kv{k, a.Significance * a.Confidence})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].s < l[j].s })
		for _, x := range l[:len(m)-200] {
			delete(m, x.k)
		}
	}
	saveExperiencesLocked()
}

// associationsFor: their associations, strongest first (copies).
func associationsFor(key string) []PersonalAssociation {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []PersonalAssociation
	for _, a := range expStore.Assoc[key] {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Significance*out[i].Confidence > out[j].Significance*out[j].Confidence
	})
	return out
}

func associationForPlace(key, place string) []PersonalAssociation {
	return associationsOfType(key, "place", strings.ToLower(place))
}

func associationForPerson(key, other string) []PersonalAssociation {
	return associationsOfType(key, "person", other)
}

func associationsOfType(key, typ, id string) []PersonalAssociation {
	var out []PersonalAssociation
	for _, a := range associationsFor(key) {
		if a.EntityType == typ && a.EntityID == id {
			out = append(out, a)
		}
	}
	return out
}

// associationsForSituation: what the place, the people present and the activity mean to them.
func associationsForSituation(key, place string, people []string, activity string) []PersonalAssociation {
	var out []PersonalAssociation
	for _, a := range associationsFor(key) {
		switch {
		case a.EntityType == "place" && place != "" && a.EntityID == strings.ToLower(place),
			a.EntityType == "person" && containsStr(people, a.EntityID),
			a.EntityType == "activity" && activity != "" && a.EntityID == activity:
			out = append(out, a)
		}
	}
	return out
}

// relevantAssociationContext: a line or two for the prompt (only associations with real support).
func relevantAssociationContext(key, place string, people []string, activity string) []string {
	var out []string
	for _, a := range associationsForSituation(key, place, people, activity) {
		if a.Confidence < 0.4 || a.Significance < 0.15 {
			continue
		}
		feel := "mixed feelings about"
		switch {
		case a.Theme == "familiarity" && a.Valence >= 0:
			feel = "know well and feel at home with"
		case a.Valence > 0.3:
			feel = "good associations (" + strings.ReplaceAll(a.Theme, "_", " ") + ") with"
		case a.Valence < -0.3:
			feel = "bad associations (" + strings.ReplaceAll(a.Theme, "_", " ") + ") with"
		}
		what := a.Name
		if a.EntityType == "place" {
			what = "this place (" + a.Name + ")"
		}
		out = append(out, fmt.Sprintf("You have %s %s, from %d times.", feel, what, a.Count))
		if len(out) >= 2 {
			break
		}
	}
	return out
}
