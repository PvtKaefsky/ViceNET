package main

// (2.2.61) An NPC's connections, for the dashboard's World tab and mods: who they know (relationship, family,
// friend, coworker...), from the bonds, relations, thought-up contacts and people in power they know. Edits use the
// bond API (POST/DELETE /api/v1/bonds); a thought-up contact (first name only so far) can be made a real person
// here, and new ones added.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

func actorConnections(n NPC) map[string]any {
	var bonds []map[string]any
	for _, b := range bondsOf(n.Key) {
		other, label := b.B, b.Label
		kind := b.Kind
		if b.B == n.Key { // seen from the other side
			other = b.A
			kind = bondMirrorKind(b.Kind)
			label = ""
		}
		o, ok := personaByKey(other)
		if !ok {
			continue
		}
		bonds = append(bonds, map[string]any{"key": o.Key, "vnId": o.VNID, "name": o.Name, "kind": kind, "label": label, "note": b.Note, "dead": o.Deceased, "by": b.By})
	}
	var rels []map[string]any
	for _, r := range relationsOf(n.Key, 0.2) {
		w, _ := r["with"].(string)
		if w == "" || w == "player" {
			continue
		}
		o, ok := personaByKey(w)
		if !ok {
			continue
		}
		rels = append(rels, map[string]any{"key": o.Key, "vnId": o.VNID, "name": o.Name, "level": r["level"], "affinity": r["affinity"], "familiarity": r["familiarity"], "dead": o.Deceased})
	}
	var notMet []map[string]any
	ensureFamily([]NPC{n}) // (2.2.67) everyone has one
	for _, c := range gcFor(n.Key) {
		notMet = append(notMet, map[string]any{"id": c.ID, "first": c.First, "last": c.Last, "kind": c.Kind, "relation": c.Relation, "role": c.Role, "male": c.Male, "place": c.Place})
	}
	var vips []map[string]any
	for _, v := range vipContactsOf(n) {
		// (2.3.6) whether they're a full character yet (the dashboard's Make the character / View character)
		av, _ := actorView(v.ActorID)
		vips = append(vips, map[string]any{"actorId": v.ActorID, "name": v.Name, "what": v.What, "kind": v.Kind,
			"vnId": av.VN, "materialized": av.VN != "", "dead": av.Dead})
	}
	if bonds == nil {
		bonds = []map[string]any{}
	}
	if rels == nil {
		rels = []map[string]any{}
	}
	if notMet == nil {
		notMet = []map[string]any{}
	}
	if vips == nil {
		vips = []map[string]any{}
	}
	return map[string]any{"person": personRef(n), "bonds": bonds, "relations": rels, "notMetYet": notMet, "peopleInPower": vips}
}

// bondMirrorKind: a bond seen from B's side (A is B's parent: B is A's child).
func bondMirrorKind(k string) string {
	switch k {
	case "parent":
		return "child"
	case "child":
		return "parent"
	}
	return k
}

// gcAdd: a contact added by hand (a first name and what they are to the person); made real later, or now.
func gcAdd(g NPC, first, kind, relation string, male bool) (genContact, error) {
	first = strings.TrimSpace(first)
	if first == "" {
		return genContact{}, fmt.Errorf("a first name, please")
	}
	switch kind {
	case "friend", "family", "coworker", "business":
	default:
		return genContact{}, fmt.Errorf("kind: friend, family, coworker or business")
	}
	var bonds []*Bond
	if kind == "family" {
		bonds = bondsOf(g.Key)
	}
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	gcSeq++
	c := &genContact{ID: fmt.Sprintf("gc_%04d", gcSeq), Organizer: g.Key, First: first, Male: male, Kind: kind, Relation: relation, Made: time.Now()}
	switch kind {
	case "family":
		c.Relation = firstNonEmpty(strings.ToLower(strings.TrimSpace(relation)), "cousin")
		if !familyRoleAvailable(familyRoleCounts(g.Key, bonds, gcList, ""), c.Relation) {
			return genContact{}, fmt.Errorf("unknown family role or family limit reached: %s", c.Relation)
		}
		if c.Relation != "cousin" {
			c.Male = familyRels[c.Relation].Male
		}
		c.Age = familyContactAge(g, c.Relation, hashStr(c.ID))
		if !familyAgeFits(g, c.Age, c.Relation) {
			return genContact{}, fmt.Errorf("no plausible adult age for a %s of %s", c.Relation, g.Name)
		}
		if c.Relation != "cousin" {
			c.Last = gcFamilyLast(g)
		} else {
			c.Last = pickLastName(hashStr("gcadd|"+c.ID), 0, 0, "")
		}
		c.Role = g.Name + "'s " + c.Relation
	case "coworker":
		wp, _, _ := workPlaceOf(g)
		c.Place = wp
		c.Role = "works with " + g.Name + map[bool]string{true: " at " + wp, false: ""}[wp != ""]
	case "business":
		c.Role = "someone " + g.Name + " knows through business"
	default:
		c.Role = "a friend of " + g.Name + "'s"
	}
	gcList = append(gcList, c)
	gcSaveLocked()
	return *c, nil
}

