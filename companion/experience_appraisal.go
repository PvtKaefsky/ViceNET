package main

// (2.5.5) Generalized human appraisal. The same thing means different things to different people: a night out
// can lift one person and make another uncomfortable; an unexpected kindness weighs most for someone who's been
// treated badly; a promise kept matters more from someone they'd learned not to count on. Each appraisal comes
// from the experience's themes and dimensions, through who this person is (their own baseline traits: no
// feedback loop), how close they are to the people in it, what they expected of them, what they lived through
// before, how they feel right now, how much they took part, and how sure they could be. Deterministic: no AI
// call.

import (
	"math"
	"strings"
)

// assessPersonalRelevance: how close to home it is (their part, the people in it, a first time).
func assessPersonalRelevance(n NPC, ep ExperienceEpisode, pe PersonalExperience) float64 {
	r := 0.3
	if ep.ParticipantRoles[n.Key] != "" || strings.HasPrefix(pe.Role, "listener") || pe.Role == "recipient" || pe.Role == "participant" {
		r += 0.3
	}
	for _, a := range ep.ActorKeys {
		if a == n.Key {
			continue
		}
		if c, _ := closenessTo(n.Key, a); c > 0 {
			r += 0.25 * c
		}
		if a == "player" && isCompanionKey(n.Key) {
			r += 0.1
		}
	}
	return unit(r * perceptionWeight(pe.Perception))
}

// assessExpectationViolation: what they expected of the one whose doing it was, against what happened (-1 worse
// than expected .. +1 better). No belief yet: nothing to violate.
func assessExpectationViolation(n NPC, ep ExperienceEpisode, subject string) float64 {
	if subject == "" || subject == n.Key {
		return 0
	}
	v := ep.Dimensions.Valence
	if v == 0 {
		return 0
	}
	exp := 0.0
	cnt := 0
	for _, b := range learnedBeliefsAbout(n.Key, subject) {
		if b.Confidence >= 0.3 {
			exp += b.Value
			cnt++
		}
	}
	if cnt == 0 {
		return 0
	}
	exp /= float64(cnt)
	return max(-1, min(1, v-exp))
}

// assessGoalImpact: whether it moved something they care about (achievement, loss, their work).
func assessGoalImpact(n NPC, ep ExperienceEpisode) float64 {
	d := ep.Dimensions
	return max(-1, min(1, d.Achievement-d.Loss+0.3*d.ExpectationMatch))
}

// assessSocialMeaning: what it says about where they stand with people (belonging +, rejection -).
func assessSocialMeaning(n NPC, ep ExperienceEpisode) float64 {
	v := 0.0
	for _, t := range ep.Themes {
		switch t {
		case "belonging", "affection", "kindness", "generosity", "loyalty", "reconciliation", "trust":
			v += 0.35
		case "rejection", "humiliation", "betrayal", "unfairness":
			v -= 0.45
		}
	}
	return max(-1, min(1, v*ep.Dimensions.SocialImportance*1.4))
}

// assessPersonalResponsibility: how much it was their own doing (pride or guilt follow it).
func assessPersonalResponsibility(n NPC, ep ExperienceEpisode) float64 {
	if ep.Subject == n.Key {
		return 1
	}
	if ep.ParticipantRoles[n.Key] == "actor" || ep.ParticipantRoles[n.Key] == "initiator" {
		return 0.7
	}
	return 0.1
}

// assessNovelty: a first time for them weighs more; the hundredth is familiar.
func assessNovelty(n NPC, ep ExperienceEpisode) float64 {
	prior := priorSimilar(n.Key, ep.Category, ep.ID)
	return unit(1/(1+0.4*float64(prior)) + 0.3*ep.Dimensions.Novelty)
}

// assessEmotionalAssociations: what the place and the people already mean to them (-1..1).
func assessEmotionalAssociations(n NPC, ep ExperienceEpisode) float64 {
	v, w := 0.0, 0.0
	for _, a := range associationsForSituation(n.Key, ep.PlaceName, ep.ActorKeys, ep.Subcategory) {
		v += a.Valence * a.Significance
		w += a.Significance
	}
	if w == 0 {
		return 0
	}
	return max(-1, min(1, v/w))
}

// experienceSubjectFor: whose doing it was, from this person's side (a conversation: the other one).
func experienceSubjectFor(ep ExperienceEpisode, pe PersonalExperience) string {
	if strings.HasPrefix(pe.Role, "listener:") {
		return strings.TrimPrefix(pe.Role, "listener:")
	}
	return ep.Subject
}

