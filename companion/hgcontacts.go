package main

// (2.2.59) People an organiser knows whom ViceNet hasn't made yet. A hangout that needs friends ("Meet my
// friends", a beach day), a business contact (a networking dinner), family ("Meet the family") or coworkers
// (after-work drinks) was never offered to someone with none on record, though everyone has friends and family,
// most people around Downtown and Ocean Beach know someone in business, and anyone with a workplace has
// coworkers there. Now the people it needs are thought up and kept with the organiser, so the same names come
// back: first names, a family's shared last name (a cousin's own), coworkers at the organiser's workplace. One
// is made a real, persistent person (a last name, a ViceNet ID, the bond with the organiser: friend, parent,
// sibling, family or coworker) only when a hangout actually brings them in; if that hangout isn't used after
// all, they're only a name again.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type genContact struct {
	ID        string    `json:"id"`
	Organizer string    `json:"organizer"` // their key
	First     string    `json:"first"`
	Male      bool      `json:"male"`
	Kind      string    `json:"kind"`           // friend | business | family | coworker
	Last      string    `json:"last,omitempty"` // family: the family's last name (a cousin's own)
	Relation  string    `json:"relation,omitempty"`
	Place     string    `json:"place,omitempty"` // coworker: where they both work
	Role      string    `json:"role,omitempty"`  // what they are ("runs a small import business")
	Made      time.Time `json:"made"`
	Age       int       `json:"age,omitempty"`
	VNID      string    `json:"vnid,omitempty"` // made a real person (vn-…) by a hangout
	Quest     string    `json:"quest,omitempty"`
	Same      string    `json:"same,omitempty"` // (2.2.67) the same relative as this one, on someone else's record
}

var (
	gcMu     sync.Mutex
	gcList   []*genContact
	gcLoaded string // the path loaded from (another folder: loaded again)
	gcSeq    int
)

func gcPath() string { return filepath.Join(chainDir(), "hangout_contacts.json") }

func gcLoadLocked() {
	if gcLoaded == gcPath() {
		return
	}
	gcLoaded = gcPath()
	gcList, gcSeq = nil, 0
	b, err := readSave(gcPath())
	if err != nil {
		return
	}
	var st struct {
		Seq  int           `json:"seq"`
		List []*genContact `json:"contacts"`
	}
	if json.Unmarshal(b, &st) == nil {
		gcList, gcSeq = st.List, st.Seq
	}
}

func gcSaveLocked() {
	b, _ := json.Marshal(map[string]any{"seq": gcSeq, "contacts": gcList}) // (2.2.67) thousands of relatives: compact
	_ = os.MkdirAll(filepath.Dir(gcPath()), 0o755)
	_ = writeSave(gcPath(), b)
}

// gcHomeXY: where the organiser's life is (home, else work, else where they were last seen).
func gcHomeXY(g NPC) (float64, float64, bool) {
	if g.Bio != nil && g.Bio.Address != nil && !g.Bio.Address.Homeless && (g.Bio.Address.X != 0 || g.Bio.Address.Y != 0) {
		return g.Bio.Address.X, g.Bio.Address.Y, true
	}
	if e, ok := employeeByKey(g.Key); ok && (e.WorkX != 0 || e.WorkY != 0) {
		return e.WorkX, e.WorkY, true
	}
	if g.LastPos[0] != 0 || g.LastPos[1] != 0 {
		return g.LastPos[0], g.LastPos[1], true
	}
	return 0, 0, false
}

// gcNearCentre: within 2.5 km of the game's Downtown or Ocean Beach district points.
func gcNearCentre(x, y float64) bool {
	loadRuntimeData()
	for _, d := range rtDistricts {
		if (strings.EqualFold(d.Name, "Downtown") || strings.EqualFold(d.Name, "Ocean Beach")) && math.Hypot(d.X-x, d.Y-y) < 2500 {
			return true
		}
	}
	return false
}

// gcKnowsBusiness: whether someone with nobody in business on record knows someone anyway. Most people around
// Downtown and Ocean Beach do (7 in 10), fewer elsewhere (3 in 10); the same answer for the same person every time.
func gcKnowsBusiness(g NPC) bool {
	near := false
	if x, y, ok := gcHomeXY(g); ok {
		near = gcNearCentre(x, y)
	}
	if g.Bio != nil && g.Bio.Address != nil && (strings.EqualFold(g.Bio.Address.District, "Downtown") || strings.EqualFold(g.Bio.Address.District, "Ocean Beach")) {
		near = true
	}
	r := hashStr("gcbiz|"+g.Key) % 10
	if near {
		return r < 7
	}
	return r < 3
}

