package main

// (2.2.67) Everyone has a family, from the start. Since 2.2.60 one was thought up only when a hangout needed it, so Tasha
// Thomas had nobody on her page, and asked about her family she had to improvise. Now everyone ViceNet keeps has at
// least three relatives on record: when they're kept, when they're first talked to, when their page is opened. No AI call:
// names from the name pools, the family's last name, the ones their bio names first ("her sister Maria"), nobody the
// bio says is dead. They're names until something brings one in (a hangout, or "make the character" on the World
// tab); then they're a real person with the bond. Relatives share relatives: a real sister has the same mother.

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const familyMin = 3

var familyKinds = map[string]bool{"parent": true, "child": true, "sibling": true, "family": true}

// relation: the bond kind (what they are to the person), whether a man, and how many there can be
var familyRels = map[string]struct {
	Kind string
	Male bool
	Max  int
}{"mother": {"parent", false, 1}, "father": {"parent", true, 1}, "brother": {"sibling", true, 3}, "sister": {"sibling", false, 3},
	"son": {"child", true, 2}, "daughter": {"child", false, 2}, "aunt": {"family", false, 10}, "uncle": {"family", true, 10},
	"grandmother": {"family", false, 2}, "grandfather": {"family", true, 2}, "cousin": {"family", false, 20}, "niece": {"family", false, 2}, "nephew": {"family", true, 2}}

var (
	famNamedRe    = regexp.MustCompile(`\b(?i:(mother|mom|father|dad|brother|sister|son|daughter|aunt|uncle|cousin|grandmother|grandma|grandfather|grandpa))(?i:,? (?:named|called))?,? ([A-Z][a-zñáéíóú]{2,14})\b`)
	famNoParentRe = regexp.MustCompile(`(?i)\b(orphan(ed)?|foster (care|home|kid|child)|lost (both )?(his|her|their|my) parents|parents (both )?(died|are dead|passed)|never knew (his|her|their) parents)\b`)
	famNoneRe     = regexp.MustCompile(`(?i)\bonly child\b`)
	famLostRe     = regexp.MustCompile(`(?i)\b(?:late (mother|father|brother|sister)|(mother|father|brother|sister)(?:'s death| (?:died|was killed|passed)))\b`)
)

func bioWords(n NPC) string {
	t := ""
	if n.Bio != nil {
		t = n.Bio.Summary + " " + n.Bio.Background + " " + n.Bio.Relationships + " " + n.Bio.Personality
	}
	if n.Quick != nil {
		t += " " + n.Quick.Background
	}
	return answFamily(t)
}

// familyOrder: which relatives, in what order, for someone of that age and with that bio.
func familyOrder(n NPC, r uint32) []string {
	bio := bioWords(n)
	no := map[string]bool{}
	if famNoParentRe.MatchString(bio) {
		no["mother"], no["father"] = true, true
	}
	if famNoneRe.MatchString(bio) {
		no["brother"], no["sister"] = true, true
	}
	for _, m := range famLostRe.FindAllStringSubmatch(bio, -1) {
		no[strings.ToLower(m[1]+m[2])] = true
	}
	sib, sib2, kid, kid2 := "brother", "sister", "son", "daughter"
	if r&1 == 0 {
		sib, sib2 = sib2, sib
	}
	if r&2 == 0 {
		kid, kid2 = kid2, kid
	}
	par, par2 := "mother", "father"
	var l []string
	switch {
	case n.Age >= 68:
		l = []string{kid, sib, kid2, "niece", "nephew", "cousin"}
	case n.Age >= 48:
		l = []string{par, sib, kid, kid2, "cousin", sib2, "nephew"}
	default:
		l = []string{par, par2, sib, "cousin", sib2, "aunt", "uncle"}
	}
	l = append(l, "cousin", "cousin", "aunt", "uncle")
	var out []string
	for _, x := range l {
		if !no[x] {
			out = append(out, x)
		}
	}
	return out
}

