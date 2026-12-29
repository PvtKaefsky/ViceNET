package main

// (2.4.9) One place, two names. ViceNet's place list (locations.txt) and the game's own business list name the same
// building differently: the game adds the district to every branch ("Mezzasega Espresso - Tequesta"), the place
// list doesn't ("Mezzasega Espresso"). The two lists were merged by exact name only, so such a building became two
// places, and the World Registry made a property (with its own owner) for each as you came across them.
//
// Now a name and the same name with " - <its district>" after it, within samePlaceM of each other, are one place:
//   - looking a place up finds the property already registered under the other name (no second one is made);
//   - two such properties already registered: one is kept and the other counts as it (aliasOf). Nothing is
//     deleted: the other record stays in the save as it was, so anything that still points at it keeps working;
//     it's only left out of lists, searches and the World Registry's own choices. The one kept is the one that's
//     yours or in use (your business, your staff's workplace, a quest, a tenant, a dashboard edit); when both
//     are, neither is touched. The one kept gets the other's height when it has none.

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

const samePlaceM = 60.0

// placeNameSplit: "mezzasega espresso", "tequesta" for "Mezzasega Espresso - Tequesta".
func placeNameSplit(s string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndex(s, " - "); i > 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
	}
	return s, ""
}

// samePlaceNames: one name is the other with " - <district>" after it (the district the record is in, or one of
// the game's districts). Two different suffixes, or the same name twice, aren't this.
func samePlaceNames(a, b, district string) bool {
	ba, sa := placeNameSplit(a)
	bb, sb := placeNameSplit(b)
	if ba == "" || ba != bb || (sa == "") == (sb == "") {
		return false
	}
	suf := sa + sb
	return suf == strings.ToLower(strings.TrimSpace(district)) || isDistrictName(suf)
}

func isDistrictName(s string) bool {
	if s == "" {
		return false
	}
	loadRuntimeData()
	for _, d := range rtDistricts {
		if strings.EqualFold(d.Name, s) {
			return true
		}
	}
	for _, p := range places {
		if strings.EqualFold(p.District, s) {
			return true
		}
	}
	return false
}

// samePlaceLoop: the pairs already registered, once soon after start and then every 30 minutes.
func samePlaceLoop() {
	time.Sleep(20 * time.Second)
	for {
		func() {
			defer func() { recover() }()
			if n := mergeSamePlaceProps(); n > 0 {
				logf("World Registry: %d place(s) registered twice under two names now count as one", n)
			}
		}()
		time.Sleep(30 * time.Minute)
	}
}

// mergeSamePlaceProps: how many records now count as another.
func mergeSamePlaceProps() int {
	if !C().WorldRegistry {
		return 0
	}
	// what's in use outside the registry's properties: staff (workplaces, premises) and quests
	loadStaff()
	staffMu.Lock()
	sj, _ := json.Marshal(staff)
	staffMu.Unlock()
	questMu.Lock()
	qj, _ := json.Marshal(questByID)
	questMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	// and inside the registry, apart from the properties and their history
	var rest map[string]json.RawMessage
	if b, err := json.Marshal(wr); err == nil && json.Unmarshal(b, &rest) == nil {
		delete(rest, "properties")
		delete(rest, "history")
	}
	rj, _ := json.Marshal(rest)
	used := func(p *WRProperty) bool {
		if p.OwnerID == "player" || p.OwnerType == "player" || len(p.OccupantIDs) > 0 || p.AcquiredAt != "" {
			return true
		}
		for _, b := range p.Businesses {
			if b.Operator == "player" || b.OwnerID == "player" || b.ManagerID != "" && b.ManagerSource != "" && b.ManagerSource != "procedural" {
				return true
			}
		}
		q := []byte(p.ID + `"`) // the whole ID ("prop_01390" isn't "prop_013901"); premises keys are "business:<id>"
		return jsonHas(sj, q) || jsonHas(qj, q) || jsonHas(rj, q)
	}
	ids := make([]string, 0, len(wr.Props))
	for id, p := range wr.Props {
		if p != nil && p.AliasOf == "" && (p.X != 0 || p.Y != 0) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	n := 0
	for i, ida := range ids {
		a := wr.Props[ida]
		if a.AliasOf != "" {
			continue
		}
		for _, idb := range ids[i+1:] {
			b := wr.Props[idb]
			if b.AliasOf != "" || wrDist(a.X, a.Y, b.X, b.Y) > samePlaceM || (a.Z != 0 && b.Z != 0 && absf(a.Z-b.Z) > 8) {
				continue
			}
			if !samePlaceNames(a.Name, b.Name, firstNonEmpty(a.District, b.District)) {
				continue
			}
			ua, ub := used(a), used(b)
			if ua && ub {
				continue // both in use: left as they are
			}
			keep, drop := a, b
			if ub || (!ua && a.Z == 0 && b.Z != 0) { // the one in use; else the one with a height (the game's)
				keep, drop = b, a
			}
			drop.AliasOf = keep.ID
			if keep.Z == 0 && drop.Z != 0 {
				keep.Z = drop.Z
			}
			if keep.CatalogueID == "" && drop.CatalogueID != "" {
				keep.CatalogueID, keep.CatalogueFlags = drop.CatalogueID, drop.CatalogueFlags
			}
			n++
			if drop == a {
				break
			}
		}
	}
	if n > 0 {
		wrCache, bizIdx, accessIdx = map[string]any{}, nil, nil
		saveWorldLocked()
	}
	return n
}

func jsonHas(b, q []byte) bool { return len(b) > 0 && strings.Contains(string(b), string(q)) }

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