// gcCan: how many of a kind could be thought up for them (0: none: the rules say they don't know such people).
func gcCan(g NPC, kind string) int {
	if !C().HangoutGenContacts || g.Key == "" || g.Deceased {
		return 0
	}
	switch kind {
	case "friend":
		return 6
	case "business":
		if gcKnowsBusiness(g) {
			return 5 // (2.2.61) someone in business knows several: a networking dinner brings a few
		}
	case "family": // everyone has family
		return 5
	case "coworker": // only people with a workplace: the coworkers are at the same place
		if p, _, _ := workPlaceOf(g); p != "" {
			return 2
		}
	}
	return 0
}

// workPlaceOf (2.2.59): where someone works: their schedule's work place, else their ViceNet job.
func workPlaceOf(n NPC) (string, float64, float64) {
	if n.Bio != nil {
		for _, it := range n.Bio.Schedule {
			if strings.EqualFold(it.Category, "work") && strings.TrimSpace(it.LocationName) != "" {
				return it.LocationName, it.LocationCoords[0], it.LocationCoords[1]
			}
		}
	}
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" && e.WorkName != "" {
		return e.WorkName, e.WorkX, e.WorkY
	}
	return "", 0, 0
}

// sameWorkplace: the people ViceNet keeps who work at the same place (by name, or within 40 m).
func sameWorkplace(g NPC) []string {
	wp, wx, wy := workPlaceOf(g)
	if wp == "" {
		return nil
	}
	var out []string
	for _, n := range personas() {
		if n.Key == g.Key || n.Deceased || n.VNID == "" {
			continue
		}
		p, x, y := workPlaceOf(n)
		if p == "" {
			continue
		}
		if strings.EqualFold(p, wp) || ((wx != 0 || wy != 0) && (x != 0 || y != 0) && math.Hypot(x-wx, y-wy) < 40) {
			out = append(out, n.Key)
		}
	}
	return out
}

// gcFamilyLast: the organiser's family name (their last name; one made up and kept if they have none).
func gcFamilyLast(g NPC) string {
	if l := strings.TrimSpace(g.Last); l != "" {
		return l
	}
	if f := strings.Fields(g.Name); len(f) > 1 {
		return f[len(f)-1]
	}
	return pickLastName(hashStr("famlast|"+g.Key), 0, 0, "")
}

var gcFamilyRel = []string{"mother", "father", "brother", "sister", "cousin", "aunt", "uncle"}

var gcBizRoles = []string{"runs a small import business", "owns a couple of rental properties", "has a car detailing shop", "is a real estate agent",
	"runs a restaurant", "manages a nightclub", "is in commercial insurance", "owns a boutique", "runs a marketing agency", "is a mortgage broker"}

// gcEnsure: at least n contacts of that kind for the organiser (as many as they can have), made up if missing.
func gcEnsure(g NPC, kind string, n int) []genContact {
	if c := gcCan(g, kind); n > c {
		n = c
	}
	var family []*Bond
	if kind == "family" {
		family = bondsOf(g.Key)
	}
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	var have []genContact
	used := map[string]bool{}
	for _, c := range gcList {
		if c.Organizer == g.Key {
			used[strings.ToLower(c.First)] = true
			if c.Kind == kind && c.VNID == "" {
				have = append(have, *c)
			}
		}
	}
	if len(have) >= n {
		return have
	}
	taken := takenNames()
	relN := familyRoleCounts(g.Key, family, gcList, "")
	var x, y float64
	if hx, hy, ok := gcHomeXY(g); ok {
		x, y = hx, hy
	}
	changed := false
	for try := 0; len(have) < n && try < 40; try++ {
		gcSeq++
		r := hashStr(fmt.Sprintf("gc|%s|%d", g.Key, gcSeq))
		male := r&1 == 0
		rel := ""
		if kind == "family" {
			// a mother and a father at most once each; siblings and the rest as they come
			rel = gcFamilyRel[int(r>>9)%len(gcFamilyRel)]
			if !familyRoleAvailable(relN, rel) {
				continue
			}
			switch rel {
			case "mother", "sister", "aunt":
				male = false
			case "father", "brother", "uncle":
				male = true
			}
		}
		first := pickFirstName(r, male, x, y, "")
		if first == "" || used[strings.ToLower(first)] || strings.EqualFold(first, g.First) || firstNameTakenAsFull(taken, first) {
			continue
		}
		c := &genContact{ID: fmt.Sprintf("gc_%04d", gcSeq), Organizer: g.Key, First: first, Male: male, Kind: kind, Made: time.Now(), Relation: rel}
		switch kind {
		case "family":
			c.Age = familyContactAge(g, rel, r)
			if !familyAgeFits(g, c.Age, rel) {
				continue
			}
			c.Last = gcFamilyLast(g) // the family's name; a cousin has their own
			if rel == "cousin" {
				for i := uint32(0); i < 8 && strings.EqualFold(c.Last, gcFamilyLast(g)); i++ {
					c.Last = pickLastName(r+i*104729, x, y, "")
				}
			}
			if taken[strings.ToLower(first+" "+c.Last)] {
				continue // that whole name is someone else's: another first name
			}
			c.Role = g.Name + "'s " + rel
			relN[rel]++
		case "coworker":
			wp, _, _ := workPlaceOf(g)
			c.Place = wp
			c.Role = "works at " + wp + " with " + g.Name
		case "friend":
			c.Role = "a friend of " + g.Name + "'s"
		case "business":
			c.Role = "someone " + g.Name + " knows who " + gcBizRoles[int(r>>8)%len(gcBizRoles)]
		}
		used[strings.ToLower(first)] = true
		gcList = append(gcList, c)
		have = append(have, *c)
		changed = true
	}
	if changed {
		gcSaveLocked()
	}
	return have
}