// famKin: a relative's relative, seen from the person: my sister's mother is mine; my mother's brother is my uncle.
func famKin(bond, rel string) string {
	switch bond {
	case "sibling":
		switch rel {
		case "son":
			return "nephew"
		case "daughter":
			return "niece"
		case "niece", "nephew":
			return ""
		}
		return rel
	case "parent":
		return map[string]string{"mother": "grandmother", "father": "grandfather", "brother": "uncle", "sister": "aunt", "son": "brother", "daughter": "sister"}[rel]
	case "child":
		return map[string]string{"brother": "son", "sister": "daughter", "son": "", "daughter": ""}[rel]
	}
	return ""
}

// familyBonds: how many relatives they really have (bonds), and those people by what they are to them.
func familyBonds(key string) map[string]string {
	out := map[string]string{}
	for _, b := range bondsOf(key) {
		if familyKinds[b.Kind] {
			out[b.B] = b.Kind
		}
	}
	return out
}

// ensureFamily: at least three relatives on record for each of these people.
func ensureFamily(l []NPC) int {
	if len(l) == 0 {
		return 0
	}
	type todo struct {
		n     NPC
		bonds map[string]string
		roles []*Bond
		x, y  float64
	}
	var work []todo
	short := familyShort(l)
	for _, n := range l {
		if n.Key == "" || strings.TrimSpace(n.Name) == "" || !short[n.Key] || n.NoAutoFamily { // (2.5.3) removed by hand: not refilled
			continue
		}
		t := todo{n: n, bonds: familyBonds(n.Key), roles: bondsOf(n.Key)}
		if len(t.bonds) >= familyMin {
			continue
		}
		t.x, t.y, _ = gcHomeXY(n)
		work = append(work, t)
	}
	if len(work) == 0 {
		return 0
	}
	taken := takenNames()
	made := 0
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	by := map[string][]*genContact{}
	for _, c := range gcList {
		by[c.Organizer] = append(by[c.Organizer], c)
	}
	for _, t := range work {
		n := t.n
		have, used := len(t.bonds), map[string]bool{strings.ToLower(n.First): true}
		relN := familyRoleCounts(n.Key, t.roles, by[n.Key], "")
		for _, c := range by[n.Key] {
			used[strings.ToLower(c.First)] = true
			if c.Kind == "family" {
				if c.VNID == "" {
					have++
				}
			}
		}
		add := func(first, last, rel string, male bool, same string) bool {
			f := familyRels[rel]
			if have >= familyMin || f.Kind == "" || !familyRoleAvailable(relN, rel) || first == "" || used[strings.ToLower(first)] {
				return false
			}
			if same == "" && taken[strings.ToLower(first+" "+last)] {
				return false
			}
			age := familyContactAge(n, rel, hashStr(n.Key+first+rel))
			if same != "" {
				for _, shared := range gcList {
					if shared.ID == same && shared.Age > 0 {
						age = shared.Age
						break
					}
				}
			}
			if !familyAgeFits(n, age, rel) {
				return false
			}
			gcSeq++
			c := &genContact{ID: fmt.Sprintf("gc_%04d", gcSeq), Organizer: n.Key, First: first, Last: last, Male: male, Kind: "family", Relation: rel, Role: n.Name + "'s " + rel, Same: same, Age: age, Made: time.Now()}
			gcList = append(gcList, c)
			by[n.Key] = append(by[n.Key], c)
			used[strings.ToLower(first)] = true
			relN[rel]++
			have++
			made++
			return true
		}
		last := gcFamilyLast(n)
		for k, kind := range t.bonds { // the relatives they share with a real one
			for _, c := range by[k] {
				if c.Kind == "family" && c.VNID == "" {
					if rel := famKin(kind, c.Relation); rel != "" {
						add(c.First, c.Last, rel, c.Male, firstNonEmpty(c.Same, c.ID))
					}
				}
			}
		}
		for _, m := range famNamedRe.FindAllStringSubmatch(bioWords(n), -1) { // the ones their bio names
			rel := strings.ToLower(m[1])
			rel = firstNonEmpty(map[string]string{"mom": "mother", "dad": "father", "grandma": "grandmother", "grandpa": "grandfather"}[rel], rel)
			male, known := nameSex(m[2])
			if !known && rel != "cousin" {
				continue // not a name ("her mother Tongue")
			}
			if rel != "cousin" {
				male = familyRels[rel].Male
			}
			add(m[2], last, rel, male, "")
		}
		r := hashStr("family|" + n.Key)
		for i, rel := range familyOrder(n, r) {
			male := familyRels[rel].Male
			if rel == "cousin" {
				male = (r>>uint(i%16))&1 == 1
			}
			for try := uint32(0); try < 12 && have < familyMin; try++ {
				h := hashStr(fmt.Sprintf("family|%s|%d|%s|%d", n.Key, i, rel, try))
				ln := last
				if rel == "cousin" || rel == "aunt" && h&8 == 0 {
					ln = pickLastName(h, t.x, t.y, "")
				}
				if add(pickFirstName(h, male, t.x, t.y, ""), ln, rel, male, "") {
					break
				}
			}
		}
	}
	if made > 0 {
		gcSaveLocked()
	}
	return made
}

