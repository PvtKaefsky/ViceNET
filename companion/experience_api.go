package main

// (2.5.4) The dashboard's view of what someone lived through: their episodes (and their own take on each), what
// they've learned, what it left them feeling now, how they've changed (their set traits beside who they are now),
// and what's still on their mind. Read only, plus a reset of their experiences.

import (
	"net/http"
	"sort"
)

func actorExperiences(n NPC) map[string]any {
	out := map[string]any{"enabled": expOn(), "person": personRef(n)}
	var eps []map[string]any
	for _, x := range episodesOf(n.Key) {
		eps = append(eps, map[string]any{"id": x.E.ID, "category": x.E.Category, "subcategory": x.E.Subcategory, "summary": x.E.Summary,
			"outcome": x.E.Outcome, "place": x.E.PlaceName, "district": x.E.District, "endedAt": x.E.EndedAt, "gameTime": x.E.GameEndedAt,
			"role": x.P.Role, "perception": x.P.Perception, "confidence": x.P.Confidence, "meaning": x.P.SubjectiveMeaning,
			"emotion": x.P.Emotion, "impact": x.P.EmotionalImpact, "importance": x.P.PersonalImportance,
			"lastDiscussedAt": x.P.LastDiscussedAt, "timesDiscussed": x.P.TimesDiscussed, "facts": relevantExperienceFacts(n.Key, x.E.ID)})
		if len(eps) >= 60 {
			break
		}
	}
	out["episodes"] = eps
	expMu.Lock()
	loadExperiencesLocked()
	var beliefs []LearnedBelief
	for _, b := range expStore.Beliefs[n.Key] {
		beliefs = append(beliefs, *b)
	}
	var pending []PendingExperienceReaction
	for _, p := range expStore.Pending {
		if p.NPCKey == n.Key {
			pending = append(pending, *p)
		}
	}
	expMu.Unlock()
	sort.Slice(beliefs, func(i, j int) bool { return beliefs[i].LastObservedAt.After(beliefs[j].LastObservedAt) })
	var bl []map[string]any
	for _, b := range beliefs {
		who := b.SubjectKey
		if who == "player" {
			who = playerName()
		} else if p, ok := personaByKey(who); ok {
			who = p.Name
		}
		bl = append(bl, map[string]any{"subject": who, "dimension": b.Dimension, "value": b.Value, "confidence": b.Confidence,
			"positive": b.PositiveEvidence, "negative": b.NegativeEvidence, "text": beliefText(b, who), "lastObservedAt": b.LastObservedAt})
	}
	out["beliefs"], out["pending"] = bl, pending
	out["affect"] = affectStateFor(n.Key)
	out["mood"] = effectiveEmotionalState(n.Key)
	base := alignTraits(n, traitsOfRaw(n))
	if n.TraitsByHand {
		base = traitsOfRaw(n)
	}
	out["traits"] = map[string]any{"original": base, "effective": effectiveTraitsOf(n, base), "development": developmentOf(n.Key), "setByHand": n.TraitsByHand}
	// (2.5.5) the generalized layer
	out["autobiography"] = autobiographicalStateFor(n.Key)
	assoc := associationsFor(n.Key)
	if len(assoc) > 30 {
		assoc = assoc[:30]
	}
	out["associations"] = assoc
	out["worldview"] = worldviewOf(n.Key)
	out["concerns"] = relevantConcernsFor(n.Key, "")
	out["commitments"] = openCommitmentsFor(n.Key)
	out["now"] = summarizeCurrentPersonalityState(n)
	return out
}

func apiExperiences(h func(string, func(http.ResponseWriter, *http.Request))) {
	person := func(w http.ResponseWriter, id string) (NPC, bool) {
		n, ok := wrPerson(id)
		if !ok {
			fail(w, 404, "no such person: "+id)
		}
		return n, ok
	}
	{
		h("GET /api/v1/actors/{id}/experiences", func(w http.ResponseWriter, r *http.Request) {
			n, ok := person(w, r.PathValue("id"))
			if !ok {
				return
			}
			ok2(w, actorExperiences(n))
		})
		h("POST /api/v1/actors/{id}/experiences/reset", func(w http.ResponseWriter, r *http.Request) {
			n, ok := person(w, r.PathValue("id"))
			if !ok {
				return
			}
			deleteExperiencesForNPC(n.Key)
			ok2(w, map[string]any{"result": "their experiences, what they learned from them and how they changed were cleared (their memories stay)"})
		})
	}
}