// appraiseGeneralExperience: the general appraisal (social, outings, gifts, milestones, conversations...).
func appraiseGeneralExperience(n NPC, ep ExperienceEpisode, pe PersonalExperience) ExperienceAppraisal {
	ap := ExperienceAppraisal{EpisodeID: ep.ID, NPCKey: n.Key}
	subj := experienceSubjectFor(ep, pe)
	rel := assessPersonalRelevance(n, ep, pe)
	nov := assessNovelty(n, ep)
	soc := assessSocialMeaning(n, ep)
	exv := assessExpectationViolation(n, ep, subj)
	goal := assessGoalImpact(n, ep)
	resp := assessPersonalResponsibility(n, ep)
	assoc := assessEmotionalAssociations(n, ep)
	af := affectStateFor(n.Key)
	extro, warm, sens, trust := traitF(n, "extroverted"), traitF(n, "affectionate"), traitF(n, "sensitive"), traitF(n, "trusting")
	temper, opt := traitF(n, "hot_tempered"), traitF(n, "optimistic")
	val := ep.Dimensions.Valence
	if subj != "" && subj != n.Key && val > 0 {
		// kindness from someone who's treated them badly before, or when they're low: it counts for more
		if exv > 0.3 {
			val += 0.2 * exv
		}
		if af.Resentment > 0.3 || af.Loneliness > 0.3 {
			val += 0.15
		}
	}
	has := func(t string) bool { return containsStr(ep.Themes, t) }
	pos := math.Max(0, val)
	neg := math.Max(0, -val)
	ap.Joy = unit(pos * (0.6 + 0.2*opt + 0.1*assoc))
	if has("kindness") || has("generosity") || has("care") {
		ap.Gratitude = unit(pos*(0.7+0.2*warm) + 0.1)
	}
	if has("affection") || has("reconciliation") {
		ap.Affection = unit(pos * (0.6 + 0.3*warm))
	}
	if has("belonging") || has("familiarity") {
		// the social ones enjoy company; the introverted can find a crowded night out tiring
		ap.Belonging = unit(pos * (0.6 + 0.3*extro))
		if extro < -0.4 && ep.Category == "outing" && ep.Count == 0 && len(ep.ActorKeys) > 3 {
			ap.Frustration = unit(0.2 + 0.3*-extro)
			ap.Joy *= 0.5
		}
	}
	if has("reliability") || has("responsibility") {
		if ep.Dimensions.ExpectationMatch > 0 {
			ap.Satisfaction = unit(0.4 + 0.4*ep.Dimensions.ExpectationMatch)
			ap.Security = unit(0.2 + 0.3*ep.Dimensions.ExpectationMatch)
		} else if ep.Dimensions.ExpectationMatch < 0 {
			ap.Disappointment = unit(0.4 - 0.5*ep.Dimensions.ExpectationMatch)
		}
	}
	if has("rejection") || has("humiliation") || has("embarrassment") {
		ap.Embarrassment = unit(neg * (0.5 + 0.4*sens))
		ap.Anger = unit(neg * (0.3 + 0.4*math.Max(0, temper)))
		ap.Loneliness = unit(neg * 0.3)
		ap.Sadness = unit(neg * 0.3 * (1 + sens))
	}
	if has("betrayal") || has("disappointment") || has("unfairness") {
		ap.Disappointment = max(ap.Disappointment, unit(neg*(0.6+0.3*math.Max(0, trust))))
		ap.Anger = max(ap.Anger, unit(neg*(0.4+0.3*math.Max(0, temper))))
	}
	if has("loss") || has("grief") {
		ap.Sadness = max(ap.Sadness, unit(neg*0.8))
	}
	if has("achievement") || goal > 0.3 {
		ap.Pride = unit(math.Max(goal, pos) * (0.4 + 0.5*resp))
		ap.Hope = unit(0.2 + 0.3*opt)
		if ep.Dimensions.Responsibility > 0.4 {
			ap.Fear = unit(0.15 + 0.2*-opt) // proud, and a little anxious about what comes with it
		}
	}
	if has("safety") {
		ap.Security = max(ap.Security, unit(pos*0.6))
	}
	if exv < -0.3 {
		ap.Disappointment = max(ap.Disappointment, unit(-exv*0.6))
	}
	ap.ExpectationShift = exv
	if assoc > 0.3 && ep.Routine {
		ap.Nostalgia = unit(assoc * 0.4)
	}
	if resp > 0.6 && val < -0.3 {
		ap.Guilt = unit(neg * 0.6)
	}
	ap.PersonalRelevance = rel
	intensity := math.Max(ap.Joy, math.Max(ap.Gratitude, math.Max(ap.Affection, math.Max(ap.Disappointment, math.Max(ap.Embarrassment, math.Max(ap.Anger, math.Max(ap.Sadness, ap.Pride)))))))
	base := max(ep.Importance, pe.PersonalImportance)
	ap.Significance = unit((0.45*base + 0.3*intensity + 0.15*math.Abs(soc) + 0.1*math.Abs(exv)) * (0.6 + 0.4*rel) * (0.7 + 0.3*nov) * max(0.4, pe.Confidence))
	if ep.Routine {
		ap.Significance = math.Min(ap.Significance, 0.4)
	}
	ap.SubjectiveMeaning = generalMeaning(n, ap, subj)
	return ap
}

// generalMeaning: one short line of how it was for them (deterministic; nothing invented).
func generalMeaning(n NPC, ap ExperienceAppraisal, subj string) string {
	who := ""
	if subj != "" && subj != n.Key {
		who = speakerWords(subj)
	}
	switch dominantExperienceEmotion(ap) {
	case "grateful":
		if who != "" {
			return "It meant something to you that " + who + " did that."
		}
		return "You were grateful for it."
	case "warm":
		return "It left you feeling close to them."
	case "included":
		return "You felt like you belonged."
	case "disappointed":
		if who != "" {
			return "You expected better from " + who + "."
		}
		return "It let you down."
	case "embarrassed":
		return "It stung more than you'd admit."
	case "proud":
		return "You're proud of how it went."
	case "satisfied":
		return "It went the way it should."
	case "frustrated":
		return "It wasn't really your kind of thing."
	case "happy":
		return "It was a good time."
	}
	return ""
}
