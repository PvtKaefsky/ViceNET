package main

// (2.2.59) People an organiser knows whom ViceNet hasn't made yet. A hangout that needs friends ("Meet my
// friends", a beach day) or a business contact (a networking dinner) was never offered to someone with
// none on record, though everyone has friends and most people around Downtown and Ocean Beach know someone in
// business. Now the people it needs are thought up as first names (with what they are to the organiser) and kept
// with the organiser, so the same names come back. One is made a real, persistent person (a last name, a ViceNet
// ID, a friend bond with the organiser) only when a hangout actually brings them in; if that hangout
// isn't used after all, they're a first name again.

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
	Kind      string    `json:"kind"`           // friend | business
	Role      string    `json:"role,omitempty"` // what they are ("runs a small import business")
	Made      time.Time `json:"made"`
	VNID      string    `json:"vnid,omitempty"` // made a real person (vn-…) by a hangout
	Quest     string    `json:"quest,omitempty"`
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
	b, err := os.ReadFile(gcPath())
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
	b, _ := json.MarshalIndent(map[string]any{"seq": gcSeq, "contacts": gcList}, "", "  ")
	_ = os.MkdirAll(filepath.Dir(gcPath()), 0o755)
	_ = os.WriteFile(gcPath(), b, 0o644)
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
		return 3
	case "business":
		if gcKnowsBusiness(g) {
			return 1
		}
	}
	return 0
}

var gcBizRoles = []string{"runs a small import business", "owns a couple of rental properties", "has a car detailing shop", "is a real estate agent",
	"runs a restaurant", "manages a nightclub", "is in commercial insurance", "owns a boutique", "runs a marketing agency", "is a mortgage broker"}

// gcEnsure: at least n contacts of that kind for the organiser (as many as they can have), made up if missing.
func gcEnsure(g NPC, kind string, n int) []genContact {
	if c := gcCan(g, kind); n > c {
		n = c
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
	var x, y float64
	if hx, hy, ok := gcHomeXY(g); ok {
		x, y = hx, hy
	}
	changed := false
	for try := 0; len(have) < n && try < 40; try++ {
		gcSeq++
		r := hashStr(fmt.Sprintf("gc|%s|%d", g.Key, gcSeq))
		male := r&1 == 0
		first := pickFirstName(r, male, x, y, "")
		if first == "" || used[strings.ToLower(first)] || strings.EqualFold(first, g.First) || firstNameTakenAsFull(taken, first) {
			continue
		}
		c := &genContact{ID: fmt.Sprintf("gc_%04d", gcSeq), Organizer: g.Key, First: first, Male: male, Kind: kind, Made: time.Now()}
		switch kind {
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
func gcRatify(q *Quest, vn string) {
	if q == nil || q.Hangout == nil || q.Hangout.Organizer == "" || vn == "" {
		return
	}
	n, ok := personaByID(vn)
	if !ok {
		return
	}
	first := strings.ToLower(strings.TrimSpace(firstNonEmpty(n.First, strings.Fields(n.Name + " ")[0])))
	var hit *genContact
	gcMu.Lock()
	gcLoadLocked()
	for _, c := range gcList {
		if c.Organizer == q.Hangout.Organizer && c.VNID == "" && strings.ToLower(c.First) == first {
			c.VNID, c.Quest = vn, q.ID
			cp := *c
			hit = &cp
			break
		}
	}
	if hit != nil {
		gcSaveLocked()
	}
	gcMu.Unlock()
	if hit == nil {
		return
	}
	g, ok := personaByKey(q.Hangout.Organizer)
	if !ok {
		return
	}
	_, _ = setBond(g, n, "friend", "", hit.Role, "hangout")
	if hit.Kind == "business" && strings.TrimSpace(n.Occupation) == "" {
		withNPC(n.Key, func(x *NPC) { x.Occupation = strings.TrimPrefix(hit.Role, "someone "+g.Name+" knows who ") })
	}
	docWrite("quests", fmt.Sprintf("%s's contact %s is now a real person: %s (%s)", g.Name, hit.First, n.Name, vn))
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
		parts = append(parts, fmt.Sprintf("%s (%s, %s)", c.First, sex, c.Role))
	}
	return "- PEOPLE " + strings.ToUpper(g.Name) + " KNOWS THAT " + strings.ToUpper(playerName()) + " HASN'T MET (first names only so far; use them for the parts nobody above fits): " +
		strings.Join(parts, "; ") + ". To bring one in, put them in new_people with exactly that first name, a last name you choose, that gender, and that role.\n"
}