// familyShort: which of them have fewer than three on record as names (bonds are looked at after).
func familyShort(l []NPC) map[string]bool {
	n := map[string]int{}
	names := map[string]NPC{}
	for _, x := range l {
		names[x.Key] = x
	}
	renamed := false
	gcMu.Lock()
	gcLoadLocked()
	for _, c := range gcList {
		if c.Kind != "family" || c.VNID != "" {
			continue
		}
		n[c.Organizer]++
		// they've got another name since (the one they were first given was replaced): the family goes by it
		if o, ok := names[c.Organizer]; ok && o.Name != "" {
			if old, cut := strings.CutSuffix(c.Role, "'s "+c.Relation); cut && old != "" && old != o.Name {
				if f := strings.Fields(old); len(f) > 1 && strings.EqualFold(c.Last, f[len(f)-1]) {
					c.Last = gcFamilyLast(o)
				}
				c.Role = o.Name + "'s " + c.Relation
				renamed = true
			}
		}
	}
	if renamed {
		gcSaveLocked()
	}
	gcMu.Unlock()
	out := map[string]bool{}
	for _, x := range l {
		if n[x.Key] < familyMin {
			out[x.Key] = true
		}
	}
	return out
}

// familyNamed: their relatives who are only names so far (made now if they had none).
func familyNamed(n NPC) []genContact {
	ensureFamily([]NPC{n})
	var out []genContact
	for _, c := range gcFor(n.Key) {
		if c.Kind == "family" {
			out = append(out, c)
		}
	}
	return out
}

// familyNote: their family in their prompt, so they say the same names every time.
func familyNote(n NPC) string {
	if n.Key == "" || n.Name == "" {
		return ""
	}
	var p []string
	for _, c := range familyNamed(n) {
		p = append(p, fmt.Sprintf("%s %s (%s)", c.First, c.Last, c.Relation))
	}
	if len(p) == 0 {
		return ""
	}
	return "Your family, when it comes up: " + strings.Join(p, ", ") + "."
}

// bondRelative: a relative who became a real person: the bond, both sides.
func bondRelative(g, n NPC, rel string) error {
	kind := familyRels[rel].Kind
	if kind == "" {
		kind = "family"
	}
	_, err := setBond(g, n, kind, "your "+rel, "", "family")
	return err
}

// familyLoop: everyone kept gets theirs, at the start and as they're made.
func familyLoop() {
	time.Sleep(20 * time.Second)
	for {
		if l := personasAll(); len(l) > 0 {
			if c := ensureFamily(l); c > 0 {
				docWrite("npcs", fmt.Sprintf("family: %d relatives put on record", c))
			}
		}
		time.Sleep(time.Minute)
	}
}