// makePowerContact (2.3.6): one of the person's people in power, made a character through the World Registry
// (wrResolveActor), only if they really are one of that person's contacts.
func makePowerContact(n NPC, actorID string) (string, error) {
	known := false
	for _, c := range vipContactsOf(n) {
		known = known || c.ActorID == actorID
	}
	if !known {
		return "", fmt.Errorf("%s isn't one of %s's people in power", actorID, n.Name)
	}
	v, ok := actorView(actorID)
	if !ok {
		return "", fmt.Errorf("no person %s in the world registry", actorID)
	}
	if v.Dead {
		return "", fmt.Errorf("%s is dead", v.Name)
	}
	if v.VN != "" {
		if p, ok := personaByID(v.VN); ok && p.Key != "" {
			return v.VN, nil
		}
	}
	return wrResolveActor(actorID, "made from "+n.Name+"'s connections on the dashboard")
}

// gcMake: a thought-up contact made a real, persistent person now (a last name, an ID, the bond).
func gcMake(g NPC, id string) (string, error) {
	gcMu.Lock()
	gcLoadLocked()
	var c *genContact
	for _, x := range gcList {
		if x.ID == id && x.Organizer == g.Key {
			c = x
		}
	}
	if c == nil || c.VNID != "" {
		gcMu.Unlock()
		return "", fmt.Errorf("no such contact (or already a real person)")
	}
	cp := *c
	gcMu.Unlock()
	last := cp.Last
	if last == "" {
		last = pickLastName(hashStr("gcmake|"+cp.ID), 0, 0, "")
	}
	sex := "woman"
	if cp.Male {
		sex = "man"
	}
	vn, err := newMissionPerson(intelNewPerson{Key: cp.ID, Name: cp.First + " " + last, Gender: sex, Role: cp.Role}, "made from the dashboard")
	if err != nil {
		return "", err
	}
	if !gcRatify(&Quest{ID: "dashboard", Hangout: &HangoutInfo{Organizer: g.Key}}, vn) {
		dropMissionPeople([]string{vn})
		return "", fmt.Errorf("the contact could not be linked without conflicting with existing family or age records")
	}
	return vn, nil
}

