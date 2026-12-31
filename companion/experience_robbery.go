package main

// (2.5.4) Robberies as the people there lived them, from the existing suspected_robbery activity (activities.go)
// and the events around it. Each factor is kept on its own (escalated, police, someone hurt, people fled, got away),
// and the outcome says only what the evidence shows: leaving a shop isn't robbing it, and money or loot is never
// claimed (the game doesn't tell ViceNet). A companion who only came in with the player was there, not an
// accomplice: participant only when the activity saw them fight. When a new one starts, the people there who lived
// through earlier ones have those in mind (experience_recall.go).

import (
	"fmt"
	"strings"
	"time"
)

// experienceFromActivity: a suspected robbery that ended (completed or abandoned).
func experienceFromActivity(a ActivitySession) {
	if a.Type != "suspected_robbery" || !expOn() {
		return
	}
	robberyExperienceFromActivity(a)
}

// robberyExperienceFromActivity: the episode and each person's part in it.
func robberyExperienceFromActivity(a ActivitySession) {
	ep := &ExperienceEpisode{ID: "ep-robbery-" + a.ID, Category: "robbery", Subcategory: a.PlaceClass, StartedAt: a.Started, EndedAt: firstTime(a.Ended, time.Now()),
		PlaceName: a.Place, District: districtAt(a.X, a.Y), ActivityID: a.ID, Subject: "player", Factors: map[string]bool{}, ParticipantRoles: map[string]string{}}
	if a.Initiator != "" && a.Initiator != "player" {
		ep.Subject = memKey(a.Initiator)
	}
	for _, e := range a.Evidence {
		switch {
		case strings.HasPrefix(e.Key, "wanted:"):
			ep.Factors["police"] = true
		case strings.HasPrefix(e.Key, "flee:"), strings.HasPrefix(e.Key, "fear:"):
			ep.Factors["people_fled"] = true
		case strings.HasPrefix(e.Key, "aim:"):
			ep.Factors["threatened"] = true
		}
	}
	// what happened around it while it went on (the events: shots, someone hurt or killed)
	evMu.Lock()
	for _, e := range events {
		if e.Time.Before(a.Started.Add(-10*time.Second)) || e.Time.After(ep.EndedAt.Add(30*time.Second)) {
			continue
		}
		if (e.X != 0 || e.Y != 0) && dist(e.X, e.Y, 0, a.X, a.Y, 0) > 80 {
			continue
		}
		switch e.Kind {
		case "gunfire", "explosion":
			ep.Factors["escalated"] = true
		case "hurt", "downed", "death", "knockdown", "assault":
			ep.Factors["injured"] = true
			ep.Factors["escalated"] = true
		}
		if e.OccurrenceID != "" {
			ep.OccurrenceIDs = append(ep.OccurrenceIDs, e.OccurrenceID)
		}
	}
	evMu.Unlock()
	ep.Outcome, ep.OutcomeConfidence = resolveRobberyOutcome(a, ep.Factors)
	// the facts, from the evidence only
	for i, e := range a.Evidence {
		if e.Weight <= 0 {
			continue
		}
		ep.Facts = append(ep.Facts, ExperienceFact{ID: fmt.Sprintf("f%d", i+1), Type: "evidence", Text: e.Text, Confidence: 0.8, Source: "activity", WitnessKeys: e.Seen})
	}
	place := firstNonEmpty(a.Place, "a place")
	var b strings.Builder
	fmt.Fprintf(&b, "%s seemed to rob %s", map[bool]string{true: playerName(), false: npcName(a.Initiator)}[ep.Subject == "player"], place)
	var what []string
	if ep.Factors["threatened"] {
		what = append(what, "a gun was pointed at people")
	}
	if ep.Factors["people_fled"] {
		what = append(what, "people ran")
	}
	if ep.Factors["escalated"] {
		what = append(what, "shots were fired")
	}
	if ep.Factors["injured"] {
		what = append(what, "someone got hurt")
	}
	if ep.Factors["police"] {
		what = append(what, "the police came after it")
	}
	if len(what) > 0 {
		b.WriteString(": " + joinAnd(what))
	}
	switch ep.Outcome {
	case "abandoned":
		b.WriteString(". It was given up before anything came of it")
	case "escalated":
		b.WriteString(". It got out of hand")
	case "unknown":
		b.WriteString(". Whether anything was taken, you don't know")
	}
	b.WriteString(".")
	ep.Summary = b.String()
	ep.Importance = unit(0.55 + 0.15*b2f(ep.Factors["escalated"]) + 0.15*b2f(ep.Factors["injured"]) + 0.1*b2f(ep.Factors["police"]))
	var people []PersonalExperience
	for id, role := range a.Involvement {
		if role == "unaware" || role == "staff" {
			continue
		}
		n, ok := experienceKeyOf(id)
		if !ok {
			continue
		}
		perc := "direct_witness"
		if role == "participant" {
			perc = "participant"
		}
		ep.ParticipantRoles[n.Key] = role
		ep.ActorKeys = append(ep.ActorKeys, n.Key)
		people = append(people, PersonalExperience{NPCKey: n.Key, Role: role, Perception: perc, Confidence: 0.9})
	}
	if len(people) == 0 {
		return
	}
	commitEpisode(ep, people)
}

func firstTime(a, b time.Time) time.Time {
	if !a.IsZero() {
		return a
	}
	return b
}

// resolveRobberyOutcome: success is never claimed (the loot isn't known); escalated, abandoned or unknown.
func resolveRobberyOutcome(a ActivitySession, f map[string]bool) (string, float64) {
	switch {
	case f["escalated"] || f["injured"]:
		return "escalated", 0.8
	case a.Status == "abandoned":
		return "abandoned", 0.7
	}
	for _, e := range a.Evidence {
		if strings.HasPrefix(e.Key, "calm:") {
			return "abandoned", 0.6
		}
	}
	return "unknown", 0.5
}

// relevantPastRobberies: the robberies this person lived through before (newest first, up to n).
func relevantPastRobberies(key string, n int) []ExperienceEpisode {
	var out []ExperienceEpisode
	for _, x := range episodesOf(key) {
		if x.E.Category == "robbery" && x.P.Perception != "told_later" {
			out = append(out, x.E)
			if len(out) >= n {
				break
			}
		}
	}
	return out
}

// robberyRiskBelief: what they've come to expect of the player's jobs, in words ("" none yet).
func robberyRiskBelief(key string) string {
	l := relevantBeliefsForContext(key, "player", playerName(), "criminal_risk", "follow_through")
	return strings.Join(l, "; ")
}

// liveRobberyWith: a suspected robbery going on now with this person there.
func liveRobberyWith(entity string) (ActivitySession, bool) {
	actsMu.Lock()
	defer actsMu.Unlock()
	for _, a := range actsLive {
		if a.Type != "suspected_robbery" || a.Confidence < 0.3 {
			continue
		}
		if r, ok := a.Involvement[entity]; ok && r != "unaware" {
			return *a, true
		}
	}
	return ActivitySession{}, false
}

// preActivityExperienceNote: a robbery starting with them there: the earlier ones they lived through come to mind
// (before anyone knows how this one goes), and what they've come to expect.
func preActivityExperienceNote(n NPC) []string {
	if _, ok := liveRobberyWith(n.ID); !ok {
		return nil
	}
	var out []string
	for _, e := range relevantPastRobberies(n.Key, 2) {
		out = append(out, "a robbery you were there for ("+humanAgo(e.EndedAt)+"): "+e.Summary)
	}
	if b := robberyRiskBelief(n.Key); b != "" {
		out = append(out, b)
	}
	return out
}