// firstNameTakenAsFull: a name the world already has as a first name of a kept person is fine to share; only an
// exact full-name match matters (takenNames is full names), so this only refuses a first name that is itself a
// kept person's whole name.
func firstNameTakenAsFull(taken map[string]bool, first string) bool {
	return taken[strings.ToLower(first)]
}

// gcFor: the organiser's unmade contacts (all kinds).
func gcFor(key string) []genContact {
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	var out []genContact
	for _, c := range gcList {
		if c.Organizer == key && c.VNID == "" {
			out = append(out, *c)
		}
	}
	return out
}

// gcRatify: a new person a hangout made whose first name is one of the organiser's thought-up contacts becomes
// that contact: the record keeps their ViceNet ID, and they get a friend bond with the organiser.
func gcRatify(q *Quest, vn string) bool {
	if q == nil || q.Hangout == nil || q.Hangout.Organizer == "" || vn == "" {
		return false
	}
	n, ok := personaByID(vn)
	if !ok {
		return false
	}
	first := strings.ToLower(strings.TrimSpace(firstNonEmpty(n.First, strings.Fields(n.Name + " ")[0])))
	var hit *genContact
	gcMu.Lock()
	gcLoadLocked()
	for _, c := range gcList {
		if c.Organizer == q.Hangout.Organizer && c.VNID == "" && strings.ToLower(c.First) == first {
			cp := *c
			hit = &cp
			break
		}
	}
	gcMu.Unlock()
	if hit == nil {
		return false
	}
	g, ok := personaByKey(q.Hangout.Organizer)
	if !ok {
		return false
	}
	if hit.Kind == "family" {
		role := hit.Relation
		bonds := bondsOf(g.Key)
		gcMu.Lock()
		counts := familyRoleCounts(g.Key, bonds, gcList, hit.ID)
		gcMu.Unlock()
		age := hit.Age
		if age == 0 {
			age = familyContactAge(g, role, hashStr(hit.ID))
		}
		if !familyRoleAvailable(counts, role) || !familyAgeFits(g, age, role) {
			docWrite("family", fmt.Sprintf("%s: could not add %s as %s; limit or age fails", g.Name, n.Name, role))
			return false
		}
		fitted, err := assignFamilyAge(n, age)
		if err != nil {
			docWrite("family", err.Error())
			return false
		}
		if err := bondRelative(g, fitted, role); err != nil {
			docWrite("family", err.Error())
			return false
		}
		withNPC(n.Key, func(x *NPC) {
			x.Age, x.DOB, x.FamilyAgeLocked = fitted.Age, fitted.DOB, true
			x.ModelKey, x.ModelName = fitted.ModelKey, fitted.ModelName
		})
		n = fitted
	}
	gcMu.Lock()
	for _, c := range gcList {
		if c.ID == hit.ID && c.VNID == "" {
			c.VNID, c.Quest, c.Age = vn, q.ID, n.Age
			break
		}
	}
	gcSaveLocked()
	gcMu.Unlock()
	switch hit.Kind {
	case "family":
		// the family's last name (a cousin's own), whatever the answer called them, unless that name is taken
		if full := hit.First + " " + hit.Last; hit.Last != "" && !strings.EqualFold(n.Name, full) && !takenNames()[strings.ToLower(full)] {
			withNPC(n.Key, func(x *NPC) {
				x.Name = full
				splitNameParts(x)
				x.First, x.KeepFirst = hit.First, true
				x.GameLabel = gameLabel(x)
			})
			n, _ = personaByID(vn)
		}
		// (2.2.67) their other relatives' record of the same person is this person too
		var same []genContact
		gcMu.Lock()
		for _, c := range gcList {
			if c.VNID == "" && c.ID != hit.ID && (c.ID == hit.Same || c.Same != "" && c.Same == firstNonEmpty(hit.Same, hit.ID)) {
				same = append(same, *c)
			}
		}
		gcMu.Unlock()
		for _, candidate := range same {
			if o, ok := personaByKey(candidate.Organizer); ok && familyAgeFits(o, n.Age, candidate.Relation) {
				if err := bondRelative(o, n, candidate.Relation); err == nil {
					gcMu.Lock()
					for _, c := range gcList {
						if c.ID == candidate.ID && c.VNID == "" {
							c.VNID, c.Quest, c.Age = vn, q.ID, n.Age
						}
					}
					gcSaveLocked()
					gcMu.Unlock()
				}
			}
		}
	case "coworker":
		// (2.5.14) a coworker at a place their own job doesn't fit (a mechanic "at Aleja's Cafe") isn't made one: the
		// workplace of the person who knew them never becomes theirs against their occupation
		if hit.Place != "" && strings.TrimSpace(n.Occupation) != "" && !workFitsJob(n, hit.Place, 0, 0) {
			docWrite("quests", fmt.Sprintf("%s's coworker contact %s: their job (%s) doesn't fit %s: a friend, not a coworker there", g.Name, n.Name, n.Occupation, hit.Place))
			_, _ = setBond(g, n, "friend", "", hit.Role, "hangout")
			break
		}
		_, _ = setBond(g, n, "coworker", "works with you at "+hit.Place, "", "hangout")
		if hit.Place != "" {
			withNPC(n.Key, func(x *NPC) {
				if !strings.Contains(strings.ToLower(x.Occupation), strings.ToLower(hit.Place)) {
					x.Occupation = strings.TrimSpace(firstNonEmpty(x.Occupation, "works") + " at " + hit.Place)
				}
			})
			addMemory(n.Key, "You work at "+hit.Place+" with "+g.Name+".")
		}
	default:
		_, _ = setBond(g, n, "friend", "", hit.Role, "hangout")
	}
	if hit.Kind == "business" && strings.TrimSpace(n.Occupation) == "" {
		withNPC(n.Key, func(x *NPC) { x.Occupation = strings.TrimPrefix(hit.Role, "someone "+g.Name+" knows who ") })
	}
	docWrite("quests", fmt.Sprintf("%s's contact %s is now a real person: %s (%s)", g.Name, hit.First, n.Name, vn))
	go saveNPCStore()
	return true
}