func apiConnections(h func(string, func(http.ResponseWriter, *http.Request))) {
	person := func(w http.ResponseWriter, id string) (NPC, bool) {
		n, ok := wrPerson(id) // (2.2.65) the dead too
		if !ok {
			fail(w, 404, "no such person: "+id)
		}
		return n, ok
	}
	h("GET /api/v1/world/choices", func(w http.ResponseWriter, r *http.Request) { ok2(w, worldChoices()) })
	h("GET /api/v1/actors/{id}/connections", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		ok2(w, actorConnections(n))
	})
	h("POST /api/v1/actors/{id}/contacts", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		var in struct {
			First, Kind, Relation string
			Male                  bool
			Make                  bool
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		c, err := gcAdd(n, in.First, strings.ToLower(in.Kind), strings.ToLower(in.Relation), in.Male)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if in.Make {
			vn, err := gcMake(n, c.ID)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			ok2(w, map[string]any{"contact": c, "vnId": vn})
			return
		}
		ok2(w, map[string]any{"contact": c})
	})
	h("POST /api/v1/actors/{id}/contacts/{cid}/make", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		vn, err := gcMake(n, r.PathValue("cid"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok2(w, map[string]any{"vnId": vn})
	})
	// (2.3.6) a person in power they know (a World Registry person) made the full character they already are: the
	// same identity (name, sex, occupation, affiliations, every registry reference); never spawned by this; asked
	// twice: the same character; the dead are never made alive
	h("POST /api/v1/actors/{id}/power-contacts/{actorId}/make", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		vn, err := makePowerContact(n, r.PathValue("actorId"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok2(w, map[string]any{"vnId": vn, "materialized": true})
	})
	h("DELETE /api/v1/actors/{id}/contacts/{cid}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		gcMu.Lock()
		gcLoadLocked()
		kept := gcList[:0]
		removed := false
		for _, c := range gcList {
			if c.ID == r.PathValue("cid") && c.Organizer == n.Key && c.VNID == "" {
				removed = true
				continue
			}
			kept = append(kept, c)
		}
		gcList = kept
		gcSaveLocked()
		gcMu.Unlock()
		ok2(w, map[string]any{"removed": removed})
	})
}

// worldChoices (2.2.61): the values the World Registry's forms pick from (organization type, leader, parent,
// jurisdiction, the game's relationship groups and gang models), for searchable dropdowns.
func worldChoices() map[string]any {
	worldEnsure()
	type opt struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	types := []string{"corporation", "private_organization", "community_organization", "advocacy_group", "public_institution", "government", "government_department",
		"political_party", "political_campaign", "political_committee", "street_gang", "criminal_organization", "motorcycle_club", "criminal_syndicate",
		"organized_crime_family", "cartel", "independent_crew", "prison_gang", "player_crew"}
	people := []opt{{ID: "player", Name: playerName() + " (you)"}}
	var orgs []opt
	jur := map[string]bool{"Vice City": true, "Leonida": true, "Leonida Keys": true, "Port Gellhorn": true, "Ambrosia": true, "Grassrivers": true}
	groups := map[string]bool{}
	for _, g := range nativeGangs {
		groups[g.group] = true
	}
	models := map[string]bool{}
	wrMu.Lock()
	for id := range wr.Actors {
		if v, ok := actorViewLocked(id); ok && !v.Dead && v.VN == "" {
			people = append(people, opt{ID: id, Name: v.Name + map[bool]string{true: " · " + v.Occupation, false: ""}[v.Occupation != ""]})
		}
	}
	for id := range wr.Orgs {
		var o WROrg
		if effectiveLocked("organization", id, &o) {
			orgs = append(orgs, opt{ID: id, Name: o.Name})
			if o.Jurisdiction != "" {
				jur[o.Jurisdiction] = true
			}
			for _, g := range o.NativeGroups {
				groups[g] = true
			}
			for _, m := range o.NativeModels {
				models[m] = true
			}
		}
	}
	for _, of := range wr.Offices {
		var e WROffice
		effectiveLocked("government_office", of.ID, &e)
		if e.Jurisdiction != "" {
			jur[e.Jurisdiction] = true
		}
	}
	wrMu.Unlock()
	for _, n := range personas() {
		if n.VNID != "" && !n.Deceased {
			people = append(people, opt{ID: n.VNID, Name: n.Name + map[bool]string{true: " · " + n.Occupation, false: ""}[n.Occupation != ""]})
		}
	}
	loadRuntimeData()
	for _, d := range rtDistricts {
		jur[d.Name] = true
	}
	for _, m := range pedModelNames() {
		if strings.HasPrefix(m, "g_") {
			models[m] = true
		}
	}
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	sort.Slice(people, func(i, j int) bool {
		return people[i].ID == "player" || (people[j].ID != "player" && people[i].Name < people[j].Name)
	})
	sort.Slice(orgs, func(i, j int) bool { return orgs[i].Name < orgs[j].Name })
	return map[string]any{"types": types, "people": people, "organizations": orgs, "jurisdictions": keys(jur), "nativeGroups": keys(groups), "nativeModels": keys(models)}
}
