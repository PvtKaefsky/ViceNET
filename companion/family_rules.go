package main

import (
	"fmt"
	"strings"
	"time"
)

func familyRole(kind, label string, male bool) string {
	label = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(label, "your ")))
	if _, ok := familyRels[label]; ok {
		return label
	}
	if _, ok := familyRels[kind]; ok {
		return kind
	}
	switch kind {
	case "parent":
		return map[bool]string{true: "father", false: "mother"}[male]
	case "child":
		return map[bool]string{true: "son", false: "daughter"}[male]
	case "sibling":
		return map[bool]string{true: "brother", false: "sister"}[male]
	}
	return ""
}

func reciprocalFamilyRole(role string, male bool) string {
	switch role {
	case "mother", "father":
		return familyRole("child", "", male)
	case "son", "daughter":
		return familyRole("parent", "", male)
	case "brother", "sister":
		return familyRole("sibling", "", male)
	case "aunt", "uncle":
		return map[bool]string{true: "nephew", false: "niece"}[male]
	case "niece", "nephew":
		return map[bool]string{true: "uncle", false: "aunt"}[male]
	case "cousin":
		return "cousin"
	}
	return ""
}

func familyRoleCounts(key string, bonds []*Bond, contacts []*genContact, exclude string) map[string]int {
	out := map[string]int{}
	seen := map[string]bool{}
	for _, b := range bonds {
		if b.A != key || !familyKinds[b.Kind] || b.B == exclude || seen[b.B] {
			continue
		}
		if n, ok := personaByKey(b.B); ok {
			role := familyRole(b.Kind, b.Label, n.Male)
			if role != "" {
				out[role]++
				seen[b.B] = true
			}
		}
	}
	for _, c := range contacts {
		if c.Organizer != key || c.Kind != "family" || c.ID == exclude {
			continue
		}
		id := c.ID
		if c.VNID != "" {
			id = "vn:" + c.VNID
		} else if c.Same != "" {
			id = c.Same
		}
		if id == exclude || seen[id] {
			continue
		}
		out[c.Relation]++
		seen[id] = true
	}
	return out
}

func familyRoleAvailable(counts map[string]int, role string) bool {
	limit, ok := familyRels[role]
	if !ok || counts[role] >= limit.Max {
		return false
	}
	return role != "aunt" && role != "uncle" || counts["aunt"]+counts["uncle"] < 10
}

func familyAgeRange(n NPC, role string) (int, int) {
	age := n.Age
	if age <= 0 {
		age = clampAge(n, 0)
	}
	if age <= 0 {
		age = 35
	}
	lo, hi := 18, 95
	switch role {
	case "mother", "father":
		lo, hi = age+18, age+50
	case "son", "daughter":
		lo, hi = age-50, age-18
	case "grandmother", "grandfather":
		lo, hi = age+36, age+100
	case "aunt", "uncle":
		lo, hi = age-10, age+65
	case "nephew", "niece":
		lo, hi = age-65, age+10
	case "sister", "brother":
		lo, hi = age-25, age+25
	}
	return max(18, lo), min(95, hi)
}

func familyAgeFits(n NPC, age int, role string) bool {
	lo, hi := familyAgeRange(n, role)
	return age >= lo && age <= hi
}

func familyContactAge(n NPC, role string, salt uint32) int {
	lo, hi := familyAgeRange(n, role)
	hi = min(hi, 82)
	if hi < lo {
		return 0
	}
	// Favor the middle of the range. A broad cap does not make a typical cousin 95.
	switch role {
	case "mother", "father":
		hi = min(hi, lo+20)
	case "son", "daughter":
		lo = max(lo, hi-20)
	case "cousin":
		lo, hi = max(lo, n.Age-12), min(hi, max(40, n.Age+12))
	}
	if hi < lo {
		return 0
	}
	return lo + int(salt%uint32(hi-lo+1))
}

func parentAgeAtBirthAllowed(parent, child NPC) bool {
	p, pe := time.Parse("2006-01-02", parent.DOB)
	c, ce := time.Parse("2006-01-02", child.DOB)
	if pe == nil && ce == nil {
		return !c.Before(p.AddDate(18, 0, 0)) && c.Before(p.AddDate(51, 0, 0))
	}
	return parent.Age > 0 && child.Age > 0 && parent.Age-child.Age >= 18 && parent.Age-child.Age <= 50
}

func checkFamilyBond(a, b NPC, role string, bonds []*Bond) error {
	switch role {
	case "mother", "father":
		if !parentAgeAtBirthAllowed(b, a) {
			return fmt.Errorf("parent must be 18 through 50 at the child's birth")
		}
	case "son", "daughter":
		if !parentAgeAtBirthAllowed(a, b) {
			return fmt.Errorf("parent must be 18 through 50 at the child's birth")
		}
	}
	if !familyRoleAvailable(familyRoleCounts(a.Key, bonds, nil, b.Key), role) {
		return fmt.Errorf("%s has reached the limit for %s relationships", a.Name, role)
	}
	if back := reciprocalFamilyRole(role, a.Male); back != "" &&
		!familyRoleAvailable(familyRoleCounts(b.Key, bonds, nil, a.Key), back) {
		return fmt.Errorf("%s has reached the limit for %s relationships", b.Name, back)
	}
	return nil
}

func assignFamilyAge(n NPC, age int) (NPC, error) {
	if age <= 0 {
		return n, fmt.Errorf("no plausible age for this relative")
	}
	model := n.ModelName
	if lo, hi, _, ok := modelAgeBand(model); !ok || age < lo || age > hi {
		loadModelNames()
		modelMu.Lock()
		model = ""
		sex := map[bool]string{true: "a_m_", false: "a_f_"}[n.Male]
		for _, entry := range modelNames {
			name := strings.ToLower(entry.Name)
			if !strings.HasPrefix(name, sex) || nonAmbientModel(name) || isAnimalModel(name) {
				continue
			}
			if lo, hi, _, ok := modelAgeBand(name); ok && age >= lo && age <= hi && (model == "" || name < model) {
				model = name
			}
		}
		modelMu.Unlock()
		if model == "" {
			return n, fmt.Errorf("no suitable adult model for age %d", age)
		}
	}
	now := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	if s := currentWorld(); s != nil && s.Clock.Yr > 1900 {
		now = time.Date(s.Clock.Yr, time.Month(s.Clock.Mon), s.Clock.Day, 0, 0, 0, 0, time.UTC)
	}
	n.Age, n.DOB, n.FamilyAgeLocked = age, now.AddDate(-age, 0, 0).Format("2006-01-02"), true
	n.ModelName, n.ModelKey = model, modelKeyOf(model)
	return n, nil
}