// gcUnratify: the hangout's new people were dropped (the hangout wasn't used): their contacts are first names again.
func gcUnratify(vns []string) {
	if len(vns) == 0 {
		return
	}
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	changed := false
	for _, c := range gcList {
		if c.VNID != "" && containsStr(vns, c.VNID) {
			if _, ok := personaByID(c.VNID); !ok {
				c.VNID, c.Quest = "", ""
				changed = true
			}
		}
	}
	if changed {
		gcSaveLocked()
	}
}

// gcText: the prompt's lines for the contacts a hangout may bring in (the ones it needs that the organiser has no
// real person for).
func gcText(g NPC, l []genContact) string {
	if len(l) == 0 {
		return ""
	}
	var parts []string
	for _, c := range l {
		sex := "woman"
		if c.Male {
			sex = "man"
		}
		if c.Kind == "family" && c.Last != "" {
			parts = append(parts, fmt.Sprintf("%s %s (%s, %s)", c.First, c.Last, sex, c.Role))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%s, %s)", c.First, sex, c.Role))
	}
	return "- PEOPLE " + strings.ToUpper(g.Name) + " KNOWS THAT " + strings.ToUpper(playerName()) + " HASN'T MET (first names only so far; use them for the parts nobody above fits): " +
		strings.Join(parts, "; ") + ". To bring one in, put them in new_people with exactly that first name (family: exactly that full name; anyone else: a last name you choose), that gender, and that role.\n"
}
