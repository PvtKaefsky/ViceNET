package main

// (2.5.5) Concerns and commitments: what someone carries forward from what happened.
//
//   - A commitment (a plan agreed, a meeting set, a favour promised) is an expectation, kept only as long as the
//     system that owns it says it's open: the offer, quest and meeting systems stay authoritative. When it's met,
//     that's an experience (reliability); when it's explicitly abandoned or expired *and the system confirms it*,
//     a different one. Something nobody could observe is never treated as broken.
//   - A concern is something unresolved that an experience left them with: a friend who got hurt, a disagreement,
//     a disappointment, someone they miss. Concerns are evidence-backed motivations for the existing Agency and
//     topic systems (which decide whether to bring it up, text, suggest a meeting or stay quiet); nothing here acts
//     on its own.

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type ExperienceConcern struct {
	ID                 string    `json:"id"`
	SubjectKey         string    `json:"subjectKey,omitempty"`
	Theme              string    `json:"theme"`
	Description        string    `json:"description"`
	Priority           float64   `json:"priority"`
	SupportingEpisodes []string  `json:"supportingEpisodes,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	LastAddressedAt    time.Time `json:"lastAddressedAt,omitempty"`
	Resolved           bool      `json:"resolved"`
}

type SocialCommitment struct {
	ID        string    `json:"id"`      // the owning system's id (offer:..., meeting:..., quest:...)
	WithKey   string    `json:"withKey"` // who it's with ("player" or a key)
	Text      string    `json:"text"`
	ByOther   bool      `json:"byOther"` // the other one committed to them (else they committed)
	CreatedAt time.Time `json:"createdAt"`
	Resolved  string    `json:"resolved,omitempty"` // kept, broken, cancelled
}

// expectationFromCommitment: an open commitment the owning system just made (its id), between key and with.
func expectationFromCommitment(key, with, id, text string, byOther bool) {
	if !expOn() || key == "" || id == "" {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, c := range expStore.Expect[key] {
		if c.ID == id {
			return
		}
	}
	expStore.Expect[key] = append(expStore.Expect[key], &SocialCommitment{ID: id, WithKey: with, Text: text, ByOther: byOther, CreatedAt: time.Now()})
	if l := expStore.Expect[key]; len(l) > 30 {
		expStore.Expect[key] = l[len(l)-30:]
	}
	saveExperiencesLocked()
}

// resolveCommitmentExperience: the owning system says how a commitment ended: "kept", "broken" (confirmed: it
// expired or was abandoned by the one who committed), or "cancelled" (called off by agreement, or it couldn't
// be observed: no experience either way).
func resolveCommitmentExperience(key, id, how string) {
	if !expOn() || key == "" || id == "" {
		return
	}
	expMu.Lock()
	loadExperiencesLocked()
	var c *SocialCommitment
	for _, x := range expStore.Expect[key] {
		if x.ID == id && x.Resolved == "" {
			c = x
		}
	}
	if c == nil {
		expMu.Unlock()
		return
	}
	c.Resolved = how
	saveExperiencesLocked()
	cc := *c
	expMu.Unlock()
	if how != "kept" && how != "broken" {
		return
	}
	n, ok := personaByKey(key)
	if !ok || n.VNID == "" {
		return
	}
	who := speakerWords(cc.WithKey)
	ep := &ExperienceEpisode{ID: "ep-commit-" + strings.NewReplacer(":", "-", " ", "-").Replace(id) + "-" + key, Category: "commitment", Subcategory: how,
		Factors: map[string]bool{how: true}, ParticipantRoles: map[string]string{cc.WithKey: "committed"}, ActorKeys: []string{cc.WithKey},
		OutcomeConfidence: 1, Importance: 0.6, SourceIDs: []string{id}, Themes: []string{"reliability", "responsibility"}}
	if cc.ByOther {
		ep.Subject = cc.WithKey
	} else {
		ep.Subject = key
	}
	if how == "kept" {
		ep.Dimensions = ExperienceDimensions{Valence: 0.5, ExpectationMatch: 0.8, Responsibility: 0.7}
		ep.Summary = fmt.Sprintf("%s did what was agreed: %s.", capFirst(map[bool]string{true: who, false: "You"}[cc.ByOther]), cc.Text)
	} else {
		ep.Themes = append(ep.Themes, "disappointment")
		ep.Dimensions = ExperienceDimensions{Valence: -0.6, ExpectationMatch: -0.8, Responsibility: 0.7}
		ep.Summary = fmt.Sprintf("%s didn't follow through on what was agreed: %s.", capFirst(map[bool]string{true: who, false: "You"}[cc.ByOther]), cc.Text)
	}
	ep.Facts = []ExperienceFact{{ID: "f1", Type: "commitment_" + how, SubjectKey: ep.Subject, Text: ep.Summary, Confidence: 1, Source: "system"}}
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, NPCUUID: n.UUID, Role: "participant", Perception: "participant", Confidence: 1}})
}

// openCommitmentsFor: what they're still waiting on (or owe).
func openCommitmentsFor(key string) []SocialCommitment {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []SocialCommitment
	for _, c := range expStore.Expect[key] {
		if c.Resolved == "" {
			out = append(out, *c)
		}
	}
	return out
}

// deriveExperienceConcern: the concern an appraised experience leaves (nil: none).
func deriveExperienceConcern(key string, ep ExperienceEpisode, ap ExperienceAppraisal, subject string) *ExperienceConcern {
	if ap.Significance < 0.4 {
		return nil
	}
	who := speakerWords(subject)
	c := &ExperienceConcern{SubjectKey: subject, SupportingEpisodes: []string{ep.ID}, CreatedAt: time.Now(), Priority: ap.Significance}
	switch {
	case ep.Category == "death":
		return nil // grief is its own thing (affect, reactions)
	case containsStr(ep.Themes, "betrayal") || ap.Disappointment >= 0.45:
		c.Theme, c.Description = "disappointment", "you're still bothered that "+who+" let you down"
	case containsStr(ep.Themes, "humiliation") || ap.Embarrassment >= 0.45:
		c.Theme, c.Description = "unresolved_conflict", "what "+who+" said to you still stings, and it hasn't been settled"
	case ep.Factors["they_were_hurt"] || ep.Factors["injury"]:
		c.Theme, c.Description = "wellbeing", "you're worried about whether everyone's alright after what happened"
	case ap.Gratitude >= 0.5 && subject != "":
		c.Theme, c.Description, c.Priority = "appreciation", "you want "+who+" to know you appreciated what they did", ap.Significance*0.7
	case ap.Loneliness >= 0.4:
		c.Theme, c.Description = "reconnect", "you'd like more time with the people you care about"
	default:
		return nil
	}
	if subject == "" && strings.Contains(c.Description, "someone") {
		return nil
	}
	c.ID = fmt.Sprintf("cn-%s-%s", c.Theme, firstNonEmpty(subject, ep.ID))
	return c
}

// updatePersonalConcerns: the concern added (or strengthened); concerns fade after a few days.
func updatePersonalConcerns(key string, c *ExperienceConcern) {
	if c == nil {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	l := expStore.Concerns[key]
	for _, x := range l {
		if x.ID == c.ID && !x.Resolved {
			x.Priority = unit(x.Priority + 0.3*c.Priority)
			x.SupportingEpisodes = append(x.SupportingEpisodes, c.SupportingEpisodes...)
			saveExperiencesLocked()
			return
		}
	}
	keep := l[:0]
	for _, x := range l {
		if !x.Resolved && time.Since(x.CreatedAt) < 5*24*time.Hour {
			keep = append(keep, x)
		}
	}
	expStore.Concerns[key] = append(keep, c)
	saveExperiencesLocked()
}

// relevantConcernsFor: their open concerns, most pressing first (optionally about one person).
func relevantConcernsFor(key, about string) []ExperienceConcern {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []ExperienceConcern
	for _, c := range expStore.Concerns[key] {
		if c.Resolved || time.Since(c.CreatedAt) > 5*24*time.Hour {
			continue
		}
		if about != "" && c.SubjectKey != "" && c.SubjectKey != about {
			continue
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Priority > out[j].Priority })
	return out
}

// resolvePersonalConcern / resolveExperienceConcern: settled (they talked it out, it was made right).
func resolvePersonalConcern(key, id string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, c := range expStore.Concerns[key] {
		if c.ID == id {
			c.Resolved = true
			saveExperiencesLocked()
		}
	}
}

func resolveExperienceConcern(key, id string) { resolvePersonalConcern(key, id) }

// experienceOpenConcern: an open concern exists about this person and theme.
func experienceOpenConcern(key, subject, theme string) bool {
	for _, c := range relevantConcernsFor(key, subject) {
		if c.Theme == theme {
			return true
		}
	}
	return false
}

// markConcernAddressed: it came up (not resolved: just not pressing again for a while).
func markConcernAddressed(key, id string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, c := range expStore.Concerns[key] {
		if c.ID == id {
			c.LastAddressedAt = time.Now()
			saveExperiencesLocked()
		}
	}
}

// experienceMotivationsFor: what their experiences give them reason to want (for Agency: evidence and priority,
// never an action).
func experienceMotivationsFor(key string) []string {
	var out []string
	for _, c := range relevantConcernsFor(key, "") {
		if time.Since(c.LastAddressedAt) < 2*time.Hour {
			continue
		}
		out = append(out, fmt.Sprintf("%s (from what really happened; it matters %s to you)", capFirst(c.Description), map[bool]string{true: "a lot", false: "somewhat"}[c.Priority >= 0.6]))
		if len(out) >= 2 {
			break
		}
	}
	return out
}

// experienceAgencyContext: the lines Agency adds for someone (their concerns, open commitments).
func experienceAgencyContext(key string) []string {
	if !expOn() {
		return nil
	}
	out := experienceMotivationsFor(key)
	for _, c := range openCommitmentsFor(key) {
		if c.ByOther {
			out = append(out, fmt.Sprintf("You're still waiting on %s: %s.", speakerWords(c.WithKey), c.Text))
		} else {
			out = append(out, fmt.Sprintf("You told %s you would: %s.", speakerWords(c.WithKey), c.Text))
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}
